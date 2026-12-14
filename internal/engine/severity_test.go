package engine

import (
	"strings"
	"testing"
)

// TestCorpusSeverities prüft Schweregrade, die das Manifest (nur Regel-IDs) nicht abdeckt.
func TestCorpusSeverities(t *testing.T) {
	_, res := loadCorpus(t, corpusDir, corpusManifestF)
	want := []struct {
		file, rule, sev string
	}{
		{"bad/e03_unused_ace_helper/server.lua", "LUA-EVENT-RCE-001", "high"},
		{"bad/e04_ace_admin_tool/server.lua", "LUA-EVENT-RCE-001", "medium"},
		{"bad/f04_cache_overwrite/server.lua", "FS-WRITE-001", "high"},
		{"bad/l25_devfolder_loader/.github/scripts/update.lua", "LUA-LOADER-001", "critical"},
		{"bad/l26_unlisted_build_script/tools/fetch_locales.lua", "LUA-LOADER-001", "low"},
		{"bad/o05_long_escaped_string/server.lua", "OBF-LONGLINE-001", "medium"},
		{"clean/gegenproben/g19_embedded_png.lua", "OBF-LONGLINE-001", "low"},
	}
	for _, w := range want {
		var got []string
		for _, f := range res.Findings {
			if strings.ReplaceAll(f.File, "\\", "/") == w.file && f.RuleID == w.rule {
				got = append(got, f.Severity)
			}
		}
		if len(got) == 0 {
			t.Errorf("%s: no finding %s", w.file, w.rule)
			continue
		}
		for _, g := range got {
			if g != w.sev {
				t.Errorf("%s: %s with severity %s, expected %s", w.file, w.rule, g, w.sev)
			}
		}
	}
	if res.Stats.NotRunLowered == 0 {
		t.Errorf("no finding was lowered for a file FiveM does not run")
	}
	if res.Stats.DevFolderLow == 0 {
		t.Errorf("low finding in the .github folder of ox_lib was not counted as hidden")
	}
}
