package engine

import (
	"latch/hashdb"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Verdict ist die Einschätzung je Ressource: Wie sicher ist es, dass hier nicht nur
// riskanter Code steht, sondern eine absichtlich versteckte Backdoor?
//
// Ein einzelner Fund reicht dafür nie. Die Einschätzung zählt Indizien zusammen, die
// bei ehrlichem Code fast nie gemeinsam auftreten: Code aus dem Netz ausführen UND das
// verstecken. Die Stufen sind bewusst streng, damit "confirmed" und "likely" so gut wie
// keine Fehlalarme haben; alles andere bleibt "suspicious" und heißt: selbst lesen.
type Verdict struct {
	Resource string `json:"resource"`
	// Level: "confirmed" (Score ab 90), "likely" (ab 75), "suspicious" (darunter)
	Level   string   `json:"level"`
	Score   int      `json:"score"`
	Signals []Signal `json:"signals"`
	File    string   `json:"file,omitempty"` // Datei mit dem stärksten Indiz
	Line    int      `json:"line,omitempty"`
}

// Signal ist ein einzelnes Indiz mit seinem Gewicht.
type Signal struct {
	Points int    `json:"points"`
	Text   string `json:"text"`
}

const (
	scoreConfirmed = 90
	scoreLikely    = 75
)

var (
	// Zeichenketten, die erst zur Laufzeit zusammengesetzt werden
	reCharCodes  = regexp.MustCompile(`string\.char\s*\(\s*\d+\s*(,\s*\d+\s*){3,}|String\.fromCharCode|\{\s*\d{2,3}\s*(,\s*\d{2,3}\s*){7,}`)
	reHexEscapes = regexp.MustCompile(`(\\x[0-9a-fA-F]{2}){6,}|(\\\d{2,3}){6,}|(\\u00[0-9a-fA-F]{2}){6,}`)
	reDecode     = regexp.MustCompile(`\batob\s*\(|Buffer\.from\([^)]{0,200}['"](base64|hex)['"]|base64[._]?[dD]ecode|\bbxor\b|\^\s*0x[0-9a-fA-F]+`)
	// Ziele, die ehrlicher Code so gut wie nie zum Nachladen von Code benutzt
	reBundle   = regexp.MustCompile(`__webpack_require__|__webpack_modules__|\b__commonJS\(|\b__toESM\(|\bparcelRequire\b`)
	reWebhook  = regexp.MustCompile(`(?i)discord(app)?\.com/api/webhooks`)
	reLongWait = regexp.MustCompile(`\b(Wait|Citizen\.Wait)\s*\(\s*\d{4,}\s*\)|set(Timeout|Interval)\s*\([^;]{0,400},\s*\d{4,}\s*\)|SetTimeout\s*\(\s*\d{4,}`)
	// Code, der hinter einer langen Leerzeichenfolge steht und selbst Code ausführt
	reHiddenTail = regexp.MustCompile(`[ \t]{60,}(\S.*)$`)
	reRunsCode   = regexp.MustCompile(`\b(load|loadstring|RunString|eval|Function)\s*\(|\bPerformHttpRequest\s*\(`)
	reShadyHost  = regexp.MustCompile(`(?i)https?://\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}|pastebin\.com/raw|hastebin|paste\.ee/r|cdn\.discordapp\.com/attachments|rentry\.(co|org)/[^\s'"]*/raw`)
)

func isLoader(id string) bool { return id == "LUA-LOADER-001" || id == "JS-LOADER-001" }

// computeVerdicts bewertet jede Ressource mit mindestens einem hohen oder kritischen Fund.
func computeVerdicts(root string, findings []Finding, resources []ResourceInfo) []Verdict {
	resPath := map[string]string{}
	for _, r := range resources {
		resPath[r.Name] = filepath.ToSlash(r.Path)
	}
	// die mitgelieferte Datenbank bekannter Originale, rein lokal
	db, _ := hashdb.Load("")
	by := map[string][]Finding{}
	for _, f := range findings {
		key := f.Resource
		if key == "" {
			key = filepath.ToSlash(filepath.Dir(f.File))
		}
		by[key] = append(by[key], f)
	}
	out := []Verdict{}
	for name, fs := range by {
		if v, ok := verdictFor(root, name, fs, resPath[name], db); ok {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Resource < out[j].Resource
	})
	return out
}

// originalCheck vergleicht eine Ressource mit den bekannten Originalen gleichen Namens.
// Es sucht das Release, das am besten passt. Nur wenn fast alle Dateien damit
// übereinstimmen (die Ressource also wirklich dieses Release ist und nicht eine andere
// Version), sagt es etwas aus, dass einzelne Dateien abweichen.
type originalCheck struct {
	version string
	files   map[string]string // Hashes des passenden Releases
	local   map[string]string
}

func checkOriginal(db *hashdb.DB, name, absDir string) *originalCheck {
	if db == nil || absDir == "" {
		return nil
	}
	e := db.Entries[strings.ToLower(name)]
	if e == nil {
		return nil
	}
	local, err := hashdb.HashDir(absDir)
	if err != nil {
		return nil
	}
	var best *originalCheck
	bestSame := -1
	for _, rel := range e.Releases {
		same, both := 0, 0
		for f, h := range rel.Files {
			if lh, ok := local[f]; ok {
				both++
				if lh == h {
					same++
				}
			}
		}
		// mindestens 3 gemeinsame Dateien, höchstens eine oder 10 Prozent davon verändert
		if both >= 3 && both-same <= max(1, both/10) && same > bestSame {
			bestSame = same
			best = &originalCheck{version: rel.Version, files: rel.Files, local: local}
		}
	}
	return best
}

// state: "original", "modified" (im Release vorhanden, anderer Inhalt) oder "added".
func (c *originalCheck) state(relInRes string) string {
	h, ok := c.files[relInRes]
	switch {
	case !ok:
		return "added"
	case h == c.local[relInRes]:
		return "original"
	}
	return "modified"
}

func verdictFor(root, name string, fs []Finding, resDir string, db *hashdb.DB) (Verdict, bool) {
	v := Verdict{Resource: name}
	add := func(points int, text string) {
		v.Score += points
		v.Signals = append(v.Signals, Signal{points, text})
	}
	has := func(id string, minSev ...string) *Finding {
		for i := range fs {
			if fs[i].RuleID != id {
				continue
			}
			if len(minSev) == 0 {
				return &fs[i]
			}
			for _, s := range minSev {
				if fs[i].Severity == s {
					return &fs[i]
				}
			}
		}
		return nil
	}

	// 1. Der Kern: Was tut der Code Gefährliches? Nur Funde in Dateien, die FiveM
	// wirklich ausführt (gesenkte Funde sind "low" und zählen nicht).
	var core *Finding
	for i := range fs {
		if isLoader(fs[i].RuleID) && fs[i].Severity == "critical" {
			core = &fs[i]
			break
		}
	}
	loader := core != nil
	switch {
	case loader:
		add(60, "runs code it downloads from the network")
	case has("LUA-LOADER-001", "high") != nil:
		core = has("LUA-LOADER-001", "high")
		add(45, "network request next to a disguised load call")
	case has("SECRET-EXFIL-001", "high") != nil:
		core = has("SECRET-EXFIL-001", "high")
		add(55, "sends server secrets to an outside address")
	case has("LUA-EVENT-RCE-001", "high") != nil:
		core = has("LUA-EVENT-RCE-001", "high")
		add(50, "runs code that any client can send")
	case has("IOC-MARKER-001") != nil:
		core = has("IOC-MARKER-001")
	case has("ACE-GRANT-001", "high") != nil:
		core = has("ACE-GRANT-001", "high")
		add(40, "gives admin rights to a fixed ID")
	case has("EXEC-SHELL-001", "high") != nil:
		core = has("EXEC-SHELL-001", "high")
		add(25, "runs operating system commands")
	case has("FS-WRITE-001", "high") != nil:
		core = has("FS-WRITE-001", "high")
		add(20, "writes into other resources or server files")
	case has("OBF-HIDDEN-001") != nil:
		core = has("OBF-HIDDEN-001")
	default:
		return v, false
	}
	// Bekannte Ressource, die bis auf einzelne Dateien dem Original entspricht, und der
	// gefährliche Code sitzt genau in einer Datei, die nicht aus dem Original stammt:
	// so sieht eine nachträglich infizierte Ressource aus.
	oc := checkOriginal(db, name, filepath.Join(root, filepath.FromSlash(resDir)))
	prefix := strings.TrimSuffix(resDir, "/") + "/"
	if oc != nil && resDir != "" {
		for i := range fs {
			f := &fs[i]
			if f.Severity != "critical" && f.Severity != "high" {
				continue
			}
			if !isLoader(f.RuleID) && f.RuleID != "SECRET-EXFIL-001" && f.RuleID != "LUA-EVENT-RCE-001" {
				continue
			}
			st := oc.state(strings.TrimPrefix(filepath.ToSlash(f.File), prefix))
			if st == "original" {
				continue
			}
			core = f
			if st == "modified" {
				add(35, "this file differs from the original "+name+" "+oc.version+", the rest of the resource matches it")
			} else {
				add(35, "this file is not part of the original "+name+" "+oc.version+", the rest of the resource matches it")
			}
			break
		}
		// Der Fund steckt in einer Datei, die Byte für Byte dem bekannten Original entspricht:
		// das ist der Code des Autors selbst und keine nachträglich eingebaute Backdoor.
		if oc.state(strings.TrimPrefix(filepath.ToSlash(core.File), prefix)) == "original" {
			return v, false
		}
	}
	v.File, v.Line = core.File, core.Line

	coreBundled := false
	if src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(core.File))); err == nil && len(src) < 8<<20 {
		coreBundled = reBundle.Match(src)
	}

	// 2. Verstecken: Indizien, dass jemand nicht will, dass man es sieht.
	if loader && strings.Contains(core.Reason, "obfuscated") {
		add(25, "the call that runs the code is disguised")
	}
	if src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(core.File))); err == nil && len(src) < 8<<20 {
		s := string(src)
		// In gebündelten Bibliotheken stecken Zeichentabellen und Dekoder ganz legal.
		bundled := reBundle.MatchString(s)
		switch {
		case bundled:
		case reCharCodes.MatchString(s):
			add(20, "strings in the same file are built from character codes")
		case reHexEscapes.MatchString(s):
			add(20, "strings in the same file are written as escape codes")
		case reDecode.MatchString(s):
			add(15, "strings in the same file are decoded at runtime")
		}
		if loader && reShadyHost.MatchString(s) {
			add(15, "loads from a paste site, a Discord attachment or a bare IP address")
		}
		if loader && reLongWait.MatchString(s) {
			add(10, "waits before it fetches the code")
		}
		if core.RuleID == "SECRET-EXFIL-001" && reWebhook.MatchString(s) {
			add(20, "the secrets go to a Discord webhook")
		}
	}
	if h := has("OBF-HIDDEN-001"); h != nil {
		add(25, "code is pushed out of view behind long runs of whitespace")
		if hiddenRunsCode(root, fs) {
			add(30, "the hidden code loads or runs further code")
		}
	}
	for i := range fs {
		if (fs[i].RuleID == "OBF-ENTROPY-001" || fs[i].RuleID == "OBF-LONGLINE-001") && fs[i].Severity != "low" && fs[i].File == core.File && !coreBundled {
			add(15, "the same file contains packed or unreadable code")
			break
		}
	}

	// 3. Bestätigung von außen
	if has("IOC-MARKER-001") != nil {
		add(40, "contains a name known from a documented backdoor family")
	}
	if has("SPREAD-001") != nil {
		add(25, "the identical code sits in other resources too")
	}
	if loader && has("SECRET-EXFIL-001", "high") != nil {
		add(10, "also sends server secrets out")
	}

	if v.Score > 99 {
		v.Score = 99
	}
	switch {
	case v.Score >= scoreConfirmed:
		v.Level = "confirmed"
	case v.Score >= scoreLikely:
		v.Level = "likely"
	default:
		v.Level = "suspicious"
	}
	return v, true
}

// hiddenRunsCode prüft die Zeilen der OBF-HIDDEN-Funde: Steht im unsichtbaren Teil ein Aufruf,
// der Code ausführt oder nachlädt, ist das kein Formatierungsunfall mehr.
func hiddenRunsCode(root string, fs []Finding) bool {
	for i := range fs {
		if fs[i].RuleID != "OBF-HIDDEN-001" {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(fs[i].File)))
		if err != nil || len(src) > 8<<20 {
			continue
		}
		lines := strings.Split(string(src), "\n")
		if fs[i].Line < 1 || fs[i].Line > len(lines) {
			continue
		}
		if m := reHiddenTail.FindStringSubmatch(lines[fs[i].Line-1]); m != nil && reRunsCode.MatchString(m[1]) {
			return true
		}
	}
	return false
}
