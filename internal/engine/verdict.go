package engine

import (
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
	reShadyHost = regexp.MustCompile(`(?i)https?://\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}|pastebin\.com/raw|hastebin|paste\.ee/r|cdn\.discordapp\.com/attachments|rentry\.(co|org)/[^\s'"]*/raw`)
)

func isLoader(id string) bool { return id == "LUA-LOADER-001" || id == "JS-LOADER-001" }

// computeVerdicts bewertet jede Ressource mit mindestens einem hohen oder kritischen Fund.
func computeVerdicts(root string, findings []Finding) []Verdict {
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
		if v, ok := verdictFor(root, name, fs); ok {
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

func verdictFor(root, name string, fs []Finding) (Verdict, bool) {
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
	v.File, v.Line = core.File, core.Line

	// 2. Verstecken: Indizien, dass jemand nicht will, dass man es sieht.
	if loader && strings.Contains(core.Reason, "obfuscated") {
		add(25, "the call that runs the code is disguised")
	}
	if src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(core.File))); err == nil && len(src) < 8<<20 {
		s := string(src)
		switch {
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
	}
	if has("OBF-HIDDEN-001") != nil {
		add(25, "code is pushed out of view behind long runs of whitespace")
	}
	for i := range fs {
		if (fs[i].RuleID == "OBF-ENTROPY-001" || fs[i].RuleID == "OBF-LONGLINE-001") && fs[i].Severity != "low" && fs[i].File == core.File {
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
