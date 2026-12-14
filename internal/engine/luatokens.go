package engine

import (
	"strings"

	"latch/internal/lua"
	"latch/rules"
)

// analyzeLuaTokens ist der Rückfall, wenn der Parser eine Datei nicht schafft.
// Ohne Syntaxbaum gibt es keinen Datenfluss, nur gemeinsames Auftreten:
// HTTP-Quelle und load-Senke in derselben Datei. Darum ein Schweregrad tiefer.
func analyzeLuaTokens(toks []lua.Token, cfg *luaConfig) []hit {
	var hits []hit
	httpLine, httpName := 0, ""
	sinkLine, sinkName, sinkHow := 0, "", ""
	secretLine, secretName := 0, ""
	seenExec := map[int]bool{}

	// resolve gibt alle Lesarten eines String-Tokens zurück.
	resolve := func(s string) []string {
		out := []string{s, reverseString(s)}
		return append(out, decodeCandidates(s)...)
	}

	for i, t := range toks {
		switch t.Kind {
		case lua.TName:
			full := t.Text
			// a.b zusammensetzen (os.execute, io.popen)
			if i+2 < len(toks) && toks[i+1].Kind == lua.TOp && toks[i+1].Text == "." && toks[i+2].Kind == lua.TName {
				full = t.Text + "." + toks[i+2].Text
			}
			if cfg.isHTTP(t.Text) && httpLine == 0 {
				httpLine, httpName = t.Line, t.Text
			}
			if cfg.sinks[t.Text] && sinkLine == 0 {
				// als Aufruf oder als Wert (Alias) benutzt, nicht als Feldname
				prevDot := i > 0 && toks[i-1].Kind == lua.TOp && (toks[i-1].Text == "." || toks[i-1].Text == ":")
				if !prevDot {
					sinkLine, sinkName, sinkHow = t.Line, t.Text, "directly"
				}
			}
			if cfg.exec != nil && cfg.execFns[full] && !seenExec[t.Line] {
				seenExec[t.Line] = true
				hits = append(hits, newHit(cfg.exec, t.Line, "", "%s runs a command on the server's operating system (token-level finding).", full))
			}
		case lua.TString:
			if len(t.Text) > 256 {
				continue
			}
			for _, s := range resolve(t.Text) {
				if cfg.sinks[s] && sinkLine == 0 {
					sinkLine, sinkName, sinkHow = t.Line, s, "as an obfuscated string"
				}
				if cfg.isHTTP(s) && httpLine == 0 {
					httpLine, httpName = t.Line, s
				}
			}
			if cfg.secret != nil && secretLine == 0 {
				lt := strings.ToLower(t.Text)
				if cfg.secretConvars[lt] {
					secretLine, secretName = t.Line, t.Text
				}
				for _, sf := range cfg.secretFiles {
					if strings.Contains(lt, sf) {
						secretLine, secretName = t.Line, sf
					}
				}
			}
		}
	}
	if cfg.loader != nil && httpLine != 0 && sinkLine != 0 {
		hits = append(hits, newHit(cfg.loader, sinkLine, rules.Lower(cfg.loader.Severity),
			"The file calls %s (line %d) and uses %s %s; the parser could not process the file, so this is only a token-level finding without data flow.",
			httpName, httpLine, sinkName, sinkHow))
	}
	if cfg.secret != nil && httpLine != 0 && secretLine != 0 {
		hits = append(hits, newHit(cfg.secret, secretLine, rules.Lower(cfg.secret.Severity),
			"The file reads the server secret %s and calls %s in line %d (token-level finding).", secretName, httpName, httpLine))
	}
	return hits
}
