package engine

import (
	"regexp"
	"strings"

	"latch/internal/lua"
)

// evOrigin und evLine liefern Name und Zeile des Netz-Ereignisses, aus dem ein Argument stammt.
func evOrigin(args []*Val) string {
	_, s := evSource(args)
	return s
}

func evLine(args []*Val) int {
	l, _ := evSource(args)
	return l
}

func evSource(args []*Val) (int, string) {
	for _, v := range args {
		if v.deepTaint(0)&tEvent != 0 {
			return v.origin()
		}
	}
	return 0, "?"
}

// checkIdent meldet, wenn Spieler-Kennungen oder ein Feld mit Namen wie token/password
// in einem ausgehenden Request stecken.
func (a *luaAnalyzer) checkIdent(args []*Val, line int, fn string) {
	cfg := a.cfg
	for _, v := range args {
		if v.deepTaint(0)&tIdent != 0 {
			l, s := identSource(v, 0)
			if s == "" || l == 0 {
				// Quelle liegt in einer anderen Datei oder ließ sich keiner Zeile zuordnen
				a.add(newHit(cfg.ident, line, "",
					"Player identifiers are sent out via %s.", fn))
				return
			}
			a.add(newHit(cfg.ident, line, "",
				"Player identifiers from %s (line %d) are sent out via %s.", s, l, fn))
			return
		}
	}
	// Feldnamen nur im Rumpf (4. Argument), nicht in den Kopfzeilen
	if len(args) >= 4 {
		for k := range args[3].Fields {
			lk := strings.ToLower(k)
			for _, suf := range cfg.identFields {
				if strings.HasSuffix(lk, suf) {
					a.add(newHit(cfg.ident, line, "",
						"A field named %q is sent out via %s.", k, fn))
					return
				}
			}
		}
	}
}

func identSource(v *Val, depth int) (int, string) {
	if v.Taint&tIdent != 0 && v.Origin != 0 {
		return v.Origin, v.OriginFn
	}
	if depth < 3 {
		for _, f := range v.Fields {
			if f.deepTaint(0)&tIdent != 0 {
				return identSource(f, depth+1)
			}
		}
	}
	return v.origin()
}

var (
	aceHardID  = regexp.MustCompile(`add_principal\s+identifier\.[a-z0-9]+:[0-9a-z]{4,}`)
	aceAllCmds = regexp.MustCompile(`add_ace\s+\S+\s+command\s+allow`)
)

// checkAce prüft einen Konsolenbefehl auf fest verdrahtete Admin-Rechte. Geprüft werden
// die aufgelösten Strings und alle String-Literale im Argument (Vorlagen für string.format).
func (a *luaAnalyzer) checkAce(v *Val, e lua.Expr, line int) {
	cands := append([]string{}, v.Strs...)
	cands = luaStringLits(e, cands, 0)
	for _, c := range cands {
		s := strings.ToLower(c)
		switch {
		case aceHardID.MatchString(s):
			a.add(newHit(a.cfg.ace, line, "", "The command grants permissions to a hard-coded identifier: %s", aceClip(c)))
			return
		case aceAllCmds.MatchString(s):
			a.add(newHit(a.cfg.ace, line, "", "The command allows all console commands: %s", aceClip(c)))
			return
		case strings.Contains(s, "add_principal"):
			for _, g := range a.cfg.aceGroups {
				if strings.HasSuffix(strings.TrimSpace(s), g) {
					a.add(newHit(a.cfg.ace, line, "", "The command permanently adds someone to the group %s: %s", g, aceClip(c)))
					return
				}
			}
		}
	}
}

func aceClip(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

func luaStringLits(e lua.Expr, out []string, depth int) []string {
	if e == nil || depth > 8 {
		return out
	}
	switch x := e.(type) {
	case *lua.StringExpr:
		out = append(out, x.Value)
	case *lua.ParenExpr:
		out = luaStringLits(x.X, out, depth+1)
	case *lua.BinExpr:
		out = luaStringLits(x.L, out, depth+1)
		out = luaStringLits(x.R, out, depth+1)
	case *lua.MethodCallExpr:
		out = luaStringLits(x.Obj, out, depth+1)
	case *lua.CallExpr:
		for _, arg := range x.Args {
			out = luaStringLits(arg, out, depth+1)
		}
	}
	return out
}

// aceCheckFns sind die Natives, mit denen eine Ressource die Rechte eines Spielers prüft.
var aceCheckFns = map[string]bool{"IsPlayerAceAllowed": true, "IsPrincipalAceAllowed": true}

// aceGuarded meldet, ob ein Ereignis-Handler eine ACE-Prüfung aufruft: direkt im Rumpf
// oder in einer benannten Funktion, die der Rumpf aufruft (eine Ebene tief, z.B. GetPrivs).
// Ob das Ergebnis der Prüfung den Codepfad wirklich sperrt, wird nicht bewiesen; darum
// stuft ein Treffer nur ab und schaltet nicht still.
func (a *luaAnalyzer) aceGuarded(f *lua.FuncExpr) bool {
	return a.callsACE(f.Body, 1)
}

func (a *luaAnalyzer) callsACE(body []lua.Stmt, depth int) bool {
	found := false
	walkLua(body, func(e lua.Expr) {
		if found {
			return
		}
		call, ok := e.(*lua.CallExpr)
		if !ok {
			return
		}
		n, ok := call.Fn.(*lua.NameExpr)
		if !ok {
			return
		}
		if n.Sym == nil && aceCheckFns[n.Name] {
			found = true
			return
		}
		if depth <= 0 {
			return
		}
		var v *Val
		if n.Sym != nil {
			v = a.env[n.Sym]
		} else {
			v = a.env["g:"+n.Name]
		}
		if v == nil {
			return
		}
		for _, fn := range v.Funcs {
			if a.callsACE(fn.Body, depth-1) {
				found = true
				return
			}
		}
	})
	return found
}

// walkLua ruft visit für jeden Ausdruck in stmts auf, auch in verschachtelten Funktionen.
func walkLua(stmts []lua.Stmt, visit func(lua.Expr)) {
	var expr func(e lua.Expr)
	var block func(b []lua.Stmt)
	exprs := func(list []lua.Expr) {
		for _, e := range list {
			expr(e)
		}
	}
	expr = func(e lua.Expr) {
		if e == nil {
			return
		}
		visit(e)
		switch x := e.(type) {
		case *lua.IndexExpr:
			expr(x.Obj)
			expr(x.Key)
		case *lua.CallExpr:
			expr(x.Fn)
			exprs(x.Args)
		case *lua.MethodCallExpr:
			expr(x.Obj)
			exprs(x.Args)
		case *lua.FuncExpr:
			block(x.Body)
		case *lua.BinExpr:
			expr(x.L)
			expr(x.R)
		case *lua.UnExpr:
			expr(x.X)
		case *lua.ParenExpr:
			expr(x.X)
		case *lua.TableExpr:
			for _, f := range x.Fields {
				expr(f.Key)
				expr(f.Value)
			}
		}
	}
	block = func(b []lua.Stmt) {
		for _, s := range b {
			switch x := s.(type) {
			case *lua.LocalStmt:
				exprs(x.Exprs)
			case *lua.AssignStmt:
				exprs(x.Targets)
				exprs(x.Exprs)
			case *lua.CallStmt:
				expr(x.Call)
			case *lua.DoStmt:
				block(x.Body)
			case *lua.WhileStmt:
				expr(x.Cond)
				block(x.Body)
			case *lua.RepeatStmt:
				block(x.Body)
				expr(x.Cond)
			case *lua.IfStmt:
				exprs(x.Conds)
				for _, bl := range x.Blocks {
					block(bl)
				}
				block(x.Else)
			case *lua.NumForStmt:
				expr(x.Start)
				expr(x.Stop)
				expr(x.Step)
				block(x.Body)
			case *lua.GenForStmt:
				exprs(x.Exprs)
				block(x.Body)
			case *lua.FuncStmt:
				expr(x.Target)
				block(x.Func.Body)
			case *lua.LocalFuncStmt:
				block(x.Func.Body)
			case *lua.ReturnStmt:
				exprs(x.Exprs)
			case *lua.DeferStmt:
				block(x.Body)
			}
		}
	}
	block(stmts)
}
