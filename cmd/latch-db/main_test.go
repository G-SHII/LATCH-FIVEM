package main

import (
	"archive/zip"
	"bytes"
	"testing"

	"latch/hashdb"
)

func mkZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

func TestHashZipStripsTopDir(t *testing.T) {
	z := mkZip(t, map[string]string{"ox_lib/fxmanifest.lua": "a\r\nb\r\n", "ox_lib/web/build/index.js": "x"})
	got, err := hashZip(z, "ox_lib")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["fxmanifest.lua"] != hashdb.HashBytes([]byte("a\nb\n")) || got["web/build/index.js"] == "" {
		t.Fatalf("unexpected: %v", got)
	}
}

func TestHashZipKeepsFlatLayout(t *testing.T) {
	z := mkZip(t, map[string]string{"fxmanifest.lua": "a", "server/main.lua": "b"})
	got, err := hashZip(z, "x")
	if err != nil {
		t.Fatal(err)
	}
	if got["server/main.lua"] == "" || got["fxmanifest.lua"] == "" {
		t.Fatalf("unexpected: %v", got)
	}
}

func TestPickAsset(t *testing.T) {
	r := ghRelease{Assets: []ghAsset{{Name: "notes.txt", URL: "n"}, {Name: "other.zip", URL: "o"}, {Name: "ox_lib.zip", URL: "u"}}}
	if _, u := pickAsset(source{Resource: "ox_lib"}, r); u != "u" {
		t.Fatalf("wrong archive: %s", u)
	}
	r = ghRelease{Assets: []ghAsset{{Name: "a.zip", URL: "a"}, {Name: "b.zip", URL: "b"}}}
	if _, u := pickAsset(source{Resource: "ox_lib"}, r); u != "" {
		t.Fatalf("with several non-matching archives nothing may be chosen, got %s", u)
	}
}

func TestSourcesList(t *testing.T) {
	s, err := loadSources("")
	if err != nil || len(s) < 20 {
		t.Fatalf("source list: %v, %d entries", err, len(s))
	}
}

func TestHashZipPicksResourceDir(t *testing.T) {
	z := mkZip(t, map[string]string{"ox_lib/init.lua": "a", "cfxlua-require/x.lua": "b"})
	got, err := hashZip(z, "ox_lib")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["init.lua"] == "" {
		t.Fatalf("unexpected: %v", got)
	}
}
