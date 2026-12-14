package lua

import "testing"

func TestParseCfxExtensions(t *testing.T) {
	cases := map[string]string{
		"backtick":     "local h = `adder`",
		"compound":     "local a = 1\na += 1 a -= 1 a *= 2 a /= 2 a <<= 1 a >>= 1 a &= 3 a |= 4 a ^= 2",
		"safe nav":     "local v = t?.a?.b\nlocal w = t?[1]",
		"c comment":    "/* x */ local a = 1 /* y\n z */",
		"not equal":    "if a != b then end",
		"in unpack":    "local a, b in t",
		"defer":        "defer print('x') end",
		"defer as var": "local defer = 1\ndefer = 2\nprint(defer)",
		"attribs":      "local x <const> = 1\nlocal y <close> = nil",
		"goto":         "::top:: goto top",
		"integer div":  "local a = 7 // 2",
		"bitops":       "local a = 1 << 2 | 3 & ~4 ~ 5",
		"long string":  "local s = [==[ a ]] b ]==]",
		"methods":      "function a.b.c:d(x, ...) return self, x, ... end",
		"string call":  "print 'x' require \"y\" f{1,2}",
		"set ctor":     "local s = { .a, .b }",
		"str method":   "local n = ('x'):rep(3)",
		"numbers":      "local a = 0x1F + 1e3 + .5 + 3. + 0x.1p4",
		"semicolons":   ";;local a = 1; return a;",
	}
	for name, src := range cases {
		if _, err := Parse(src); err != nil {
			t.Errorf("%s: %v\n%s", name, err, src)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{"local x = = 1", "if then end", "x = ", "function f( end", "local s = 'abc"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("error expected for %q", src)
		}
	}
}

func TestStringEscapes(t *testing.T) {
	toks, err := Lex(`x = "\x6c\x6f\97\100\u{41}\n"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := toks[2].Text; got != "load"+"A\n" {
		t.Errorf("got %q", got)
	}
}

func TestScopes(t *testing.T) {
	block, err := Parse("local a = 1\ndo local a = a end\nprint(a)")
	if err != nil {
		t.Fatal(err)
	}
	outer := block[0].(*LocalStmt).Names[0].Sym
	inner := block[1].(*DoStmt).Body[0].(*LocalStmt)
	if inner.Names[0].Sym == outer {
		t.Error("inner declaration must have its own symbol")
	}
	if inner.Exprs[0].(*NameExpr).Sym != outer {
		t.Error("right-hand side must point to the outer symbol")
	}
}
