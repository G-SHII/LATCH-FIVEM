package hashdb

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	corpus   = "../testdata/corpus/clean"
	external = "../testdata/external"
)

func TestEmbeddedDBHasExamples(t *testing.T) {
	db, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"qb-core", "ox_lib", "es_extended"} {
		e := db.Entries[name]
		if e == nil || len(e.Releases) == 0 || len(e.Releases[0].Files) < 50 {
			t.Errorf("%s is missing from the database or empty", name)
		}
	}
}

// Die sauberen Korpus-Dateien sind unveränderte Ausschnitte der Originale:
// nichts geändert, nichts zusätzlich (fehlende Dateien sind hier normal).
func TestCorpusMatchesOriginals(t *testing.T) {
	db, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"qb-core":     external + "/qb-core",
		"ox_lib":      corpus + "/ox_lib",
		"es_extended": external + "/esx_core/es_extended",
	} {
		if _, err := os.Stat(dir); err != nil {
			t.Logf("%s skipped: %s is missing (sh scripts/fetch-testdata.sh)", name, dir)
			continue
		}
		d, err := db.Verify(dir, name, "")
		if err != nil {
			t.Fatal(err)
		}
		if !d.Clean() || d.Same == 0 {
			t.Errorf("%s: modified %v, added %v, unchanged %d", name, d.Modified, d.Added, d.Same)
		}
	}
}

func TestVerifyFindsTampering(t *testing.T) {
	orig := t.TempDir()
	write := func(root, rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(orig, "fxmanifest.lua", "fx_version 'cerulean'\nserver_script 'server/main.lua'\n")
	write(orig, "server/main.lua", "print('hallo')\n")
	write(orig, "README.md", "lies mich\n")

	dbDir := t.TempDir()
	if _, n, err := AddRelease(dbDir, Entry{Resource: "demo"}, "1.0.0", "abc", "git-tree", orig); err != nil || n != 3 {
		t.Fatalf("AddRelease: n=%d err=%v", n, err)
	}
	db, err := Load(dbDir)
	if err != nil {
		t.Fatal(err)
	}

	// Kopie mit CRLF statt LF gilt als unverändert
	crlf := t.TempDir()
	write(crlf, "fxmanifest.lua", "fx_version 'cerulean'\r\nserver_script 'server/main.lua'\r\n")
	write(crlf, "server/main.lua", "print('hallo')\r\n")
	write(crlf, "README.md", "lies mich\r\n")
	if d, err := db.Verify(crlf, "demo", "1.0.0"); err != nil || !d.Clean() || d.Same != 3 {
		t.Fatalf("CRLF copy: %+v err=%v", d, err)
	}

	// manipulierte Kopie
	bad := t.TempDir()
	write(bad, "fxmanifest.lua", "fx_version 'cerulean'\nserver_script 'server/main.lua'\nserver_script 'server/x.lua'\n")
	write(bad, "server/main.lua", "print('hallo')\n")
	write(bad, "server/x.lua", "-- eingeschleust\n")
	d, err := db.Verify(bad, "DEMO", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Clean() || len(d.Modified) != 1 || d.Modified[0] != "fxmanifest.lua" ||
		len(d.Added) != 1 || d.Added[0] != "server/x.lua" || len(d.Missing) != 1 || d.Missing[0] != "README.md" || d.Same != 1 {
		t.Errorf("unexpected result: %+v", d)
	}

	if _, err := db.Verify(bad, "unbekannt", ""); err == nil {
		t.Error("error expected for unknown resource")
	}
	if _, err := db.Verify(bad, "demo", "9.9.9"); err == nil {
		t.Error("error expected for unknown version")
	}
}
