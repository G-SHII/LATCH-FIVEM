package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"latch/rules"
)

type corpusEntry struct {
	Path           string   `json:"path"`
	Expect         []string `json:"expect"`
	KnownFP        []string `json:"known_false_positives,omitempty"`
	ParserFallback bool     `json:"parser_fallback,omitempty"`
	Note           string   `json:"note,omitempty"`
}

type corpusManifest struct {
	Files []corpusEntry `json:"files"`
}

const (
	corpusDir        = "../../testdata/corpus"
	corpusManifestF  = "../../testdata/manifest.json"
	externalDir      = "../../testdata/external"
	externalManifest = "../../testdata/external-manifest.json"
)

func loadCorpus(t *testing.T, corpusDir, manifestFile string) (corpusManifest, *Result) {
	t.Helper()
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var m corpusManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", manifestFile, err)
	}
	set, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Scan(corpusDir, Options{Rules: set, KeepFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	return m, res
}

// TestCorpus prüft jede Korpus-Datei gegen die Erwartung im Manifest und
// gibt Treffer, Verpasste und Fehlalarme je Regel aus.
func TestCorpus(t *testing.T) { checkCorpus(t, "Korpus", corpusDir, corpusManifestF) }

// TestCorpusExternal prüft die nachgeholten GPL-Dateien (qb-core, esx_core).
// Sie liegen nicht im Repo; ohne sie wird der Test übersprungen.
// Holen mit: sh scripts/fetch-testdata.sh
func TestCorpusExternal(t *testing.T) {
	if _, err := os.Stat(externalDir); err != nil {
		t.Skip("testdata/external is missing, fetch it with: sh scripts/fetch-testdata.sh")
	}
	checkCorpus(t, "External files", externalDir, externalManifest)
}

func checkCorpus(t *testing.T, title, corpusDir, manifestFile string) {
	t.Helper()
	m, res := loadCorpus(t, corpusDir, manifestFile)

	found := map[string]map[string]bool{} // Datei -> Regel-IDs
	for _, f := range res.Findings {
		if found[f.File] == nil {
			found[f.File] = map[string]bool{}
		}
		found[f.File][f.RuleID] = true
	}

	inManifest := map[string]bool{}
	for _, e := range m.Files {
		inManifest[e.Path] = true
		if _, err := os.Stat(filepath.Join(corpusDir, filepath.FromSlash(e.Path))); err != nil {
			t.Errorf("manifest names %s, the file is missing", e.Path)
		}
	}
	parse := map[string]string{}
	for _, fi := range res.Files {
		parse[fi.Path] = fi.Parse
		if !inManifest[fi.Path] {
			t.Errorf("corpus file %s has no entry in the manifest", fi.Path)
		}
	}

	type count struct{ hit, expected, fp, knownFP, negatives int }
	per := map[string]*count{}
	get := func(id string) *count {
		if per[id] == nil {
			per[id] = &count{}
		}
		return per[id]
	}
	set, _ := rules.Load("")
	for _, r := range set.Rules {
		get(r.ID)
	}
	var missed, alarms []string
	bad, clean := 0, 0
	for _, e := range m.Files {
		exp := map[string]bool{}
		for _, id := range e.Expect {
			exp[id] = true
		}
		known := map[string]bool{}
		for _, id := range e.KnownFP {
			known[id] = true
		}
		if len(e.Expect) > 0 {
			bad++
		} else {
			clean++
		}
		for id := range per {
			c := per[id]
			got := found[e.Path][id]
			switch {
			case exp[id]:
				c.expected++
				if got {
					c.hit++
				} else {
					missed = append(missed, e.Path+" "+id)
				}
			default:
				c.negatives++
				if got {
					c.fp++
					if known[id] {
						c.knownFP++
					} else {
						alarms = append(alarms, e.Path+" "+id)
					}
				}
			}
		}
		for id := range found[e.Path] {
			if per[id] == nil {
				t.Errorf("%s: finding with unknown rule %s", e.Path, id)
			}
		}
		if got := parse[e.Path] == "tokens" && strings.HasSuffix(e.Path, ".lua"); got != e.ParserFallback {
			t.Errorf("%s: parser fallback = %v, the manifest says %v", e.Path, got, e.ParserFallback)
		}
	}

	ids := make([]string, 0, len(per))
	for id := range per {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var sb strings.Builder
	fmt.Fprintf(&sb, "\n%s: %d files (%d with expected findings, %d without)\n", title, len(m.Files), bad, clean)
	fmt.Fprintf(&sb, "%-20s %-10s %-10s %s\n", "Rule", "Hits", "Missed", "False positives (known)")
	for _, id := range ids {
		c := per[id]
		fmt.Fprintf(&sb, "%-20s %-10s %-10d %d/%d (%d)\n", id,
			fmt.Sprintf("%d/%d", c.hit, c.expected), c.expected-c.hit, c.fp, c.negatives, c.knownFP)
	}
	s := res.Stats
	fmt.Fprintf(&sb, "Lua parser: %d/%d as syntax tree, failures %d/%d (token-level fallback)\n",
		s.LuaParsed, s.LuaFiles, s.LuaFallback, s.LuaFiles)
	t.Log(sb.String())

	sort.Strings(missed)
	sort.Strings(alarms)
	for _, x := range missed {
		t.Errorf("MISSED: %s", x)
	}
	for _, x := range alarms {
		t.Errorf("FALSE POSITIVE: %s", x)
	}
}

// TestCorpusSize sichert die Mindestgrößen aus der Aufgabenstellung ab.
func TestCorpusSize(t *testing.T) {
	data, err := os.ReadFile(corpusManifestF)
	if err != nil {
		t.Fatal(err)
	}
	var m corpusManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	bad, clean := 0, 0
	for _, e := range m.Files {
		if len(e.Expect) > 0 {
			bad++
		} else {
			clean++
		}
	}
	if bad < 15 || clean < 30 {
		t.Errorf("corpus too small: %d infected (min. 15), %d clean (min. 30)", bad, clean)
	}
}
