// Package hashdb enthält die Hash-Datenbank bekannter Originale und den
// Abgleich einer Ressource dagegen. Je Ressource eine JSON-Datei in diesem
// Ordner; die mitgelieferten Dateien werden ins Programm eingebettet.
// Alles läuft lokal: Hashes entstehen aus einem Ordner auf der Platte,
// es wird nichts heruntergeladen.
//
// Format (schema 1):
//
//	{
//	  "schema": 1,
//	  "resource": "qb-core",
//	  "source": "https://github.com/qbcore-framework/qb-core",
//	  "license": "GPL-3.0",
//	  "releases": [
//	    {
//	      "version": "1.3.0",
//	      "ref": "<Commit oder Tag>",
//	      "origin": "git-tree",          // woraus die Hashes stammen: git-tree oder release-zip
//	      "hash": "sha256-text-lf",      // SHA-256; bei Textdateien vorher CRLF -> LF
//	      "files": { "server/main.lua": "<hex>", ... }
//	    }
//	  ]
//	}
package hashdb

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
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

const (
	Schema   = 1
	HashKind = "sha256-text-lf"
)

type Release struct {
	Version string            `json:"version"`
	Ref     string            `json:"ref,omitempty"`
	Origin  string            `json:"origin,omitempty"`
	Hash    string            `json:"hash"`
	Files   map[string]string `json:"files"`
}

type Entry struct {
	Schema   int       `json:"schema"`
	Resource string    `json:"resource"`
	Source   string    `json:"source,omitempty"`
	License  string    `json:"license,omitempty"`
	Releases []Release `json:"releases"`
}

// DB ist die geladene Datenbank, Schlüssel ist der Ressourcenname in Kleinbuchstaben.
type DB struct {
	Entries map[string]*Entry
}

func parseEntry(data []byte, src string) (*Entry, error) {
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("%s: %w", src, err)
	}
	if e.Schema != Schema {
		return nil, fmt.Errorf("%s: schema %d is not supported (expected %d)", src, e.Schema, Schema)
	}
	if e.Resource == "" {
		return nil, fmt.Errorf("%s: resource is missing", src)
	}
	for _, r := range e.Releases {
		if r.Hash != HashKind {
			return nil, fmt.Errorf("%s: release %s: hash kind %q is not supported", src, r.Version, r.Hash)
		}
	}
	return &e, nil
}

// Load lädt die eingebettete Datenbank oder, wenn dir gesetzt ist, nur diesen Ordner.
func Load(dir string) (*DB, error) {
	db := &DB{Entries: map[string]*Entry{}}
	if dir == "" {
		entries, err := fs.ReadDir(builtin, ".")
		if err != nil {
			return nil, err
		}
		for _, de := range entries {
			data, err := builtin.ReadFile(de.Name())
			if err != nil {
				return nil, err
			}
			e, err := parseEntry(data, "embedded:"+de.Name())
			if err != nil {
				return nil, err
			}
			db.Entries[strings.ToLower(e.Resource)] = e
		}
		return db, nil
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		e, err := parseEntry(data, f)
		if err != nil {
			return nil, err
		}
		db.Entries[strings.ToLower(e.Resource)] = e
	}
	return db, nil
}

// HashFile bildet den Hash einer Datei. Textdateien (kein NUL-Byte am Anfang)
// werden vorher auf LF-Zeilenenden gebracht, damit ein Checkout mit CRLF
// nicht als Änderung zählt.
func HashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return HashBytes(data), nil
}

// HashBytes bildet den Hash eines Dateiinhalts nach derselben Regel wie HashFile.
func HashBytes(data []byte) string {
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) < 0 {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashDir bildet die Hashes aller Dateien unter dir (ohne .git).
func HashDir(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		h, err := HashFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = h
		return nil
	})
	return out, err
}

// AddRelease liest dir ein und schreibt die Hashes als Release in die
// Datenbankdatei dbDir/<name>.json. Ein Release gleicher Version wird ersetzt.
func AddRelease(dbDir string, e Entry, version, ref, origin, dir string) (string, int, error) {
	files, err := HashDir(dir)
	if err != nil {
		return "", 0, err
	}
	if len(files) == 0 {
		return "", 0, fmt.Errorf("%s contains no files", dir)
	}
	path := filepath.Join(dbDir, strings.ToLower(e.Resource)+".json")
	entry := &Entry{Schema: Schema, Resource: e.Resource, Source: e.Source, License: e.License}
	if data, err := os.ReadFile(path); err == nil {
		old, err := parseEntry(data, path)
		if err != nil {
			return "", 0, err
		}
		entry.Releases = old.Releases
		if entry.Source == "" {
			entry.Source = old.Source
		}
		if entry.License == "" {
			entry.License = old.License
		}
	}
	rel := Release{Version: version, Ref: ref, Origin: origin, Hash: HashKind, Files: files}
	replaced := false
	for i := range entry.Releases {
		if entry.Releases[i].Version == version {
			entry.Releases[i] = rel
			replaced = true
		}
	}
	if !replaced {
		entry.Releases = append(entry.Releases, rel)
	}
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return "", 0, err
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "", 0, err
	}
	return path, len(files), os.WriteFile(path, append(data, '\n'), 0o644)
}

// Diff ist das Ergebnis eines Abgleichs.
type Diff struct {
	Resource string   `json:"resource"`
	Version  string   `json:"version"`
	Ref      string   `json:"ref,omitempty"`
	Origin   string   `json:"origin,omitempty"`
	Guessed  bool     `json:"version_guessed"` // Version nicht angegeben, bester Treffer gewählt
	Same     int      `json:"unchanged"`
	Modified []string `json:"modified"`
	Added    []string `json:"added"`
	Missing  []string `json:"missing"`
}

// Clean meldet, ob nichts geändert und nichts hinzugefügt wurde.
// Fehlende Dateien allein zählen nicht als Abweichung mit Risiko.
func (d *Diff) Clean() bool { return len(d.Modified) == 0 && len(d.Added) == 0 }

func compare(local map[string]string, rel Release) *Diff {
	d := &Diff{Version: rel.Version, Ref: rel.Ref, Origin: rel.Origin, Modified: []string{}, Added: []string{}, Missing: []string{}}
	for p, h := range local {
		want, ok := rel.Files[p]
		switch {
		case !ok:
			d.Added = append(d.Added, p)
		case want != h:
			d.Modified = append(d.Modified, p)
		default:
			d.Same++
		}
	}
	for p := range rel.Files {
		if _, ok := local[p]; !ok {
			d.Missing = append(d.Missing, p)
		}
	}
	sort.Strings(d.Modified)
	sort.Strings(d.Added)
	sort.Strings(d.Missing)
	return d
}

// Verify gleicht den Ordner dir mit einem bekannten Release ab. Ist version
// leer, wird das Release mit den meisten unveränderten Dateien genommen.
func (db *DB) Verify(dir, name, version string) (*Diff, error) {
	e := db.Entries[strings.ToLower(name)]
	if e == nil {
		known := make([]string, 0, len(db.Entries))
		for _, x := range db.Entries {
			known = append(known, x.Resource)
		}
		sort.Strings(known)
		return nil, fmt.Errorf("resource %q is not in the hash database (known: %s)", name, strings.Join(known, ", "))
	}
	if len(e.Releases) == 0 {
		return nil, fmt.Errorf("no release is recorded for %s", e.Resource)
	}
	local, err := HashDir(dir)
	if err != nil {
		return nil, err
	}
	var best *Diff
	if version != "" {
		for _, r := range e.Releases {
			// dieselbe Version kann aus Git-Stand und aus Release-Archiv hinterlegt sein: bester Treffer zählt
			if r.Version == version {
				if d := compare(local, r); best == nil || d.Same > best.Same {
					best = d
				}
			}
		}
		if best == nil {
			var vs []string
			for _, r := range e.Releases {
				vs = append(vs, r.Version)
			}
			return nil, fmt.Errorf("version %q of %s is not recorded (known: %s)", version, e.Resource, strings.Join(vs, ", "))
		}
	} else {
		for _, r := range e.Releases {
			d := compare(local, r)
			if best == nil || d.Same > best.Same {
				best = d
			}
		}
		best.Guessed = true
	}
	best.Resource = e.Resource
	return best, nil
}

// PutRelease trägt ein fertig berechnetes Release in dbDir/<name>.json ein.
// Ein Release mit gleicher Version und gleicher Herkunft wird ersetzt.
func PutRelease(dbDir string, e Entry, rel Release) (string, error) {
	if len(rel.Files) == 0 {
		return "", fmt.Errorf("%s %s: no files", e.Resource, rel.Version)
	}
	rel.Hash = HashKind
	path := filepath.Join(dbDir, strings.ToLower(e.Resource)+".json")
	entry := &Entry{Schema: Schema, Resource: e.Resource, Source: e.Source, License: e.License}
	if data, err := os.ReadFile(path); err == nil {
		old, err := parseEntry(data, path)
		if err != nil {
			return "", err
		}
		entry.Releases = old.Releases
		if entry.Source == "" {
			entry.Source = old.Source
		}
		if entry.License == "" {
			entry.License = old.License
		}
	}
	replaced := false
	for i := range entry.Releases {
		if entry.Releases[i].Version == rel.Version && entry.Releases[i].Origin == rel.Origin {
			entry.Releases[i] = rel
			replaced = true
		}
	}
	if !replaced {
		entry.Releases = append(entry.Releases, rel)
	}
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, append(data, '\n'), 0o644)
}
