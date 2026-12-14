package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"

	"latch/rules"
)

// contextKey bildet aus der Fundzeile und ihren Nachbarzeilen einen Schlüssel,
// der Leerraum ignoriert. Zu kurze Stellen bekommen keinen Schlüssel.
func contextKey(lines []string, line int) string {
	var sb strings.Builder
	for i := line - 2; i <= line; i++ {
		if i < 0 || i >= len(lines) {
			continue
		}
		l := lines[i]
		if len(l) > 4000 {
			l = l[:4000]
		}
		for _, f := range strings.Fields(l) {
			sb.WriteString(f)
		}
		sb.WriteByte('\n')
	}
	if sb.Len() < 40 {
		return ""
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:8])
}

// crossResource meldet verdächtige Stellen, die wortgleich in mehreren
// Ressourcen stehen. Das deutet darauf hin, dass sich etwas ausgebreitet hat.
func crossResource(cfg *config, results []fileResult) []Finding {
	rule := cfg.set.First("spread")
	if rule == nil {
		return nil
	}
	minRank := rules.SeverityRank(rule.String("min_severity", "medium"))
	type loc struct {
		f     Finding
		group string
	}
	byKey := map[string][]loc{}
	for _, fr := range results {
		for i, f := range fr.findings {
			key := fr.keys[i]
			if key == "" || rules.SeverityRank(f.Severity) < minRank {
				continue
			}
			group := f.Resource
			if group == "" {
				group = path.Dir(f.File)
			}
			byKey[f.RuleID+"|"+key] = append(byKey[f.RuleID+"|"+key], loc{f, group})
		}
	}
	var out []Finding
	seen := map[string]bool{}
	for _, locs := range byKey {
		groups := map[string]bool{}
		for _, l := range locs {
			groups[l.group] = true
		}
		if len(groups) < 2 {
			continue
		}
		for _, l := range locs {
			var others []string
			for g := range groups {
				if g != l.group {
					others = append(others, g)
				}
			}
			sort.Strings(others)
			shown := others
			more := ""
			if len(shown) > 5 {
				more = " and " + itoa(len(shown)-5) + " more"
				shown = shown[:5]
			}
			sev := rule.Severity
			if rules.SeverityRank(l.f.Severity) < rules.SeverityRank(sev) {
				sev = l.f.Severity
			}
			k := l.f.File + ":" + itoa(l.f.Line)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, Finding{
				File: l.f.File, Line: l.f.Line, RuleID: rule.ID, Severity: sev, Resource: l.f.Resource, Snippet: l.f.Snippet,
				Reason: "The same suspicious code (" + l.f.RuleID + ") also appears verbatim in: " + strings.Join(shown, ", ") + more + ".",
			})
		}
	}
	return out
}
