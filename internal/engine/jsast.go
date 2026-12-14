package engine

import (
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"latch/rules"
)

// Datenflussanalyse auf dem JS-Syntaxbaum, flussunabhängig bis zum Fixpunkt,
// nach demselben Prinzip wie luaflow.go: Werte sind Mengen möglicher Strings,
// eingebauter Namen und Funktionen, dazu eine Marke "stammt aus dem Netz".
// Erkennt den Nachlader (Netzantwort in eval/Function/vm). Es wird nichts ausgeführt.

type jsVal struct {
	Strs     []string
	Num      float64
	HasNum   bool
	Builtins []string
	Funcs    []*jsNode
	Fields   map[string]*jsVal
	Elems    []*jsVal // exakter Inhalt eines Array-Literals
	IsArr    bool
	arrInit  bool
	Taint    bool
	Origin   int
	OriginFn string
	// sub: ein Feld oder Element trägt die Marke (Kurzform, damit die Prüfung billig bleibt)
	sub     bool
	subLine int
	subFn   string
}

// note vermerkt am Elternwert, dass ein Kind die Marke trägt.
func (v *jsVal) note(c *jsVal) bool {
	if v.sub || c == nil {
		return false
	}
	if c.Taint {
		v.sub, v.subLine, v.subFn = true, c.Origin, c.OriginFn
		return true
	}
	if c.sub {
		v.sub, v.subLine, v.subFn = true, c.subLine, c.subFn
		return true
	}
	return false
}

const (
	jsMaxIter    = 6
	jsStepBudget = 250_000
	jsMaxFields  = 48
)

func sameElems(a, b []*jsVal) bool {
	return len(a) == len(b) && (len(a) == 0 || a[0] == b[0])
}

func jsJoin(dst, src *jsVal, depth int) bool {
	if src == nil || dst == src || depth > 1 {
		return false
	}
	ch := false
	for _, s := range src.Strs {
		if len(dst.Strs) >= maxStrs || len(s) > maxStrLen {
			break
		}
		var added bool
		if dst.Strs, added = addStr(dst.Strs, s); added {
			ch = true
		}
	}
	for _, s := range src.Builtins {
		if len(dst.Builtins) >= 16 {
			break
		}
		var added bool
		if dst.Builtins, added = addStr(dst.Builtins, s); added {
			ch = true
		}
	}
	for _, f := range src.Funcs {
		found := false
		for _, g := range dst.Funcs {
			if g == f {
				found = true
				break
			}
		}
		if !found && len(dst.Funcs) < maxFuncs {
			dst.Funcs = append(dst.Funcs, f)
			ch = true
		}
	}
	if src.HasNum && !dst.HasNum {
		dst.HasNum, dst.Num = true, src.Num
		ch = true
	}
	if src.Taint && !dst.Taint {
		dst.Taint, dst.Origin, dst.OriginFn = true, src.Origin, src.OriginFn
		ch = true
	}
	if src.sub && !dst.sub {
		dst.sub, dst.subLine, dst.subFn = true, src.subLine, src.subFn
		ch = true
	}
	if src.IsArr {
		if !dst.arrInit {
			dst.arrInit, dst.IsArr, dst.Elems = true, true, src.Elems
			ch = true
		} else if dst.IsArr && !sameElems(dst.Elems, src.Elems) {
			// zwei verschiedene Arrays möglich: Inhalt nicht mehr exakt, Marken behalten
			old := dst.Elems
			dst.IsArr, dst.Elems = false, nil
			for _, e := range append(old, src.Elems...) {
				jsJoin(dst.field("*"), &jsVal{Taint: e.Taint, Origin: e.Origin, OriginFn: e.OriginFn}, depth+1)
			}
			ch = true
		}
	}
	for k, v := range src.Fields {
		if dst.Fields == nil {
			dst.Fields = map[string]*jsVal{}
		}
		d := dst.Fields[k]
		if d == nil {
			if len(dst.Fields) >= jsMaxFields {
				continue
			}
			// Feldwert teilen statt kopieren: beide Namen zeigen auf denselben Wert.
			// Das überschätzt höchstens, spart aber bei großen Bundles fast alle Kopien.
			d = v
			dst.Fields[k] = v
			ch = true
		} else if d != v && jsJoin(d, v, depth+1) {
			ch = true
		}
		if dst.note(d) {
			ch = true
		}
	}
	return ch
}

func (v *jsVal) field(k string) *jsVal {
	if v.Fields == nil {
		v.Fields = map[string]*jsVal{}
	}
	f := v.Fields[k]
	if f == nil {
		f = &jsVal{}
		v.Fields[k] = f
	}
	return f
}

// tainted meldet, ob der Wert oder ein Teil davon aus dem Netz stammt.
func (v *jsVal) tainted(depth int) (bool, int, string) {
	if v == nil {
		return false, 0, ""
	}
	if v.Taint {
		return true, v.Origin, v.OriginFn
	}
	if v.sub {
		return true, v.subLine, v.subFn
	}
	return false, 0, ""
}

type jsFlow struct {
	cfg      *jsConfig
	minified bool
	env      map[any]*jsVal
	lit      map[*jsNode]*jsVal
	rets     map[*jsNode]*jsVal
	visited  map[*jsNode]bool
	fnStack  []*jsNode
	changed  bool
	collect  bool
	steps    int
	total    int  // Schritte über alle Durchläufe, begrenzt die Zeit je Datei
	cut      bool // Budget erschöpft, Ergebnis unvollständig
	hits     []hit
	seen     map[string]bool
}

// analyzeJSAst sucht den Nachlader auf dem Syntaxbaum. complete ist false, wenn das
// Schrittbudget nicht gereicht hat (sehr große Bundles); dann läuft zusätzlich die Token-Analyse.
func analyzeJSAst(root *jsNode, cfg *jsConfig, minified bool) (hits []hit, complete bool) {
	if cfg.loader == nil {
		return nil, true
	}
	a := &jsFlow{cfg: cfg, minified: minified, env: map[any]*jsVal{}, lit: map[*jsNode]*jsVal{},
		rets: map[*jsNode]*jsVal{}, seen: map[string]bool{}}
	for i := 0; i < jsMaxIter; i++ {
		a.changed = false
		a.visited = map[*jsNode]bool{}
		a.steps = 0
		a.ev(root)
		if !a.changed {
			break
		}
	}
	a.collect = true
	a.visited = map[*jsNode]bool{}
	a.steps = 0
	a.total = 0
	a.ev(root)
	return a.hits, !a.cut
}

func (a *jsFlow) assign(key any, v *jsVal) {
	if v == nil {
		return
	}
	dst := a.env[key]
	if dst == v {
		return
	}
	if dst == nil {
		// erster Wert: teilen statt kopieren
		a.env[key] = v
		a.changed = true
		return
	}
	if jsJoin(dst, v, 0) {
		a.changed = true
	}
}

func jsKey(n *jsNode) any {
	if n.sym != nil {
		return n.sym
	}
	return "g:" + n.s
}

func (a *jsFlow) global(name string) *jsVal {
	if v, ok := a.env["g:"+name]; ok {
		return v
	}
	return &jsVal{Builtins: []string{name}}
}

// cached liefert je Knoten immer denselben Wert, damit der Fixpunkt stabil bleibt.
func (a *jsFlow) cached(n *jsNode) *jsVal {
	v := a.lit[n]
	if v == nil {
		v = &jsVal{}
		a.lit[n] = v
	}
	return v
}

func (a *jsFlow) member(obj *jsVal, prop string) *jsVal {
	// Normalfall ohne Kopie: nur ein Feld, nichts dazuzumischen
	if len(obj.Builtins) == 0 && !obj.Taint && !obj.IsArr {
		if obj.Fields == nil {
			return &jsVal{}
		}
		f, star := obj.Fields[prop], obj.Fields["*"]
		if star == nil {
			if f == nil {
				return &jsVal{}
			}
			return f
		}
	}
	res := &jsVal{}
	for _, b := range obj.Builtins {
		if jsGlobalObjs[b] {
			jsJoin(res, a.global(prop), 0)
		} else {
			res.Builtins, _ = addStr(res.Builtins, b+"."+prop)
		}
	}
	if obj.Fields != nil {
		jsJoin(res, obj.Fields[prop], 0)
		jsJoin(res, obj.Fields["*"], 0)
	}
	if obj.IsArr {
		if i, err := strconv.Atoi(prop); err == nil && i >= 0 && i < len(obj.Elems) {
			jsJoin(res, obj.Elems[i], 0)
		}
	}
	if obj.Taint && !res.Taint {
		res.Taint, res.Origin, res.OriginFn = true, obj.Origin, obj.OriginFn
	}
	return res
}

func (a *jsFlow) index(obj, key *jsVal) *jsVal {
	if len(key.Strs) > 0 {
		if len(key.Strs) == 1 {
			return a.member(obj, key.Strs[0])
		}
		res := &jsVal{}
		for _, k := range key.Strs {
			jsJoin(res, a.member(obj, k), 0)
		}
		return res
	}
	if key.HasNum {
		return a.member(obj, fmtNum(key.Num))
	}
	res := &jsVal{}
	// unbekannter Schlüssel: alle Inhalte kommen in Frage, aber nur flach und begrenzt
	for i, e := range obj.Elems {
		if i >= 64 {
			break
		}
		jsJoin(res, e, 2)
	}
	cnt := 0
	for _, f := range obj.Fields {
		if cnt++; cnt > 64 {
			break
		}
		jsJoin(res, f, 2)
	}
	if ok, l, nm := obj.tainted(0); ok && !res.Taint {
		res.Taint, res.Origin, res.OriginFn = true, l, nm
	}
	if obj.Taint {
		res.Taint, res.Origin, res.OriginFn = true, obj.Origin, obj.OriginFn
	}
	return res
}

// bind weist einen Wert einem Muster zu (Name, Destrukturierung, Zuweisungsziel).
func (a *jsFlow) bind(pat *jsNode, v *jsVal) {
	if pat == nil || v == nil {
		return
	}
	switch pat.k {
	case "id":
		a.assign(jsKey(pat), v)
	case "asg":
		a.bind(pat.kids[0], v)
		a.bind(pat.kids[0], a.ev(pat.kids[1]))
	case "spread":
		a.bind(pat.kids[0], v)
	case "obj":
		for _, p := range pat.kids {
			if p.k == "spread" {
				a.bind(p.kids[0], v)
				continue
			}
			a.bind(p.kids[0], a.member(v, p.s))
		}
	case "arr":
		for i, p := range pat.kids {
			if v.IsArr && i < len(v.Elems) {
				a.bind(p, v.Elems[i])
			} else {
				a.bind(p, a.index(v, &jsVal{}))
			}
		}
	case "mem":
		obj := a.ev(pat.kids[0])
		if jsJoin(obj.field(pat.s), v, 0) {
			a.changed = true
		}
		if obj.note(obj.Fields[pat.s]) {
			a.changed = true
		}
	case "idx":
		obj := a.ev(pat.kids[0])
		key := a.ev(pat.kids[1])
		name := "*"
		if len(key.Strs) == 1 {
			name = key.Strs[0]
		}
		if jsJoin(obj.field(name), v, 0) {
			a.changed = true
		}
		if obj.note(obj.Fields[name]) {
			a.changed = true
		}
	}
}

func (a *jsFlow) walkFn(fn *jsNode) {
	if a.visited[fn] {
		return
	}
	a.visited[fn] = true
	a.fnStack = append(a.fnStack, fn)
	for _, p := range fn.kids[0].kids {
		if p.k == "asg" {
			a.bind(p.kids[0], a.ev(p.kids[1]))
		}
	}
	a.ev(fn.kids[1])
	a.fnStack = a.fnStack[:len(a.fnStack)-1]
}

func (a *jsFlow) ev(n *jsNode) *jsVal {
	if n == nil {
		return &jsVal{}
	}
	a.steps++
	a.total++
	if a.steps > jsStepBudget || a.total > 2*jsStepBudget {
		a.cut = true
		return &jsVal{}
	}
	switch n.k {
	case "str":
		return &jsVal{Strs: []string{n.s}}
	case "num":
		return &jsVal{HasNum: true, Num: n.num}
	case "empty", "re":
		return &jsVal{}
	case "id":
		switch n.s {
		case "undefined", "null", "true", "false", "this", "super":
			return &jsVal{}
		}
		key := jsKey(n)
		if v, ok := a.env[key]; ok {
			return v
		}
		if n.sym == nil {
			return &jsVal{Builtins: []string{n.s}}
		}
		v := &jsVal{}
		a.env[key] = v
		return v
	case "arr":
		v := a.cached(n)
		if !v.arrInit {
			v.arrInit, v.IsArr = true, true
			v.Elems = make([]*jsVal, len(n.kids))
			for i := range v.Elems {
				v.Elems[i] = &jsVal{}
			}
		}
		for i, k := range n.kids {
			e := k
			if k.k == "spread" {
				e = k.kids[0]
			}
			ev := a.ev(e)
			if !v.IsArr || i >= len(v.Elems) {
				// Der Wert wurde inzwischen mit einem anderen Array zusammengeführt (jsJoin
				// setzt dann IsArr=false und leert Elems). Der Inhalt ist nicht mehr exakt:
				// Marken wie dort unter "*" sammeln.
				if jsJoin(v.field("*"), &jsVal{Taint: ev.Taint, Origin: ev.Origin, OriginFn: ev.OriginFn}, 0) {
					a.changed = true
				}
				continue
			}
			if jsJoin(v.Elems[i], ev, 0) {
				a.changed = true
			}
			if v.note(v.Elems[i]) {
				a.changed = true
			}
		}
		return v
	case "obj":
		v := a.cached(n)
		for _, p := range n.kids {
			if p.k == "spread" {
				jsJoin(v, a.ev(p.kids[0]), 0)
				continue
			}
			name := p.s
			if len(p.kids) > 1 {
				name = "*"
				if kv := a.ev(p.kids[1]); len(kv.Strs) == 1 {
					name = kv.Strs[0]
				}
			}
			val := p.kids[0]
			if val.k == "asg" { // { a = 1 } kommt nur als Muster vor
				val = val.kids[1]
			}
			if jsJoin(v.field(name), a.ev(val), 0) {
				a.changed = true
			}
			if v.note(v.Fields[name]) {
				a.changed = true
			}
		}
		return v
	case "fn":
		v := a.cached(n)
		if len(v.Funcs) == 0 {
			v.Funcs = []*jsNode{n}
		}
		a.walkFn(n)
		return v
	case "class":
		v := a.cached(n)
		a.ev(n.kids[0])
		for _, p := range n.kids[1:] {
			if p.k != "prop" {
				continue
			}
			if p.kids[0].k == "block" {
				a.ev(p.kids[0])
				continue
			}
			if jsJoin(v.field(p.s), a.ev(p.kids[0]), 0) {
				a.changed = true
			}
		}
		return v
	case "fndecl":
		a.assign(jsKey(n.kids[0]), a.ev(n.kids[1]))
		return &jsVal{}
	case "var":
		for _, d := range n.kids {
			if d.kids[1].k == "empty" {
				continue
			}
			a.bind(d.kids[0], a.ev(d.kids[1]))
		}
		return &jsVal{}
	case "ret":
		if len(n.kids) > 0 {
			v := a.ev(n.kids[0])
			if len(a.fnStack) > 0 {
				fn := a.fnStack[len(a.fnStack)-1]
				r := a.rets[fn]
				if r == nil {
					r = &jsVal{}
					a.rets[fn] = r
				}
				if jsJoin(r, v, 0) {
					a.changed = true
				}
			}
		}
		return &jsVal{}
	case "forin":
		rhs := a.ev(n.kids[1])
		elem := a.index(rhs, &jsVal{})
		init := n.kids[0]
		if init.k == "var" {
			for _, d := range init.kids {
				a.bind(d.kids[0], elem)
			}
		} else {
			a.bind(init, elem)
		}
		a.ev(n.kids[2])
		return &jsVal{}
	case "catch":
		a.ev(n.kids[1])
		return &jsVal{}
	case "mem":
		return a.member(a.ev(n.kids[0]), n.s)
	case "idx":
		return a.index(a.ev(n.kids[0]), a.ev(n.kids[1]))
	case "call", "new":
		return a.call(n)
	case "seq":
		var last *jsVal
		for _, k := range n.kids {
			last = a.ev(k)
		}
		return last
	case "cond":
		a.ev(n.kids[0])
		res := &jsVal{}
		jsJoin(res, a.ev(n.kids[1]), 0)
		jsJoin(res, a.ev(n.kids[2]), 0)
		return res
	case "spread":
		return a.ev(n.kids[0])
	case "un":
		if len(n.kids) == 0 {
			return &jsVal{}
		}
		v := a.ev(n.kids[0])
		switch n.s {
		case "await", "yield":
			return v
		case "-":
			if v.HasNum {
				return &jsVal{HasNum: true, Num: -v.Num}
			}
		}
		return &jsVal{}
	case "bin":
		l, r := a.ev(n.kids[0]), a.ev(n.kids[1])
		res := &jsVal{}
		switch n.s {
		case "||", "&&", "??":
			jsJoin(res, l, 0)
			jsJoin(res, r, 0)
		case "+":
			part := func(v *jsVal) []string {
				if len(v.Strs) > 0 {
					return v.Strs
				}
				if v.HasNum {
					return []string{fmtNum(v.Num)}
				}
				return nil
			}
			ls, rs := part(l), part(r)
			if l.HasNum && r.HasNum && len(l.Strs) == 0 && len(r.Strs) == 0 {
				res.HasNum, res.Num = true, l.Num+r.Num
			} else {
				for _, x := range ls {
					for _, y := range rs {
						if len(res.Strs) < maxStrs && len(x)+len(y) <= maxStrLen {
							res.Strs, _ = addStr(res.Strs, x+y)
						}
					}
				}
			}
			for _, v := range []*jsVal{l, r} {
				if ok, line, name := v.tainted(0); ok && !res.Taint {
					res.Taint, res.Origin, res.OriginFn = true, line, name
				}
			}
		case "-", "*", "/", "%", "^", "|", "&", "<<", ">>", ">>>":
			if l.HasNum && r.HasNum {
				res.HasNum = true
				li, ri := int64(l.Num), int64(r.Num)
				switch n.s {
				case "-":
					res.Num = l.Num - r.Num
				case "*":
					res.Num = l.Num * r.Num
				case "/":
					if r.Num != 0 {
						res.Num = l.Num / r.Num
					}
				case "%":
					if ri != 0 {
						res.Num = float64(li % ri)
					}
				case "^":
					res.Num = float64(li ^ ri)
				case "|":
					res.Num = float64(li | ri)
				case "&":
					res.Num = float64(li & ri)
				case "<<":
					res.Num = float64(li << (uint(ri) & 31))
				default:
					res.Num = float64(li >> (uint(ri) & 31))
				}
			}
		}
		return res
	case "asg":
		v := a.ev(n.kids[1])
		if n.s == "=" || n.s == "||=" || n.s == "&&=" || n.s == "??=" {
			a.bind(n.kids[0], v)
			return v
		}
		// += und Verwandte: nur die Marke wandert weiter
		if ok, line, name := v.tainted(0); ok {
			a.bind(n.kids[0], &jsVal{Taint: true, Origin: line, OriginFn: name})
		}
		return a.ev(n.kids[0])
	}
	// Anweisungen und alles Übrige: Kinder auswerten
	for _, k := range n.kids {
		a.ev(k)
	}
	return &jsVal{}
}

// jsPlainName gibt a.b.c für einfache Namensketten zurück, sonst "".
func jsPlainName(n *jsNode) string {
	switch n.k {
	case "id":
		return n.s
	case "mem":
		if b := jsPlainName(n.kids[0]); b != "" {
			return b + "." + n.s
		}
	}
	return ""
}

func lastSeg(s string) string {
	if i := strings.LastIndexByte(s, '.'); i >= 0 {
		return s[i+1:]
	}
	return s
}

var jsMutatorSet = map[string]bool{"push": true, "unshift": true, "add": true, "set": true, "append": true,
	"write": true, "concat": true, "splice": true, "fill": true}

func (a *jsFlow) isSink(b string) bool {
	c := a.cfg
	return c.sinkCalls[b] || c.sinkMembers[b] || (strings.Contains(b, ".") && c.sinkMembers[lastSeg(b)])
}

func (a *jsFlow) call(n *jsNode) *jsVal {
	calleeN := n.kids[0]
	argNodes := n.kids[1:]
	args := make([]*jsVal, len(argNodes))
	for i, an := range argNodes {
		args[i] = a.ev(an)
	}
	arg := func(i int) *jsVal {
		if i < len(args) {
			return args[i]
		}
		return &jsVal{}
	}
	var fn, obj *jsVal
	method := ""
	switch calleeN.k {
	case "mem":
		obj = a.ev(calleeN.kids[0])
		method = calleeN.s
		fn = a.member(obj, method)
	case "idx":
		obj = a.ev(calleeN.kids[0])
		key := a.ev(calleeN.kids[1])
		if len(key.Strs) == 1 {
			method = key.Strs[0]
		}
		fn = a.index(obj, key)
	default:
		fn = a.ev(calleeN)
	}
	// die Marke des Objekts gehört nicht zur aufgerufenen Funktion
	res := &jsVal{}
	argT, oLine, oFn := false, 0, ""
	for _, v := range args {
		if ok, l, nm := v.tainted(0); ok && !argT {
			argT, oLine, oFn = true, l, nm
		}
	}
	objT := false
	if obj != nil {
		if ok, l, nm := obj.tainted(0); ok {
			objT = true
			if !argT {
				oLine, oFn = l, nm
			}
		}
	}
	handled := false

	// String- und Array-Methoden auf Konstanten
	if obj != nil && method != "" {
		if a.constMethod(n, obj, method, args, res) {
			handled = true
		}
	}

	sinkName := ""
	for _, b := range fn.Builtins {
		switch {
		case b == "require":
			handled = true
			for _, s := range arg(0).Strs {
				res.Builtins, _ = addStr(res.Builtins, strings.TrimPrefix(s, "node:"))
			}
		case a.isSink(b):
			sinkName = b
		case a.cfg.sourceCalls[b] || a.cfg.sourceMembers[b]:
			handled = true
			src := &jsVal{Taint: true, Origin: n.line, OriginFn: b}
			jsJoin(res, src, 0)
			for _, v := range args {
				for _, f := range v.Funcs {
					for _, p := range f.kids[0].kids {
						a.bind(p, src)
					}
				}
			}
		case b == "atob":
			handled = true
			for _, s := range arg(0).Strs {
				if d, err := base64.StdEncoding.DecodeString(s); err == nil {
					res.Strs, _ = addStr(res.Strs, string(d))
				}
			}
		case b == "decodeURIComponent" || b == "unescape" || b == "decodeURI":
			handled = true
			for _, s := range arg(0).Strs {
				if d, err := url.PathUnescape(s); err == nil {
					res.Strs, _ = addStr(res.Strs, d)
				}
			}
		case b == "Buffer.from":
			handled = true
			enc := "utf8"
			if len(arg(1).Strs) == 1 {
				enc = strings.ToLower(arg(1).Strs[0])
			}
			for _, s := range arg(0).Strs {
				switch enc {
				case "base64":
					if d, err := base64.StdEncoding.DecodeString(s); err == nil {
						res.Strs, _ = addStr(res.Strs, string(d))
					} else if d, err := base64.RawStdEncoding.DecodeString(s); err == nil {
						res.Strs, _ = addStr(res.Strs, string(d))
					}
				case "hex":
					if d, err := hex.DecodeString(s); err == nil {
						res.Strs, _ = addStr(res.Strs, string(d))
					}
				default:
					res.Strs, _ = addStr(res.Strs, s)
				}
			}
			if arg(0).IsArr { // Buffer.from([104, 105])
				if s, ok := jsCharCodes(arg(0).Elems); ok {
					res.Strs, _ = addStr(res.Strs, s)
				}
			}
		case b == "String.fromCharCode" || b == "String.fromCodePoint":
			handled = true
			list := args
			if len(args) == 1 && args[0].IsArr {
				list = args[0].Elems
			}
			if s, ok := jsCharCodes(list); ok {
				res.Strs, _ = addStr(res.Strs, s)
			}
		case b == "String" || b == "parseInt" || b == "Number" || b == "parseFloat":
			handled = true
			if b == "String" {
				jsJoin(res, arg(0), 0)
			} else {
				for _, s := range arg(0).Strs {
					base := 10
					if arg(1).HasNum {
						base = int(arg(1).Num)
					}
					if v, err := strconv.ParseInt(strings.TrimSpace(s), base, 64); err == nil {
						res.HasNum, res.Num = true, float64(v)
					}
				}
				if arg(0).HasNum {
					res.HasNum, res.Num = true, arg(0).Num
				}
			}
		}
	}
	if sinkName == "" && method != "" && a.cfg.sinkMembers[method] {
		sinkName = method
	}
	if sinkName != "" {
		handled = true
		if argT {
			plain := jsPlainName(calleeN)
			obf := plain == "" || lastSeg(plain) != lastSeg(sinkName) || (calleeN.k == "id" && plain != sinkName)
			sev, note := "", ""
			if obf {
				note = " The call is obfuscated (alias, index access or assembled name)."
			}
			if a.minified {
				sev = rules.Lower(a.cfg.loader.Severity)
				note += " The file is minified."
			}
			a.add(newHit(a.cfg.loader, n.line, sev,
				"The network response from %s (line %d) is passed to %s and executed as code.%s", oFn, oLine, sinkName, note))
		}
	}

	// eigene Funktionen: Parameter binden, Rückgabewert übernehmen
	for _, f := range fn.Funcs {
		if f.k != "fn" {
			continue
		}
		handled = true
		params := f.kids[0].kids
		for i, p := range params {
			if p.k == "spread" {
				for j := i; j < len(args); j++ {
					a.bind(p.kids[0], args[j])
				}
				break
			}
			if i < len(args) {
				a.bind(p, args[i])
			}
		}
		jsJoin(res, a.rets[f], 0)
	}

	// Aufruf auf einem Wert aus dem Netz: Ergebnis und Callback-Parameter tragen die Marke
	if objT {
		src := &jsVal{Taint: true, Origin: oLine, OriginFn: oFn}
		jsJoin(res, src, 0)
		for _, v := range args {
			for _, f := range v.Funcs {
				if f.k != "fn" {
					continue
				}
				for _, p := range f.kids[0].kids {
					a.bind(p, src)
				}
			}
		}
	}
	// Daten mit Marke werden in ein Objekt gesteckt: parts.push(chunk)
	if argT && obj != nil && jsMutatorSet[method] {
		a.bind(calleeN.kids[0], &jsVal{Taint: true, Origin: oLine, OriginFn: oFn})
	}
	if !handled {
		if argT || fn.Taint {
			res.Taint = true
			res.Origin, res.OriginFn = oLine, oFn
			if !argT {
				res.Origin, res.OriginFn = fn.Origin, fn.OriginFn
			}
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

func jsCharCodes(list []*jsVal) (string, bool) {
	if len(list) == 0 {
		return "", false
	}
	var sb strings.Builder
	for _, v := range list {
		if !v.HasNum || v.Num < 0 || v.Num > 0x10FFFF {
			return "", false
		}
		sb.WriteRune(rune(v.Num))
	}
	return sb.String(), true
}

// constMethod wertet String- und Array-Methoden auf bekannten Werten aus.
func (a *jsFlow) constMethod(n *jsNode, obj *jsVal, method string, args []*jsVal, res *jsVal) bool {
	arg := func(i int) *jsVal {
		if i < len(args) {
			return args[i]
		}
		return &jsVal{}
	}
	str1 := func(v *jsVal) (string, bool) {
		if len(v.Strs) == 1 {
			return v.Strs[0], true
		}
		return "", false
	}
	done := false
	if obj.IsArr {
		switch method {
		case "join":
			sep := ","
			if s, ok := str1(arg(0)); ok {
				sep = s
			}
			parts := make([]string, 0, len(obj.Elems))
			for _, e := range obj.Elems {
				switch {
				case len(e.Strs) == 1:
					parts = append(parts, e.Strs[0])
				case e.HasNum:
					parts = append(parts, fmtNum(e.Num))
				default:
					return false
				}
			}
			res.Strs, _ = addStr(res.Strs, strings.Join(parts, sep))
			return true
		case "reverse":
			out := a.cached(n)
			if !out.arrInit {
				out.arrInit, out.IsArr = true, true
				out.Elems = make([]*jsVal, len(obj.Elems))
				for i := range out.Elems {
					out.Elems[i] = obj.Elems[len(obj.Elems)-1-i]
				}
			}
			jsJoin(res, out, 0)
			return true
		case "map":
			// arr.map(c => String.fromCharCode(c ^ k)) und Ähnliches: Funktion je Element nicht
			// auswertbar, aber die Elemente bleiben als Kandidaten für join erhalten
			return false
		}
	}
	for _, s := range obj.Strs {
		switch method {
		case "split":
			sep, ok := str1(arg(0))
			if !ok || len(s) > 4096 {
				continue
			}
			out := a.cached(n)
			if !out.arrInit {
				var parts []string
				if sep == "" {
					for _, r := range s {
						parts = append(parts, string(r))
					}
				} else {
					parts = strings.Split(s, sep)
				}
				out.arrInit, out.IsArr = true, true
				for _, p := range parts {
					out.Elems = append(out.Elems, &jsVal{Strs: []string{p}})
				}
			}
			jsJoin(res, out, 0)
			done = true
		case "concat":
			if t, ok := str1(arg(0)); ok {
				res.Strs, _ = addStr(res.Strs, s+t)
				done = true
			}
		case "replace", "replaceAll":
			from, ok1 := str1(arg(0))
			to, ok2 := str1(arg(1))
			if ok1 && ok2 {
				cnt := -1
				if method == "replace" {
					cnt = 1
				}
				res.Strs, _ = addStr(res.Strs, strings.Replace(s, from, to, cnt))
				done = true
			}
		case "slice", "substring", "substr":
			if !arg(0).HasNum {
				continue
			}
			from, to := int(arg(0).Num), len(s)
			if from < 0 {
				from += len(s)
			}
			if arg(1).HasNum {
				to = int(arg(1).Num)
				if method == "substr" {
					to = from + to
				} else if to < 0 {
					to += len(s)
				}
			}
			if from >= 0 && from <= to && to <= len(s) {
				res.Strs, _ = addStr(res.Strs, s[from:to])
				done = true
			}
		case "charAt":
			if arg(0).HasNum && int(arg(0).Num) >= 0 && int(arg(0).Num) < len(s) {
				res.Strs, _ = addStr(res.Strs, s[int(arg(0).Num):int(arg(0).Num)+1])
				done = true
			}
		case "toLowerCase":
			res.Strs, _ = addStr(res.Strs, strings.ToLower(s))
			done = true
		case "toUpperCase":
			res.Strs, _ = addStr(res.Strs, strings.ToUpper(s))
			done = true
		case "trim", "toString", "valueOf", "normalize":
			res.Strs, _ = addStr(res.Strs, s)
			done = true
		}
	}
	return done
}

func (a *jsFlow) add(h hit) {
	if !a.collect {
		return
	}
	key := h.rule.ID + ":" + strconv.Itoa(h.line)
	if a.seen[key] {
		return
	}
	a.seen[key] = true
	a.hits = append(a.hits, h)
}
