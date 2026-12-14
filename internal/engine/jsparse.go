package engine

import (
	"fmt"
	"strconv"
	"strings"
)

// JavaScript-Syntaxbaum. Der Parser arbeitet auf den Tokens aus jstok.go und
// deckt den üblichen Sprachumfang ab (ES2020, Klassen, Pfeilfunktionen,
// Destrukturierung, optionale Verkettung). Schafft er eine Datei nicht, fällt
// der Scanner auf die Token-Analyse zurück; das wird gezählt.
//
// Knoten sind bewusst generisch gehalten: k ist die Art, s Name/Wert/Operator,
// kids die Kinder.
//
//	id s=name | str s=wert | num | re | arr | obj (kids: prop, spread)
//	prop s=schlüssel kids[0]=wert [kids[1]=berechneter schlüssel]
//	fn s=name kids[0]=params kids[1]=block | class s=name kids[0]=super, dann prop
//	call/new kids[0]=ziel, rest argumente | mem s=eigenschaft | idx
//	bin/asg/un s=operator | cond | seq | spread
//	var s=art kids: decl(kids[0]=muster, kids[1]=wert|empty)
//	fndecl kids[0]=id kids[1]=fn | block | if | for | forin | while | ret | expr
//	try kids[0]=block kids[1]=catch(kids[0]=muster|empty, kids[1]=block) kids[2]=block|empty
type jsNode struct {
	k    string
	line int
	s    string
	num  float64
	kids []*jsNode
	sym  *jsSym
}

type jsSym struct{ name string }

type jsParseError struct {
	line int
	msg  string
}

func (e *jsParseError) Error() string { return fmt.Sprintf("line %d: %s", e.line, e.msg) }

type jsParser struct {
	toks  []jsTok
	i     int
	depth int
	noIn  bool
	match map[int]int
}

const jsMaxDepth = 1500

var jsEOF = jsTok{kind: jsPunct, text: "\x00"}

// jsParse baut den Syntaxbaum und löst Namen auf ihre Deklaration auf.
func jsParse(toks []jsTok) (root *jsNode, err error) {
	p := &jsParser{toks: toks, match: map[int]int{}}
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*jsParseError); ok {
				root, err = nil, pe
				return
			}
			panic(r)
		}
	}()
	root = &jsNode{k: "block", line: 1}
	for !p.eof() {
		root.kids = append(root.kids, p.statement())
	}
	jsResolve(root)
	return root, nil
}

func (p *jsParser) eof() bool { return p.i >= len(p.toks) }

func (p *jsParser) at(k int) jsTok {
	if p.i+k < len(p.toks) && p.i+k >= 0 {
		return p.toks[p.i+k]
	}
	return jsEOF
}
func (p *jsParser) peek() jsTok { return p.at(0) }
func (p *jsParser) next() jsTok {
	t := p.peek()
	p.i++
	return t
}
func (p *jsParser) isP(s string) bool { return p.peek().punct(s) }
func (p *jsParser) isK(s string) bool { return p.peek().is(jsIdent, s) }
func (p *jsParser) fail(msg string) {
	panic(&jsParseError{p.peek().line, msg})
}
func (p *jsParser) expectP(s string) jsTok {
	if !p.isP(s) {
		p.fail("expected '" + s + "', found '" + p.peek().text + "'")
	}
	return p.next()
}
func (p *jsParser) acceptP(s string) bool {
	if p.isP(s) {
		p.i++
		return true
	}
	return false
}
func (p *jsParser) enter() {
	p.depth++
	if p.depth > jsMaxDepth {
		p.fail("nested too deeply")
	}
}
func (p *jsParser) leave() { p.depth-- }

func (p *jsParser) matching(open int) int {
	if v, ok := p.match[open]; ok {
		return v
	}
	v := jsMatch(p.toks, open)
	p.match[open] = v
	return v
}

func jsEmpty(line int) *jsNode { return &jsNode{k: "empty", line: line} }

var jsReserved = map[string]bool{
	"var": true, "const": true, "function": true, "return": true, "if": true, "else": true, "for": true,
	"while": true, "do": true, "break": true, "continue": true, "switch": true, "case": true, "default": true,
	"throw": true, "try": true, "catch": true, "finally": true, "new": true, "delete": true, "typeof": true,
	"void": true, "in": true, "instanceof": true, "class": true, "extends": true, "import": true,
	"export": true, "debugger": true, "with": true,
}

// --- Anweisungen ---

func (p *jsParser) statement() *jsNode {
	p.enter()
	defer p.leave()
	t := p.peek()
	if t.kind == jsPunct {
		switch t.text {
		case "{":
			return p.block()
		case ";":
			p.next()
			return jsEmpty(t.line)
		}
	}
	if t.kind == jsIdent {
		switch t.text {
		case "var", "const":
			n := p.varDecl()
			p.acceptP(";")
			return n
		case "let":
			if a := p.at(1); (a.kind == jsIdent && !jsReserved[a.text]) || a.punct("[") || a.punct("{") {
				n := p.varDecl()
				p.acceptP(";")
				return n
			}
		case "function":
			return p.funcDecl()
		case "async":
			if p.at(1).is(jsIdent, "function") {
				p.next()
				return p.funcDecl()
			}
		case "class":
			c := p.class()
			if c.s == "" {
				return &jsNode{k: "expr", line: t.line, kids: []*jsNode{c}}
			}
			return &jsNode{k: "fndecl", line: t.line, kids: []*jsNode{{k: "id", s: c.s, line: t.line}, c}}
		case "if":
			p.next()
			p.expectP("(")
			c := p.expr()
			p.expectP(")")
			n := &jsNode{k: "if", line: t.line, kids: []*jsNode{c, p.statement()}}
			if p.isK("else") {
				p.next()
				n.kids = append(n.kids, p.statement())
			}
			return n
		case "for":
			return p.forStmt()
		case "while", "with":
			p.next()
			p.expectP("(")
			c := p.expr()
			p.expectP(")")
			return &jsNode{k: "while", line: t.line, kids: []*jsNode{c, p.statement()}}
		case "do":
			p.next()
			body := p.statement()
			if !p.isK("while") {
				p.fail("expected 'while' after do")
			}
			p.next()
			p.expectP("(")
			c := p.expr()
			p.expectP(")")
			p.acceptP(";")
			return &jsNode{k: "while", line: t.line, kids: []*jsNode{c, body}}
		case "return", "throw":
			p.next()
			n := &jsNode{k: "ret", line: t.line}
			if t.text == "throw" {
				n.k = "expr"
			}
			nt := p.peek()
			if !(nt.punct(";") || nt.punct("}") || p.eof() || (t.text == "return" && nt.line > t.line)) {
				n.kids = append(n.kids, p.expr())
			}
			p.acceptP(";")
			return n
		case "break", "continue":
			p.next()
			if nt := p.peek(); nt.kind == jsIdent && nt.line == t.line && !jsReserved[nt.text] {
				p.next()
			}
			p.acceptP(";")
			return jsEmpty(t.line)
		case "debugger":
			p.next()
			p.acceptP(";")
			return jsEmpty(t.line)
		case "try":
			p.next()
			n := &jsNode{k: "try", line: t.line, kids: []*jsNode{p.block(), jsEmpty(t.line), jsEmpty(t.line)}}
			if p.isK("catch") {
				c := &jsNode{k: "catch", line: p.next().line}
				if p.acceptP("(") {
					c.kids = append(c.kids, p.assign())
					p.expectP(")")
				} else {
					c.kids = append(c.kids, jsEmpty(c.line))
				}
				c.kids = append(c.kids, p.block())
				n.kids[1] = c
			}
			if p.isK("finally") {
				p.next()
				n.kids[2] = p.block()
			}
			return n
		case "switch":
			p.next()
			p.expectP("(")
			n := &jsNode{k: "block", line: t.line, kids: []*jsNode{{k: "expr", line: t.line, kids: []*jsNode{p.expr()}}}}
			p.expectP(")")
			p.expectP("{")
			for !p.isP("}") {
				if p.eof() {
					p.fail("unclosed switch")
				}
				if p.isK("case") {
					p.next()
					n.kids = append(n.kids, &jsNode{k: "expr", line: t.line, kids: []*jsNode{p.expr()}})
					p.expectP(":")
				} else if p.isK("default") && p.at(1).punct(":") {
					p.next()
					p.next()
				} else {
					n.kids = append(n.kids, p.statement())
				}
			}
			p.next()
			return n
		case "import":
			if !p.at(1).punct("(") && !p.at(1).punct(".") {
				return p.importDecl()
			}
		case "export":
			return p.exportDecl()
		}
		if p.at(1).punct(":") && !jsReserved[t.text] {
			p.next()
			p.next()
			return p.statement()
		}
	}
	e := p.expr()
	p.acceptP(";")
	return &jsNode{k: "expr", line: t.line, kids: []*jsNode{e}}
}

func (p *jsParser) block() *jsNode {
	n := &jsNode{k: "block", line: p.expectP("{").line}
	for !p.isP("}") {
		if p.eof() {
			p.fail("unclosed block")
		}
		n.kids = append(n.kids, p.statement())
	}
	p.next()
	return n
}

func (p *jsParser) varDecl() *jsNode {
	t := p.next()
	n := &jsNode{k: "var", s: t.text, line: t.line}
	for {
		var pat *jsNode
		if p.isP("{") || p.isP("[") {
			pat = p.primary()
		} else {
			nt := p.next()
			if nt.kind != jsIdent {
				p.i--
				p.fail("name expected")
			}
			pat = &jsNode{k: "id", s: nt.text, line: nt.line}
		}
		d := &jsNode{k: "decl", line: pat.line, kids: []*jsNode{pat, jsEmpty(pat.line)}}
		if p.acceptP("=") {
			d.kids[1] = p.assign()
		}
		n.kids = append(n.kids, d)
		if !p.acceptP(",") {
			break
		}
	}
	return n
}

func (p *jsParser) forStmt() *jsNode {
	t := p.next()
	if p.isK("await") {
		p.next()
	}
	p.expectP("(")
	init := jsEmpty(t.line)
	old := p.noIn
	p.noIn = true
	if !p.isP(";") {
		if p.isK("var") || p.isK("const") || (p.isK("let") && !p.at(1).punct(";") && !p.at(1).is(jsIdent, "in") && !p.at(1).is(jsIdent, "of")) {
			init = p.varDecl()
		} else {
			init = p.expr()
		}
	}
	p.noIn = old
	if p.isK("of") || p.isK("in") {
		p.next()
		rhs := p.expr()
		p.expectP(")")
		return &jsNode{k: "forin", line: t.line, kids: []*jsNode{init, rhs, p.statement()}}
	}
	p.expectP(";")
	cond, upd := jsEmpty(t.line), jsEmpty(t.line)
	if !p.isP(";") {
		cond = p.expr()
	}
	p.expectP(";")
	if !p.isP(")") {
		upd = p.expr()
	}
	p.expectP(")")
	return &jsNode{k: "for", line: t.line, kids: []*jsNode{init, cond, upd, p.statement()}}
}

func (p *jsParser) funcDecl() *jsNode {
	line := p.peek().line
	fn := p.function()
	if fn.s == "" {
		return &jsNode{k: "expr", line: line, kids: []*jsNode{fn}}
	}
	return &jsNode{k: "fndecl", line: line, kids: []*jsNode{{k: "id", s: fn.s, line: line}, fn}}
}

// function steht auf "function".
func (p *jsParser) function() *jsNode {
	t := p.next()
	p.acceptP("*")
	fn := &jsNode{k: "fn", line: t.line}
	if nt := p.peek(); nt.kind == jsIdent && !p.isP("(") {
		fn.s = p.next().text
	}
	fn.kids = []*jsNode{p.params(), p.funcBody()}
	return fn
}

func (p *jsParser) funcBody() *jsNode {
	old := p.noIn
	p.noIn = false
	b := p.block()
	p.noIn = old
	return b
}

func (p *jsParser) params() *jsNode {
	n := &jsNode{k: "params", line: p.expectP("(").line}
	old := p.noIn
	p.noIn = false
	for !p.isP(")") {
		if p.eof() {
			p.fail("unclosed parameter list")
		}
		if p.isP("...") {
			t := p.next()
			n.kids = append(n.kids, &jsNode{k: "spread", line: t.line, kids: []*jsNode{p.assign()}})
		} else {
			n.kids = append(n.kids, p.assign())
		}
		if !p.acceptP(",") {
			break
		}
	}
	p.noIn = old
	p.expectP(")")
	return n
}

func (p *jsParser) importDecl() *jsNode {
	t := p.next()
	n := &jsNode{k: "var", s: "const", line: t.line}
	var names []string
	module := ""
	for !p.eof() {
		c := p.peek()
		if c.kind == jsStr {
			module = c.text
			p.next()
			break
		}
		if c.punct(";") || c.line > t.line+40 {
			break
		}
		p.next()
		if c.kind == jsIdent && c.text != "from" && c.text != "as" && c.text != "type" {
			// bei "a as b" zählt b
			if p.peek().is(jsIdent, "as") {
				continue
			}
			names = append(names, c.text)
		}
	}
	// import ... assert/with { type: "json" }
	if (p.isK("assert") || p.isK("with")) && p.at(1).punct("{") {
		p.next()
		if e := p.matching(p.i); e > 0 {
			p.i = e + 1
		}
	}
	p.acceptP(";")
	for _, nm := range names {
		req := &jsNode{k: "call", line: t.line, kids: []*jsNode{{k: "id", s: "require", line: t.line}, {k: "str", s: module, line: t.line}}}
		n.kids = append(n.kids, &jsNode{k: "decl", line: t.line, kids: []*jsNode{{k: "id", s: nm, line: t.line}, req}})
	}
	if len(n.kids) == 0 {
		return jsEmpty(t.line)
	}
	return n
}

func (p *jsParser) exportDecl() *jsNode {
	t := p.next()
	if p.isK("default") {
		p.next()
		if p.isK("function") || p.isK("class") || (p.isK("async") && p.at(1).is(jsIdent, "function")) {
			return p.statement()
		}
		e := p.assign()
		p.acceptP(";")
		return &jsNode{k: "expr", line: t.line, kids: []*jsNode{e}}
	}
	if p.isP("{") || p.isP("*") {
		if p.isP("{") {
			if e := p.matching(p.i); e > 0 {
				p.i = e + 1
			} else {
				p.fail("unclosed export list")
			}
		} else {
			p.next()
			if p.isK("as") {
				p.next()
				p.next()
			}
		}
		if p.isK("from") {
			p.next()
			p.next()
		}
		p.acceptP(";")
		return jsEmpty(t.line)
	}
	return p.statement()
}

// --- Ausdrücke ---

func (p *jsParser) expr() *jsNode {
	e := p.assign()
	if !p.isP(",") {
		return e
	}
	n := &jsNode{k: "seq", line: e.line, kids: []*jsNode{e}}
	for p.acceptP(",") {
		n.kids = append(n.kids, p.assign())
	}
	return n
}

var jsAssignOps = map[string]bool{
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "**=": true, "<<=": true, ">>=": true,
	">>>=": true, "&=": true, "|=": true, "^=": true, "&&=": true, "||=": true, "??=": true,
}

func (p *jsParser) arrowBody(params *jsNode, line int) *jsNode {
	p.expectP("=>")
	fn := &jsNode{k: "fn", line: line, kids: []*jsNode{params, nil}}
	if p.isP("{") {
		fn.kids[1] = p.funcBody()
	} else {
		old := p.noIn
		p.noIn = false
		e := p.assign()
		p.noIn = old
		fn.kids[1] = &jsNode{k: "block", line: line, kids: []*jsNode{{k: "ret", line: e.line, kids: []*jsNode{e}}}}
	}
	return fn
}

func (p *jsParser) assign() *jsNode {
	p.enter()
	defer p.leave()
	t := p.peek()
	// Pfeilfunktionen
	if t.kind == jsIdent {
		off := 0
		if t.text == "async" && (p.at(1).kind == jsIdent || p.at(1).punct("(")) && p.at(1).line == t.line {
			off = 1
		}
		a := p.at(off)
		if a.kind == jsIdent && !jsReserved[a.text] && p.at(off+1).punct("=>") {
			p.i += off + 1
			return p.arrowBody(&jsNode{k: "params", line: a.line, kids: []*jsNode{{k: "id", s: a.text, line: a.line}}}, t.line)
		}
		if off == 1 && a.punct("(") {
			if c := p.matching(p.i + 1); c > 0 && c+1 < len(p.toks) && p.toks[c+1].punct("=>") {
				p.i++
				return p.arrowBody(p.params(), t.line)
			}
		}
	}
	if t.punct("(") {
		if c := p.matching(p.i); c > 0 && c+1 < len(p.toks) && p.toks[c+1].punct("=>") {
			return p.arrowBody(p.params(), t.line)
		}
	}
	if t.is(jsIdent, "yield") {
		p.next()
		p.acceptP("*")
		n := &jsNode{k: "un", s: "yield", line: t.line}
		nt := p.peek()
		if !(nt.punct(")") || nt.punct("]") || nt.punct("}") || nt.punct(",") || nt.punct(";") || nt.punct(":") || p.eof()) {
			n.kids = append(n.kids, p.assign())
		}
		return n
	}
	left := p.binary(0)
	if p.isP("?") {
		p.next()
		old := p.noIn
		p.noIn = false
		a := p.assign()
		p.noIn = old
		p.expectP(":")
		b := p.assign()
		return &jsNode{k: "cond", line: left.line, kids: []*jsNode{left, a, b}}
	}
	if op := p.peek(); op.kind == jsPunct && jsAssignOps[op.text] {
		p.next()
		return &jsNode{k: "asg", s: op.text, line: left.line, kids: []*jsNode{left, p.assign()}}
	}
	return left
}

var jsBinPrec = map[string]int{
	"??": 1, "||": 2, "&&": 3, "|": 4, "^": 5, "&": 6,
	"==": 7, "!=": 7, "===": 7, "!==": 7,
	"<": 8, ">": 8, "<=": 8, ">=": 8, "instanceof": 8, "in": 8,
	"<<": 9, ">>": 9, ">>>": 9, "+": 10, "-": 10, "*": 11, "/": 11, "%": 11, "**": 12,
}

func (p *jsParser) binary(minPrec int) *jsNode {
	left := p.unary()
	for {
		t := p.peek()
		prec, ok := 0, false
		if t.kind == jsPunct || (t.kind == jsIdent && (t.text == "in" || t.text == "instanceof")) {
			prec, ok = jsBinPrec[t.text]
		}
		if !ok || prec < minPrec || (t.text == "in" && p.noIn) {
			return left
		}
		p.next()
		next := prec + 1
		if t.text == "**" {
			next = prec
		}
		right := p.binary(next)
		left = &jsNode{k: "bin", s: t.text, line: left.line, kids: []*jsNode{left, right}}
	}
}

func (p *jsParser) unary() *jsNode {
	p.enter()
	defer p.leave()
	t := p.peek()
	if t.kind == jsPunct {
		switch t.text {
		case "!", "~", "+", "-", "++", "--":
			p.next()
			return &jsNode{k: "un", s: t.text, line: t.line, kids: []*jsNode{p.unary()}}
		}
	}
	if t.kind == jsIdent {
		switch t.text {
		case "typeof", "void", "delete":
			p.next()
			return &jsNode{k: "un", s: t.text, line: t.line, kids: []*jsNode{p.unary()}}
		case "await":
			// await als Operator, wenn ein Operand folgt
			if nt := p.at(1); !(nt.punct(")") || nt.punct("]") || nt.punct("}") || nt.punct(",") || nt.punct(";") ||
				nt.punct("=") || nt.punct(".") || nt.punct("=>") || nt.punct(":") || p.i+1 >= len(p.toks)) {
				p.next()
				return &jsNode{k: "un", s: "await", line: t.line, kids: []*jsNode{p.unary()}}
			}
		}
	}
	e := p.callMember()
	if nt := p.peek(); nt.punct("++") || nt.punct("--") {
		p.next()
		return &jsNode{k: "un", s: nt.text, line: e.line, kids: []*jsNode{e}}
	}
	return e
}

func (p *jsParser) args() []*jsNode {
	p.expectP("(")
	old := p.noIn
	p.noIn = false
	var out []*jsNode
	for !p.isP(")") {
		if p.eof() {
			p.fail("unclosed argument list")
		}
		if p.isP("...") {
			t := p.next()
			out = append(out, &jsNode{k: "spread", line: t.line, kids: []*jsNode{p.assign()}})
		} else {
			out = append(out, p.assign())
		}
		if !p.acceptP(",") {
			break
		}
	}
	p.noIn = old
	p.expectP(")")
	return out
}

func (p *jsParser) propName() jsTok {
	if p.isP("#") {
		p.next()
	}
	t := p.next()
	if t.kind != jsIdent {
		p.i--
		p.fail("property name expected")
	}
	return t
}

func (p *jsParser) callMember() *jsNode {
	var e *jsNode
	if p.isK("new") {
		e = p.newExpr()
	} else {
		e = p.primary()
	}
	for {
		t := p.peek()
		switch {
		case t.punct("."):
			p.next()
			e = &jsNode{k: "mem", s: p.propName().text, line: e.line, kids: []*jsNode{e}}
		case t.punct("?."):
			p.next()
			switch {
			case p.isP("("):
				e = &jsNode{k: "call", line: e.line, kids: append([]*jsNode{e}, p.args()...)}
			case p.isP("["):
				p.next()
				k := p.exprIn()
				p.expectP("]")
				e = &jsNode{k: "idx", line: e.line, kids: []*jsNode{e, k}}
			default:
				e = &jsNode{k: "mem", s: p.propName().text, line: e.line, kids: []*jsNode{e}}
			}
		case t.punct("["):
			p.next()
			k := p.exprIn()
			p.expectP("]")
			e = &jsNode{k: "idx", line: e.line, kids: []*jsNode{e, k}}
		case t.punct("("):
			e = &jsNode{k: "call", line: t.line, kids: append([]*jsNode{e}, p.args()...)}
		case t.punct("!") && p.at(1).punct("."):
			p.next() // TypeScript-artiges a!.b kommt in Bundles vor
		case t.kind == jsStr && strings.HasPrefix(t.raw, "`"):
			p.next()
			e = &jsNode{k: "call", line: e.line, kids: []*jsNode{e, {k: "str", s: t.text, line: t.line}}}
		default:
			return e
		}
	}
}

// exprIn parst einen Ausdruck in Klammern, in dem "in" wieder erlaubt ist.
func (p *jsParser) exprIn() *jsNode {
	old := p.noIn
	p.noIn = false
	e := p.expr()
	p.noIn = old
	return e
}

func (p *jsParser) newExpr() *jsNode {
	t := p.next()
	if p.isP(".") { // new.target
		p.next()
		p.next()
		return &jsNode{k: "id", s: "new.target", line: t.line}
	}
	var callee *jsNode
	if p.isK("new") {
		callee = p.newExpr()
	} else {
		callee = p.primary()
	}
	for {
		if p.isP(".") {
			p.next()
			callee = &jsNode{k: "mem", s: p.propName().text, line: callee.line, kids: []*jsNode{callee}}
		} else if p.isP("[") {
			p.next()
			k := p.exprIn()
			p.expectP("]")
			callee = &jsNode{k: "idx", line: callee.line, kids: []*jsNode{callee, k}}
		} else {
			break
		}
	}
	n := &jsNode{k: "new", line: t.line, kids: []*jsNode{callee}}
	if p.isP("(") {
		n.kids = append(n.kids, p.args()...)
	}
	return n
}

func jsParseNumber(s string) float64 {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "_", ""), "n")
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			v, _ := strconv.ParseUint(s[2:], base, 64)
			return float64(v)
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func (p *jsParser) primary() *jsNode {
	p.enter()
	defer p.leave()
	t := p.next()
	switch t.kind {
	case jsStr:
		return &jsNode{k: "str", s: t.text, line: t.line}
	case jsNum:
		return &jsNode{k: "num", s: t.text, num: jsParseNumber(t.text), line: t.line}
	case jsRegex:
		return &jsNode{k: "re", s: t.text, line: t.line}
	case jsIdent:
		switch t.text {
		case "function":
			p.i--
			return p.function()
		case "class":
			p.i--
			return p.class()
		case "async":
			if p.isK("function") {
				return p.function()
			}
		}
		return &jsNode{k: "id", s: t.text, line: t.line}
	}
	switch t.text {
	case "(":
		e := p.exprIn()
		p.expectP(")")
		return e
	case "[":
		old := p.noIn
		p.noIn = false
		n := &jsNode{k: "arr", line: t.line}
		for !p.isP("]") {
			if p.eof() {
				p.fail("unclosed array")
			}
			if p.isP(",") {
				p.next()
				n.kids = append(n.kids, jsEmpty(t.line))
				continue
			}
			if p.isP("...") {
				st := p.next()
				n.kids = append(n.kids, &jsNode{k: "spread", line: st.line, kids: []*jsNode{p.assign()}})
			} else {
				n.kids = append(n.kids, p.assign())
			}
			if !p.acceptP(",") {
				break
			}
		}
		p.noIn = old
		p.expectP("]")
		return n
	case "{":
		p.i--
		return p.object()
	case "#":
		nt := p.next()
		return &jsNode{k: "id", s: "#" + nt.text, line: t.line}
	}
	p.i--
	p.fail("unexpected '" + t.text + "'")
	return nil
}

// member liest einen Eintrag eines Objektliterals oder Klassenkörpers.
func (p *jsParser) member(inClass bool) *jsNode {
	line := p.peek().line
	if p.isP("...") {
		p.next()
		return &jsNode{k: "spread", line: line, kids: []*jsNode{p.assign()}}
	}
	ends := func(t jsTok) bool {
		return t.punct("(") || t.punct(":") || t.punct(",") || t.punct("}") || t.punct("=") || t.punct(";")
	}
	for {
		t := p.peek()
		if t.punct("*") {
			p.next()
			continue
		}
		if t.kind == jsIdent && (t.text == "get" || t.text == "set" || t.text == "async" || t.text == "static") && !ends(p.at(1)) {
			if t.text == "static" && p.at(1).punct("{") { // static-Block
				p.next()
				return &jsNode{k: "prop", line: line, kids: []*jsNode{p.funcBody()}}
			}
			p.next()
			continue
		}
		break
	}
	prop := &jsNode{k: "prop", line: line}
	var computed *jsNode
	t := p.next()
	switch {
	case t.punct("["):
		computed = p.exprIn()
		p.expectP("]")
	case t.punct("#"):
		prop.s = "#" + p.next().text
	case t.kind == jsIdent || t.kind == jsStr:
		prop.s = t.text
	case t.kind == jsNum:
		prop.s = fmtNum(jsParseNumber(t.text))
	default:
		p.i--
		p.fail("key expected, found '" + t.text + "'")
	}
	var val *jsNode
	switch {
	case p.isP("("):
		val = &jsNode{k: "fn", s: "", line: line}
		val.kids = []*jsNode{p.params(), p.funcBody()}
	case p.isP(":") && !inClass:
		p.next()
		val = p.assign()
	case p.isP("="):
		p.next()
		def := p.assign()
		if inClass {
			val = def
		} else { // { a = 1 } als Muster
			val = &jsNode{k: "asg", s: "=", line: line, kids: []*jsNode{{k: "id", s: prop.s, line: line}, def}}
		}
	default:
		if inClass || computed != nil {
			val = jsEmpty(line)
		} else {
			val = &jsNode{k: "id", s: prop.s, line: line}
		}
	}
	prop.kids = []*jsNode{val}
	if computed != nil {
		prop.kids = append(prop.kids, computed)
	}
	return prop
}

func (p *jsParser) object() *jsNode {
	n := &jsNode{k: "obj", line: p.expectP("{").line}
	old := p.noIn
	p.noIn = false
	for !p.isP("}") {
		if p.eof() {
			p.fail("unclosed object")
		}
		n.kids = append(n.kids, p.member(false))
		if !p.acceptP(",") {
			break
		}
	}
	p.noIn = old
	p.expectP("}")
	return n
}

// class steht auf "class".
func (p *jsParser) class() *jsNode {
	t := p.next()
	n := &jsNode{k: "class", line: t.line, kids: []*jsNode{jsEmpty(t.line)}}
	if nt := p.peek(); nt.kind == jsIdent && nt.text != "extends" {
		n.s = p.next().text
	}
	if p.isK("extends") {
		p.next()
		n.kids[0] = p.callMember()
	}
	p.expectP("{")
	old := p.noIn
	p.noIn = false
	for !p.isP("}") {
		if p.eof() {
			p.fail("unclosed class")
		}
		if p.acceptP(";") {
			continue
		}
		n.kids = append(n.kids, p.member(true))
		p.acceptP(";")
	}
	p.noIn = old
	p.next()
	return n
}

// --- Namensauflösung ---

type jsScope struct {
	vars   map[string]*jsSym
	parent *jsScope
	fn     bool
}

func (s *jsScope) declare(name string) *jsSym {
	if v, ok := s.vars[name]; ok {
		return v
	}
	v := &jsSym{name: name}
	s.vars[name] = v
	return v
}

func (s *jsScope) lookup(name string) *jsSym {
	for c := s; c != nil; c = c.parent {
		if v, ok := c.vars[name]; ok {
			return v
		}
	}
	return nil
}

func jsPatternNames(n *jsNode, out *[]string) {
	if n == nil {
		return
	}
	switch n.k {
	case "id":
		*out = append(*out, n.s)
	case "obj", "arr", "params":
		for _, k := range n.kids {
			jsPatternNames(k, out)
		}
	case "prop", "spread", "asg":
		jsPatternNames(n.kids[0], out)
	}
}

// jsHoist sammelt var- und Funktionsdeklarationen bis zur nächsten Funktionsgrenze.
func jsHoist(n *jsNode, sc *jsScope, top bool) {
	if n == nil {
		return
	}
	switch n.k {
	case "fn", "class":
		return
	case "fndecl":
		if top {
			sc.declare(n.kids[0].s)
		}
		return
	case "var":
		if n.s == "var" {
			var names []string
			for _, d := range n.kids {
				jsPatternNames(d.kids[0], &names)
			}
			for _, nm := range names {
				sc.declare(nm)
			}
		}
	}
	for _, k := range n.kids {
		jsHoist(k, sc, false)
	}
}

func jsBlockDecls(stmts []*jsNode, sc *jsScope) {
	for _, st := range stmts {
		switch st.k {
		case "var":
			if st.s != "var" {
				var names []string
				for _, d := range st.kids {
					jsPatternNames(d.kids[0], &names)
				}
				for _, nm := range names {
					sc.declare(nm)
				}
			}
		case "fndecl":
			sc.declare(st.kids[0].s)
		}
	}
}

func jsResolve(root *jsNode) {
	top := &jsScope{vars: map[string]*jsSym{}, fn: true}
	for _, st := range root.kids {
		jsHoist(st, top, true)
	}
	jsBlockDecls(root.kids, top)
	for _, st := range root.kids {
		jsResolveNode(st, top, 0)
	}
}

func jsResolveNode(n *jsNode, sc *jsScope, depth int) {
	if n == nil || depth > 4000 {
		return
	}
	depth++
	switch n.k {
	case "id":
		n.sym = sc.lookup(n.s)
		return
	case "fn":
		in := &jsScope{vars: map[string]*jsSym{}, parent: sc, fn: true}
		if n.s != "" {
			in.declare(n.s)
		}
		var names []string
		jsPatternNames(n.kids[0], &names)
		for _, nm := range names {
			in.declare(nm)
		}
		body := n.kids[1]
		for _, st := range body.kids {
			jsHoist(st, in, true)
		}
		jsBlockDecls(body.kids, in)
		for _, k := range n.kids[0].kids {
			jsResolveNode(k, in, depth)
		}
		for _, st := range body.kids {
			jsResolveNode(st, in, depth)
		}
		return
	case "block":
		in := &jsScope{vars: map[string]*jsSym{}, parent: sc}
		jsBlockDecls(n.kids, in)
		for _, k := range n.kids {
			jsResolveNode(k, in, depth)
		}
		return
	case "for", "forin":
		in := &jsScope{vars: map[string]*jsSym{}, parent: sc}
		jsBlockDecls(n.kids[:1], in)
		for _, k := range n.kids {
			jsResolveNode(k, in, depth)
		}
		return
	case "catch":
		in := &jsScope{vars: map[string]*jsSym{}, parent: sc}
		var names []string
		jsPatternNames(n.kids[0], &names)
		for _, nm := range names {
			in.declare(nm)
		}
		for _, k := range n.kids {
			jsResolveNode(k, in, depth)
		}
		return
	case "class":
		in := &jsScope{vars: map[string]*jsSym{}, parent: sc}
		if n.s != "" {
			in.declare(n.s)
		}
		for _, k := range n.kids {
			jsResolveNode(k, in, depth)
		}
		return
	case "mem":
		jsResolveNode(n.kids[0], sc, depth)
		return
	}
	for _, k := range n.kids {
		jsResolveNode(k, sc, depth)
	}
}
