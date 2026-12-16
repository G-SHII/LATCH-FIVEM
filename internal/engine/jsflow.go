package engine

import (
	"strings"

	"latch/rules"
)

// jsConfig sind die Listen aus den Regeldateien für die JS-Detektoren.
type jsConfig struct {
	loader        *rules.Rule
	sinkCalls     map[string]bool
	sinkMembers   map[string]bool // "runInThisContext" oder "vm.Script"
	sourceCalls   map[string]bool
	sourceMembers map[string]bool // "https.get"

	secret        *rules.Rule
	secretConvars map[string]bool
	secretFiles   []string

	exec        *rules.Rule
	execModules map[string]bool
	execMembers map[string]bool

	fsw        *rules.Rule
	fsModules  map[string]bool
	fsMembers  map[string]bool
	fswTargets []string
}

func newJSConfig(set *rules.Set) *jsConfig {
	c := &jsConfig{}
	if r := set.First("js-loader"); r != nil {
		c.loader = r
		c.sinkCalls = toSet(r.Strings("sink_calls"), false)
		c.sinkMembers = toSet(r.Strings("sink_members"), false)
		c.sourceCalls = toSet(r.Strings("source_calls"), false)
		c.sourceMembers = toSet(r.Strings("source_members"), false)
	}
	if r := set.First("secret-exfil"); r != nil && r.HasLang("js") {
		c.secret = r
		c.secretConvars = toSet(r.Strings("secret_convars"), true)
		for _, s := range r.Strings("secret_files") {
			c.secretFiles = append(c.secretFiles, strings.ToLower(s))
		}
		if c.sourceCalls == nil {
			c.sourceCalls = toSet(r.Strings("js_outgoing_calls"), false)
			c.sourceMembers = toSet(r.Strings("js_outgoing_members"), false)
		}
	}
	if r := set.First("exec-shell"); r != nil && r.HasLang("js") {
		c.exec = r
		c.execModules = toSet(r.Strings("js_modules"), false)
		c.execMembers = toSet(r.Strings("js_functions"), false)
	}
	if r := set.First("fs-write"); r != nil && r.HasLang("js") {
		c.fsw = r
		c.fsModules = toSet(r.Strings("js_modules"), false)
		c.fsMembers = toSet(r.Strings("js_write_functions"), false)
		for _, s := range r.Strings("sensitive_targets") {
			c.fswTargets = append(c.fswTargets, strings.ToLower(s))
		}
	}
	return c
}

var jsGlobalObjs = map[string]bool{"window": true, "global": true, "globalThis": true, "self": true}

type jsOrigin struct {
	line int
	name string
}

type jsAnalyzer struct {
	cfg       *jsConfig
	toks      []jsTok
	strConsts map[string]string
	funcs     map[string][]string // Funktionsname -> Parameter
}

const (
	jsMaxTokens   = 400_000
	jsMaxRHS      = 600
	jsMaxCallback = 8000
)

func (a *jsAnalyzer) at(i int) jsTok {
	if i >= 0 && i < len(a.toks) {
		return a.toks[i]
	}
	return jsTok{kind: jsPunct}
}

// isProp: Token i ist ein Eigenschaftsname (obj.name), kein eigener Bezeichner.
func (a *jsAnalyzer) isProp(i int) bool {
	p := a.at(i - 1)
	return p.punct(".") || p.punct("?.")
}

// sourceAt erkennt einen ausgehenden Request, der bei Token i beginnt.
func (a *jsAnalyzer) sourceAt(i int) (name string, paren int, ok bool) {
	t := a.toks[i]
	if t.kind != jsIdent {
		return
	}
	cfg := a.cfg
	if cfg.sourceCalls[t.text] && a.at(i+1).punct("(") {
		if a.isProp(i) && !jsGlobalObjs[a.at(i-2).text] {
			return
		}
		if a.at(i-1).is(jsIdent, "function") {
			return
		}
		// fetch(a, b) { ... } ist eine Methodendefinition (class { async fetch(k) {} }), kein Aufruf
		if end := jsMatch(a.toks, i+1); end > 0 && a.at(end+1).punct("{") {
			return
		}
		return t.text, i + 1, true
	}
	if a.at(i+1).punct(".") && a.at(i+2).kind == jsIdent && a.at(i+3).punct("(") && !a.isProp(i) {
		if full := t.text + "." + a.at(i+2).text; cfg.sourceMembers[full] {
			return full, i + 3, true
		}
	}
	return
}

// sinkAt erkennt einen Code-Ausführer (eval, Function, vm.*), der bei Token i beginnt.
func (a *jsAnalyzer) sinkAt(i int, aliases map[string]bool) (name string, paren int, obf bool, ok bool) {
	t := a.toks[i]
	cfg := a.cfg
	switch t.kind {
	case jsIdent:
		if a.at(i-1).is(jsIdent, "function") {
			return
		}
		if cfg.sinkCalls[t.text] && (!a.isProp(i) || jsGlobalObjs[a.at(i-2).text]) {
			if a.at(i + 1).punct("(") {
				return t.text, i + 1, false, true
			}
			if a.at(i+1).punct(")") && a.at(i+2).punct("(") { // (0, eval)(x)
				return t.text, i + 2, true, true
			}
		}
		if aliases[t.text] && !a.isProp(i) && a.at(i+1).punct("(") {
			return t.text + " (alias for eval/Function)", i + 1, true, true
		}
		if a.isProp(i) && a.at(i+1).punct("(") {
			if cfg.sinkMembers[t.text] {
				return t.text, i + 1, false, true
			}
			if full := a.at(i-2).text + "." + t.text; cfg.sinkMembers[full] {
				return full, i + 1, false, true
			}
		}
	case jsPunct:
		// obj["eval"](x) oder obj[k](x) mit k = "eval"
		if t.text == "[" && a.at(i+2).punct("]") && a.at(i+3).punct("(") && i > 0 &&
			(a.at(i-1).kind == jsIdent || a.at(i-1).punct(")") || a.at(i-1).punct("]")) {
			if s, ok := a.strValue(i + 1); ok && (cfg.sinkCalls[s] || cfg.sinkMembers[s]) {
				return s, i + 3, true, true
			}
		}
	}
	return
}

func (a *jsAnalyzer) strValue(i int) (string, bool) {
	t := a.at(i)
	if t.kind == jsStr {
		return t.text, true
	}
	if t.kind == jsIdent {
		s, ok := a.strConsts[t.text]
		return s, ok
	}
	return "", false
}

// params sammelt die Parameternamen aller Funktionsliterale im Bereich [from, to).
func (a *jsAnalyzer) params(from, to int) []string {
	var out []string
	if to-from > jsMaxCallback {
		to = from + jsMaxCallback
	}
	for i := from; i < to && i < len(a.toks); i++ {
		t := a.toks[i]
		if t.is(jsIdent, "function") {
			j := i + 1
			if a.at(j).kind == jsIdent {
				j++
			}
			if a.at(j).punct("(") {
				if c := jsMatch(a.toks, j); c > 0 {
					out = append(out, a.identsIn(j+1, c)...)
				}
			}
		} else if t.punct("=>") {
			if a.at(i-1).kind == jsIdent {
				out = append(out, a.at(i-1).text)
			} else if a.at(i - 1).punct(")") {
				// öffnende Klammer rückwärts suchen
				depth := 0
				for j := i - 1; j >= from-1 && j >= 0; j-- {
					if a.toks[j].punct(")") {
						depth++
					} else if a.toks[j].punct("(") {
						depth--
						if depth == 0 {
							out = append(out, a.identsIn(j+1, i-1)...)
							break
						}
					}
				}
			}
		}
	}
	return out
}

// identsIn gibt die Bezeichner einer Parameter- oder Destrukturierungsliste zurück.
func (a *jsAnalyzer) identsIn(from, to int) []string {
	var out []string
	skipDefault := 0
	for i := from; i < to && i < len(a.toks); i++ {
		t := a.toks[i]
		if t.kind == jsPunct {
			switch t.text {
			case "=":
				skipDefault = 1
			case ",":
				skipDefault = 0
			}
			continue
		}
		if t.kind == jsIdent && skipDefault == 0 && !a.at(i+1).punct(":") {
			out = append(out, t.text)
		}
	}
	return out
}

// lhsNames gibt die Namen links von einem Zuweisungsoperator an Position k zurück.
func (a *jsAnalyzer) lhsNames(k int) []string {
	p := a.at(k - 1)
	switch {
	case p.kind == jsIdent:
		return []string{p.text}
	case p.punct("}") || p.punct("]"):
		depth := 0
		for j := k - 1; j >= 0 && k-j < 200; j-- {
			t := a.toks[j]
			if t.punct("}") || t.punct("]") {
				depth++
			} else if t.punct("{") || t.punct("[") {
				depth--
				if depth == 0 {
					// nur Destrukturierung (const {a} = ...), kein Indexzugriff x[i] = ...
					if a.at(j-1).kind == jsIdent && !jsDeclKw[a.at(j-1).text] {
						if a.at(j-1).kind == jsIdent {
							return []string{a.at(j - 1).text}
						}
						return nil
					}
					return a.identsIn(j+1, k-1)
				}
			}
		}
	}
	return nil
}

var jsDeclKw = map[string]bool{"const": true, "let": true, "var": true}

// rhsEnd gibt das Ende des Ausdrucks zurück, der bei from beginnt.
func (a *jsAnalyzer) rhsEnd(from int) int {
	depth := 0
	limit := min(len(a.toks), from+jsMaxRHS)
	for i := from; i < limit; i++ {
		t := a.toks[i]
		if t.kind == jsPunct {
			switch t.text {
			case "(", "[", "{":
				depth++
				continue
			case ")", "]", "}":
				depth--
				if depth < 0 {
					return i
				}
				continue
			case ";":
				if depth == 0 {
					return i
				}
			case ",":
				if depth == 0 {
					return i
				}
			}
		}
		if depth == 0 && i > from && t.line > a.toks[i-1].line {
			prev := a.toks[i-1]
			prevEnds := prev.kind != jsPunct || prev.text == ")" || prev.text == "]" || prev.text == "}"
			if prevEnds && (t.kind == jsIdent || t.kind == jsStr || t.kind == jsNum) {
				return i
			}
		}
	}
	return limit
}

var jsMutators = map[string]bool{"push": true, "unshift": true, "add": true, "set": true, "append": true, "write": true, "splice": true}

type jsSeed func(i int) (name string, paren int, ok bool)

// taintRun verfolgt, welche Namen Daten aus einer Quelle (seed) tragen.
func (a *jsAnalyzer) taintRun(seed jsSeed) (map[string]jsOrigin, map[int]jsOrigin) {
	tainted := map[string]jsOrigin{}
	seeds := map[int]jsOrigin{} // Tokenindex -> Quelle
	n := len(a.toks)
	mark := func(names []string, o jsOrigin) bool {
		ch := false
		for _, nm := range names {
			if nm == "" || jsDeclKw[nm] || nm == "async" || nm == "await" || nm == "this" {
				continue
			}
			if _, ok := tainted[nm]; !ok {
				tainted[nm] = o
				ch = true
			}
		}
		return ch
	}
	// Kette .then(...).on(...) hinter einem Aufruf: Callback-Parameter markieren
	chain := func(closeIdx int, o jsOrigin) bool {
		ch := false
		c := closeIdx
		for hops := 0; hops < 8; hops++ {
			if !(a.at(c+1).punct(".") || a.at(c+1).punct("?.")) || a.at(c+2).kind != jsIdent || !a.at(c+3).punct("(") {
				break
			}
			end := jsMatch(a.toks, c+3)
			if end < 0 {
				break
			}
			if mark(a.params(c+4, end), o) {
				ch = true
			}
			// .then(handle): benannte Funktion aus dieser Datei als Callback
			for k := c + 4; k < end && k < c+40; k++ {
				if ps, ok := a.funcs[a.toks[k].text]; ok && a.toks[k].kind == jsIdent && !a.isProp(k) && !a.at(k+1).punct("(") {
					if mark(ps, o) {
						ch = true
					}
				}
			}
			c = end
		}
		return ch
	}
	for i := 0; i < n; i++ {
		if name, paren, ok := seed(i); ok {
			seeds[i] = jsOrigin{a.toks[i].line, name}
		} else {
			_ = paren
		}
	}
	rangeOrigin := func(from, to int) (jsOrigin, bool) {
		for i := from; i < to && i < n; i++ {
			if o, ok := seeds[i]; ok {
				return o, true
			}
			t := a.toks[i]
			if t.kind == jsIdent && !a.isProp(i) {
				if o, ok := tainted[t.text]; ok && !a.at(i+1).punct(":") {
					return o, true
				}
			}
		}
		return jsOrigin{}, false
	}
	for iter := 0; iter < 10; iter++ {
		changed := false
		for i := 0; i < n; i++ {
			t := a.toks[i]
			// 1. Quelle: Callback-Parameter und Kette
			if o, ok := seeds[i]; ok {
				_, paren, _ := seed(i)
				if end := jsMatch(a.toks, paren); end > 0 {
					if mark(a.params(paren+1, end), o) {
						changed = true
					}
					if chain(end, o) {
						changed = true
					}
				}
			}
			// 2. Zuweisung: rechte Seite trägt Daten -> linke Seite auch
			if t.kind == jsPunct && (t.text == "=" || t.text == "+=") || t.is(jsIdent, "of") {
				end := a.rhsEnd(i + 1)
				if o, ok := rangeOrigin(i+1, end); ok {
					if mark(a.lhsNames(i), o) {
						changed = true
					}
				}
			}
			if t.kind != jsIdent || a.isProp(i) {
				continue
			}
			// 2b. Sammelobjekt: parts.push(chunk) markiert parts
			if a.at(i+1).punct(".") && jsMutators[a.at(i+2).text] && a.at(i+3).punct("(") {
				if end := jsMatch(a.toks, i+3); end > 0 && end-i < jsMaxRHS {
					if o, ok := rangeOrigin(i+4, end); ok {
						if mark([]string{t.text}, o) {
							changed = true
						}
					}
				}
			}
			// 3. Methodenkette auf markiertem Objekt: res.on('data', chunk => ...)
			if o, ok := tainted[t.text]; ok {
				c := i
				if a.at(i + 1).punct("(") { // markierter Name wird selbst aufgerufen
					if end := jsMatch(a.toks, i+1); end > 0 {
						c = end
					}
				}
				if chain(c, o) {
					changed = true
				}
			}
			// 4. Aufruf einer Funktion aus dieser Datei mit markiertem Argument
			if ps, ok := a.funcs[t.text]; ok && a.at(i+1).punct("(") && !a.at(i-1).is(jsIdent, "function") {
				if end := jsMatch(a.toks, i+1); end > 0 && end-i < jsMaxRHS {
					if o, ok := rangeOrigin(i+2, end); ok {
						if mark(ps, o) {
							changed = true
						}
					}
				}
			}
		}
		if !changed {
			break
		}
	}
	return tainted, seeds
}

// analyzeJS wertet eine JavaScript-Datei auf Token-Ebene aus.
func analyzeJS(raw []jsTok, cfg *jsConfig, resource string, minified bool) []hit {
	toks := jsFold(raw)
	if len(toks) == 0 {
		return nil
	}
	a := &jsAnalyzer{cfg: cfg, toks: toks, strConsts: map[string]string{}, funcs: map[string][]string{}}
	n := len(toks)

	// einfache String-Konstanten und Funktionsdeklarationen einsammeln
	aliases := map[string]bool{}
	for i := 0; i < n; i++ {
		t := toks[i]
		if t.kind == jsIdent && a.at(i+1).punct("=") && !a.isProp(i) {
			v := a.at(i + 2)
			after := a.at(i + 3)
			simpleEnd := after.punct(";") || after.punct(",") || after.line > v.line || i+3 >= n
			if v.kind == jsStr && simpleEnd {
				if _, dup := a.strConsts[t.text]; !dup {
					a.strConsts[t.text] = v.text
				}
			}
			// Alias: const e = eval / const F = Function / const e = global["eval"]
			if v.kind == jsIdent && cfg.sinkCalls[v.text] && !after.punct("(") && !after.punct(".") {
				aliases[t.text] = true
			}
			if v.kind == jsIdent && a.at(i+3).punct("[") && a.at(i+5).punct("]") && !a.at(i+6).punct("(") {
				if s, ok := a.strValue(i + 4); ok && cfg.sinkCalls[s] {
					aliases[t.text] = true
				}
			}
			// f = function(a, b) / f = (a, b) => / f = a =>
			j := i + 2
			if a.at(j).is(jsIdent, "async") {
				j++
			}
			if a.at(j).is(jsIdent, "function") {
				k := j + 1
				if a.at(k).kind == jsIdent {
					k++
				}
				if c := jsMatch(toks, k); a.at(k).punct("(") && c > 0 {
					a.funcs[t.text] = a.identsIn(k+1, c)
				}
			} else if a.at(j).punct("(") {
				if c := jsMatch(toks, j); c > 0 && a.at(c+1).punct("=>") {
					a.funcs[t.text] = a.identsIn(j+1, c)
				}
			} else if a.at(j).kind == jsIdent && a.at(j+1).punct("=>") {
				a.funcs[t.text] = []string{a.at(j).text}
			}
		}
		if t.is(jsIdent, "function") && a.at(i+1).kind == jsIdent && a.at(i+2).punct("(") {
			if c := jsMatch(toks, i+2); c > 0 {
				a.funcs[a.at(i+1).text] = a.identsIn(i+3, c)
			}
		}
	}

	var hits []hit
	seen := map[string]bool{}
	add := func(h hit) {
		key := h.rule.ID + ":" + itoa(h.line)
		if !seen[key] {
			seen[key] = true
			hits = append(hits, h)
		}
	}
	flowOK := n <= jsMaxTokens
	// Gebündelte Bibliotheken (esbuild, webpack, parcel): viele Module teilen sich eine Datei
	// und dieselben Variablennamen. Die namensbasierte Verfolgung verbindet dort Dinge, die
	// nichts miteinander zu tun haben.
	bundled := jsIsBundle(toks)

	// --- Nachlader: Netzantwort in eval/Function/vm ---
	var firstSource jsOrigin
	for i := 0; i < n; i++ {
		if name, _, ok := a.sourceAt(i); ok {
			firstSource = jsOrigin{toks[i].line, name}
			break
		}
	}
	if cfg.loader != nil && flowOK && firstSource.line != 0 {
		tainted, seeds := a.taintRun(a.sourceAt)
		for i := 0; i < n; i++ {
			name, paren, obf, ok := a.sinkAt(i, aliases)
			if !ok {
				continue
			}
			end := jsMatch(toks, paren)
			if end < 0 {
				continue
			}
			var org jsOrigin
			found := false
			for j := paren + 1; j < end; j++ {
				if o, ok := seeds[j]; ok {
					org, found = o, true
					break
				}
				if toks[j].kind == jsIdent && !a.isProp(j) && !a.at(j+1).punct(":") {
					if o, ok := tainted[toks[j].text]; ok {
						org, found = o, true
						break
					}
				}
			}
			if !found {
				continue
			}
			sev, note := "", ""
			if obf {
				note = " The call is obfuscated (alias, index access or assembled name)."
			}
			if minified {
				sev = rules.Lower(cfg.loader.Severity)
				note += " The file is minified, so the mapping of names is less reliable."
			}
			add(newHit(cfg.loader, toks[i].line, sev,
				"The network response from %s (line %d) is passed to %s and executed as code.%s", org.name, org.line, name, note))
		}
	}

	// --- Server-Geheimnisse zusammen mit ausgehendem Request ---
	if cfg.secret != nil {
		secretSeed := func(i int) (string, int, bool) {
			t := toks[i]
			if t.kind != jsIdent || !a.at(i+1).punct("(") {
				return "", 0, false
			}
			arg, isStr := a.strValue(i + 2)
			if !isStr {
				return "", 0, false
			}
			la := strings.ToLower(arg)
			if t.text == "GetConvar" && cfg.secretConvars[la] {
				return arg, i + 1, true
			}
			if t.text == "readFileSync" || t.text == "readFile" || t.text == "LoadResourceFile" {
				for k := i + 2; k < i+6; k++ {
					if s, ok := a.strValue(k); ok {
						for _, sf := range cfg.secretFiles {
							if strings.Contains(strings.ToLower(s), sf) {
								return sf, i + 1, true
							}
						}
					}
				}
			}
			return "", 0, false
		}
		var firstSecret jsOrigin
		for i := 0; i < n; i++ {
			if name, _, ok := secretSeed(i); ok {
				firstSecret = jsOrigin{toks[i].line, name}
				break
			}
		}
		if firstSecret.line != 0 && firstSource.line != 0 {
			flow := false
			if flowOK && !bundled {
				tainted, seeds := a.taintRun(secretSeed)
				for i := 0; i < n; i++ {
					name, paren, ok := a.sourceAt(i)
					if !ok {
						continue
					}
					end := jsMatch(toks, paren)
					for j := paren + 1; j < end; j++ {
						o, isSeed := seeds[j]
						if !isSeed && toks[j].kind == jsIdent && !a.isProp(j) {
							o, isSeed = tainted[toks[j].text]
						}
						if isSeed {
							flow = true
							add(newHit(cfg.secret, toks[i].line, "",
								"The server secret %s (line %d) is sent out via %s.", o.name, o.line, name))
							break
						}
					}
				}
			}
			if !flow {
				note := ""
				if bundled {
					note = " The file bundles several libraries, so Latch cannot tell whether the two are connected."
				}
				add(newHit(cfg.secret, firstSecret.line, rules.Lower(cfg.secret.Severity),
					"The file reads the server secret %s and sends an outbound request in line %d via %s.%s",
					firstSecret.name, firstSource.line, firstSource.name, note))
			}
		}
	}

	// --- Shell: child_process ---
	if cfg.exec != nil {
		objs, bare, modLine := a.boundNames(cfg.execModules)
		if modLine != 0 {
			count := 0
			for i := 0; i < n; i++ {
				t := toks[i]
				if t.kind != jsIdent || !a.at(i+1).punct("(") {
					continue
				}
				isCall := false
				if a.isProp(i) && cfg.execMembers[t.text] {
					prev := a.at(i - 2)
					isCall = objs[prev.text] || prev.punct(")") && a.at(i-3).kind == jsStr && cfg.execModules[a.at(i-3).text]
				} else if !a.isProp(i) && bare[t.text] && cfg.execMembers[t.text] {
					isCall = true
				}
				if isCall {
					count++
					add(newHit(cfg.exec, t.line, "", "%s from child_process runs a command on the server's operating system.", t.text))
				}
			}
			if count == 0 {
				add(newHit(cfg.exec, modLine, rules.Lower(cfg.exec.Severity), "The file loads child_process, which can run commands on the server's operating system."))
			}
		}
	}

	// --- Dateisystem: Schreiben in fremde Ressourcen ---
	if cfg.fsw != nil {
		objs, bare, modLine := a.boundNames(cfg.fsModules)
		for i := 0; i < n; i++ {
			t := toks[i]
			if t.kind != jsIdent || !a.at(i+1).punct("(") {
				continue
			}
			end := jsMatch(toks, i+1)
			if end < 0 {
				continue
			}
			if t.text == "SaveResourceFile" && !a.isProp(i) {
				if a.at(i+2).is(jsIdent, "GetCurrentResourceName") {
					continue
				}
				if s, ok := a.strValue(i + 2); ok && strings.EqualFold(s, resource) {
					continue
				}
				sev := rules.Lower(cfg.fsw.Severity)
				if a.sensitiveIn(i+2, end) {
					sev = ""
				}
				add(newHit(cfg.fsw, t.line, sev, "SaveResourceFile does not write to its own resource."))
				continue
			}
			if modLine == 0 || !cfg.fsMembers[t.text] {
				continue
			}
			isCall := false
			if a.isProp(i) {
				prev := a.at(i - 2)
				isCall = objs[prev.text] || (prev.is(jsIdent, "promises") && objs[a.at(i-4).text])
			} else {
				isCall = bare[t.text]
			}
			if !isCall {
				continue
			}
			if a.sensitiveIn(i+2, end) {
				add(newHit(cfg.fsw, t.line, "", "%s writes to script or configuration files of the server or to the folder of another resource.", t.text))
			} else {
				add(newHit(cfg.fsw, t.line, "low", "%s modifies files on the server.", t.text))
			}
		}
	}
	return hits
}

// sensitiveIn prüft, ob im Bereich ein heikles Ziel steht (Skriptdatei, server.cfg, fremder Ressourcenpfad).
func (a *jsAnalyzer) sensitiveIn(from, to int) bool {
	for i := from; i < to && i < len(a.toks); i++ {
		t := a.toks[i]
		if t.is(jsIdent, "GetResourcePath") {
			return true
		}
		if s, ok := a.strValue(i); ok && (t.kind == jsStr || !a.isProp(i)) {
			ls := strings.ToLower(s)
			for _, tg := range a.cfg.fswTargets {
				if strings.Contains(ls, tg) {
					return true
				}
			}
		}
	}
	return false
}

// boundNames findet, unter welchen Namen ein Modul eingebunden ist:
// const cp = require("m") -> objs; const {exec} = require("m") / import {exec} from "m" -> bare.
func (a *jsAnalyzer) boundNames(modules map[string]bool) (objs, bare map[string]bool, line int) {
	objs, bare = map[string]bool{}, map[string]bool{}
	for i, t := range a.toks {
		if t.kind != jsStr || !modules[t.text] {
			continue
		}
		isReq := a.at(i-1).punct("(") && (a.at(i-2).is(jsIdent, "require") || a.at(i-2).is(jsIdent, "import"))
		isFrom := a.at(i-1).is(jsIdent, "from")
		if !isReq && !isFrom {
			continue
		}
		if line == 0 {
			line = t.line
		}
		if isReq {
			for k := i - 3; k >= 0 && i-k < 6; k-- {
				if a.toks[k].punct("=") {
					p := a.at(k - 1)
					if p.kind == jsIdent {
						objs[p.text] = true
					} else if p.punct("}") {
						for _, nm := range a.lhsNames(k) {
							bare[nm] = true
						}
					}
					break
				}
			}
			continue
		}
		// import a, * as b, { c, d as e } from "m"
		inBraces := false
		for k := i - 2; k >= 0 && i-k < 60; k-- {
			x := a.toks[k]
			if x.is(jsIdent, "import") {
				break
			}
			switch {
			case x.punct("}"):
				inBraces = true
			case x.punct("{"):
				inBraces = false
			case x.kind == jsIdent && x.text != "as":
				if inBraces {
					bare[x.text] = true
				} else {
					objs[x.text] = true
				}
			}
		}
	}
	return
}

// jsIsBundle erkennt Dateien, die ein Bundler aus vielen Modulen zusammengesetzt hat.
func jsIsBundle(toks []jsTok) bool {
	for _, t := range toks {
		if t.kind != jsIdent {
			continue
		}
		switch t.text {
		case "__webpack_require__", "__commonJS", "__toESM", "parcelRequire", "__webpack_modules__":
			return true
		}
	}
	return false
}
