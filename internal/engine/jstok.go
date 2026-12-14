package engine

import (
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf8"
)

// JavaScript wird nicht in einen Syntaxbaum geparst, sondern in Tokens zerlegt.
// Darauf läuft eine einfache, namensbasierte Flussanalyse (siehe jsflow.go).

type jsKind int

const (
	jsIdent jsKind = iota
	jsStr
	jsNum
	jsPunct
	jsRegex
)

type jsTok struct {
	kind   jsKind
	text   string // bei Strings der dekodierte Wert
	raw    string // bei Strings der Rohtext
	line   int
	folded bool // aus mehreren Tokens statisch zusammengesetzt
}

func (t jsTok) is(kind jsKind, text string) bool { return t.kind == kind && t.text == text }
func (t jsTok) punct(text string) bool           { return t.kind == jsPunct && t.text == text }

var jsOps = []string{
	">>>=", "...", "===", "!==", "**=", "<<=", ">>=", ">>>", "&&=", "||=", "??=",
	"=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.", "++", "--", "+=", "-=", "*=", "/=", "%=",
	"&=", "|=", "^=", "**", "<<", ">>",
}

var jsRegexAfterKw = map[string]bool{
	"return": true, "typeof": true, "case": true, "in": true, "of": true, "delete": true,
	"void": true, "throw": true, "new": true, "else": true, "do": true, "yield": true, "await": true,
}

func jsIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

// jsLex zerlegt JavaScript in Tokens. Fehler führen nie zum Abbruch.
func jsLex(src string) []jsTok {
	var toks []jsTok
	line := 1
	i := 0
	n := len(src)
	if strings.HasPrefix(src, "\xEF\xBB\xBF") {
		i = 3
	}
	budget := 4_000_000
	for i < n && budget > 0 {
		budget--
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case c == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '#' && i == 0 && i+1 < n && src[i+1] == '!':
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			stop := n
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			line += strings.Count(src[i:stop], "\n")
			i = stop
		case c == '"' || c == '\'':
			start := i
			val, next, nl := jsReadString(src, i, c)
			toks = append(toks, jsTok{kind: jsStr, text: val, raw: src[start:next], line: line})
			line += nl
			i = next
		case c == '`':
			start := i
			parts, exprs, next := jsReadTemplate(src, i)
			startLine := line
			line += strings.Count(src[start:next], "\n")
			if len(exprs) == 0 {
				toks = append(toks, jsTok{kind: jsStr, text: strings.Join(parts, ""), raw: src[start:next], line: startLine})
			} else {
				// `a${x}b` wird zu ( "a" + (x) + "b" ), damit Namen sichtbar bleiben
				toks = append(toks, jsTok{kind: jsPunct, text: "(", line: startLine})
				for k, p := range parts {
					if k > 0 {
						toks = append(toks, jsTok{kind: jsPunct, text: "+", line: startLine})
						toks = append(toks, jsTok{kind: jsPunct, text: "(", line: startLine})
						for _, et := range jsLex(exprs[k-1]) {
							et.line = startLine
							toks = append(toks, et)
						}
						toks = append(toks, jsTok{kind: jsPunct, text: ")", line: startLine})
						toks = append(toks, jsTok{kind: jsPunct, text: "+", line: startLine})
					}
					toks = append(toks, jsTok{kind: jsStr, text: p, raw: p, line: startLine})
				}
				toks = append(toks, jsTok{kind: jsPunct, text: ")", line: startLine})
			}
			i = next
		case jsIdentStart(c):
			start := i
			for i < n && (jsIdentStart(src[i]) || (src[i] >= '0' && src[i] <= '9')) {
				i++
			}
			toks = append(toks, jsTok{kind: jsIdent, text: src[start:i], line: line})
		case c >= '0' && c <= '9' || (c == '.' && i+1 < n && src[i+1] >= '0' && src[i+1] <= '9'):
			start := i
			for i < n && (jsIdentStart(src[i]) || (src[i] >= '0' && src[i] <= '9') || src[i] == '.') {
				i++
			}
			toks = append(toks, jsTok{kind: jsNum, text: src[start:i], line: line})
		case c == '/' && jsRegexAllowed(toks):
			start := i
			i++
			inClass := false
			for i < n && src[i] != '\n' {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == '[' {
					inClass = true
				} else if src[i] == ']' {
					inClass = false
				} else if src[i] == '/' && !inClass {
					break
				}
				i++
			}
			if i < n && src[i] == '/' {
				i++
				for i < n && jsIdentStart(src[i]) {
					i++
				}
				toks = append(toks, jsTok{kind: jsRegex, text: src[start:min(i, n)], line: line})
			} else {
				// doch kein Regex: als Division behandeln
				i = start + 1
				toks = append(toks, jsTok{kind: jsPunct, text: "/", line: line})
			}
		default:
			matched := false
			for _, op := range jsOps {
				if strings.HasPrefix(src[i:], op) {
					toks = append(toks, jsTok{kind: jsPunct, text: op, line: line})
					i += len(op)
					matched = true
					break
				}
			}
			if !matched {
				_, size := utf8.DecodeRuneInString(src[i:])
				toks = append(toks, jsTok{kind: jsPunct, text: src[i : i+size], line: line})
				i += size
			}
		}
	}
	return toks
}

func jsRegexAllowed(toks []jsTok) bool {
	if len(toks) == 0 {
		return true
	}
	p := toks[len(toks)-1]
	switch p.kind {
	case jsPunct:
		return p.text != ")" && p.text != "]" && p.text != "}" && p.text != "++" && p.text != "--"
	case jsIdent:
		return jsRegexAfterKw[p.text]
	}
	return false
}

func jsReadString(src string, i int, quote byte) (val string, next int, newlines int) {
	var sb strings.Builder
	n := len(src)
	i++
	for i < n {
		c := src[i]
		if c == quote {
			return sb.String(), i + 1, newlines
		}
		if c == '\n' { // nicht geschlossen
			return sb.String(), i, newlines
		}
		if c != '\\' || i+1 >= n {
			sb.WriteByte(c)
			i++
			continue
		}
		i++
		e := src[i]
		switch e {
		case 'n':
			sb.WriteByte('\n')
			i++
		case 't':
			sb.WriteByte('\t')
			i++
		case 'r':
			sb.WriteByte('\r')
			i++
		case 'b', 'f', 'v', '0':
			sb.WriteByte(' ')
			i++
		case 'x':
			if i+2 < n {
				if b, err := hex.DecodeString(src[i+1 : i+3]); err == nil {
					sb.WriteByte(b[0])
					i += 3
					continue
				}
			}
			i++
		case 'u':
			if i+1 < n && src[i+1] == '{' {
				if end := strings.IndexByte(src[i:], '}'); end > 0 {
					if r, err := strconv.ParseUint(src[i+2:i+end], 16, 32); err == nil {
						sb.WriteRune(rune(r))
					}
					i += end + 1
					continue
				}
			}
			if i+4 < n {
				if r, err := strconv.ParseUint(src[i+1:i+5], 16, 32); err == nil {
					sb.WriteRune(rune(r))
					i += 5
					continue
				}
			}
			i++
		case '\n':
			newlines++
			i++
		case '\r':
			i++
			if i < n && src[i] == '\n' {
				newlines++
				i++
			}
		default:
			sb.WriteByte(e)
			i++
		}
	}
	return sb.String(), n, newlines
}

// jsReadTemplate liest ein Template-Literal und trennt Textteile und ${...}-Ausdrücke.
func jsReadTemplate(src string, i int) (parts []string, exprs []string, next int) {
	n := len(src)
	i++
	var sb strings.Builder
	for i < n {
		c := src[i]
		switch {
		case c == '`':
			parts = append(parts, sb.String())
			return parts, exprs, i + 1
		case c == '\\' && i+1 < n:
			sb.WriteByte(src[i+1])
			i += 2
		case c == '$' && i+1 < n && src[i+1] == '{':
			depth := 1
			j := i + 2
			for j < n && depth > 0 {
				switch src[j] {
				case '{':
					depth++
				case '}':
					depth--
				case '`': // verschachteltes Template grob überspringen
					if end := strings.IndexByte(src[j+1:], '`'); end >= 0 {
						j += end + 1
					}
				}
				j++
			}
			parts = append(parts, sb.String())
			sb.Reset()
			if j-1 > i+2 {
				exprs = append(exprs, src[i+2:j-1])
			} else {
				exprs = append(exprs, "")
			}
			i = j
		default:
			sb.WriteByte(c)
			i++
		}
	}
	parts = append(parts, sb.String())
	return parts, exprs, n
}

// jsFold fasst statisch berechenbare String-Ausdrücke zu einem Token zusammen:
// "a"+"b", atob("..."), Buffer.from("...","base64"), String.fromCharCode(...),
// "...".split("").reverse().join("").
func jsFold(toks []jsTok) []jsTok {
	for pass := 0; pass < 4; pass++ {
		out := make([]jsTok, 0, len(toks))
		changed := false
		for i := 0; i < len(toks); i++ {
			t := toks[i]
			at := func(k int) jsTok {
				if i+k < len(toks) {
					return toks[i+k]
				}
				return jsTok{kind: jsPunct}
			}
			// "a" + "b"
			if t.kind == jsStr && at(1).punct("+") && at(2).kind == jsStr {
				prevOK := len(out) == 0 || !out[len(out)-1].punct(".")
				nextTok := at(3)
				nextOK := !(nextTok.punct(".") || nextTok.punct("["))
				if prevOK && nextOK && len(t.text)+len(at(2).text) < 1<<16 {
					out = append(out, jsTok{kind: jsStr, text: t.text + at(2).text, raw: t.raw + at(2).raw, line: t.line, folded: true})
					i += 2
					changed = true
					continue
				}
			}
			// atob("...")
			if t.is(jsIdent, "atob") && at(1).punct("(") && at(2).kind == jsStr && at(3).punct(")") {
				if b, err := base64.StdEncoding.DecodeString(at(2).text); err == nil {
					out = append(out, jsTok{kind: jsStr, text: string(b), raw: at(2).raw, line: t.line, folded: true})
					i += 3
					changed = true
					continue
				}
			}
			// Buffer.from("...", "base64"|"hex")[.toString(...)]
			if t.is(jsIdent, "Buffer") && at(1).punct(".") && at(2).is(jsIdent, "from") && at(3).punct("(") &&
				at(4).kind == jsStr && at(5).punct(",") && at(6).kind == jsStr && at(7).punct(")") {
				var b []byte
				var err error
				switch strings.ToLower(at(6).text) {
				case "base64":
					b, err = base64.StdEncoding.DecodeString(at(4).text)
					if err != nil {
						b, err = base64.RawStdEncoding.DecodeString(at(4).text)
					}
				case "hex":
					b, err = hex.DecodeString(at(4).text)
				default:
					err = strconv.ErrSyntax
				}
				if err == nil {
					skip := 7
					if at(8).punct(".") && at(9).is(jsIdent, "toString") && at(10).punct("(") {
						if at(11).punct(")") {
							skip = 11
						} else if at(12).punct(")") {
							skip = 12
						}
					}
					out = append(out, jsTok{kind: jsStr, text: string(b), raw: at(4).raw, line: t.line, folded: true})
					i += skip
					changed = true
					continue
				}
			}
			// String.fromCharCode(1, 2, 3)
			if t.is(jsIdent, "String") && at(1).punct(".") && at(2).is(jsIdent, "fromCharCode") && at(3).punct("(") {
				var sb strings.Builder
				k := 4
				ok := false
				for i+k < len(toks) {
					nt := at(k)
					if nt.kind != jsNum {
						break
					}
					v, err := strconv.ParseInt(nt.text, 0, 32)
					if err != nil {
						break
					}
					sb.WriteRune(rune(v))
					k++
					if at(k).punct(",") {
						k++
						continue
					}
					if at(k).punct(")") {
						ok = true
					}
					break
				}
				if ok {
					out = append(out, jsTok{kind: jsStr, text: sb.String(), line: t.line, folded: true})
					i += k
					changed = true
					continue
				}
			}
			// "...".split("").reverse().join("")
			if t.kind == jsStr && at(1).punct(".") && at(2).is(jsIdent, "split") && at(3).punct("(") && at(4).is(jsStr, "") && at(5).punct(")") &&
				at(6).punct(".") && at(7).is(jsIdent, "reverse") && at(8).punct("(") && at(9).punct(")") &&
				at(10).punct(".") && at(11).is(jsIdent, "join") && at(12).punct("(") && at(13).is(jsStr, "") && at(14).punct(")") {
				out = append(out, jsTok{kind: jsStr, text: reverseString(t.text), raw: t.raw, line: t.line, folded: true})
				i += 14
				changed = true
				continue
			}
			// ("...") -> "..." (nur wenn kein Aufruf)
			if t.punct("(") && at(1).kind == jsStr && at(2).punct(")") {
				prevCall := len(out) > 0 && (out[len(out)-1].kind == jsIdent || out[len(out)-1].punct(")") || out[len(out)-1].punct("]"))
				if !prevCall {
					nt := at(1)
					nt.folded = true
					out = append(out, nt)
					i += 2
					changed = true
					continue
				}
			}
			out = append(out, t)
		}
		toks = out
		if !changed {
			break
		}
	}
	return toks
}

// jsMatch gibt den Index der schließenden Klammer zu toks[open] zurück (oder -1).
func jsMatch(toks []jsTok, open int) int {
	if open >= len(toks) {
		return -1
	}
	depth := 0
	for i := open; i < len(toks); i++ {
		if toks[i].kind != jsPunct {
			continue
		}
		switch toks[i].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
