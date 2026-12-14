package engine

import (
	"regexp"
	"strings"

	"latch/rules"
)

// strLit ist ein String-Literal aus dem Quelltext.
type strLit struct {
	value string
	raw   string
	line  int
}

type textConfig struct {
	entropy       *rules.Rule
	entMinLen     int
	entMin        float64
	escRatio      float64
	escMinLen     int
	hexMinLen     int
	entSkipPrefix []string

	longline *rules.Rule
	longLua  int
	longJS   int

	hidden     *rules.Rule
	hiddenRun  int
	hiddenLead int
	regexRules []regexRule
}

type regexRule struct {
	rule *rules.Rule
	res  []*regexp.Regexp
}

func newTextConfig(set *rules.Set) *textConfig {
	c := &textConfig{}
	if r := set.First("obf-entropy"); r != nil {
		c.entropy = r
		c.entMinLen = r.Int("min_length", 200)
		c.entMin = r.Float("min_entropy", 5.3)
		c.escRatio = r.Float("escape_ratio", 0.5)
		c.escMinLen = r.Int("escape_min_length", 120)
		c.hexMinLen = r.Int("hex_min_length", 256)
		c.entSkipPrefix = r.Strings("skip_prefixes")
	}
	if r := set.First("obf-longline"); r != nil {
		c.longline = r
		c.longLua = r.Int("lua_min_length", 1500)
		c.longJS = r.Int("js_min_length", 20000)
	}
	if r := set.First("obf-hidden"); r != nil {
		c.hidden = r
		c.hiddenRun = r.Int("min_run", 80)
		c.hiddenLead = r.Int("min_leading_run", 200)
	}
	for _, r := range set.All("regex") {
		rr := regexRule{rule: r}
		for _, p := range r.Strings("patterns") {
			if re, err := regexp.Compile(p); err == nil {
				rr.res = append(rr.res, re)
			}
		}
		if len(rr.res) > 0 {
			c.regexRules = append(c.regexRules, rr)
		}
	}
	return c
}

// countEscapes zählt \xNN-, \NNN- und \uNNNN-Escapes im Rohtext eines Strings.
func countEscapes(raw string) (count, bytes int) {
	for i := 0; i+1 < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		j := i + 1
		switch {
		case raw[j] == 'x' && j+2 < len(raw):
			count++
			bytes += 4
			i += 3
		case raw[j] == 'u':
			count++
			bytes += 6
			i += 5
		case raw[j] >= '0' && raw[j] <= '9':
			k := j
			for k < len(raw) && k-j < 3 && raw[k] >= '0' && raw[k] <= '9' {
				k++
			}
			count++
			bytes += k - i
			i = k - 1
		default:
			i++
		}
	}
	return
}

// textHits sind die Detektoren, die auf Rohtext und String-Literalen arbeiten.
func textHits(src, lang string, lines []string, strs []strLit, c *textConfig) []hit {
	var hits []hit

	// Verschleierung: Datenblobs
	if c.entropy != nil && c.entropy.HasLang(lang) {
		n := 0
		seenLine := map[int]bool{}
	strLoop:
		for _, s := range strs {
			if n >= 5 {
				break
			}
			if seenLine[s.line] {
				continue
			}
			for _, p := range c.entSkipPrefix {
				if strings.HasPrefix(s.value, p) {
					continue strLoop
				}
			}
			reason := ""
			if len(s.raw) >= c.escMinLen {
				if cnt, b := countEscapes(s.raw); cnt >= 20 && float64(b) >= c.escRatio*float64(len(s.raw)) {
					reason = "consists almost entirely of character escapes (" + itoa(cnt) + " of them); obfuscators hide names and code this way"
				}
			}
			if reason == "" && len(s.value) >= c.hexMinLen && isHexString(s.value) {
				reason = "is a hex block of " + itoa(len(s.value)) + " characters"
			}
			if reason == "" && len(s.value) >= c.entMinLen && !strings.ContainsAny(s.value, " \n") {
				if e := entropy(s.value); e >= c.entMin {
					reason = "is a dense data block of " + itoa(len(s.value)) + " characters (entropy " + fmtNum(float64(int(e*100))/100) + " bits per character)"
				}
			}
			if reason != "" {
				n++
				seenLine[s.line] = true
				hits = append(hits, newHit(c.entropy, s.line, "", "A string %s.", reason))
			}
		}
	}

	// Verschleierung: sehr lange Zeilen (ein Fund je Datei, längste Zeile)
	if c.longline != nil && c.longline.HasLang(lang) {
		limit, sev := c.longLua, ""
		if lang == "js" {
			limit, sev = c.longJS, "low"
		}
		best, bestLen := 0, 0
		for i, l := range lines {
			if len(l) > bestLen {
				best, bestLen = i+1, len(l)
			}
		}
		if limit > 0 && bestLen >= limit {
			if lang == "lua" && dataLine(lines[best-1]) {
				hits = append(hits, newHit(c.longline, best, "low", "The line is %d characters long, but almost all of it is plain data in string literals (an embedded image or JSON), not code.", bestLen))
			} else {
				hits = append(hits, newHit(c.longline, best, sev, "The line is %d characters long; this is what minified or obfuscated code looks like.", bestLen))
			}
		}
	}

	// Verschleierung: Code hinter langen Leerzeichen-Läufen
	if c.hidden != nil && c.hidden.HasLang(lang) {
		n := 0
		for i, l := range lines {
			if n >= 5 {
				break
			}
			if len(l) < c.hiddenRun {
				continue
			}
			if col, run := hiddenCode(l, lang, c.hiddenRun, c.hiddenLead); run > 0 {
				n++
				hits = append(hits, newHit(c.hidden, i+1, "", "After %d whitespace characters, more code starts at column %d that is not visible in an editor without scrolling.", run, col))
			}
		}
	}

	// frei definierbare Muster
	for _, rr := range c.regexRules {
		if !rr.rule.HasLang(lang) {
			continue
		}
		n := 0
		for i, l := range lines {
			if n >= 5 {
				break
			}
			if len(l) > 20000 {
				l = l[:20000]
			}
			for _, re := range rr.res {
				if m := re.FindString(l); m != "" {
					n++
					hits = append(hits, newHit(rr.rule, i+1, "", "The line contains the pattern %q (%s).", clip(m, 60), rr.rule.Title))
					break
				}
			}
		}
	}
	return hits
}

// hiddenCode sucht in einer Zeile einen Lauf aus Leerzeichen/Tabs, hinter dem noch Code steht.
func hiddenCode(l, lang string, minRun, minLead int) (col, run int) {
	l = strings.TrimRight(l, "\r")
	i := 0
	sawCode := false
	for i < len(l) {
		if l[i] != ' ' && l[i] != '\t' {
			sawCode = true
			i++
			continue
		}
		start := i
		for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
			i++
		}
		length := i - start
		need := minRun
		if !sawCode {
			need = minLead
		}
		if length < need || i >= len(l) {
			continue
		}
		rest := l[i:]
		// ausgerichtete Kommentare sind harmlos
		if strings.HasPrefix(rest, "--") || strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "*") {
			continue
		}
		return i + 1, length
	}
	return 0, 0
}

// dataLine meldet, ob eine lange Lua-Zeile fast nur aus String-Literalen mit Daten besteht:
// mindestens 90 % der Zeichen stehen in Anführungszeichen, es gibt keine Escape-Folgen
// (\x.., \ddd, \u{..}, damit verpackter Code nicht durchrutscht) und die Strings sehen
// nach eingebettetem Bild oder JSON aus. Lange Strings mit [[ ]] zählen nicht.
func dataLine(l string) bool {
	in := byte(0)
	quoted := 0
	for i := 0; i < len(l); i++ {
		ch := l[i]
		if in != 0 {
			if ch == '\\' {
				return false
			}
			if ch == in {
				in = 0
				continue
			}
			quoted++
			continue
		}
		if ch == '"' || ch == '\'' {
			in = ch
		}
	}
	if quoted*10 < len(l)*9 {
		return false
	}
	return strings.Contains(l, "data:image/") || strings.Contains(l, "data:font/") ||
		strings.Contains(l, `'{"`) || strings.Contains(l, `'[{"`)
}
