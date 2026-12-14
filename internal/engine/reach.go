package engine

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"latch/rules"
)

// Erreichbarkeit: Führt FiveM eine Datei überhaupt aus?
//
// Repos auf GitHub enthalten neben der Ressource oft Build-Skripte, CI-Aktionen oder
// Demo-Werkzeuge (build.js, scripts/*.mjs, .github/actions/*.js). Die laufen auf dem
// Rechner des Entwicklers, nie auf dem Server. Funde darin werden auf niedrig gesetzt,
// aber nur, wenn das sicher ist:
//
//   - Die Ressource hat ein lesbares Manifest, das Skripte nennt.
//   - Die Datei steht nicht im Manifest (Skripte, files, ui_page usw.).
//   - Kein ausgeführtes Skript der Ressource lädt sie nach. Nachladen per
//     LoadResourceFile, require, import usw. mit festem Pfad wird verfolgt; mit einem
//     Pfad, der sich statisch nicht auflösen lässt, gilt jede Datei dieser Sprache als
//     erreichbar und nichts wird abgestuft.
//
// Dateien außerhalb jeder Ressource (kein Manifest darüber) werden ebenfalls abgestuft,
// aber nur, wenn der Scan überhaupt Ressourcen gefunden hat. Wer nur einen Unterordner
// ohne Manifest scannt, bekommt die volle Stufe.

const (
	noteNotListed = " The file is not listed in the resource manifest and no script of the resource loads it, so FiveM does not run it (typical for build, CI or demo scripts)."
	noteOutside   = " The file is not inside a FiveM resource (no fxmanifest.lua above it), so FiveM does not run it (typical for source repos that generate the manifest at build time)."
)

var (
	reLuaLoadRes    = regexp.MustCompile(`LoadResourceFile\s*\(`)
	reLuaLoadResLit = regexp.MustCompile(`LoadResourceFile\s*\(\s*[^,()]*,\s*['"]([^'"\n]+)['"]`)
	reLuaRequire    = regexp.MustCompile(`(?:^|[^\w.])(?:lib\.)?require\s*[(]?`)
	reLuaRequireLit = regexp.MustCompile(`(?:^|[^\w.])(?:lib\.)?require\s*[(]?\s*['"]([^'"\n]+)['"]`)
	reLuaOtherLoad  = regexp.MustCompile(`\b(?:dofile|loadfile|io\.open|io\.lines)\b`)

	reJSRelLit = regexp.MustCompile(`(?:require\s*\(\s*|import\s*\(\s*|from\s*|import\s+)['"](\.{1,2}/[^'"\n]+)['"]`)
	reJSDynReq = regexp.MustCompile(`\b(?:require|import)\s*\(\s*[^'"\s)]`)
	reJSRead   = regexp.MustCompile(`\b(?:readFile|readFileSync|LoadResourceFile)\b`)
	reJSExec   = regexp.MustCompile(`\b(?:eval|Function|vm|runInThisContext|runInNewContext)\b`)
)

type reach struct {
	files  map[string]bool // Pfade relativ zur Ressource, die FiveM ausführt oder nachlädt
	luaAll bool            // ein Lua-Skript lädt mit nicht auflösbarem Pfad nach
	jsAll  bool            // ein JS-Skript lädt mit nicht auflösbarem Pfad nach
}

func (r *reach) runs(rel, lang string) bool {
	if r.files[rel] {
		return true
	}
	return (lang == "lua" && r.luaAll) || (lang == "js" && r.jsAll)
}

// computeReach sammelt die Dateien einer Ressource, die FiveM ausführt, und verfolgt
// das Nachladen von dort aus. Gelesen werden nur Dateien, die ohnehin ausgeführt werden.
func computeReach(r *resource, members []*scanFile) *reach {
	rc := &reach{files: map[string]bool{}}
	byRel := map[string]*scanFile{}
	var queue []string
	for _, f := range members {
		relIn, err := filepath.Rel(r.dir, f.abs)
		if err != nil {
			continue
		}
		relIn = filepath.ToSlash(relIn)
		byRel[relIn] = f
		if r.man.loaded(relIn) {
			rc.files[relIn] = true
			queue = append(queue, relIn)
		}
	}
	add := func(rel string) {
		rel = strings.TrimPrefix(path.Clean(rel), "./")
		if !rc.files[rel] {
			rc.files[rel] = true
			if byRel[rel] != nil {
				queue = append(queue, rel)
			}
		}
	}
	for len(queue) > 0 {
		rel := queue[0]
		queue = queue[1:]
		f := byRel[rel]
		if f == nil {
			continue
		}
		data, err := os.ReadFile(f.abs)
		if err != nil || len(data) > maxFileSize {
			continue
		}
		src := string(data)
		switch f.lang {
		case "lua":
			lits := reLuaLoadResLit.FindAllStringSubmatch(src, -1)
			if len(reLuaLoadRes.FindAllStringIndex(src, -1)) > len(lits) {
				rc.luaAll = true
			}
			for _, m := range lits {
				add(m[1])
			}
			reqs := reLuaRequireLit.FindAllStringSubmatch(src, -1)
			if len(reLuaRequire.FindAllStringIndex(src, -1)) > len(reqs) {
				rc.luaAll = true
			}
			for _, m := range reqs {
				mod := m[1]
				if strings.HasPrefix(mod, "@") {
					// @ressource/pfad oder @ressource.modul: nur den Pfad in der Ressource nehmen
					if i := strings.IndexAny(mod, "/."); i > 0 {
						mod = mod[i+1:]
					}
				}
				mod = strings.TrimSuffix(mod, ".lua")
				add(strings.ReplaceAll(mod, ".", "/") + ".lua")
				add(strings.ReplaceAll(mod, ".", "/") + "/init.lua")
			}
			if reLuaOtherLoad.MatchString(src) {
				rc.luaAll = true
			}
		case "js":
			if reJSDynReq.MatchString(src) || (reJSRead.MatchString(src) && reJSExec.MatchString(src)) {
				rc.jsAll = true
			}
			dir := path.Dir(rel)
			for _, m := range reJSRelLit.FindAllStringSubmatch(src, -1) {
				p := path.Join(dir, m[1])
				for _, c := range []string{p, p + ".js", p + ".mjs", p + ".cjs", p + "/index.js"} {
					add(c)
				}
			}
		}
	}
	return rc
}

// applyReach stuft Funde in Dateien ab, die FiveM nicht ausführt. Gibt die Zahl der
// abgestuften Funde zurück.
func applyReach(files []*scanFile, results []fileResult, anyResource bool) int {
	members := map[*resource][]*scanFile{}
	for _, f := range files {
		if f.res != nil {
			members[f.res] = append(members[f.res], f)
		}
	}
	cache := map[*resource]*reach{}
	lowered := 0
	for i := range results {
		fr := &results[i]
		if len(fr.findings) == 0 {
			continue
		}
		f := files[i]
		note := ""
		switch {
		case f.res == nil:
			if !anyResource {
				continue
			}
			note = noteOutside
		case !f.res.man.ok:
			continue
		default:
			rc := cache[f.res]
			if rc == nil {
				rc = computeReach(f.res, members[f.res])
				cache[f.res] = rc
			}
			relIn, err := filepath.Rel(f.res.dir, f.abs)
			if err != nil || rc.runs(filepath.ToSlash(relIn), f.lang) {
				continue
			}
			note = noteNotListed
		}
		for n := range fr.findings {
			fd := &fr.findings[n]
			if rules.SeverityRank(fd.Severity) > rules.SeverityRank("low") {
				fd.Severity = "low"
				lowered++
			}
			fd.Reason += note
		}
	}
	return lowered
}
