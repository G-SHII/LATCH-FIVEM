// Package engine enthält den Scanner: Dateien finden, analysieren, Funde
// einsammeln. Es wird nichts ausgeführt, nichts geschrieben und kein Netz benutzt.
package engine

import (
	"fmt"
	"sort"

	"latch/rules"
)

// Finding ist ein einzelner Fund.
type Finding struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	RuleID   string `json:"rule_id"`
	Severity string `json:"severity"`
	Reason   string `json:"reason"`
	Resource string `json:"resource,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

// FileInfo beschreibt eine gescannte Datei.
type FileInfo struct {
	Path     string `json:"path"`
	Resource string `json:"resource,omitempty"`
	Lang     string `json:"lang"`
	Side     string `json:"side,omitempty"` // server, client, shared, unlisted
	// Parse: "ast" (Syntaxbaum), "tokens" (Rückfall), "skipped" (nicht analysierbar)
	Parse      string `json:"parse"`
	ParseError string `json:"parse_error,omitempty"`
	// Escrow: Datei beginnt mit der FXAP-Kennung (Asset Escrow), Inhalt verschlüsselt.
	Escrow bool `json:"escrow,omitempty"`
}

// ResourceInfo beschreibt eine FiveM-Ressource.
type ResourceInfo struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Manifest string   `json:"manifest,omitempty"`
	Server   []string `json:"server_scripts,omitempty"`
	Client   []string `json:"client_scripts,omitempty"`
	Shared   []string `json:"shared_scripts,omitempty"`
	Files    int      `json:"files"`
}

// Unverifiable zählt je Ressource die Dateien, die der Scanner nicht prüfen kann.
// Das ist kein Fund: Es heißt nur, dass über diese Dateien keine Aussage möglich ist.
type Unverifiable struct {
	Resource string   `json:"resource"`
	Escrow   int      `json:"escrow_files"`
	Other    int      `json:"other_unreadable_files"`
	Files    []string `json:"files"`
}

// Stats sind die Zählwerte eines Laufs.
type Stats struct {
	Resources      int   `json:"resources"`
	Files          int   `json:"files"`
	LuaFiles       int   `json:"lua_files"`
	JSFiles        int   `json:"js_files"`
	LuaParsed      int   `json:"lua_parsed_ast"`
	LuaFallback    int   `json:"lua_token_fallback"`
	JSParsed       int   `json:"js_parsed_ast"`
	JSFallback     int   `json:"js_token_fallback"`
	Skipped        int   `json:"skipped"`
	Escrow         int   `json:"escrow_files"`
	Suppressed     int   `json:"suppressed_by_ignore"`
	DevFolderLow   int   `json:"low_in_dev_folders"`
	NotRunLowered  int   `json:"lowered_not_run_by_fivem"`
	DurationMillis int64 `json:"duration_ms"`
}

// Result ist das Ergebnis eines Scans.
type Result struct {
	Root      string         `json:"root"`
	Findings  []Finding      `json:"findings"`
	Resources []ResourceInfo `json:"resources"`
	Files     []FileInfo     `json:"files,omitempty"`
	// Unverifiable: Ressourcen mit Dateien, die statisch nicht prüfbar sind.
	Unverifiable []Unverifiable `json:"unverifiable"`
	Stats        Stats          `json:"stats"`
	// Verdicts: Einschätzung je Ressource mit hohen Funden, höchster Score zuerst.
	Verdicts []Verdict `json:"verdicts"`
}

// SortFindings sortiert nach Schweregrad (höchster zuerst), dann Datei und Zeile.
func SortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		ra, rb := rules.SeverityRank(a.Severity), rules.SeverityRank(b.Severity)
		if ra != rb {
			return ra > rb
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.RuleID < b.RuleID
	})
}

// MaxSeverity gibt den höchsten Rang der Funde zurück (0 = keine).
func MaxSeverity(fs []Finding) int {
	m := 0
	for _, f := range fs {
		if r := rules.SeverityRank(f.Severity); r > m {
			m = r
		}
	}
	return m
}

// hit ist ein Rohfund eines Detektors, noch ohne Dateibezug.
type hit struct {
	rule   *rules.Rule
	line   int
	sev    string // leer = Schweregrad der Regel
	reason string
	// refines: die Gruppenanalyse (mehrere Dateien) weiß hier mehr als die Einzeldatei,
	// z.B. eine ACE-Prüfung in einer anderen Datei. Ersetzt dann einen Einzeldatei-Fund
	// an derselben Stelle statt als Doppelung verworfen zu werden.
	refines bool
}

func newHit(r *rules.Rule, line int, sev string, format string, a ...any) hit {
	return hit{rule: r, line: line, sev: sev, reason: fmt.Sprintf(format, a...)}
}
