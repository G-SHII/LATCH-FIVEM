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

const (
	blindtestDir      = "../../testdata/blindtest"
	blindtestManifest = "../../testdata/blindtest-manifest.json"
)

type blindFamily struct {
	Title string   `json:"title"`
	Ideal []string `json:"ideal"`
	// IdealAfter: Regeln, die erst beim Nachbessern (Phase 6) dazukamen. Zählen nur für die Nachher-Zahl.
	IdealAfter []string `json:"ideal_after,omitempty"`
	Note       string   `json:"note,omitempty"`
	Sources    []string `json:"sources"`
}

type blindProbe struct {
	Dir    string `json:"dir"`
	Family string `json:"family"`
}

type blindManifest struct {
	Families map[string]blindFamily `json:"families"`
	Probes   []blindProbe           `json:"probes"`
}

// TestBlindtest misst die EINGEFRORENEN Regeln an Proben, die nicht beim
// Regelbau benutzt wurden (Phase 5). Ein verpasster Fund ist ein Messergebnis,
// kein Testfehler: der Test schlägt nur bei strukturellen Problemen fehl
// (fehlende Proben, Manifest/Ordner-Abweichung, unbekannte Regel-ID), und
// gibt die Trefferquote je Familie aus.
func TestBlindtest(t *testing.T) {
	data, err := os.ReadFile(blindtestManifest)
	if err != nil {
		t.Fatal(err)
	}
	var m blindManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", blindtestManifest, err)
	}

	// bekannte Regel-IDs, um 'ideal' zu prüfen
	set, err := rules.Load("")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, r := range set.Rules {
		known[r.ID] = true
	}
	for fam, f := range m.Families {
		for _, id := range f.Ideal {
			if !known[id] {
				t.Errorf("family %s names unknown rule ID %q in 'ideal'", fam, id)
			}
		}
		for _, id := range f.IdealAfter {
			if !known[id] {
				t.Errorf("family %s names unknown rule ID %q in 'ideal_after'", fam, id)
			}
		}
	}

	// Jede Probe muss im Manifest stehen und auf der Platte liegen, mit fxmanifest.lua.
	probeByDir := map[string]blindProbe{}
	for _, p := range m.Probes {
		probeByDir[p.Dir] = p
		if _, ok := m.Families[p.Family]; !ok {
			t.Errorf("sample %s names unknown family %q", p.Dir, p.Family)
		}
		dir := filepath.Join(blindtestDir, p.Dir)
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("manifest names sample %s, the folder is missing", p.Dir)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "fxmanifest.lua")); err != nil {
			t.Errorf("sample %s has no fxmanifest.lua", p.Dir)
		}
	}
	entries, err := os.ReadDir(blindtestDir)
	if err != nil {
		t.Fatal(err)
	}
	onDisk := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		onDisk++
		if _, ok := probeByDir[e.Name()]; !ok {
			t.Errorf("folder %s is in the blind test but not in the manifest", e.Name())
		}
	}

	// Scan.
	res, err := Scan(blindtestDir, Options{Rules: set, KeepFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	// Funde je Probe (Resource) -> Regel-IDs.
	hitByProbe := map[string]map[string]bool{}
	for _, f := range res.Findings {
		if hitByProbe[f.Resource] == nil {
			hitByProbe[f.Resource] = map[string]bool{}
		}
		hitByProbe[f.Resource][f.RuleID] = true
	}

	// Auswertung je Familie.
	type famStat struct {
		total, detected int
		after           int  // getroffen einschließlich der in Phase 6 ergänzten Regeln
		gap             bool // keine Regel für diese Familie
		detail          []string
	}
	stats := map[string]*famStat{}
	famOrder := make([]string, 0, len(m.Families))
	for fam := range m.Families {
		famOrder = append(famOrder, fam)
		stats[fam] = &famStat{gap: len(m.Families[fam].Ideal) == 0}
	}
	sort.Strings(famOrder)

	for _, p := range m.Probes {
		fam := m.Families[p.Family]
		st := stats[p.Family]
		st.total++
		got := hitByProbe[p.Dir]
		detected := false
		var firedIdeal []string
		if len(fam.Ideal) > 0 {
			for _, id := range fam.Ideal {
				if got[id] {
					detected = true
					firedIdeal = append(firedIdeal, id)
				}
			}
		}
		// Was sonst noch anschlug (für den Bericht, auch bei Lücken-Familien).
		var other []string
		for id := range got {
			isIdeal := false
			for _, x := range fam.Ideal {
				if x == id {
					isIdeal = true
				}
			}
			if !isIdeal {
				other = append(other, id)
			}
		}
		sort.Strings(firedIdeal)
		sort.Strings(other)
		fixed := false
		for _, id := range fam.IdealAfter {
			if got[id] {
				fixed = true
			}
		}
		if detected {
			st.detected++
		}
		if detected || fixed {
			st.after++
		}
		mark := "MISSED"
		if detected {
			mark = "hit"
		} else if fixed {
			mark = "fixed later"
		} else if st.gap && len(other) > 0 {
			mark = "unexpectedly flagged"
		} else if st.gap {
			mark = "no rule (expected)"
		}
		line := fmt.Sprintf("    %-26s %-12s", p.Dir, mark)
		if len(firedIdeal) > 0 {
			line += " ideal:" + strings.Join(firedIdeal, ",")
		}
		if len(other) > 0 {
			line += " other:" + strings.Join(other, ",")
		}
		st.detail = append(st.detail, line)
	}

	// Ausgabe.
	var sb strings.Builder
	fmt.Fprintf(&sb, "\nBlind test: %d samples in %d families (frozen rules, independent measurement)\n", len(m.Probes), len(m.Families))
	coveredHit, coveredTotal := 0, 0
	for _, fam := range famOrder {
		st := stats[fam]
		f := m.Families[fam]
		tag := ""
		if st.gap {
			tag = "  [no rule for this family before phase 6]"
		} else {
			coveredHit += st.detected
			coveredTotal += st.total
		}
		fmt.Fprintf(&sb, "  %-24s before %d/%d, after %d/%d%s\n", fam, st.detected, st.total, st.after, st.total, tag)
		for _, d := range st.detail {
			sb.WriteString(d + "\n")
		}
		_ = f
	}
	totalAfter := 0
	totalHit, totalAll := 0, len(m.Probes)
	for _, st := range stats {
		totalHit += st.detected
		totalAfter += st.after
	}
	fmt.Fprintf(&sb, "  ----\n")
	fmt.Fprintf(&sb, "  Families WITH a matching rule: %d/%d hit\n", coveredHit, coveredTotal)
	fmt.Fprintf(&sb, "  All samples (incl. uncovered families): %d/%d hit\n", totalHit, totalAll)
	fmt.Fprintf(&sb, "  After the fixes (phase 6, with the added rules): %d/%d hit\n", totalAfter, totalAll)
	t.Log(sb.String())

	if onDisk != len(m.Probes) {
		t.Errorf("blind test: %d folders on disk, %d samples in the manifest", onDisk, len(m.Probes))
	}
}

// TestBlindtestSize sichert die Mindestgröße aus der Aufgabenstellung (min. 25 Proben).
func TestBlindtestSize(t *testing.T) {
	data, err := os.ReadFile(blindtestManifest)
	if err != nil {
		t.Fatal(err)
	}
	var m blindManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Probes) < 25 {
		t.Errorf("blind test too small: %d samples (min. 25)", len(m.Probes))
	}
}
