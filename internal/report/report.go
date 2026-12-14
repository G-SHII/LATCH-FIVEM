// Package report gibt Scan-Ergebnisse als Text, JSON oder HTML aus.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"latch/internal/engine"
)

// SeverityLabel ist die Bezeichnung eines Schweregrads in der Ausgabe.
func SeverityLabel(s string) string {
	switch s {
	case "critical":
		return "CRITICAL"
	case "high":
		return "HIGH"
	case "medium":
		return "MEDIUM"
	case "low":
		return "LOW"
	}
	return s
}

// JSON schreibt das Ergebnis als eingerücktes JSON.
func JSON(w io.Writer, res *engine.Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(res)
}

// Text schreibt eine lesbare Liste, schwerste Funde zuerst.
// VerdictLabel ist die Beschriftung einer Einschätzung.
func VerdictLabel(level string) string {
	switch level {
	case "confirmed":
		return "BACKDOOR"
	case "likely":
		return "LIKELY BACKDOOR"
	}
	return "SUSPICIOUS"
}

// StrongVerdicts liefert die Einschätzungen ab "likely".
func StrongVerdicts(vs []engine.Verdict) []engine.Verdict {
	var out []engine.Verdict
	for _, v := range vs {
		if v.Level != "suspicious" {
			out = append(out, v)
		}
	}
	return out
}

func signalTexts(v engine.Verdict) string {
	t := make([]string, len(v.Signals))
	for i, s := range v.Signals {
		t[i] = s.Text
	}
	return strings.Join(t, "; ")
}

func Text(w io.Writer, res *engine.Result) {
	for _, f := range res.Findings {
		fmt.Fprintf(w, "[%s] %s  %s:%d\n", SeverityLabel(f.Severity), f.RuleID, f.File, f.Line)
		fmt.Fprintf(w, "    %s\n", f.Reason)
		if f.Snippet != "" {
			fmt.Fprintf(w, "    > %s\n", f.Snippet)
		}
		fmt.Fprintln(w)
	}
	s := res.Stats
	resWord := "resources"
	if s.Resources == 1 {
		resWord = "resource"
	}
	fmt.Fprintf(w, "%d %s, %d files (%d Lua, %d JS) in %d ms.\n", s.Resources, resWord, s.Files, s.LuaFiles, s.JSFiles, s.DurationMillis)
	fmt.Fprintf(w, "Lua parser: %d of %d as syntax tree, %d via token-level fallback, %d not readable.\n",
		s.LuaParsed, s.LuaFiles, s.LuaFallback, s.Skipped)
	if s.JSFiles > 0 {
		fmt.Fprintf(w, "JS parser: %d of %d as syntax tree, %d via token-level fallback.\n", s.JSParsed, s.JSFiles, s.JSFallback)
	}
	counts := map[string]int{}
	for _, f := range res.Findings {
		counts[f.Severity]++
	}
	if len(res.Findings) == 0 {
		fmt.Fprintln(w, "No findings.")
	} else {
		fmt.Fprintf(w, "Findings: %d (critical %d, high %d, medium %d, low %d).\n",
			len(res.Findings), counts["critical"], counts["high"], counts["medium"], counts["low"])
	}
	if strong := StrongVerdicts(res.Verdicts); len(strong) > 0 {
		fmt.Fprintln(w, "Backdoor assessment (several independent signs together, score out of 100):")
		for _, v := range strong {
			fmt.Fprintf(w, "  %s %d  %s  (%s:%d)\n      %s.\n", VerdictLabel(v.Level), v.Score, v.Resource, v.File, v.Line, signalTexts(v))
		}
	}
	if len(res.Unverifiable) > 0 {
		fmt.Fprintln(w, "\nNOT VERIFIABLE (no finding, but no all-clear either):")
		for _, u := range res.Unverifiable {
			fmt.Fprintf(w, "  %-30s %d escrow-encrypted, %d otherwise not readable\n", u.Resource, u.Escrow, u.Other)
		}
		fmt.Fprintln(w, "Escrow files are encrypted. No static scanner can see what is inside them.")
	}
	if s.Suppressed > 0 {
		fmt.Fprintf(w, "Findings suppressed via the ignore file: %d.\n", s.Suppressed)
	}
	if s.NotRunLowered > 0 {
		fmt.Fprintf(w, "Findings lowered to low because FiveM does not run the file: %d.\n", s.NotRunLowered)
	}
	if s.DevFolderLow > 0 {
		fmt.Fprintf(w, "Low findings in development folders (.github, .vscode, .idea) not shown: %d.\n", s.DevFolderLow)
	}
}
