// latch-db pflegt die Hash-Datenbank von Latch. Es ist bewusst ein eigenes
// Programm: Der Scanner (latch) geht nie ins Netz, latch-db schon. Es holt
// die offiziellen Release-Archive von GitHub, hasht deren Inhalt im Speicher
// und schreibt je Ressource eine JSON-Datei. Entpackt oder ausgeführt wird nichts.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"latch/hashdb"
)

//go:embed sources.json
var defaultSources []byte

const (
	maxZipBytes  = 400 << 20
	maxFileBytes = 64 << 20
	userAgent    = "latch-db"
)

type source struct {
	Resource string `json:"resource"`
	Repo     string `json:"repo"`
	License  string `json:"license"`
	Asset    string `json:"asset,omitempty"` // fester Name des Archivs, sonst wird geraten
}

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Zipball    string    `json:"zipball_url"`
	Assets     []ghAsset `json:"assets"`
	guessed    bool      // aus dem Feed gebaut: Archivname ist geraten, kann fehlen
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "sources":
		srcs, err := loadSources("")
		if err != nil {
			fmt.Fprintln(stderr, "Error:", err)
			return 2
		}
		for _, s := range srcs {
			fmt.Fprintf(stdout, "%-22s %-40s %s\n", s.Resource, s.Repo, s.License)
		}
		return 0
	case "fetch":
		return cmdFetch(args[1:], stdout, stderr)
	}
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprint(w, `latch-db maintains the hash database. Unlike latch, this program accesses the network.

  latch-db sources
  latch-db fetch [--db hashdb] [--releases 3] [--only name,name] [--sources file.json] [--cache dir]

For each resource, fetch downloads the latest releases from GitHub (release archive, or else the
source archive of the tag), hashes the files in memory and writes <db>/<resource>.json.
`)
}

func loadSources(file string) ([]source, error) {
	data := defaultSources
	if file != "" {
		var err error
		if data, err = os.ReadFile(file); err != nil {
			return nil, err
		}
	}
	var out []source
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("source list: %w", err)
	}
	return out, nil
}

func cmdFetch(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	db := fs.String("db", "hashdb", "target folder of the database")
	n := fs.Int("releases", 3, "number of releases per resource")
	only := fs.String("only", "", "only these resources (comma-separated)")
	srcFile := fs.String("sources", "", "custom source list instead of the built-in one")
	cache := fs.String("cache", "", "folder for downloaded archives (avoids downloading again)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	srcs, err := loadSources(*srcFile)
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 2
	}
	want := map[string]bool{}
	for _, s := range strings.Split(*only, ",") {
		if s = strings.TrimSpace(strings.ToLower(s)); s != "" {
			want[s] = true
		}
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	failed, done := 0, 0
	for _, s := range srcs {
		if len(want) > 0 && !want[strings.ToLower(s.Resource)] {
			continue
		}
		got, err := fetchResource(client, s, *db, *n, *cache, stdout)
		if err != nil {
			failed++
			fmt.Fprintf(stdout, "%-22s ERROR: %v\n", s.Resource, err)
			continue
		}
		done++
		if got < *n {
			fmt.Fprintf(stdout, "%-22s only %d of %d releases available\n", s.Resource, got, *n)
		}
	}
	fmt.Fprintf(stdout, "%d resources written, %d failed.\n", done, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

func get(client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if strings.HasPrefix(url, "https://api.github.com/") {
		req.Header.Set("Accept", "application/vnd.github+json")
		if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: larger than %d MB", url, limit>>20)
	}
	return data, nil
}

// pickAsset wählt das Archiv, das Nutzer installieren: bevorzugt <ressource>.zip.
func pickAsset(s source, r ghRelease) (name, url string) {
	var zips []ghAsset
	for _, a := range r.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
			zips = append(zips, a)
		}
	}
	res := strings.ToLower(s.Resource)
	for _, a := range zips {
		if s.Asset != "" && a.Name == s.Asset {
			return a.Name, a.URL
		}
	}
	for _, a := range zips {
		if strings.ToLower(a.Name) == res+".zip" {
			return a.Name, a.URL
		}
	}
	for _, a := range zips {
		if strings.Contains(strings.ToLower(a.Name), res) {
			return a.Name, a.URL
		}
	}
	if len(zips) == 1 {
		return zips[0].Name, zips[0].URL
	}
	return "", ""
}

func fetchResource(client *http.Client, s source, db string, n int, cache string, stdout io.Writer) (int, error) {
	rels, err := listReleases(client, s)
	if err != nil {
		return 0, err
	}
	got := 0
	for _, r := range rels {
		if got >= n {
			break
		}
		if r.Draft || r.Prerelease || r.Tag == "" {
			continue
		}
		name, link := pickAsset(s, r)
		origin := "release-zip"
		if link == "" {
			name, link, origin = "source archive of the tag", r.Zipball, "source-zip"
		}
		if link == "" {
			continue
		}
		zipData, err := cached(client, cache, s.Resource+"_"+r.Tag+"_"+origin+".zip", link)
		if err != nil && r.guessed && origin == "release-zip" {
			// geratener Archivname gibt es nicht: Quell-Archiv des Tags nehmen
			name, link, origin = "source archive of the tag", r.Zipball, "source-zip"
			zipData, err = cached(client, cache, s.Resource+"_"+r.Tag+"_"+origin+".zip", link)
		}
		if err != nil {
			return got, fmt.Errorf("%s: %w", r.Tag, err)
		}
		files, err := hashZip(zipData, s.Resource)
		if err != nil {
			return got, fmt.Errorf("%s (%s): %w", r.Tag, name, err)
		}
		sum := sha256.Sum256(zipData)
		rel := hashdb.Release{Version: r.Tag, Ref: name + " sha256:" + hex.EncodeToString(sum[:]), Origin: origin, Files: files}
		entry := hashdb.Entry{Resource: s.Resource, Source: "https://github.com/" + s.Repo, License: s.License}
		if _, err := hashdb.PutRelease(db, entry, rel); err != nil {
			return got, err
		}
		got++
		fmt.Fprintf(stdout, "%-22s %-14s %-11s %5d files  %s\n", s.Resource, r.Tag, origin, len(files), name)
	}
	if got == 0 {
		return 0, fmt.Errorf("no published release found")
	}
	return got, nil
}

func cached(client *http.Client, dir, name, url string) ([]byte, error) {
	if dir == "" {
		return get(client, url, maxZipBytes)
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	p := filepath.Join(dir, name)
	if data, err := os.ReadFile(p); err == nil {
		return data, nil
	}
	data, err := get(client, url, maxZipBytes)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return data, os.WriteFile(p, data, 0o644)
}

// hashZip hasht alle Dateien eines Archivs im Speicher. Liegt alles in einem
// gemeinsamen Oberordner (ox_lib/..., repo-abc123/...), fällt der weg, damit die
// Pfade zu einer installierten Ressource passen.
func hashZip(data []byte, resource string) (map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() {
			names = append(names, cleanName(f.Name))
		}
	}
	prefix := commonTop(names)
	only := ""
	if prefix == "" {
		// mehrere Oberordner: liegt einer mit dem Namen der Ressource dabei, zählt nur der
		for _, n := range names {
			if i := strings.IndexByte(n, '/'); i > 0 && strings.EqualFold(n[:i], resource) {
				only, prefix = n[:i+1], n[:i+1]
				break
			}
		}
	}
	out := map[string]string{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := cleanName(f.Name)
		if only != "" && !strings.HasPrefix(name, only) {
			continue
		}
		if name == "" || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return nil, fmt.Errorf("invalid path in archive: %q", f.Name)
		}
		if f.UncompressedSize64 > maxFileBytes {
			return nil, fmt.Errorf("%s is larger than %d MB", f.Name, maxFileBytes>>20)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(rc, maxFileBytes+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if len(body) > maxFileBytes {
			return nil, fmt.Errorf("%s is larger than %d MB", f.Name, maxFileBytes>>20)
		}
		out[strings.TrimPrefix(name, prefix)] = hashdb.HashBytes(body)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("archive contains no files")
	}
	return out, nil
}

func cleanName(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	return strings.TrimPrefix(path.Clean("/"+n), "/")
}

// commonTop liefert "ordner/", wenn alle Dateien im selben Oberordner liegen.
func commonTop(names []string) string {
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	i := strings.IndexByte(names[0], '/')
	if i < 0 {
		return ""
	}
	top := names[0][:i+1]
	for _, n := range names {
		if !strings.HasPrefix(n, top) {
			return ""
		}
	}
	return top
}

var feedTag = regexp.MustCompile(`<link[^>]+href="https://github\.com/[^"]+/releases/tag/([^"]+)"`)

var preTag = regexp.MustCompile(`(?i)(alpha|beta|\d[ab]\d+$|experimental|preview|nightly|[-.]?rc[-.]?\d*$|[-.]pre\b)`)

// listReleases fragt die GitHub-Schnittstelle. Ohne Anmeldung sind dort nur 60 Abfragen
// je Stunde frei; ist das Limit erreicht oder hat das Projekt keine Releases, kommen die
// Tags aus dem öffentlichen Feed (releases.atom, sonst tags.atom). Der Feed kennt weder
// Vorab-Kennzeichen noch Archivnamen: Der Name wird als <ressource>.zip geraten.
func listReleases(client *http.Client, s source) ([]ghRelease, error) {
	var rels []ghRelease
	data, apiErr := get(client, "https://api.github.com/repos/"+s.Repo+"/releases?per_page=20", 32<<20)
	if apiErr == nil {
		if err := json.Unmarshal(data, &rels); err != nil {
			return nil, err
		}
		if len(rels) > 0 {
			return rels, nil
		}
	}
	base := "https://github.com/" + s.Repo
	for _, feed := range []string{"/releases.atom", "/tags.atom"} {
		data, err := get(client, base+feed, 8<<20)
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, m := range feedTag.FindAllSubmatch(data, -1) {
			tag, err := url.PathUnescape(string(m[1]))
			if err != nil || seen[tag] {
				continue
			}
			if preTag.MatchString(tag) {
				continue // Vorabversion, am Namen erkannt
			}
			seen[tag] = true
			asset := s.Asset
			if asset == "" {
				asset = s.Resource + ".zip"
			}
			r := ghRelease{Tag: tag, Zipball: base + "/archive/refs/tags/" + url.PathEscape(tag) + ".zip", guessed: true}
			if feed == "/releases.atom" {
				r.Assets = []ghAsset{{Name: asset, URL: base + "/releases/download/" + url.PathEscape(tag) + "/" + asset}}
			}
			rels = append(rels, r)
		}
		if len(rels) > 0 {
			return rels, nil
		}
	}
	if apiErr != nil {
		return nil, apiErr
	}
	return nil, fmt.Errorf("no release and no tag found")
}
