package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"latch/internal/lua"
	"latch/rules"
)

// Options steuert einen Scan.
type Options struct {
	Rules              *rules.Set
	IncludeNodeModules bool
	Ignore             *IgnoreList
	Workers            int
	KeepFiles          bool // Dateiliste ins Ergebnis übernehmen
}

const maxFileSize = 8 << 20

type scanFile struct {
	abs, rel string
	res      *resource
	lang     string
}

type resource struct {
	info ResourceInfo
	dir  string // absolut
	man  manifest
}

type fileResult struct {
	info     FileInfo
	findings []Finding
	keys     []string // je Fund ein Kontextschlüssel für die Ausbreitungserkennung
	// nur für die Gruppenanalyse, danach verworfen
	block []lua.Stmt
	lines []string
	relIn string
}

// Scan durchsucht root rekursiv. Es wird nur gelesen.
func Scan(root string, opt Options) (*Result, error) {
	start := time.Now()
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absRoot); err != nil {
		return nil, err
	}
	rel := func(p string) string {
		r, err := filepath.Rel(absRoot, p)
		if err != nil {
			return filepath.ToSlash(p)
		}
		return filepath.ToSlash(r)
	}

	resources := map[string]*resource{} // Schlüssel: absoluter Ordner
	var files []*scanFile
	var dirs []string

	err = filepath.WalkDir(absRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unlesbare Einträge überspringen
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || (name == "node_modules" && !opt.IncludeNodeModules) {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		lower := strings.ToLower(name)
		for _, mn := range ManifestNames {
			if lower == mn {
				dir := filepath.Dir(p)
				if _, ok := resources[dir]; !ok {
					r := &resource{dir: dir}
					r.info.Name = filepath.Base(dir)
					r.info.Path = rel(dir)
					r.info.Manifest = rel(p)
					if data, err := os.ReadFile(p); err == nil && len(data) < maxFileSize {
						r.man = parseManifest(string(data))
						r.info.Server, r.info.Client, r.info.Shared = r.man.server, r.man.client, r.man.shared
					}
					resources[dir] = r
				}
			}
		}
		lang := ""
		switch strings.ToLower(filepath.Ext(name)) {
		case ".lua":
			lang = "lua"
		case ".js", ".mjs", ".cjs":
			lang = "js"
		}
		if lang != "" {
			files = append(files, &scanFile{abs: p, rel: rel(p), lang: lang})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// jede Datei der nächsten Ressource darüber zuordnen
	for _, f := range files {
		dir := filepath.Dir(f.abs)
		for {
			if r, ok := resources[dir]; ok {
				f.res = r
				r.info.Files++
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir || len(dir) <= len(absRoot) {
				break
			}
			dir = parent
		}
	}

	cfg := newConfig(opt.Rules)
	workers := opt.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	results := make([]fileResult, len(files))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = scanOneSafe(files[i], cfg)
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	groupPass(files, results, cfg, workers)

	res := &Result{Root: absRoot}
	res.Stats.NotRunLowered = applyReach(files, results, len(resources) > 0)
	for _, r := range resources {
		res.Resources = append(res.Resources, r.info)
	}
	sort.Slice(res.Resources, func(i, j int) bool { return res.Resources[i].Path < res.Resources[j].Path })
	res.Stats.Resources = len(resources)
	unver := map[string]*Unverifiable{}
	for _, fr := range results {
		res.Stats.Files++
		switch fr.info.Lang {
		case "lua":
			res.Stats.LuaFiles++
			switch fr.info.Parse {
			case "ast":
				res.Stats.LuaParsed++
			case "tokens":
				res.Stats.LuaFallback++
			}
		case "js":
			res.Stats.JSFiles++
			switch fr.info.Parse {
			case "ast":
				res.Stats.JSParsed++
			case "tokens":
				res.Stats.JSFallback++
			}
		}
		if fr.info.Parse == "skipped" {
			res.Stats.Skipped++
			name := fr.info.Resource
			if name == "" {
				name = "(no resource)"
			}
			u := unver[name]
			if u == nil {
				u = &Unverifiable{Resource: name}
				unver[name] = u
			}
			if fr.info.Escrow {
				u.Escrow++
				res.Stats.Escrow++
			} else {
				u.Other++
			}
			u.Files = append(u.Files, fr.info.Path)
		}
		for _, fd := range fr.findings {
			if fd.Severity == "low" && inDevFolder(fd.File) {
				res.Stats.DevFolderLow++
				continue
			}
			res.Findings = append(res.Findings, fd)
		}
		if opt.KeepFiles {
			res.Files = append(res.Files, fr.info)
		}
	}
	res.Unverifiable = []Unverifiable{}
	for _, u := range unver {
		sort.Strings(u.Files)
		res.Unverifiable = append(res.Unverifiable, *u)
	}
	sort.Slice(res.Unverifiable, func(i, j int) bool { return res.Unverifiable[i].Resource < res.Unverifiable[j].Resource })
	res.Findings = append(res.Findings, crossResource(cfg, results)...)
	if opt.Ignore != nil {
		kept := res.Findings[:0]
		for _, f := range res.Findings {
			if opt.Ignore.Match(f) {
				res.Stats.Suppressed++
				continue
			}
			kept = append(kept, f)
		}
		res.Findings = kept
	}
	SortFindings(res.Findings)
	if res.Findings == nil {
		res.Findings = []Finding{}
	}
	res.Verdicts = computeVerdicts(absRoot, res.Findings, res.Resources)
	res.Stats.DurationMillis = time.Since(start).Milliseconds()
	return res, nil
}

func scanOne(f *scanFile, cfg *config) fileResult {
	fr := fileResult{info: FileInfo{Path: f.rel, Lang: f.lang}}
	resName := ""
	if f.res != nil {
		resName = f.res.info.Name
		fr.info.Resource = resName
		if relIn, err := filepath.Rel(f.res.dir, f.abs); err == nil {
			fr.info.Side = f.res.man.side(filepath.ToSlash(relIn))
			fr.relIn = filepath.ToSlash(relIn)
		}
	}
	st, err := os.Stat(f.abs)
	if err != nil || st.Size() > maxFileSize {
		fr.info.Parse = "skipped"
		fr.info.ParseError = "not readable or larger than 8 MB"
		return fr
	}
	data, err := os.ReadFile(f.abs)
	if err != nil {
		fr.info.Parse = "skipped"
		fr.info.ParseError = err.Error()
		return fr
	}
	src := string(data)
	if strings.HasPrefix(src, "FXAP") || strings.HasPrefix(src, "\x1bLua") || strings.IndexByte(src[:min(len(src), 4096)], 0) >= 0 {
		fr.info.Parse = "skipped"
		fr.info.Escrow = strings.HasPrefix(src, "FXAP")
		fr.info.ParseError = "binary file (escrow-encrypted or bytecode), not statically readable"
		return fr
	}
	var hits []hit
	var strs []strLit
	lines := strings.Split(src, "\n")
	switch f.lang {
	case "lua":
		toks, lexErr := lua.Lex(src)
		var block []lua.Stmt
		var perr error = lexErr
		if lexErr == nil {
			block, perr = lua.ParseTokens(toks)
		}
		if perr == nil {
			fr.info.Parse = "ast"
			if f.res != nil {
				fr.block, fr.lines = block, lines
			}
			hits = append(hits, analyzeLua(block, cfg.lua, resName)...)
		} else {
			fr.info.Parse = "tokens"
			fr.info.ParseError = perr.Error()
			hits = append(hits, analyzeLuaTokens(toks, cfg.lua)...)
		}
		for _, t := range toks {
			if t.Kind == lua.TString && len(t.Raw) >= 100 {
				strs = append(strs, strLit{t.Text, t.Raw, t.Line})
			}
		}
	case "js":
		toks := jsLex(src)
		for _, t := range toks {
			if t.kind == jsStr && len(t.raw) >= 100 {
				strs = append(strs, strLit{t.text, t.raw, t.line})
			}
		}
		maxLen := 0
		for _, l := range lines {
			if len(l) > maxLen {
				maxLen = len(l)
			}
		}
		minified := maxLen > 2000
		if root, perr := jsParse(toks); perr == nil {
			// Nachlader auf dem Syntaxbaum, die übrigen JS-Detektoren weiter auf Tokens
			fr.info.Parse = "ast"
			astHits, complete := analyzeJSAst(root, cfg.js, minified)
			hits = append(hits, astHits...)
			if complete {
				hits = append(hits, analyzeJS(toks, cfg.jsNoLoader, resName, minified)...)
			} else {
				fr.info.ParseError = "syntax tree analysis aborted because of file size, token analysis added"
				hits = append(hits, analyzeJS(toks, cfg.js, resName, minified)...)
			}
		} else {
			fr.info.Parse = "tokens"
			fr.info.ParseError = perr.Error()
			hits = append(hits, analyzeJS(toks, cfg.js, resName, minified)...)
		}
	}
	hits = append(hits, textHits(src, f.lang, lines, strs, cfg.text)...)
	if len(hits) == 0 {
		return fr
	}
	seen := map[string]bool{}
	for _, h := range hits {
		sev := h.sev
		if sev == "" {
			sev = h.rule.Severity
		}
		fd := Finding{File: f.rel, Line: h.line, RuleID: h.rule.ID, Severity: sev, Reason: h.reason, Resource: resName}
		if h.line >= 1 && h.line <= len(lines) {
			fd.Snippet = clip(strings.TrimRight(lines[h.line-1], "\r"), 200)
		}
		key := fd.RuleID + ":" + fd.Reason + ":" + itoa(fd.Line)
		if seen[key] {
			continue
		}
		seen[key] = true
		fr.findings = append(fr.findings, fd)
		fr.keys = append(fr.keys, contextKey(lines, h.line))
	}
	return fr
}

const crossFileNote = " The data flow spans several files of the resource (shared global environment, event, export or require)."

// groupPass wertet die Lua-Dateien einer Ressource je Seite gemeinsam aus und
// ergänzt Funde, die erst über Dateigrenzen hinweg sichtbar werden.
func groupPass(files []*scanFile, results []fileResult, cfg *config, workers int) {
	byRes := map[*resource][]int{}
	for i, f := range files {
		if f.res != nil && results[i].block != nil {
			byRes[f.res] = append(byRes[f.res], i)
		}
	}
	type job struct {
		res *resource
		idx []int
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				for _, side := range []string{"server", "client"} {
					var idx []int
					own := 0
					for _, i := range j.idx {
						switch results[i].info.Side {
						case side:
							own++
							idx = append(idx, i)
						case "shared", "unlisted":
							idx = append(idx, i)
						}
					}
					// unlisted-Dateien allein bilden die Server-Gruppe mit, sonst gäbe es für
					// Ressourcen ohne lesbares Manifest gar keine Gruppe
					if len(idx) < 2 || (own == 0 && side == "client") {
						continue
					}
					blocks := make([][]lua.Stmt, len(idx))
					names := make([]string, len(idx))
					for k, i := range idx {
						blocks[k], names[k] = results[i].block, results[i].relIn
					}
					hits := analyzeLuaGroup(blocks, names, cfg.lua, j.res.info.Name)
					for k, i := range idx {
						fr := &results[i]
						for _, h := range hits[k] {
							sev := h.sev
							if sev == "" {
								sev = h.rule.Severity
							}
							dup := false
							for n := range fr.findings {
								fd := &fr.findings[n]
								if fd.RuleID == h.rule.ID && fd.Line == h.line {
									dup = true
									if h.refines && fd.Severity != sev {
										fd.Severity = sev
										fd.Reason = h.reason + crossFileNote
									}
									break
								}
							}
							if dup {
								continue
							}
							fd := Finding{File: files[i].rel, Line: h.line, RuleID: h.rule.ID, Severity: sev,
								Reason: h.reason + crossFileNote, Resource: j.res.info.Name}
							if h.line >= 1 && h.line <= len(fr.lines) {
								fd.Snippet = clip(strings.TrimRight(fr.lines[h.line-1], "\r"), 200)
							}
							fr.findings = append(fr.findings, fd)
							fr.keys = append(fr.keys, contextKey(fr.lines, h.line))
						}
					}
				}
			}
		}()
	}
	for r, idx := range byRes {
		if len(idx) >= 2 {
			jobs <- job{r, idx}
		}
	}
	close(jobs)
	wg.Wait()
	for i := range results {
		results[i].block, results[i].lines = nil, nil
	}
}

// devFolders enthalten Werkzeuge für Entwicklung und CI (GitHub Actions, Editor-Einstellungen).
// Ein FiveM-Server lädt daraus keine Skripte. Niedrige Funde dort werden nur gezählt;
// mittlere und höhere bleiben sichtbar, falls eine Ressource Code von dort nachlädt.
var devFolders = []string{".github", ".vscode", ".idea"}

func inDevFolder(rel string) bool {
	p := "/" + strings.ReplaceAll(rel, "\\", "/")
	for _, d := range devFolders {
		if strings.Contains(p, "/"+d+"/") {
			return true
		}
	}
	return false
}

// scanOneSafe fängt einen Absturz der Analyse ab. Die Datei zählt dann als nicht prüfbar,
// der Scan der übrigen Dateien läuft weiter. Ein Scanner, der an einer präparierten Datei
// abstürzt, wäre selbst ein Weg, ihn zu umgehen.
func scanOneSafe(f *scanFile, cfg *config) (fr fileResult) {
	defer func() {
		if r := recover(); r != nil {
			fr = fileResult{}
			fr.info.Path = f.rel
			fr.info.Lang = f.lang
			if f.res != nil {
				fr.info.Resource = f.res.info.Name
			}
			fr.info.Parse = "skipped"
			fr.info.ParseError = fmt.Sprintf("internal analysis error, file not checked: %v", r)
		}
	}()
	return scanOne(f, cfg)
}
