// Package lua enthält einen Lexer und Parser für Lua 5.4 mit den
// Cfx-Erweiterungen (Backtick-Hashes, zusammengesetzte Zuweisungen,
// Safe-Navigation, C-Kommentare, !=, in-Entpacken, defer).
// Der Code wird nur gelesen, nie ausgeführt.
package lua

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type TokKind int

const (
	TEOF TokKind = iota
	TName
	TKeyword
	TNumber
	TString // Wert bereits dekodiert (Escapes aufgelöst)
	THash   // `name` (Cfx-Jenkins-Hash)
	TOp
)

type Token struct {
	Kind TokKind
	Text string // Name, Schlüsselwort, Operator, Rohzahl oder dekodierter String
	Raw  string // nur Strings: Rohtext inkl. Anführungszeichen
	Line int
	Col  int
}

func (t Token) String() string {
	return fmt.Sprintf("%q@%d", t.Text, t.Line)
}

var keywords = map[string]bool{
	"and": true, "break": true, "do": true, "else": true, "elseif": true, "end": true,
	"false": true, "for": true, "function": true, "goto": true, "if": true, "in": true,
	"local": true, "nil": true, "not": true, "or": true, "repeat": true, "return": true,
	"then": true, "true": true, "until": true, "while": true,
}

// Operatoren, längste zuerst.
var operators = []string{
	"...", "<<=", ">>=", "//=", "..=",
	"==", "~=", "!=", "<=", ">=", "//", "::", "<<", ">>", "..",
	"+=", "-=", "*=", "/=", "%=", "^=", "&=", "|=", "?.", "?[", "?:",
	"+", "-", "*", "/", "%", "^", "#", "&", "~", "|", "<", ">", "=",
	"(", ")", "{", "}", "[", "]", ";", ":", ",", ".", "!", "?",
}

type LexError struct {
	Line int
	Msg  string
}

func (e *LexError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Lex zerlegt src in Tokens. Bei einem Fehler werden die bis dahin
// gelesenen Tokens trotzdem zurückgegeben, und der Lexer versucht
// weiterzulesen (wichtig für den Rückfall auf Token-Ebene).
func Lex(src string) ([]Token, error) {
	lx := &lexer{src: src, line: 1}
	var firstErr error
	for {
		before := lx.pos
		tok, err := lx.next()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if lx.pos == before && lx.pos < len(lx.src) {
				lx.advance(1) // ein Zeichen überspringen und weitermachen
			}
			if tok.Kind == TString {
				lx.toks = append(lx.toks, tok) // unvollständiger String bleibt für Heuristiken sichtbar
			}
			continue
		}
		lx.toks = append(lx.toks, tok)
		if tok.Kind == TEOF {
			break
		}
	}
	return lx.toks, firstErr
}

type lexer struct {
	src       string
	pos       int
	line      int
	lineStart int
	toks      []Token
}

func (lx *lexer) advance(n int) {
	for i := 0; i < n && lx.pos < len(lx.src); i++ {
		if lx.src[lx.pos] == '\n' {
			lx.line++
			lx.lineStart = lx.pos + 1
		}
		lx.pos++
	}
}

func (lx *lexer) peekAt(off int) byte {
	if lx.pos+off < len(lx.src) {
		return lx.src[lx.pos+off]
	}
	return 0
}

func isNameStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
func isDigit(c byte) bool    { return c >= '0' && c <= '9' }
func isHexDigit(c byte) bool { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }

// longBracket prüft auf [[ oder [=*[ an Position pos; gibt Level zurück oder -1.
func (lx *lexer) longBracket(pos int) int {
	if pos >= len(lx.src) || lx.src[pos] != '[' {
		return -1
	}
	i := pos + 1
	level := 0
	for i < len(lx.src) && lx.src[i] == '=' {
		level++
		i++
	}
	if i < len(lx.src) && lx.src[i] == '[' {
		return level
	}
	return -1
}

func (lx *lexer) readLong(level int) (string, error) {
	startLine := lx.line
	lx.advance(level + 2)
	closer := "]" + strings.Repeat("=", level) + "]"
	idx := strings.Index(lx.src[lx.pos:], closer)
	if idx < 0 {
		lx.advance(len(lx.src) - lx.pos)
		return "", &LexError{startLine, "unclosed long string/comment"}
	}
	body := lx.src[lx.pos : lx.pos+idx]
	lx.advance(idx + len(closer))
	// führender Zeilenumbruch wird verworfen
	if strings.HasPrefix(body, "\r\n") {
		body = body[2:]
	} else if strings.HasPrefix(body, "\n") {
		body = body[1:]
	}
	return body, nil
}

func (lx *lexer) skipSpaceAndComments() error {
	for lx.pos < len(lx.src) {
		c := lx.src[lx.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v':
			lx.advance(1)
		case c == 0xEF && lx.peekAt(1) == 0xBB && lx.peekAt(2) == 0xBF: // BOM
			lx.advance(3)
		case c == '-' && lx.peekAt(1) == '-':
			lx.advance(2)
			if lvl := lx.longBracket(lx.pos); lvl >= 0 {
				if _, err := lx.readLong(lvl); err != nil {
					return err
				}
			} else {
				for lx.pos < len(lx.src) && lx.src[lx.pos] != '\n' {
					lx.pos++
				}
			}
		case c == '/' && lx.peekAt(1) == '*': // Cfx: C-Kommentar
			startLine := lx.line
			idx := strings.Index(lx.src[lx.pos+2:], "*/")
			if idx < 0 {
				lx.advance(len(lx.src) - lx.pos)
				return &LexError{startLine, "unclosed C comment"}
			}
			lx.advance(idx + 4)
		case c == '#' && lx.pos == 0 && lx.peekAt(1) == '!': // Shebang
			for lx.pos < len(lx.src) && lx.src[lx.pos] != '\n' {
				lx.pos++
			}
		default:
			return nil
		}
	}
	return nil
}

func (lx *lexer) next() (Token, error) {
	if err := lx.skipSpaceAndComments(); err != nil {
		return Token{}, err
	}
	tok := Token{Line: lx.line, Col: lx.pos - lx.lineStart + 1}
	if lx.pos >= len(lx.src) {
		tok.Kind = TEOF
		return tok, nil
	}
	c := lx.src[lx.pos]
	start := lx.pos
	switch {
	case isNameStart(c):
		for lx.pos < len(lx.src) && (isNameStart(lx.src[lx.pos]) || isDigit(lx.src[lx.pos])) {
			lx.pos++
		}
		tok.Text = lx.src[start:lx.pos]
		if keywords[tok.Text] {
			tok.Kind = TKeyword
		} else {
			tok.Kind = TName
		}
		return tok, nil
	case isDigit(c) || (c == '.' && isDigit(lx.peekAt(1))):
		lx.readNumber()
		tok.Kind = TNumber
		tok.Text = lx.src[start:lx.pos]
		return tok, nil
	case c == '"' || c == '\'':
		val, err := lx.readString(c)
		tok.Kind = TString
		tok.Text = val
		tok.Raw = lx.src[start:lx.pos]
		return tok, err
	case c == '`':
		end := strings.IndexByte(lx.src[lx.pos+1:], '`')
		if end < 0 || strings.ContainsRune(lx.src[lx.pos+1:lx.pos+1+end], '\n') {
			return tok, &LexError{lx.line, "unclosed backtick hash"}
		}
		tok.Kind = THash
		tok.Text = lx.src[lx.pos+1 : lx.pos+1+end]
		lx.advance(end + 2)
		return tok, nil
	case c == '[':
		if lvl := lx.longBracket(lx.pos); lvl >= 0 {
			val, err := lx.readLong(lvl)
			tok.Kind = TString
			tok.Text = val
			tok.Raw = lx.src[start:lx.pos]
			return tok, err
		}
	}
	for _, op := range operators {
		if strings.HasPrefix(lx.src[lx.pos:], op) {
			tok.Kind = TOp
			tok.Text = op
			lx.advance(len(op))
			return tok, nil
		}
	}
	r, _ := utf8.DecodeRuneInString(lx.src[lx.pos:])
	return tok, &LexError{lx.line, fmt.Sprintf("unexpected character %q", r)}
}

func (lx *lexer) readNumber() {
	s := lx.src
	if s[lx.pos] == '0' && (lx.peekAt(1) == 'x' || lx.peekAt(1) == 'X') {
		lx.pos += 2
		for lx.pos < len(s) {
			c := s[lx.pos]
			if isHexDigit(c) || c == '.' {
				lx.pos++
			} else if (c == 'p' || c == 'P') && lx.pos+1 < len(s) {
				lx.pos++
				if s[lx.pos] == '+' || s[lx.pos] == '-' {
					lx.pos++
				}
			} else {
				break
			}
		}
	} else {
		for lx.pos < len(s) {
			c := s[lx.pos]
			if isDigit(c) {
				lx.pos++
			} else if c == '.' {
				// ".." ist Konkatenation, nicht Teil der Zahl
				if lx.peekAt(1) == '.' {
					break
				}
				lx.pos++
			} else if (c == 'e' || c == 'E') && lx.pos+1 < len(s) {
				lx.pos++
				if s[lx.pos] == '+' || s[lx.pos] == '-' {
					lx.pos++
				}
			} else {
				break
			}
		}
	}
	// Suffixe (LL, ULL, i) aus LuaJIT/Cfx tolerieren
	for lx.pos < len(s) && isNameStart(s[lx.pos]) {
		lx.pos++
	}
}

func (lx *lexer) readString(quote byte) (string, error) {
	startLine := lx.line
	lx.pos++ // öffnendes Anführungszeichen
	var sb strings.Builder
	s := lx.src
	for {
		if lx.pos >= len(s) {
			return sb.String(), &LexError{startLine, "unclosed string"}
		}
		c := s[lx.pos]
		if c == quote {
			lx.pos++
			return sb.String(), nil
		}
		if c == '\n' {
			return sb.String(), &LexError{startLine, "unclosed string"}
		}
		if c != '\\' {
			sb.WriteByte(c)
			lx.pos++
			continue
		}
		lx.pos++
		if lx.pos >= len(s) {
			return sb.String(), &LexError{startLine, "unclosed string"}
		}
		e := s[lx.pos]
		switch e {
		case 'n':
			sb.WriteByte('\n')
			lx.pos++
		case 't':
			sb.WriteByte('\t')
			lx.pos++
		case 'r':
			sb.WriteByte('\r')
			lx.pos++
		case 'a':
			sb.WriteByte(7)
			lx.pos++
		case 'b':
			sb.WriteByte(8)
			lx.pos++
		case 'f':
			sb.WriteByte(12)
			lx.pos++
		case 'v':
			sb.WriteByte(11)
			lx.pos++
		case '\\', '"', '\'':
			sb.WriteByte(e)
			lx.pos++
		case '\n':
			sb.WriteByte('\n')
			lx.advance(1)
		case '\r':
			sb.WriteByte('\n')
			lx.advance(1)
			if lx.pos < len(s) && s[lx.pos] == '\n' {
				lx.advance(1)
			}
		case 'x':
			if lx.pos+2 < len(s) && isHexDigit(s[lx.pos+1]) && isHexDigit(s[lx.pos+2]) {
				sb.WriteByte(hexVal(s[lx.pos+1])<<4 | hexVal(s[lx.pos+2]))
				lx.pos += 3
			} else {
				lx.pos++
			}
		case 'z':
			lx.pos++
			for lx.pos < len(s) && (s[lx.pos] == ' ' || s[lx.pos] == '\t' || s[lx.pos] == '\r' || s[lx.pos] == '\n') {
				lx.advance(1)
			}
		case 'u':
			lx.pos++
			if lx.pos < len(s) && s[lx.pos] == '{' {
				end := strings.IndexByte(s[lx.pos:], '}')
				if end > 0 {
					var r rune
					for _, h := range []byte(s[lx.pos+1 : lx.pos+end]) {
						if isHexDigit(h) {
							r = r<<4 | rune(hexVal(h))
						}
					}
					sb.WriteRune(r)
					lx.pos += end + 1
				}
			}
		default:
			if isDigit(e) {
				n := 0
				cnt := 0
				for cnt < 3 && lx.pos < len(s) && isDigit(s[lx.pos]) {
					n = n*10 + int(s[lx.pos]-'0')
					lx.pos++
					cnt++
				}
				sb.WriteByte(byte(n))
			} else {
				sb.WriteByte(e)
				lx.pos++
			}
		}
	}
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}
