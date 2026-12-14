package lua

import "fmt"

type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse liest einen Lua-Chunk und löst lokale Namen auf.
func Parse(src string) (block []Stmt, err error) {
	toks, lexErr := Lex(src)
	if lexErr != nil {
		return nil, lexErr
	}
	return ParseTokens(toks)
}

const maxDepth = 200

func ParseTokens(toks []Token) (block []Stmt, err error) {
	p := &parser{toks: toks}
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*ParseError); ok {
				block, err = nil, pe
				return
			}
			panic(r)
		}
	}()
	p.pushScope()
	block = p.block()
	if p.tok().Kind != TEOF {
		p.fail("unexpected token %q", p.tok().Text)
	}
	return block, nil
}

type parser struct {
	toks   []Token
	i      int
	scopes []map[string]*Symbol
	nextID int
	depth  int
}

func (p *parser) tok() Token { return p.toks[p.i] }
func (p *parser) peek(n int) Token {
	if p.i+n < len(p.toks) {
		return p.toks[p.i+n]
	}
	return p.toks[len(p.toks)-1]
}
func (p *parser) next() Token {
	t := p.toks[p.i]
	if p.i < len(p.toks)-1 {
		p.i++
	}
	return t
}
func (p *parser) fail(f string, a ...any) {
	panic(&ParseError{p.tok().Line, fmt.Sprintf(f, a...)})
}
func (p *parser) isOp(s string) bool { t := p.tok(); return t.Kind == TOp && t.Text == s }
func (p *parser) isKw(s string) bool { t := p.tok(); return t.Kind == TKeyword && t.Text == s }
func (p *parser) acceptOp(s string) bool {
	if p.isOp(s) {
		p.next()
		return true
	}
	return false
}
func (p *parser) acceptKw(s string) bool {
	if p.isKw(s) {
		p.next()
		return true
	}
	return false
}
func (p *parser) expectOp(s string) {
	if !p.acceptOp(s) {
		p.fail("%q expected, found %q", s, p.tok().Text)
	}
}
func (p *parser) expectKw(s string) {
	if !p.acceptKw(s) {
		p.fail("%q expected, found %q", s, p.tok().Text)
	}
}
func (p *parser) expectName() Token {
	if p.tok().Kind != TName {
		p.fail("name expected, found %q", p.tok().Text)
	}
	return p.next()
}

// --- Gültigkeitsbereiche ---

func (p *parser) pushScope() { p.scopes = append(p.scopes, map[string]*Symbol{}) }
func (p *parser) popScope()  { p.scopes = p.scopes[:len(p.scopes)-1] }
func (p *parser) declare(n *NameExpr) {
	p.nextID++
	n.Sym = &Symbol{Name: n.Name, ID: p.nextID}
	p.scopes[len(p.scopes)-1][n.Name] = n.Sym
}
func (p *parser) lookup(name string) *Symbol {
	for i := len(p.scopes) - 1; i >= 0; i-- {
		if s, ok := p.scopes[i][name]; ok {
			return s
		}
	}
	return nil
}

// --- Anweisungen ---

func (p *parser) blockEnd() bool {
	t := p.tok()
	if t.Kind == TEOF {
		return true
	}
	if t.Kind == TKeyword {
		switch t.Text {
		case "end", "else", "elseif", "until":
			return true
		}
	}
	return false
}

func (p *parser) block() []Stmt {
	p.depth++
	if p.depth > maxDepth {
		p.fail("nesting too deep")
	}
	defer func() { p.depth-- }()
	var out []Stmt
	for !p.blockEnd() {
		if p.acceptOp(";") {
			continue
		}
		if p.isKw("return") {
			out = append(out, p.returnStmt())
			break
		}
		out = append(out, p.statement())
	}
	return out
}

func (p *parser) scopedBlock() []Stmt {
	p.pushScope()
	b := p.block()
	p.popScope()
	return b
}

func (p *parser) returnStmt() Stmt {
	line := p.next().Line
	st := &ReturnStmt{pos: pos{line}}
	if !p.blockEnd() && !p.isOp(";") {
		st.Exprs = p.exprList()
	}
	p.acceptOp(";")
	return st
}

func (p *parser) statement() Stmt {
	t := p.tok()
	line := t.Line
	if t.Kind == TKeyword {
		switch t.Text {
		case "if":
			return p.ifStmt()
		case "while":
			p.next()
			cond := p.expr()
			p.expectKw("do")
			body := p.scopedBlock()
			p.expectKw("end")
			return &WhileStmt{pos{line}, cond, body}
		case "do":
			p.next()
			body := p.scopedBlock()
			p.expectKw("end")
			return &DoStmt{pos{line}, body}
		case "for":
			return p.forStmt()
		case "repeat":
			p.next()
			p.pushScope()
			body := p.block()
			p.expectKw("until")
			cond := p.expr()
			p.popScope()
			return &RepeatStmt{pos{line}, body, cond}
		case "function":
			return p.funcStmt()
		case "local":
			return p.localStmt()
		case "break":
			p.next()
			return &BreakStmt{pos{line}}
		case "goto":
			p.next()
			return &GotoStmt{pos{line}, p.expectName().Text}
		}
	}
	if t.Kind == TOp && t.Text == "::" {
		p.next()
		name := p.expectName().Text
		p.expectOp("::")
		return &LabelStmt{pos{line}, name}
	}
	// Cfx: defer ... end (nur wenn "defer" nicht als Variable benutzt wird)
	if t.Kind == TName && t.Text == "defer" {
		n := p.peek(1)
		isExprUse := n.Kind == TOp && (n.Text == "=" || n.Text == "(" || n.Text == "." || n.Text == "[" || n.Text == ":" || n.Text == ",")
		if !isExprUse && n.Kind != TString && !(n.Kind == TOp && n.Text == "{") {
			p.next()
			body := p.scopedBlock()
			p.expectKw("end")
			return &DeferStmt{pos{line}, body}
		}
	}
	// Ausdrucksanweisung: Aufruf oder Zuweisung
	e := p.suffixedExpr()
	if p.isOp("=") || p.isOp(",") {
		targets := []Expr{e}
		for p.acceptOp(",") {
			targets = append(targets, p.suffixedExpr())
		}
		p.expectOp("=")
		return &AssignStmt{pos{line}, "=", targets, p.exprList()}
	}
	if tk := p.tok(); tk.Kind == TOp {
		switch tk.Text {
		case "+=", "-=", "*=", "/=", "%=", "^=", "&=", "|=", "<<=", ">>=", "//=", "..=":
			p.next()
			return &AssignStmt{pos{line}, tk.Text, []Expr{e}, []Expr{p.expr()}}
		}
	}
	switch e.(type) {
	case *CallExpr, *MethodCallExpr:
		return &CallStmt{pos{line}, e}
	}
	p.fail("statement expected near %q", p.tok().Text)
	return nil
}

func (p *parser) ifStmt() Stmt {
	line := p.next().Line
	st := &IfStmt{pos: pos{line}}
	cond := p.expr()
	p.expectKw("then")
	st.Conds = append(st.Conds, cond)
	st.Blocks = append(st.Blocks, p.scopedBlock())
	for {
		if p.acceptKw("elseif") {
			c := p.expr()
			p.expectKw("then")
			st.Conds = append(st.Conds, c)
			st.Blocks = append(st.Blocks, p.scopedBlock())
			continue
		}
		if p.acceptKw("else") {
			st.Else = p.scopedBlock()
		}
		p.expectKw("end")
		return st
	}
}

func (p *parser) forStmt() Stmt {
	line := p.next().Line
	first := p.expectName()
	if p.acceptOp("=") {
		start := p.expr()
		p.expectOp(",")
		stop := p.expr()
		var step Expr
		if p.acceptOp(",") {
			step = p.expr()
		}
		p.expectKw("do")
		p.pushScope()
		v := &NameExpr{pos: pos{first.Line}, Name: first.Text}
		p.declare(v)
		body := p.block()
		p.popScope()
		p.expectKw("end")
		return &NumForStmt{pos{line}, v, start, stop, step, body}
	}
	names := []*NameExpr{{pos: pos{first.Line}, Name: first.Text}}
	for p.acceptOp(",") {
		t := p.expectName()
		names = append(names, &NameExpr{pos: pos{t.Line}, Name: t.Text})
	}
	p.expectKw("in")
	exprs := p.exprList()
	p.expectKw("do")
	p.pushScope()
	for _, n := range names {
		p.declare(n)
	}
	body := p.block()
	p.popScope()
	p.expectKw("end")
	return &GenForStmt{pos{line}, names, exprs, body}
}

func (p *parser) funcStmt() Stmt {
	line := p.next().Line
	nt := p.expectName()
	var target Expr = &NameExpr{pos: pos{nt.Line}, Name: nt.Text, Sym: p.lookup(nt.Text)}
	display := nt.Text
	isMethod := false
	for {
		if p.acceptOp(".") {
			k := p.expectName()
			target = &IndexExpr{pos{k.Line}, target, &StringExpr{pos: pos{k.Line}, Value: k.Text}}
			display += "." + k.Text
			continue
		}
		if p.acceptOp(":") {
			k := p.expectName()
			target = &IndexExpr{pos{k.Line}, target, &StringExpr{pos: pos{k.Line}, Value: k.Text}}
			display += ":" + k.Text
			isMethod = true
		}
		break
	}
	fn := p.funcBody(line, isMethod)
	fn.Name = display
	return &FuncStmt{pos{line}, target, fn}
}

func (p *parser) localStmt() Stmt {
	line := p.next().Line
	if p.acceptKw("function") {
		nt := p.expectName()
		n := &NameExpr{pos: pos{nt.Line}, Name: nt.Text}
		p.declare(n) // vor dem Rumpf sichtbar (Rekursion)
		fn := p.funcBody(line, false)
		fn.Name = nt.Text
		return &LocalFuncStmt{pos{line}, n, fn}
	}
	var names []*NameExpr
	for {
		nt := p.expectName()
		names = append(names, &NameExpr{pos: pos{nt.Line}, Name: nt.Text})
		if p.acceptOp("<") { // Attribut <const>/<close>
			p.expectName()
			p.expectOp(">")
		}
		if !p.acceptOp(",") {
			break
		}
	}
	st := &LocalStmt{pos: pos{line}, Names: names}
	if p.acceptOp("=") {
		st.Exprs = p.exprList()
	} else if p.acceptKw("in") { // Cfx: local a, b in t
		t := p.expr()
		for _, n := range names {
			st.Exprs = append(st.Exprs, &IndexExpr{pos{line}, t, &StringExpr{pos: pos{line}, Value: n.Name}})
		}
	}
	for _, n := range names {
		p.declare(n)
	}
	return st
}

func (p *parser) funcBody(line int, isMethod bool) *FuncExpr {
	fn := &FuncExpr{pos: pos{line}}
	p.expectOp("(")
	p.pushScope()
	if isMethod {
		self := &NameExpr{pos: pos{line}, Name: "self"}
		p.declare(self)
		fn.Params = append(fn.Params, self)
	}
	for !p.isOp(")") {
		if p.acceptOp("...") {
			fn.IsVararg = true
			break
		}
		nt := p.expectName()
		n := &NameExpr{pos: pos{nt.Line}, Name: nt.Text}
		p.declare(n)
		fn.Params = append(fn.Params, n)
		if !p.acceptOp(",") {
			break
		}
	}
	p.expectOp(")")
	fn.Body = p.block()
	p.popScope()
	p.expectKw("end")
	return fn
}

// --- Ausdrücke ---

func (p *parser) exprList() []Expr {
	out := []Expr{p.expr()}
	for p.acceptOp(",") {
		out = append(out, p.expr())
	}
	return out
}

type prec struct{ left, right int }

var binPrec = map[string]prec{
	"or": {1, 1}, "and": {2, 2},
	"<": {3, 3}, ">": {3, 3}, "<=": {3, 3}, ">=": {3, 3}, "~=": {3, 3}, "==": {3, 3}, "!=": {3, 3},
	"|": {4, 4}, "~": {5, 5}, "&": {6, 6}, "<<": {7, 7}, ">>": {7, 7},
	"..": {9, 8}, "+": {10, 10}, "-": {10, 10},
	"*": {11, 11}, "/": {11, 11}, "//": {11, 11}, "%": {11, 11},
	"^": {14, 13},
}

const unaryPrec = 12

func (p *parser) expr() Expr { return p.subExpr(0) }

func (p *parser) subExpr(limit int) Expr {
	p.depth++
	if p.depth > maxDepth {
		p.fail("expression nested too deeply")
	}
	defer func() { p.depth-- }()
	var left Expr
	t := p.tok()
	if (t.Kind == TKeyword && t.Text == "not") || (t.Kind == TOp && (t.Text == "-" || t.Text == "#" || t.Text == "~" || t.Text == "!")) {
		p.next()
		x := p.subExpr(unaryPrec)
		left = &UnExpr{pos{t.Line}, t.Text, x}
	} else {
		left = p.simpleExpr()
	}
	for {
		t := p.tok()
		if t.Kind != TOp && !(t.Kind == TKeyword && (t.Text == "and" || t.Text == "or")) {
			break
		}
		pr, ok := binPrec[t.Text]
		if !ok || pr.left <= limit {
			break
		}
		p.next()
		right := p.subExpr(pr.right)
		left = &BinExpr{pos{t.Line}, t.Text, left, right}
	}
	return left
}

func (p *parser) simpleExpr() Expr {
	t := p.tok()
	switch t.Kind {
	case TNumber:
		p.next()
		return &NumberExpr{pos{t.Line}, t.Text}
	case TString:
		// String direkt gefolgt von Suffix nur über Klammern oder Methodenaufruf möglich -> suffixedExpr
		if n := p.peek(1); n.Kind == TOp && (n.Text == ":" || n.Text == "." || n.Text == "[") {
			return p.suffixedExpr()
		}
		p.next()
		return &StringExpr{pos{t.Line}, t.Text, t.Raw}
	case THash:
		p.next()
		return &HashExpr{pos{t.Line}, t.Text}
	case TKeyword:
		switch t.Text {
		case "nil":
			p.next()
			return &NilExpr{pos{t.Line}}
		case "true":
			p.next()
			return &TrueExpr{pos{t.Line}}
		case "false":
			p.next()
			return &FalseExpr{pos{t.Line}}
		case "function":
			p.next()
			return p.funcBody(t.Line, false)
		}
	case TOp:
		switch t.Text {
		case "...":
			p.next()
			return &VarargExpr{pos{t.Line}}
		case "{":
			return p.tableExpr()
		}
	}
	return p.suffixedExpr()
}

func (p *parser) primaryExpr() Expr {
	t := p.tok()
	switch {
	case t.Kind == TName:
		p.next()
		return &NameExpr{pos: pos{t.Line}, Name: t.Text, Sym: p.lookup(t.Text)}
	case t.Kind == TOp && t.Text == "(":
		p.next()
		e := p.expr()
		p.expectOp(")")
		return &ParenExpr{pos{t.Line}, e}
	case t.Kind == TString: // "abc":upper() ist in Cfx-Lua nicht gültig, wird aber toleriert
		p.next()
		return &StringExpr{pos{t.Line}, t.Text, t.Raw}
	}
	p.fail("expression expected near %q", t.Text)
	return nil
}

func (p *parser) suffixedExpr() Expr {
	e := p.primaryExpr()
	for {
		t := p.tok()
		if t.Kind == TString {
			p.next()
			e = &CallExpr{pos{t.Line}, e, []Expr{&StringExpr{pos{t.Line}, t.Text, t.Raw}}}
			continue
		}
		if t.Kind != TOp {
			return e
		}
		switch t.Text {
		case ".", "?.":
			p.next()
			k := p.tok()
			if k.Kind != TName && k.Kind != TKeyword {
				p.fail("field name expected, found %q", k.Text)
			}
			p.next()
			e = &IndexExpr{pos{t.Line}, e, &StringExpr{pos: pos{k.Line}, Value: k.Text}}
		case "[", "?[":
			p.next()
			k := p.expr()
			p.expectOp("]")
			e = &IndexExpr{pos{t.Line}, e, k}
		case ":", "?:":
			p.next()
			m := p.tok()
			if m.Kind != TName && m.Kind != TKeyword {
				p.fail("method name expected, found %q", m.Text)
			}
			p.next()
			args := p.callArgs()
			e = &MethodCallExpr{pos{t.Line}, e, m.Text, args}
		case "(", "{":
			args := p.callArgs()
			e = &CallExpr{pos{t.Line}, e, args}
		default:
			return e
		}
	}
}

func (p *parser) callArgs() []Expr {
	t := p.tok()
	if t.Kind == TString {
		p.next()
		return []Expr{&StringExpr{pos{t.Line}, t.Text, t.Raw}}
	}
	if p.isOp("{") {
		return []Expr{p.tableExpr()}
	}
	p.expectOp("(")
	var args []Expr
	if !p.isOp(")") {
		args = p.exprList()
	}
	p.expectOp(")")
	return args
}

func (p *parser) tableExpr() Expr {
	line := p.tok().Line
	p.expectOp("{")
	tb := &TableExpr{pos: pos{line}}
	for !p.isOp("}") {
		t := p.tok()
		switch {
		case t.Kind == TOp && t.Text == "[":
			p.next()
			k := p.expr()
			p.expectOp("]")
			p.expectOp("=")
			tb.Fields = append(tb.Fields, TableField{k, p.expr()})
		case t.Kind == TName && p.peek(1).Kind == TOp && p.peek(1).Text == "=":
			p.next()
			p.next()
			tb.Fields = append(tb.Fields, TableField{&StringExpr{pos: pos{t.Line}, Value: t.Text}, p.expr()})
		case t.Kind == TOp && t.Text == "." && p.peek(1).Kind == TName: // Cfx: { .a, .b } Set-Konstruktor
			p.next()
			k := p.next()
			tb.Fields = append(tb.Fields, TableField{&StringExpr{pos: pos{k.Line}, Value: k.Text}, &TrueExpr{pos{k.Line}}})
		default:
			tb.Fields = append(tb.Fields, TableField{nil, p.expr()})
		}
		if !p.acceptOp(",") && !p.acceptOp(";") {
			break
		}
	}
	p.expectOp("}")
	return tb
}
