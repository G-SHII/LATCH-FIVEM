package main

import (
	"archive/zip"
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
	if !strings.Contains(out.String(), "NO HIGH-RISK FINDINGS") || !strings.Contains(out.String(), "Drag another folder") {
		t.Errorf("unexpected output:\n%s", out.String())
	}
}

func tempReports(t *testing.T) {
	t.Setenv("LATCH_NO_BROWSER", "1")
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TEMP", os.Getenv("TMP"))
	t.Setenv("TMPDIR", os.Getenv("TMP"))
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

func TestInteractiveZip(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(corpus, "bad", "j01_fetch_eval", "server.js"))
	if err != nil {
		t.Fatal(err)
	}
	zipDir := t.TempDir()
	zp := filepath.Join(zipDir, "my_resource.zip")
	writeZip(t, zp, map[string]string{
		"my_resource/fxmanifest.lua": "fx_version 'cerulean'\ngame 'gta5'\nserver_script 'server.js'\n",
		"my_resource/server.js":      string(src),
	})
	tempReports(t)
	var out bytes.Buffer
	code := runInteractive([]string{zp}, strings.NewReader(""), &out, false)
	if code != 1 || !strings.Contains(out.String(), "CRITICAL") || !strings.Contains(out.String(), "my_resource.zip") {
		t.Fatalf("zip scan: exit %d\n%s", code, out.String())
	}
	reports, _ := filepath.Glob(filepath.Join(os.TempDir(), "latch-reports", "latch-my_resource-*.html"))
	if len(reports) != 1 {
		t.Fatalf("want one report, got %v", reports)
	}
	html, _ := os.ReadFile(reports[0])
	if !strings.Contains(string(html), "my_resource.zip") {
		t.Error("the report must name the zip, not the temporary folder")
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "latch-zip-*")); len(left) > 0 {
		t.Errorf("temporary unpack folder not removed: %v", left)
	}
	if entries, _ := os.ReadDir(zipDir); len(entries) != 1 {
		t.Errorf("the folder of the zip must stay unchanged, has %d entries", len(entries))
	}
}

func TestUnzipRejectsEscapingPaths(t *testing.T) {
	for _, name := range []string{"../evil.lua", "a/../../evil.lua", "/abs/evil.lua", "..\\evil.lua"} {
		zp := filepath.Join(t.TempDir(), "x.zip")
		writeZip(t, zp, map[string]string{name: "print(1)"})
		dst := filepath.Join(t.TempDir(), "out")
		os.Mkdir(dst, 0o755)
		err := unzipSafe(zp, dst)
		if err == nil {
			// darf höchstens innerhalb von dst gelandet sein
			if _, serr := os.Stat(filepath.Join(filepath.Dir(dst), "evil.lua")); serr == nil {
				t.Errorf("%q escaped the target folder", name)
			}
		}
	}
}

func TestInteractiveOddInput(t *testing.T) {
	tempReports(t)
	dir := t.TempDir()
	rar := filepath.Join(dir, "thing.rar")
	os.WriteFile(rar, []byte("x"), 0o644)
	var out bytes.Buffer
	// eigenes Fenster: Fehler zeigen, dann eine einzelne Datei annehmen, dann Enter
	js, _ := filepath.Abs(filepath.Join(corpus, "bad", "j01_fetch_eval", "server.js"))
	in := strings.NewReader(filepath.Join(dir, "missing") + "\n" + rar + "\n" + js + "\n\n")
	code := runInteractive(nil, in, &out, true)
	s := out.String()
	for _, want := range []string{"Not found", "can open .zip files only", "JS code loader"} {
		if !strings.Contains(s, want) {
			t.Errorf("output is missing %q:\n%s", want, s)
		}
	}
	if code != 2 {
		t.Errorf("exit code %d, want 2 (worst of error and findings)", code)
	}
}
