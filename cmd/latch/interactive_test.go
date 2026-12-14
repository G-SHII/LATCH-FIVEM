package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsPathArg(t *testing.T) {
	dir := t.TempDir()
	if !isPathArg([]string{dir}) {
		t.Error("an existing folder must start the simple mode")
	}
	if isPathArg([]string{dir, filepath.Join(dir, "missing")}) {
		t.Error("a missing path must not start the simple mode")
	}
	if isPathArg(nil) {
		t.Error("no arguments are not a path")
	}
	// ein Ordner, der wie ein Befehl heißt, darf den Befehl nicht verdrängen
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	os.Mkdir("rules", 0o755)
	if isPathArg([]string{"rules"}) {
		t.Error("the command rules must win over a folder named rules")
	}
}

func TestInteractiveScan(t *testing.T) {
	t.Setenv("LATCH_NO_BROWSER", "1")
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TEMP", os.Getenv("TMP"))
	t.Setenv("TMPDIR", os.Getenv("TMP"))
	var out bytes.Buffer
	code := runInteractive([]string{corpus + "/bad"}, strings.NewReader(""), &out, false)
	if code != 1 {
		t.Errorf("exit code %d, want 1 for the bad corpus", code)
	}
	s := out.String()
	for _, want := range []string{"CRITICAL", "Full report", "latch-bad-"} {
		if !strings.Contains(s, want) {
			t.Errorf("output is missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "\x1b[") {
		t.Error("colors must be off when the output is not a console")
	}
	reports, _ := filepath.Glob(filepath.Join(os.TempDir(), "latch-reports", "latch-bad-*.html"))
	if len(reports) != 1 {
		t.Errorf("want exactly one report in the temp folder, got %v", reports)
	}
	// der gescannte Ordner bleibt unverändert: kein Bericht darin
	if m, _ := filepath.Glob(filepath.Join(corpus, "bad", "*.html")); len(m) > 0 {
		t.Errorf("report written into the scanned folder: %v", m)
	}
}

func TestInteractiveAsksForPath(t *testing.T) {
	t.Setenv("LATCH_NO_BROWSER", "1")
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TEMP", os.Getenv("TMP"))
	t.Setenv("TMPDIR", os.Getenv("TMP"))
	clean, _ := filepath.Abs(corpus + "/clean/gegenproben_multi")
	var out bytes.Buffer
	// Explorer fügt beim Hineinziehen den Pfad in Anführungszeichen ein
	code := runInteractive(nil, strings.NewReader(`"`+clean+`"`+"\r\n\r\n"), &out, true)
	if code != 0 {
		t.Errorf("exit code %d, want 0 for clean files:\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "NO HIGH-RISK FINDINGS") || !strings.Contains(out.String(), "Press Enter") {
		t.Errorf("unexpected output:\n%s", out.String())
	}
}
