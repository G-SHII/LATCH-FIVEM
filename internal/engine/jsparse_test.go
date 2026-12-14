package engine

import (
	"os"
	"path/filepath"
	"testing"

	"latch/rules"
)

func TestJSParseSyntax(t *testing.T) {
	ok := []string{
		`const a = 1, b = "x"; let c; var d = [1, , 2, ...r];`,
		`function f(a, b = 2, ...rest) { return a + b }`,
		`async function g() { const { x, y: [z], ...o } = await h(); for await (const v of s) {} }`,
		`const f = async (a) => a * 2, g = b => ({ b }), h = () => { return 1 }`,
		`class A extends B { static x = 1; #p = 2; constructor() { super() } get v() { return this.#p } static async *gen() {} [k]() {} }`,
		`a?.b?.[c]?.(d); x ??= y; z ||= 1; q = a ? b : c ? d : e;`,
		`for (let i = 0; i < n; i++) { if (i in o) continue; else break }`,
		`for (const k in obj) {} for (x of list) ; while (1) {} do { } while (0)`,
		`try { throw new Error("x") } catch { } finally { }`,
		`switch (v) { case 1: f(); break; default: g() }`,
		"const s = `a${b}c${d + 1}`; tag`x`;",
		`label: for (;;) { break label }`,
		`import a, { b as c } from "mod"; import * as ns from "m2"; import "side";`,
		`export default function () {}` + "\n" + `export const z = 1; export { z as y };`,
		`const o = { a, b: 1, "c": 2, 3: 4, [k]: 5, get g() { return 1 }, m() {}, async n() {}, ...rest };`,
		`x = y / 2 / z; r = /ab+c/gi.test(s); t = typeof u === "string" && !v;`,
		`new Foo; new a.b.C(1, 2); new (g())(); void 0; delete o.p;`,
		`(function () { "use strict"; })(); (() => {})(); !function () {}();`,
		`if (a) b = 1` + "\n" + `else b = 2` + "\n" + `return_ = b`,
		`var yield_ = function* () { yield 1; yield; };`,
	}
	for _, src := range ok {
		if _, err := jsParse(jsLex(src)); err != nil {
			t.Errorf("should parse: %q\n  %v", src, err)
		}
	}
	bad := []string{`function (`, `const = 1`, `a +`, `{ "x": }`, `if (a {`}
	for _, src := range bad {
		if _, err := jsParse(jsLex(src)); err == nil {
			t.Errorf("should fail: %q", src)
		}
	}
}

func TestJSScopes(t *testing.T) {
	root, err := jsParse(jsLex(`let a = 1; function f(a) { return a } { let a = 2; g(a) } h(a)`))
	if err != nil {
		t.Fatal(err)
	}
	syms := map[*jsSym]bool{}
	var walk func(n *jsNode)
	walk = func(n *jsNode) {
		if n == nil {
			return
		}
		if n.k == "id" && n.s == "a" {
			if n.sym == nil {
				t.Errorf("a in line %d not resolved", n.line)
			}
			syms[n.sym] = true
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(root)
	if len(syms) != 3 {
		t.Errorf("expected 3 different a (global, parameter, block), found %d", len(syms))
	}
}

// Die String-Auflösung muss dieselben Tricks auflösen wie bei Lua.
func TestJSStringResolution(t *testing.T) {
	cases := map[string]string{
		`"ev" + "al"`:      "eval",
		`atob("ZXZhbA==")`: "eval",
		`Buffer.from("6576616c", "hex").toString()`:       "eval",
		`String.fromCharCode(101, 118, 97, 108)`:          "eval",
		`"lave".split("").reverse().join("")`:             "eval",
		`["e", "v", "a", "l"].join("")`:                   "eval",
		`"xevalx".slice(1, 5)`:                            "eval",
		`"e_v_a_l".replaceAll("_", "")`:                   "eval",
		`[101, 118, 97, 108].length ? "eval" : "eval"`:    "eval",
		`String.fromCharCode(0x65 ^ 0, 118, 90 + 7, 108)`: "eval",
	}
	for expr, want := range cases {
		root, err := jsParse(jsLex("const v = " + expr + ";"))
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		a := &jsFlow{cfg: &jsConfig{}, env: map[any]*jsVal{}, lit: map[*jsNode]*jsVal{}, rets: map[*jsNode]*jsVal{}, seen: map[string]bool{}, visited: map[*jsNode]bool{}}
		a.ev(root)
		got := ""
		for _, v := range a.env {
			if len(v.Strs) == 1 {
				got = v.Strs[0]
			}
		}
		if got != want {
			t.Errorf("%s: resolved to %q, expected %q", expr, got, want)
		}
	}
}

// Regression: Ein Array-Literal, dessen Wert mit einem zweiten Array zusammengeführt
// wurde (Elems geleert), brachte die Analyse mit index out of range zum Absturz.
// Gefunden an xsound/html/scripts/listener.js beim Massenscan.
func TestJSArrayReassignNoPanic(t *testing.T) {
	src := `let pos = [ -1, -1, -1 ];
function upd(item) { pos = [ item.x, item.y, item.z ]; use(pos); }
function use(p) { const [a, b, c] = p; return a + b + c; }
window.addEventListener('message', (e) => { upd(e.data); });
upd({x: 1, y: 2, z: 3});
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "listener.js"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Scan(dir, Options{Rules: set, KeepFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if f.Parse == "skipped" {
			t.Fatalf("file was skipped: %s", f.ParseError)
		}
	}
}
