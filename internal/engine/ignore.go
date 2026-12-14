package engine

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// IgnoreFileName ist der Name der Ignore-Datei, die im Scan-Ordner automatisch geladen wird.
const IgnoreFileName = ".latchignore"

// IgnoreList unterdrückt bestätigte Fehlalarme.
//
// Format, eine Regel je Zeile:
//
//	<REGEL-ID oder *>  <pfad-glob>[:<zeile>]   # Begründung
//
// Der Pfad ist relativ zum Scan-Ordner, mit / getrennt; * steht für einen
// Namensteil, ** für beliebig viele Ordner.
type IgnoreList struct {
	entries []*ignoreEntry
}

type ignoreEntry struct {
	rule    string
	pattern string
	line    int
	srcLine int
	used    int
}

// LoadIgnore liest eine Ignore-Datei.
func LoadIgnore(path string) (*IgnoreList, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	l := &IgnoreList{}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "\xEF\xBB\xBF"))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("%s:%d: expected \"<RULE-ID|*> <path-glob>[:line]\"", path, n)
		}
		e := &ignoreEntry{rule: fields[0], pattern: strings.Join(fields[1:], " "), srcLine: n}
		if i := strings.LastIndex(e.pattern, ":"); i > 0 {
			if ln, err := strconv.Atoi(e.pattern[i+1:]); err == nil {
				e.line = ln
				e.pattern = e.pattern[:i]
			}
		}
		e.pattern = strings.ReplaceAll(e.pattern, "\\", "/")
		l.entries = append(l.entries, e)
	}
	return l, sc.Err()
}

// Match meldet, ob ein Fund unterdrückt wird.
func (l *IgnoreList) Match(f Finding) bool {
	if l == nil {
		return false
	}
	for _, e := range l.entries {
		if e.rule != "*" && e.rule != f.RuleID {
			continue
		}
		if e.line != 0 && e.line != f.Line {
			continue
		}
		if globMatch(e.pattern, f.File) {
			e.used++
			return true
		}
	}
	return false
}

// Unused gibt Einträge zurück, die auf keinen Fund gepasst haben (veraltet).
func (l *IgnoreList) Unused() []string {
	if l == nil {
		return nil
	}
	var out []string
	for _, e := range l.entries {
		if e.used == 0 {
			out = append(out, fmt.Sprintf("line %d: %s %s", e.srcLine, e.rule, e.pattern))
		}
	}
	return out
}
