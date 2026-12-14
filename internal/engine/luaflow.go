package engine

import (
	"math"
	"strconv"
	"strings"

	"latch/internal/lua"
	"latch/rules"
)

// Die Lua-Analyse ist eine flussunabhängige Datenflussanalyse über den
// Syntaxbaum einer Datei. Jeder Ausdruck wird auf einen abstrakten Wert
// abgebildet: mögliche konstante Strings, mögliche eingebaute Funktionen,
// Herkunftsmarken (Netzantwort, Server-Geheimnis). Der Code wird dabei nur
// gelesen, nie ausgeführt.

type taint uint8

const (
	tNet     taint = 1 << iota // stammt aus einer HTTP-Antwort
	tSecret                    // stammt aus einem Server-Geheimnis
	tResPath                   // Pfad einer (fremden) Ressource
	tEvent                     // Parameter eines Netz-Ereignisses
	tIdent                     // Spieler-Kennung

	tFlow = tNet | tSecret | tEvent | tIdent
)

const (
	maxStrs    = 8
	maxStrLen  = 2048
	maxFuncs   = 8
	maxFields  = 256
	maxIter    = 6
	stepBudget = 3_000_000
)

type Val struct {
	Strs      []string
	Num       float64
	HasNum    bool
	Builtins  []string
	Funcs     []*lua.FuncExpr
	Fields    map[string]*Val
	Taint     taint
	Origin    int    // Zeile der Taint-Quelle
	OriginFn  string // Name der Quelle
	DynGlobal bool   // _G[<nicht auflösbar>]
	SelfRes   bool   // GetCurrentResourceName()
	Open      bool   // String-Wert ist (auch) etwas, das statisch nicht aufzählbar ist
	NumMulti  bool   // mehrere verschiedene Zahlen möglich
}

func addStr(list []string, s string) ([]string, bool) {
	if len(s) > maxStrLen {
		return list, false
	}
	for _, x := range list {
		if x == s {
			return list, false
		}
	}
	if len(list) >= maxStrs {
		return list, false
	}
	return append(list, s), true
}

func hasStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// join übernimmt alles aus src nach dst; true, wenn dst sich geändert hat.
func join(dst, src *Val, depth int) bool {
	if src == nil || dst == src {
		return false
	}
	ch := false
	for _, s := range src.Strs {
		var c bool
		dst.Strs, c = addStr(dst.Strs, s)
		ch = ch || c
		if !c && !dst.Open && !hasStr(dst.Strs, s) {
			dst.Open = true // Liste voll: ab hier gilt der Wert als offen
			ch = true
		}
	}
	if src.Open && !dst.Open {
		dst.Open = true
		ch = true
	}
	for _, b := range src.Builtins {
		var c bool
		dst.Builtins, c = addStr(dst.Builtins, b)
		ch = ch || c
	}
	if src.NumMulti && !dst.NumMulti {
		dst.NumMulti, dst.HasNum = true, false
		ch = true
	}
	if src.HasNum && !dst.NumMulti {
		if !dst.HasNum {
			dst.HasNum, dst.Num = true, src.Num
			ch = true
		} else if dst.Num != src.Num {
			dst.NumMulti, dst.HasNum = true, false
			ch = true
		}
	}
outer:
	for _, f := range src.Funcs {
		for _, g := range dst.Funcs {
			if f == g {
				continue outer
			}
		}
		if len(dst.Funcs) < maxFuncs {
			dst.Funcs = append(dst.Funcs, f)
			ch = true
		}
	}
	if dst.Taint|src.Taint != dst.Taint {
		dst.Taint |= src.Taint
		ch = true
	}
	if dst.Origin == 0 && src.Origin != 0 {
		dst.Origin, dst.OriginFn = src.Origin, src.OriginFn
	}
	if src.DynGlobal && !dst.DynGlobal {
		dst.DynGlobal = true
		ch = true
	}
	if src.SelfRes && !dst.SelfRes {
		dst.SelfRes = true
		ch = true
	}
	if src.Fields != nil && depth < 3 {
		if dst.Fields == nil {
			dst.Fields = map[string]*Val{}
		}
		for k, v := range src.Fields {
			d := dst.Fields[k]
			if d == nil {
				if len(dst.Fields) >= maxFields {
					continue
				}
				d = &Val{}
				dst.Fields[k] = d
				ch = true
			}
			if join(d, v, depth+1) {
				ch = true
			}
		}
	}
	return ch
}

func (v *Val) deepTaint(depth int) taint {
	if v == nil {
		return 0
	}
	t := v.Taint
	if depth < 3 {
		for _, f := range v.Fields {
			t |= f.deepTaint(depth + 1)
		}
	}
	return t
}

func (v *Val) origin() (int, string) {
	if v == nil {
		return 0, ""
	}
	if v.Origin != 0 {
		return v.Origin, v.OriginFn
	}
	for _, f := range v.Fields {
		if f.Origin != 0 {
			return f.Origin, f.OriginFn
		}
	}
	return 0, ""
}

func (v *Val) hasBuiltin(name string) bool {
	for _, b := range v.Builtins {
		if b == name {
			return true
		}
	}
	return false
}

func fmtNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func parseLuaNumber(raw string) (float64, bool) {
	s := strings.TrimRight(raw, "uUlLi")
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		if n, err := strconv.ParseUint(s[2:], 16, 64); err == nil {
			return float64(n), true
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, true
		}
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// luaConfig sind die aus den Regeldateien gelesenen Listen.
type luaConfig struct {
	loader     *rules.Rule
	sources    map[string]bool
	sinks      map[string]bool
	respEvents map[string]bool

	secret        *rules.Rule
	secretConvars map[string]bool
	secretFiles   []string
	outgoing      map[string]bool

	exec    *rules.Rule
	execFns map[string]bool

	fsw       *rules.Rule
	fswTarget []string
	fswDelete map[string]bool

	evRCE   *rules.Rule
	evRegFn map[string]bool

	ident       *rules.Rule
	identFns    map[string]bool
	identFields []string

	ace       *rules.Rule
	aceFns    map[string]bool
	aceGroups []string
}

func newLuaConfig(set *rules.Set) *luaConfig {
	c := &luaConfig{}
	if r := set.First("lua-loader"); r != nil {
		c.loader = r
		c.sources = toSet(r.Strings("sources"), false)
		c.sinks = toSet(r.Strings("sinks"), false)
		c.respEvents = toSet(r.Strings("response_events"), false)
	}
	if r := set.First("secret-exfil"); r != nil && r.HasLang("lua") {
		c.secret = r
		c.secretConvars = toSet(r.Strings("secret_convars"), true)
		for _, s := range r.Strings("secret_files") {
			c.secretFiles = append(c.secretFiles, strings.ToLower(s))
		}
		c.outgoing = toSet(r.Strings("lua_outgoing"), false)
	}
	if r := set.First("exec-shell"); r != nil && r.HasLang("lua") {
		c.exec = r
		c.execFns = toSet(r.Strings("lua_functions"), false)
	}
	if r := set.First("fs-write"); r != nil && r.HasLang("lua") {
		c.fsw = r
		for _, s := range r.Strings("sensitive_targets") {
			c.fswTarget = append(c.fswTarget, strings.ToLower(s))
		}
		c.fswDelete = toSet(r.Strings("lua_delete_functions"), false)
	}
	if r := set.First("event-rce"); r != nil {
		c.evRCE = r
		c.evRegFn = toSet(r.Strings("register_functions"), false)
	}
	if r := set.First("ident-exfil"); r != nil {
		c.ident = r
		c.identFns = toSet(r.Strings("functions"), false)
		for _, s := range r.Strings("field_suffixes") {
			c.identFields = append(c.identFields, strings.ToLower(s))
		}
	}
	if r := set.First("ace-grant"); r != nil {
		c.ace = r
		c.aceFns = toSet(r.Strings("command_functions"), false)
		for _, s := range r.Strings("admin_groups") {
			c.aceGroups = append(c.aceGroups, strings.ToLower(s))
		}
	}
	return c
}

func (c *luaConfig) isHTTP(name string) bool { return c.sources[name] || c.outgoing[name] }

type secretHit struct {
	line int
	what string
}

type luaAnalyzer struct {
	cfg       *luaConfig
	netEvents map[string]bool // per RegisterNetEvent/RegisterServerEvent freigegebene Ereignisse
	aceEvents map[string]bool // Netz-Ereignisse, deren Handler eine ACE-Prüfung aufruft
	resource  string
	env       map[any]*Val
	rets      map[*lua.FuncExpr]*Val
	visited   map[*lua.FuncExpr]bool
	fnStack   []*lua.FuncExpr
	changed   bool
	collect   bool
	steps     int
	hits      []hit
	seen      map[string]bool

	// Gruppenanalyse: mehrere Dateien einer Ressource teilen sich die globale Umgebung
	group     bool
	cur       int
	fileNames []string
	fileRets  []*Val
	hitFiles  [][]hit

	httpLines   []int
	secretHits  []secretHit
	secretFlows bool
}

// analyzeLua wertet einen geparsten Chunk aus und liefert Rohfunde.
func analyzeLua(block []lua.Stmt, cfg *luaConfig, resource string) []hit {
	a := &luaAnalyzer{
		cfg:      cfg,
		resource: resource,
		env:      map[any]*Val{},
		rets:     map[*lua.FuncExpr]*Val{},
		seen:     map[string]bool{},
	}
	for i := 0; i < maxIter; i++ {
		a.changed = false
		a.visited = map[*lua.FuncExpr]bool{}
		a.steps = 0
		a.block(block)
		if !a.changed {
			break
		}
	}
	a.collect = true
	a.visited = map[*lua.FuncExpr]bool{}
	a.steps = 0
	a.httpLines = nil
	a.secretHits = nil
	a.block(block)

	// Geheimnis und ausgehender Request in derselben Datei, ohne nachgewiesenen Fluss
	if cfg.secret != nil && !a.secretFlows && len(a.secretHits) > 0 && len(a.httpLines) > 0 {
		sh := a.secretHits[0]
		a.add(newHit(cfg.secret, sh.line, rules.Lower(cfg.secret.Severity),
			"The file reads the server secret %s and sends an outbound HTTP request in line %d.", sh.what, a.httpLines[0]))
	}
	return a.hits
}

func (a *luaAnalyzer) add(h hit) {
	if !a.collect {
		return
	}
	key := h.rule.ID + ":" + strconv.Itoa(h.line)
	if a.group {
		key = strconv.Itoa(a.cur) + "|" + key
	}
	if a.seen[key] {
		return
	}
	a.seen[key] = true
	if a.group {
		a.hitFiles[a.cur] = append(a.hitFiles[a.cur], h)
		return
	}
	a.hits = append(a.hits, h)
}

func (a *luaAnalyzer) assign(key any, v *Val) {
	if v == nil {
		return
	}
	dst := a.env[key]
	if dst == nil {
		dst = &Val{}
		a.env[key] = dst
		a.changed = true
	}
	if join(dst, v, 0) {
		a.changed = true
	}
}

func nameKey(n *lua.NameExpr) any {
	if n.Sym != nil {
		return n.Sym
	}
	return "g:" + n.Name
}

func (a *luaAnalyzer) global(name string) *Val {
	if v, ok := a.env["g:"+name]; ok {
		return v
	}
	return &Val{Builtins: []string{name}}
}

func isEnvName(b string) bool { return b == "_G" || b == "_ENV" }

// --- Anweisungen ---

func (a *luaAnalyzer) block(stmts []lua.Stmt) {
	for _, s := range stmts {
		a.stmt(s)
	}
}

func (a *luaAnalyzer) evalList(exprs []lua.Expr) []*Val {
	out := make([]*Val, len(exprs))
	for i, e := range exprs {
		out[i] = a.eval(e)
	}
	return out
}

// pick gibt den Wert für das i-te Ziel einer Mehrfachzuweisung zurück.
func pick(vals []*Val, i int) *Val {
	if len(vals) == 0 {
		return nil
	}
	if i < len(vals) {
		return vals[i]
	}
	return vals[len(vals)-1] // Mehrfachrückgabe des letzten Ausdrucks
}

func (a *luaAnalyzer) stmt(s lua.Stmt) {
	if a.steps > stepBudget {
		return
	}
	a.steps++
	switch st := s.(type) {
	case *lua.LocalStmt:
		vals := a.evalList(st.Exprs)
		for i, n := range st.Names {
			if v := pick(vals, i); v != nil {
				a.assign(nameKey(n), v)
			}
		}
	case *lua.AssignStmt:
		vals := a.evalList(st.Exprs)
		for i, t := range st.Targets {
			a.assignTo(t, pick(vals, i))
		}
	case *lua.CallStmt:
		a.eval(st.Call)
	case *lua.DoStmt:
		a.block(st.Body)
	case *lua.DeferStmt:
		a.block(st.Body)
	case *lua.WhileStmt:
		a.eval(st.Cond)
		a.block(st.Body)
	case *lua.RepeatStmt:
		a.block(st.Body)
		a.eval(st.Cond)
	case *lua.IfStmt:
		for i, c := range st.Conds {
			a.eval(c)
			a.block(st.Blocks[i])
		}
		a.block(st.Else)
	case *lua.NumForStmt:
		a.eval(st.Start)
		a.eval(st.Stop)
		if st.Step != nil {
			a.eval(st.Step)
		}
		a.block(st.Body)
	case *lua.GenForStmt:
		vals := a.evalList(st.Exprs)
		elem := &Val{}
		for _, v := range vals {
			if v == nil {
				continue
			}
			elem.Taint |= v.deepTaint(0)
			if elem.Origin == 0 {
				elem.Origin, elem.OriginFn = v.origin()
			}
			for _, f := range v.Fields {
				join(elem, f, 0)
			}
		}
		for _, n := range st.Names {
			a.assign(nameKey(n), elem)
		}
		a.block(st.Body)
	case *lua.FuncStmt:
		a.assignTo(st.Target, a.eval(st.Func))
	case *lua.LocalFuncStmt:
		a.assign(nameKey(st.Name), a.eval(st.Func))
	case *lua.ReturnStmt:
		vals := a.evalList(st.Exprs)
		if len(a.fnStack) > 0 {
			fn := a.fnStack[len(a.fnStack)-1]
			ret := a.rets[fn]
			if ret == nil {
				ret = &Val{}
				a.rets[fn] = ret
			}
			for _, v := range vals {
				if join(ret, v, 0) {
					a.changed = true
				}
			}
		} else if a.group {
			for _, v := range vals {
				if join(a.fileRets[a.cur], v, 0) {
					a.changed = true
				}
			}
		}
	}
}

func (a *luaAnalyzer) assignTo(target lua.Expr, v *Val) {
	if v == nil {
		return
	}
	switch t := target.(type) {
	case *lua.NameExpr:
		a.assign(nameKey(t), v)
	case *lua.IndexExpr:
		key := a.eval(t.Key)
		var obj *Val
		if n, ok := t.Obj.(*lua.NameExpr); ok {
			k := nameKey(n)
			obj = a.env[k]
			if obj == nil {
				// globale Tabelle, die in dieser Datei nie zugewiesen wurde
				obj = &Val{}
				if n.Sym == nil {
					obj.Builtins = []string{n.Name}
				}
				a.env[k] = obj
				a.changed = true
			}
		} else {
			obj = a.eval(t.Obj)
		}
		if obj == nil {
			return
		}
		keys := keyStrings(key)
		// _G.x = v / _G["x"] = v ist eine globale Zuweisung
		for _, b := range obj.Builtins {
			if isEnvName(b) {
				for _, k := range keys {
					a.assign("g:"+k, v)
				}
			}
		}
		if obj.Fields == nil {
			obj.Fields = map[string]*Val{}
		}
		if len(keys) == 0 {
			keys = []string{"*"}
		}
		for _, k := range keys {
			d := obj.Fields[k]
			if d == nil {
				if len(obj.Fields) >= maxFields {
					continue
				}
				d = &Val{}
				obj.Fields[k] = d
				a.changed = true
			}
			if join(d, v, 1) {
				a.changed = true
			}
		}
	}
}

func keyStrings(key *Val) []string {
	if key == nil {
		return nil
	}
	keys := append([]string(nil), key.Strs...)
	if key.HasNum {
		keys = append(keys, fmtNum(key.Num))
	}
	return keys
}

// --- Ausdrücke ---

func (a *luaAnalyzer) walkFunc(fn *lua.FuncExpr) {
	if a.visited[fn] {
		return
	}
	a.visited[fn] = true
	a.fnStack = append(a.fnStack, fn)
	a.block(fn.Body)
	a.fnStack = a.fnStack[:len(a.fnStack)-1]
}

func (a *luaAnalyzer) eval(e lua.Expr) *Val {
	if e == nil {
		return &Val{}
	}
	a.steps++
	if a.steps > stepBudget {
		return &Val{}
	}
	switch x := e.(type) {
	case *lua.StringExpr:
		if len(x.Value) > maxStrLen {
			return &Val{}
		}
		return &Val{Strs: []string{x.Value}}
	case *lua.NumberExpr:
		if f, ok := parseLuaNumber(x.Raw); ok {
			return &Val{Num: f, HasNum: true}
		}
		return &Val{}
	case *lua.NameExpr:
		if x.Sym != nil {
			if v := a.env[x.Sym]; v != nil {
				return v
			}
			return &Val{}
		}
		return a.global(x.Name)
	case *lua.ParenExpr:
		return a.eval(x.X)
	case *lua.FuncExpr:
		a.walkFunc(x)
		return &Val{Funcs: []*lua.FuncExpr{x}}
	case *lua.TableExpr:
		v := &Val{Fields: map[string]*Val{}}
		idx := 0
		for _, f := range x.Fields {
			fv := a.eval(f.Value)
			var keys []string
			if f.Key == nil {
				idx++
				keys = []string{strconv.Itoa(idx)}
			} else {
				keys = keyStrings(a.eval(f.Key))
				if len(keys) == 0 {
					keys = []string{"*"}
				}
			}
			for _, k := range keys {
				if len(v.Fields) >= maxFields {
					break
				}
				d := v.Fields[k]
				if d == nil {
					d = &Val{}
					v.Fields[k] = d
				}
				join(d, fv, 1)
			}
		}
		return v
	case *lua.UnExpr:
		v := a.eval(x.X)
		res := &Val{Taint: v.Taint, Origin: v.Origin, OriginFn: v.OriginFn}
		if x.Op == "-" && v.HasNum {
			res.HasNum, res.Num = true, -v.Num
		}
		return res
	case *lua.BinExpr:
		return a.binop(x)
	case *lua.IndexExpr:
		return a.index(a.eval(x.Obj), a.eval(x.Key))
	case *lua.CallExpr:
		fn := a.eval(x.Fn)
		args := a.evalList(x.Args)
		return a.call(fn, args, x.Args, x.Line, x.Fn)
	case *lua.MethodCallExpr:
		return a.methodCall(x)
	}
	return &Val{}
}

func (a *luaAnalyzer) binop(x *lua.BinExpr) *Val {
	l, r := a.eval(x.L), a.eval(x.R)
	res := &Val{Taint: l.Taint | r.Taint}
	res.Origin, res.OriginFn = l.Origin, l.OriginFn
	if res.Origin == 0 {
		res.Origin, res.OriginFn = r.Origin, r.OriginFn
	}
	switch x.Op {
	case "or", "and":
		join(res, l, 0)
		join(res, r, 0)
	case "..":
		ls, rs := l.Strs, r.Strs
		if l.HasNum {
			ls = append(append([]string(nil), ls...), fmtNum(l.Num))
		}
		if r.HasNum {
			rs = append(append([]string(nil), rs...), fmtNum(r.Num))
		}
		if len(ls) == 0 || len(rs) == 0 || l.Open || r.Open || l.NumMulti || r.NumMulti {
			res.Open = true
		}
		for _, s1 := range ls {
			for _, s2 := range rs {
				var ok bool
				if res.Strs, ok = addStr(res.Strs, s1+s2); !ok && !hasStr(res.Strs, s1+s2) {
					res.Open = true
				}
			}
		}
	default:
		if l.HasNum && r.HasNum {
			var n float64
			ok := true
			switch x.Op {
			case "+":
				n = l.Num + r.Num
			case "-":
				n = l.Num - r.Num
			case "*":
				n = l.Num * r.Num
			case "/":
				n = l.Num / r.Num
			case "//":
				n = math.Floor(l.Num / r.Num)
			case "%":
				n = math.Mod(l.Num, r.Num)
			case "^":
				n = math.Pow(l.Num, r.Num)
			case "~":
				n = float64(int64(l.Num) ^ int64(r.Num))
			case "&":
				n = float64(int64(l.Num) & int64(r.Num))
			case "|":
				n = float64(int64(l.Num) | int64(r.Num))
			case "<<":
				n = float64(int64(l.Num) << (uint64(r.Num) & 63))
			case ">>":
				n = float64(uint64(l.Num) >> (uint64(r.Num) & 63))
			default:
				ok = false
			}
			if ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
				res.HasNum, res.Num = true, n
			}
		}
	}
	return res
}

func (a *luaAnalyzer) index(obj, key *Val) *Val {
	res := &Val{Taint: obj.Taint, Origin: obj.Origin, OriginFn: obj.OriginFn}
	keys := keyStrings(key)
	for _, b := range obj.Builtins {
		if isEnvName(b) {
			if len(keys) == 0 || key.Open {
				res.DynGlobal = true
			}
			for _, k := range keys {
				join(res, a.global(k), 0)
			}
		} else {
			if b == "exports" && len(keys) == 0 {
				// exports[GetCurrentResourceName()] oder ein anderer nicht konstanter Name
				res.Builtins, _ = addStr(res.Builtins, "exports.?")
			}
			for _, k := range keys {
				res.Builtins, _ = addStr(res.Builtins, b+"."+k)
				// ox_lib legt cache.resource = GetCurrentResourceName() an. Nur wenn die
				// Ressource cache nicht selbst belegt; sonst stünde cache in env und käme über Fields.
				if b == "cache" && k == "resource" && obj.Fields["resource"] == nil && obj.Fields["*"] == nil {
					res.SelfRes = true
				}
			}
		}
	}
	if obj.Fields != nil {
		if len(keys) == 0 {
			for _, f := range obj.Fields {
				join(res, f, 0)
			}
		} else {
			for _, k := range keys {
				join(res, obj.Fields[k], 0)
			}
			join(res, obj.Fields["*"], 0)
		}
	}
	// Indexzugriff auf einen konstanten String: s.reverse usw.
	if len(obj.Strs) > 0 {
		for _, k := range keys {
			res.Builtins, _ = addStr(res.Builtins, "string."+k)
		}
	}
	return res
}

func (a *luaAnalyzer) methodCall(x *lua.MethodCallExpr) *Val {
	obj := a.eval(x.Obj)
	args := a.evalList(x.Args)
	res := &Val{}
	handled := false
	// String-Methoden auf Konstanten
	if len(obj.Strs) > 0 {
		for _, s := range obj.Strs {
			if out, ok := strOp(x.Method, s, args); ok {
				for _, o := range out {
					res.Strs, _ = addStr(res.Strs, o)
				}
				handled = true
			}
		}
	}
	// Methode ist ein Feld mit Funktionswert oder eine eingebaute Funktion
	m := a.index(obj, &Val{Strs: []string{x.Method}})
	if len(m.Funcs) > 0 || len(m.Builtins) > 0 {
		full := append([]*Val{obj}, args...)
		fullExprs := append([]lua.Expr{x.Obj}, x.Args...)
		m.Taint = 0
		join(res, a.call(m, full, fullExprs, x.Line, nil), 0)
		handled = true
	}
	argT := taint(0)
	var oLine int
	var oFn string
	for _, v := range args {
		argT |= v.deepTaint(0)
		if oLine == 0 {
			oLine, oFn = v.origin()
		}
	}
	res.Taint |= obj.Taint | argT
	if res.Origin == 0 {
		res.Origin, res.OriginFn = obj.Origin, obj.OriginFn
	}
	if res.Origin == 0 {
		res.Origin, res.OriginFn = oLine, oFn
	}
	// Daten mit Marke werden in ein Objekt gesteckt (p:resolve(body), t:insert(body))
	if argT&tFlow != 0 {
		if n, ok := x.Obj.(*lua.NameExpr); ok {
			a.assign(nameKey(n), &Val{Taint: argT & tFlow, Origin: oLine, OriginFn: oFn})
		}
	}
	if !handled {
		for _, v := range args {
			for _, s := range v.Strs {
				for _, c := range decodeCandidates(s) {
					res.Strs, _ = addStr(res.Strs, c)
				}
			}
		}
	}
	return res
}

// strOp wertet einfache String-Funktionen auf Konstanten aus.
func strOp(name, s string, args []*Val) ([]string, bool) {
	num := func(i int) (int, bool) {
		if i < len(args) && args[i].HasNum {
			return int(args[i].Num), true
		}
		return 0, false
	}
	switch name {
	case "reverse":
		return []string{reverseString(s)}, true
	case "upper":
		return []string{strings.ToUpper(s)}, true
	case "lower":
		return []string{strings.ToLower(s)}, true
	case "rep":
		if n, ok := num(0); ok && n >= 0 && n*len(s) <= maxStrLen {
			return []string{strings.Repeat(s, n)}, true
		}
	case "sub":
		i, ok := num(0)
		if !ok {
			return nil, false
		}
		j, okj := num(1)
		if !okj {
			j = -1
		}
		n := len(s)
		if i < 0 {
			i = n + i + 1
		}
		if j < 0 {
			j = n + j + 1
		}
		if i < 1 {
			i = 1
		}
		if j > n {
			j = n
		}
		if i > j {
			return []string{""}, true
		}
		return []string{s[i-1 : j]}, true
	case "gsub":
		// häufig: Hex-Paare per gsub in Zeichen wandeln, oder Füllzeichen entfernen
		out := decodeCandidates(s)
		if len(args) >= 2 && len(args[0].Strs) == 1 && len(args[1].Strs) == 1 {
			pat := args[0].Strs[0]
			if !strings.ContainsAny(pat, "%.[]*+-?^$()") && pat != "" {
				out = append(out, strings.ReplaceAll(s, pat, args[1].Strs[0]))
			}
		}
		return out, len(out) > 0
	}
	return nil, false
}

func tableList(v *Val) ([]*Val, bool) {
	if v == nil || v.Fields == nil {
		return nil, false
	}
	var out []*Val
	for i := 1; ; i++ {
		f, ok := v.Fields[strconv.Itoa(i)]
		if !ok {
			break
		}
		out = append(out, f)
	}
	return out, len(out) > 0 && len(out) == len(v.Fields)
}

// call wertet einen Aufruf aus. fnExpr ist nur für die Meldung da (kann nil sein).
func (a *luaAnalyzer) call(fn *Val, args []*Val, argExprs []lua.Expr, line int, fnExpr lua.Expr) *Val {
	res := &Val{}
	argT := taint(0)
	var oLine int
	var oFn string
	for _, v := range args {
		t := v.deepTaint(0)
		argT |= t
		if oLine == 0 && t != 0 {
			oLine, oFn = v.origin()
		}
	}
	arg := func(i int) *Val {
		if i < len(args) {
			return args[i]
		}
		return &Val{}
	}
	handled := false
	cfg := a.cfg

	for _, b := range fn.Builtins {
		switch {
		case cfg.sinks[b]:
			handled = true
			if cfg.loader != nil && argT&tNet != 0 {
				note := ""
				if n, ok := fnExpr.(*lua.NameExpr); !ok || n.Name != b {
					note = " The call to " + b + " is obfuscated (alias, _G access or assembled name)."
				}
				a.add(newHit(cfg.loader, line, "",
					"The response from %s (line %d) is passed to %s and executed as code.%s", oFn, oLine, b, note))
			}
			if cfg.evRCE != nil && argT&tEvent != 0 && argT&tNet == 0 {
				ev := evOrigin(args)
				if a.aceEvents[ev] {
					h := newHit(cfg.evRCE, line, "medium",
						"A parameter of the network event %s (line %d) is passed to %s and executed as code. The handler checks ACE permissions first (IsPlayerAceAllowed), which fits an admin tool. Someone should review whether the check really blocks the call.", ev, evLine(args), b)
					h.refines = true
					a.add(h)
				} else {
					a.add(newHit(cfg.evRCE, line, "",
						"A parameter of the network event %s (line %d) is passed to %s and executed as code.", ev, evLine(args), b))
				}
			}
			continue
		case cfg.execFns[b]:
			if cfg.exec != nil {
				a.add(newHit(cfg.exec, line, "", "%s runs a command on the server's operating system.", b))
			}
		}
		if cfg.isHTTP(b) {
			handled = true
			if a.collect {
				a.httpLines = append(a.httpLines, line)
			}
			if cfg.secret != nil && argT&tSecret != 0 {
				a.secretFlows = true
				a.add(newHit(cfg.secret, line, "",
					"The server secret %s (line %d) is sent out via %s.", oFn, oLine, b))
			}
			if cfg.ident != nil {
				a.checkIdent(args, line, b)
			}
			if cfg.sources[b] {
				src := &Val{Taint: tNet, Origin: line, OriginFn: b}
				join(res, src, 0)
				for _, v := range args {
					for _, f := range v.Funcs {
						for _, p := range f.Params {
							a.assign(nameKey(p), src)
						}
					}
				}
			}
			continue
		}
		if cfg.identFns[b] {
			handled = true
			res.Taint |= tIdent
			res.Origin, res.OriginFn = line, b
		}
		if cfg.aceFns[b] && cfg.ace != nil && len(argExprs) > 0 {
			a.checkAce(arg(0), argExprs[0], line)
		}
		switch b {
		case "pcall", "xpcall":
			handled = true
			rest := 1
			if b == "xpcall" {
				rest = 2
			}
			if len(args) > 0 {
				var restArgs []*Val
				var restExprs []lua.Expr
				if len(args) > rest {
					restArgs = args[rest:]
					restExprs = argExprs[rest:]
				}
				var fe lua.Expr
				if len(argExprs) > 0 {
					fe = argExprs[0]
				}
				join(res, a.call(args[0], restArgs, restExprs, line, fe), 0)
			}
		case "assert", "tostring", "tonumber", "select", "rawget_passthrough", "pairs", "ipairs", "next",
			"table.unpack", "unpack", "Citizen.Await", "json.decode", "json.encode", "msgpack.unpack", "string.format":
			handled = true
			for _, v := range args {
				join(res, v, 0)
			}
			if b == "json.decode" || b == "json.encode" || b == "string.format" {
				res.Strs = nil
			}
		case "rawget":
			handled = true
			if len(args) >= 2 {
				join(res, a.index(args[0], args[1]), 0)
			}
		case "getfenv":
			handled = true
			res.Builtins, _ = addStr(res.Builtins, "_G")
		case "setmetatable":
			handled = true
			join(res, arg(0), 0)
		case "GetCurrentResourceName":
			handled = true
			res.SelfRes = true
		case "GetResourcePath":
			handled = true
			res.Taint |= tResPath
		case "string.char":
			handled = true
			list := args
			if len(args) == 1 {
				if l, ok := tableList(args[0]); ok {
					list = l
				}
			}
			var sb strings.Builder
			ok := len(list) > 0
			for _, v := range list {
				if !v.HasNum || v.Num < 0 || v.Num > 255 {
					ok = false
					break
				}
				sb.WriteByte(byte(v.Num))
			}
			if ok {
				res.Strs, _ = addStr(res.Strs, sb.String())
			} else {
				res.Open = true
			}
		case "table.concat":
			handled = true
			if l, ok := tableList(arg(0)); ok {
				sep := ""
				if len(arg(1).Strs) == 1 {
					sep = arg(1).Strs[0]
				}
				parts := make([]string, 0, len(l))
				good := true
				for _, v := range l {
					switch {
					case len(v.Strs) == 1:
						parts = append(parts, v.Strs[0])
					case v.HasNum:
						parts = append(parts, fmtNum(v.Num))
					default:
						good = false
					}
				}
				if good {
					res.Strs, _ = addStr(res.Strs, strings.Join(parts, sep))
				}
			}
		case "table.insert":
			handled = true
			if len(argExprs) >= 2 && argT&tFlow != 0 {
				if n, ok := argExprs[0].(*lua.NameExpr); ok {
					a.assign(nameKey(n), &Val{Taint: argT & tFlow, Origin: oLine, OriginFn: oFn})
				}
			}
		case "string.reverse", "string.upper", "string.lower", "string.rep", "string.sub", "string.gsub":
			handled = true
			for _, s := range arg(0).Strs {
				var rest []*Val
				if len(args) > 1 {
					rest = args[1:]
				}
				if out, ok := strOp(strings.TrimPrefix(b, "string."), s, rest); ok {
					for _, o := range out {
						res.Strs, _ = addStr(res.Strs, o)
					}
				}
			}
		case "TriggerEvent", "TriggerServerEvent":
			// Ereignis-Argumente merken, damit Handler in anderen Dateien sie sehen
			for _, s := range arg(0).Strs {
				for i := 1; i < len(args); i++ {
					a.assign("ev:"+s+":"+strconv.Itoa(i-1), args[i])
				}
			}
		case "exports":
			// exports('name', fn)
			for _, s := range arg(0).Strs {
				a.assign("ex:"+s, arg(1))
			}
		case "require":
			if a.group {
				for _, s := range arg(0).Strs {
					if i := a.moduleFile(s); i >= 0 {
						handled = true
						join(res, a.fileRets[i], 0)
					}
				}
			}
		case "AddEventHandler", "RegisterNetEvent", "RegisterServerEvent":
			if cfg.evRCE != nil {
				for _, s := range arg(0).Strs {
					if cfg.evRegFn[b] && !a.netEvents[s] {
						if a.netEvents == nil {
							a.netEvents = map[string]bool{}
						}
						a.netEvents[s] = true
						a.changed = true
					}
					if a.netEvents[s] {
						src := &Val{Taint: tEvent, Origin: line, OriginFn: s}
						for _, v := range args {
							for _, f := range v.Funcs {
								if !a.aceEvents[s] && a.aceGuarded(f) {
									if a.aceEvents == nil {
										a.aceEvents = map[string]bool{}
									}
									a.aceEvents[s] = true
								}
								for _, p := range f.Params {
									a.assign(nameKey(p), src)
								}
							}
						}
					}
				}
			}
			for _, s := range arg(0).Strs {
				for _, v := range args {
					for _, f := range v.Funcs {
						for i, p := range f.Params {
							if ev := a.env["ev:"+s+":"+strconv.Itoa(i)]; ev != nil {
								a.assign(nameKey(p), ev)
							}
						}
					}
				}
			}
			for _, s := range arg(0).Strs {
				if cfg.respEvents[s] {
					src := &Val{Taint: tNet, Origin: line, OriginFn: s}
					for _, v := range args {
						for _, f := range v.Funcs {
							for _, p := range f.Params {
								a.assign(nameKey(p), src)
							}
						}
					}
				}
			}
		case "GetConvar":
			if cfg.secret != nil {
				for _, s := range arg(0).Strs {
					if cfg.secretConvars[strings.ToLower(s)] {
						handled = true
						res.Taint |= tSecret
						res.Origin, res.OriginFn = line, s
						if a.collect {
							a.secretHits = append(a.secretHits, secretHit{line, s})
						}
					}
				}
			}
		case "LoadResourceFile", "io.open", "io.lines":
			pathArg := arg(0)
			if b == "LoadResourceFile" {
				pathArg = arg(1)
			}
			if cfg.secret != nil {
				for _, s := range pathArg.Strs {
					for _, sf := range cfg.secretFiles {
						if strings.Contains(strings.ToLower(s), sf) {
							res.Taint |= tSecret
							res.Origin, res.OriginFn = line, sf
							if a.collect {
								a.secretHits = append(a.secretHits, secretHit{line, sf})
							}
						}
					}
				}
			}
			if b == "io.open" {
				a.checkWrite(arg(0), arg(1), line)
			}
		case "SaveResourceFile":
			a.checkSave(arg(0), arg(1), line)
		}
		// exports.ressource:name(...) oder exports[ressource]:name(...): auf eigene Exporte auflösen
		if strings.HasPrefix(b, "exports.") && strings.Count(b, ".") == 2 {
			if ex := a.env["ex:"+b[strings.LastIndexByte(b, '.')+1:]]; ex != nil && len(ex.Funcs) > 0 {
				handled = true
				callArgs, callExprs := args, argExprs
				if len(args) > 0 && len(args[0].Builtins) > 0 && strings.HasPrefix(args[0].Builtins[0], "exports.") {
					callArgs, callExprs = args[1:], argExprs[1:]
				}
				join(res, a.call(&Val{Funcs: ex.Funcs}, callArgs, callExprs, line, nil), 0)
			}
		}
		if cfg.fswDelete[b] && cfg.fsw != nil {
			a.add(newHit(cfg.fsw, line, "low", "%s deletes or moves files on the server.", b))
		}
	}

	for _, f := range fn.Funcs {
		for i, p := range f.Params {
			if i < len(args) {
				a.assign(nameKey(p), args[i])
			}
		}
		join(res, a.rets[f], 0)
	}

	// _G[<unbekannt>](antwort): Ziel nicht auflösbar, Daten kommen aus dem Netz
	if fn.DynGlobal && argT&tNet != 0 && cfg.loader != nil {
		a.add(newHit(cfg.loader, line, rules.Lower(cfg.loader.Severity),
			"The response from %s (line %d) is passed to a function whose name is only looked up in _G at runtime; the target cannot be resolved statically.", oFn, oLine))
	}

	if !handled {
		res.Taint |= argT | fn.Taint
		res.Open = true
		if res.Origin == 0 {
			res.Origin, res.OriginFn = oLine, oFn
		}
		if res.Origin == 0 {
			res.Origin, res.OriginFn = fn.Origin, fn.OriginFn
		}
		// unbekannte Funktion mit konstantem String: könnte ein Dekodierer sein
		for _, v := range args {
			for _, s := range v.Strs {
				for _, c := range decodeCandidates(s) {
					res.Strs, _ = addStr(res.Strs, c)
				}
			}
		}
	}
	return res
}

func modeWrites(mode *Val) bool {
	for _, m := range mode.Strs {
		if strings.ContainsAny(m, "wa+") {
			return true
		}
	}
	return false
}

func (a *luaAnalyzer) checkWrite(path, mode *Val, line int) {
	cfg := a.cfg
	if cfg.fsw == nil || !modeWrites(mode) {
		return
	}
	if path.deepTaint(0)&tResPath != 0 {
		a.add(newHit(cfg.fsw, line, "", "io.open writes to the folder of a resource whose path was obtained via GetResourcePath."))
		return
	}
	for _, s := range path.Strs {
		ls := strings.ToLower(s)
		for _, t := range cfg.fswTarget {
			if strings.Contains(ls, t) {
				a.add(newHit(cfg.fsw, line, "", "io.open writes to %q, i.e. to script or configuration files of the server.", clip(s, 80)))
				return
			}
		}
	}
	a.add(newHit(cfg.fsw, line, "low", "io.open opens a file for writing."))
}

func (a *luaAnalyzer) checkSave(res, path *Val, line int) {
	cfg := a.cfg
	if cfg.fsw == nil {
		return
	}
	if res.SelfRes {
		return
	}
	if len(res.Strs) == 0 {
		a.add(newHit(cfg.fsw, line, "low", "SaveResourceFile writes to a resource whose name cannot be resolved statically."))
		return
	}
	own := len(res.Strs) > 0
	for _, s := range res.Strs {
		if !strings.EqualFold(s, a.resource) {
			own = false
		}
	}
	if own {
		return
	}
	target := "another resource"
	if len(res.Strs) == 1 {
		target = "the resource " + strconv.Quote(clip(res.Strs[0], 60))
	}
	sev := rules.Lower(cfg.fsw.Severity)
	for _, s := range path.Strs {
		ls := strings.ToLower(s)
		for _, t := range cfg.fswTarget {
			if strings.Contains(ls, t) {
				sev = ""
			}
		}
	}
	if len(path.Strs) == 0 {
		sev = ""
	}
	a.add(newHit(cfg.fsw, line, sev, "SaveResourceFile writes to %s instead of its own resource.", target))
}

// moduleFile sucht die Datei, die ein require-Name meint ("modules.util",
// "@ressource/modules/util", "modules/util"). -1, wenn keine passt.
func (a *luaAnalyzer) moduleFile(name string) int {
	name = strings.TrimSuffix(name, ".lua")
	if strings.HasPrefix(name, "@") {
		if i := strings.IndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
	}
	if !strings.Contains(name, "/") {
		name = strings.ReplaceAll(name, ".", "/")
	}
	name = strings.TrimPrefix(name, "./")
	if name == "" {
		return -1
	}
	for i, fn := range a.fileNames {
		base := strings.TrimSuffix(fn, ".lua")
		if base == name || strings.HasSuffix(base, "/"+name) {
			return i
		}
	}
	return -1
}

// analyzeLuaGroup wertet mehrere Dateien einer Ressource gemeinsam aus.
// In FiveM teilen sich alle Skripte einer Seite (Server oder Client) eine
// globale Lua-Umgebung; dazu kommen Ereignisse, Exporte und require.
// names sind die Pfade relativ zur Ressource. Ergebnis: Rohfunde je Datei.
func analyzeLuaGroup(blocks [][]lua.Stmt, names []string, cfg *luaConfig, resource string) [][]hit {
	a := &luaAnalyzer{
		cfg:       cfg,
		resource:  resource,
		env:       map[any]*Val{},
		rets:      map[*lua.FuncExpr]*Val{},
		seen:      map[string]bool{},
		group:     true,
		fileNames: names,
		fileRets:  make([]*Val, len(blocks)),
		hitFiles:  make([][]hit, len(blocks)),
	}
	for i := range a.fileRets {
		a.fileRets[i] = &Val{}
	}
	run := func() {
		a.visited = map[*lua.FuncExpr]bool{}
		a.steps = 0
		for i, b := range blocks {
			a.cur = i
			a.block(b)
		}
	}
	for i := 0; i < maxIter; i++ {
		a.changed = false
		run()
		if !a.changed {
			break
		}
	}
	a.collect = true
	run()
	return a.hitFiles
}
