package engine

import (
	"path"
	"regexp"
	"strings"

	"latch/internal/lua"
)

// ManifestNames sind die Dateinamen, an denen eine Ressource erkannt wird.
var ManifestNames = []string{"fxmanifest.lua", "__resource.lua"}

type manifest struct {
	server, client, shared []string
	// files: files, ui_page, loadscreen, data_file usw. Diese Dateien lädt FiveM ebenfalls
	// (Oberfläche im Browser des Clients, Datendateien).
	files []string
	// ok: Manifest ließ sich parsen und nennt mindestens ein Skript. Nur dann darf der
	// Scanner daraus schließen, dass eine nicht genannte Datei nicht ausgeführt wird.
	ok bool
}

// parseManifest liest die Skriptlisten aus fxmanifest.lua/__resource.lua.
// Das Manifest wird geparst, nicht ausgeführt.
func parseManifest(src string) (m manifest) {
	// benannter Rückgabewert, damit das defer unten ok setzen kann
	block, err := lua.Parse(src)
	if err != nil {
		return m
	}
	defer func() { m.ok = len(m.server)+len(m.client)+len(m.shared) > 0 }()
	for _, s := range block {
		cs, ok := s.(*lua.CallStmt)
		if !ok {
			continue
		}
		call, ok := cs.Call.(*lua.CallExpr)
		if !ok {
			continue
		}
		name, ok := call.Fn.(*lua.NameExpr)
		if !ok {
			continue
		}
		var list []string
		for _, a := range call.Args {
			switch v := a.(type) {
			case *lua.StringExpr:
				list = append(list, v.Value)
			case *lua.TableExpr:
				for _, f := range v.Fields {
					if sv, ok := f.Value.(*lua.StringExpr); ok {
						list = append(list, sv.Value)
					}
				}
			}
		}
		switch name.Name {
		case "server_script", "server_scripts":
			m.server = append(m.server, list...)
		case "client_script", "client_scripts":
			m.client = append(m.client, list...)
		case "shared_script", "shared_scripts":
			m.shared = append(m.shared, list...)
		case "file", "files", "ui_page", "loadscreen", "data_file", "this_is_a_map":
			m.files = append(m.files, list...)
		}
	}
	return m
}

// globMatch prüft einen FiveM-Glob (*, **) gegen einen relativen Pfad.
func globMatch(pattern, rel string) bool {
	pattern = strings.TrimPrefix(path.Clean(strings.ReplaceAll(pattern, "\\", "/")), "./")
	if strings.HasPrefix(pattern, "@") {
		return false
	}
	var sb strings.Builder
	sb.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '*' && i+1 < len(pattern) && pattern[i+1] == '*':
			sb.WriteString(".*")
			i++
			if i+1 < len(pattern) && pattern[i+1] == '/' {
				i++
			}
		case c == '*':
			sb.WriteString("[^/]*")
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString("$")
	re, err := regexp.Compile(sb.String())
	if err != nil {
		return false
	}
	return re.MatchString(rel)
}

func (m manifest) side(rel string) string {
	match := func(list []string) bool {
		for _, p := range list {
			if globMatch(p, rel) {
				return true
			}
		}
		return false
	}
	switch {
	case match(m.server):
		return "server"
	case match(m.shared):
		return "shared"
	case match(m.client):
		return "client"
	}
	return "unlisted"
}

// loaded meldet, ob FiveM die Datei laut Manifest lädt: als Skript, als Datei für
// Oberfläche oder Daten, oder als Manifest selbst.
func (m manifest) loaded(rel string) bool {
	if m.side(rel) != "unlisted" {
		return true
	}
	for _, mn := range ManifestNames {
		if strings.EqualFold(rel, mn) {
			return true
		}
	}
	for _, p := range m.files {
		if globMatch(p, rel) {
			return true
		}
	}
	return false
}
