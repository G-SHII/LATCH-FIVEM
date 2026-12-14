// Package rules lädt die Regeldateien. Jede Regel ist eine JSON-Datei in
// diesem Ordner; die mitgelieferten Dateien werden in das Programm eingebettet.
// Mit --rules <ordner> lassen sich eigene Dateien dazuladen oder
// mitgelieferte (gleiche ID) ersetzen.
package rules

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed *.json
var builtin embed.FS

// Rule ist eine Regeldatei. Der Detektor (Go-Code) wird über "detector"
// gewählt; "params" liefert ihm Namenslisten und Schwellwerte.
type Rule struct {
	ID          string                     `json:"id"`
	Detector    string                     `json:"detector"`
	Severity    string                     `json:"severity"`
	Title       string                     `json:"title"`
	Description string                     `json:"description"`
	Languages   []string                   `json:"languages,omitempty"`
	Params      map[string]json.RawMessage `json:"params,omitempty"`
	Source      string                     `json:"-"`
}

var severities = map[string]int{"low": 1, "medium": 2, "high": 3, "critical": 4}

// SeverityRank gibt 1 (low) bis 4 (critical) zurück, 0 bei unbekannt.
func SeverityRank(s string) int { return severities[s] }

// Lower gibt den nächstniedrigeren Schweregrad zurück.
func Lower(s string) string {
	switch s {
	case "critical":
		return "high"
	case "high":
		return "medium"
	default:
		return "low"
	}
}

func (r *Rule) Strings(key string) []string {
	var out []string
	if raw, ok := r.Params[key]; ok {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (r *Rule) Int(key string, def int) int {
	if raw, ok := r.Params[key]; ok {
		var v float64
		if json.Unmarshal(raw, &v) == nil {
			return int(v)
		}
	}
	return def
}

func (r *Rule) Float(key string, def float64) float64 {
	if raw, ok := r.Params[key]; ok {
		var v float64
		if json.Unmarshal(raw, &v) == nil {
			return v
		}
	}
	return def
}

func (r *Rule) HasLang(lang string) bool {
	if len(r.Languages) == 0 {
		return true
	}
	for _, l := range r.Languages {
		if l == lang {
			return true
		}
	}
	return false
}

// Set ist die geladene Regelmenge.
type Set struct {
	Rules []*Rule
}

// First gibt die erste Regel für einen Detektor zurück (nil = Detektor aus).
func (s *Set) First(detector string) *Rule {
	for _, r := range s.Rules {
		if r.Detector == detector {
			return r
		}
	}
	return nil
}

func (s *Set) All(detector string) []*Rule {
	var out []*Rule
	for _, r := range s.Rules {
		if r.Detector == detector {
			out = append(out, r)
		}
	}
	return out
}

func (s *Set) ByID(id string) *Rule {
	for _, r := range s.Rules {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func parse(data []byte, source string) (*Rule, error) {
	var r Rule
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	if r.ID == "" || r.Detector == "" {
		return nil, fmt.Errorf("%s: id and detector are required", source)
	}
	if SeverityRank(r.Severity) == 0 {
		return nil, fmt.Errorf("%s: severity must be low, medium, high or critical", source)
	}
	r.Source = source
	return &r, nil
}

// Load lädt die eingebetteten Regeln und danach optional einen Ordner.
func Load(extraDir string) (*Set, error) {
	byID := map[string]*Rule{}
	entries, err := fs.ReadDir(builtin, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		data, err := builtin.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		r, err := parse(data, "embedded:"+e.Name())
		if err != nil {
			return nil, err
		}
		byID[r.ID] = r
	}
	if extraDir != "" {
		files, err := filepath.Glob(filepath.Join(extraDir, "*.json"))
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("no *.json rules in %s", extraDir)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			r, err := parse(data, f)
			if err != nil {
				return nil, err
			}
			byID[r.ID] = r
		}
	}
	set := &Set{}
	for _, r := range byID {
		set.Rules = append(set.Rules, r)
	}
	sort.Slice(set.Rules, func(i, j int) bool { return strings.Compare(set.Rules[i].ID, set.Rules[j].ID) < 0 })
	return set, nil
}

func (r *Rule) String(key, def string) string {
	if raw, ok := r.Params[key]; ok {
		var v string
		if json.Unmarshal(raw, &v) == nil && v != "" {
			return v
		}
	}
	return def
}
