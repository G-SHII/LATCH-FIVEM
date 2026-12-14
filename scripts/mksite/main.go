// mksite baut aus reports/*.md eine statische Webseite (für GitHub Pages).
// Nur Standardbibliothek, kein JavaScript, keine fremden Schriften oder Bilder.
//
//	go run ./scripts/mksite <Zielordner>
package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const repoURL = "https://github.com/G-SHII/LATCH-FIVEM"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mksite <output dir>")
		os.Exit(2)
	}
	if err := build("reports", os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "mksite:", err)
		os.Exit(1)
	}
}

func build(src, out string) error {
	files, err := filepath.Glob(filepath.Join(src, "*.md"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	n := 0
	for _, f := range files {
		base := filepath.Base(f)
		if base == "TEMPLATE.md" {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		md := strings.ReplaceAll(string(data), "\r\n", "\n")
		home := base == "README.md"
		name := strings.TrimSuffix(base, ".md") + ".html"
		if home {
			name = "index.html"
		}
		title, body := render(md)
		if err := os.WriteFile(filepath.Join(out, name), []byte(page(title, body, home)), 0o644); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("no reports found in %s", src)
	}
	// GitHub Pages soll die Dateien unverändert ausliefern
	return os.WriteFile(filepath.Join(out, ".nojekyll"), nil, 0o644)
}

var (
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	reCode   = regexp.MustCompile("`([^`]+)`")
	reBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reBare   = regexp.MustCompile(`(^|[\s(])(https://[^\s<)]+)`)
	reOrder  = regexp.MustCompile(`^\d+\.\s+`)
	reTabSep = regexp.MustCompile(`^\|[\s:|-]+\|$`)
)

// href macht aus Verweisen zwischen den Markdown-Dateien Verweise zwischen den Seiten.
func href(u string) string {
	switch {
	case strings.HasPrefix(u, "https://"), strings.HasPrefix(u, "#"):
		return u
	case strings.Contains(u, "issues/new"):
		return repoURL + u[strings.Index(u, "/issues/new"):]
	case u == "README.md":
		return "index.html"
	case strings.HasSuffix(u, ".md") && !strings.Contains(u, "/"):
		return strings.TrimSuffix(u, ".md") + ".html"
	}
	// alles andere liegt im Repository
	return repoURL + "/blob/main/reports/" + u
}

func inline(s string) string {
	s = html.EscapeString(s)
	// Code zuerst sichern, damit darin nichts weiter ersetzt wird
	var codes []string
	s = reCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+m[1:len(m)-1]+"</code>")
		return fmt.Sprintf("\x00%d\x00", len(codes)-1)
	})
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		return `<a href="` + href(html.UnescapeString(p[2])) + `">` + p[1] + `</a>`
	})
	s = reBare.ReplaceAllString(s, `$1<a href="$2">$2</a>`)
	s = reBold.ReplaceAllString(s, "<strong>$1</strong>")
	for i, c := range codes {
		s = strings.Replace(s, fmt.Sprintf("\x00%d\x00", i), c, 1)
	}
	return s
}

func cells(line string) []string {
	line = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// render wandelt den kleinen Markdown-Umfang der Berichte um: Überschriften, Absätze,
// Listen, Tabellen, eingerückte Codeblöcke. Liefert den Titel (erste Überschrift) und HTML.
func render(md string) (string, string) {
	var b strings.Builder
	title := ""
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); {
		l := lines[i]
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			i++
		case strings.HasPrefix(l, "# "):
			title = strings.TrimPrefix(l, "# ")
			fmt.Fprintf(&b, "<h1>%s</h1>\n", inline(title))
			i++
		case strings.HasPrefix(l, "## "):
			fmt.Fprintf(&b, "<h2>%s</h2>\n", inline(strings.TrimPrefix(l, "## ")))
			i++
		case strings.HasPrefix(l, "    "):
			var code []string
			for i < len(lines) && (strings.HasPrefix(lines[i], "    ") || strings.TrimSpace(lines[i]) == "") {
				code = append(code, strings.TrimPrefix(lines[i], "    "))
				i++
			}
			fmt.Fprintf(&b, "<pre>%s</pre>\n", html.EscapeString(strings.TrimRight(strings.Join(code, "\n"), "\n ")))
		case strings.HasPrefix(t, "|"):
			head := cells(l)
			i++
			if i < len(lines) && reTabSep.MatchString(strings.TrimSpace(lines[i])) {
				i++
			}
			keyval := strings.Join(head, "") == ""
			if keyval {
				b.WriteString(`<table class="facts">`)
			} else {
				b.WriteString("<table><tr>")
				for _, c := range head {
					fmt.Fprintf(&b, "<th>%s</th>", inline(c))
				}
				b.WriteString("</tr>")
			}
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				b.WriteString("<tr>")
				for j, c := range cells(lines[i]) {
					if keyval && j == 0 {
						fmt.Fprintf(&b, "<th>%s</th>", inline(c))
					} else {
						fmt.Fprintf(&b, "<td>%s</td>", inline(c))
					}
				}
				b.WriteString("</tr>")
				i++
			}
			b.WriteString("</table>\n")
		case strings.HasPrefix(t, "- "), reOrder.MatchString(t):
			tag := "ul"
			if reOrder.MatchString(t) {
				tag = "ol"
			}
			fmt.Fprintf(&b, "<%s>\n", tag)
			for i < len(lines) {
				t = strings.TrimSpace(lines[i])
				var item string
				switch {
				case tag == "ul" && strings.HasPrefix(t, "- "):
					item = t[2:]
				case tag == "ol" && reOrder.MatchString(t):
					item = reOrder.ReplaceAllString(t, "")
				}
				if item == "" {
					break
				}
				i++
				// Fortsetzungszeilen eines Punktes sind eingerückt
				for i < len(lines) && strings.HasPrefix(lines[i], "  ") && strings.TrimSpace(lines[i]) != "" &&
					!strings.HasPrefix(strings.TrimSpace(lines[i]), "- ") && !reOrder.MatchString(strings.TrimSpace(lines[i])) {
					item += " " + strings.TrimSpace(lines[i])
					i++
				}
				fmt.Fprintf(&b, "<li>%s</li>\n", inline(item))
			}
			fmt.Fprintf(&b, "</%s>\n", tag)
		default:
			var p []string
			for i < len(lines) {
				t = strings.TrimSpace(lines[i])
				if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") || strings.HasPrefix(t, "- ") || reOrder.MatchString(t) {
					break
				}
				p = append(p, t)
				i++
			}
			fmt.Fprintf(&b, "<p>%s</p>\n", inline(strings.Join(p, " ")))
		}
	}
	return title, b.String()
}

func page(title, body string, home bool) string {
	back := `<a class="back" href="index.html">&larr; All reports</a>`
	if home {
		back = ""
	}
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + html.EscapeString(title) + ` · Latch for FiveM</title>
<style>` + css + `</style>
</head>
<body>
<header><div class="wrap bar">
<a class="brand" href="index.html">` + shield + `<b>LATCH</b><span>for FiveM · reports</span></a>
<nav><a href="` + repoURL + `">Scanner on GitHub</a><a class="btn" href="` + repoURL + `/issues/new?template=suspicious-resource.yml">Report a resource</a></nav>
</div></header>
<main class="wrap">
` + back + `
` + body + `</main>
<footer><div class="wrap">Latch for FiveM is a free, static backdoor scanner. Reports follow the <a href="index.html">rules on the front page</a>. Corrections: <a href="` + repoURL + `/issues">open an issue</a>.</div></footer>
</body>
</html>
`
}

const shield = `<svg viewBox="0 0 24 24" width="30" height="30" aria-hidden="true"><path d="M12 2 4 5v6c0 5 3.4 9.3 8 11 4.6-1.700 8-6 8-11V5z" fill="#0f2a33" stroke="#5eead4" stroke-width="1.500"/><rect x="8.500" y="11" width="7" height="5.500" rx="1.200" fill="#5eead4"/><path d="M10 11V9.200a2 2 0 0 1 4 0V11" fill="none" stroke="#5eead4" stroke-width="1.500"/></svg>`

const css = `
:root{--bg:#0b0f14;--card:#131a22;--line:#222c38;--text:#e6edf3;--muted:#8b98a8;--accent:#5eead4;--crit:#ff6b6b}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font:16px/1.650 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
.wrap{max-width:860px;margin:0 auto;padding:0 22px}
header{background:linear-gradient(120deg,#0e3a44,#0c4a6e);border-bottom:1px solid var(--line)}
.bar{display:flex;align-items:center;justify-content:space-between;gap:16px;padding-top:16px;padding-bottom:16px;flex-wrap:wrap}
.brand{display:flex;align-items:center;gap:10px;color:var(--text);text-decoration:none}
.brand b{font-size:20px;letter-spacing:.12em}
.brand span{color:#b6c7d6;font-size:14px}
nav{display:flex;gap:16px;align-items:center;font-size:14px}
nav a{color:#d5e3ee;text-decoration:none}
nav a:hover{text-decoration:underline}
nav .btn{background:var(--accent);color:#06222a;font-weight:700;padding:7px 12px;border-radius:8px}
main{padding-top:30px;padding-bottom:50px}
.back{display:inline-block;margin-bottom:6px;color:var(--muted);font-size:14px;text-decoration:none}
h1{font-size:32px;line-height:1.200;margin:8px 0 18px}
h2{font-size:20px;margin:36px 0 10px;padding-bottom:6px;border-bottom:1px solid var(--line)}
p,li{color:#d3dce6}
a{color:var(--accent)}
strong{color:var(--text)}
code{font:13.500px/1.400 ui-monospace,Consolas,monospace;background:#1a232e;border:1px solid var(--line);border-radius:5px;padding:1px 5px;overflow-wrap:anywhere}
pre{font:13.500px/1.550 ui-monospace,Consolas,monospace;background:#0f151c;border:1px solid var(--line);border-left:3px solid var(--crit);border-radius:8px;padding:14px 16px;overflow-x:auto;color:#e6edf3}
table{border-collapse:collapse;width:100%;margin:14px 0;background:var(--card);border:1px solid var(--line);border-radius:10px;overflow:hidden;font-size:15px}
th,td{text-align:left;padding:10px 14px;border-bottom:1px solid var(--line);vertical-align:top}
tr:last-child td,tr:last-child th{border-bottom:0}
th{color:var(--muted);font-size:12.500px;text-transform:uppercase;letter-spacing:.06em;white-space:nowrap}
table.facts th{width:150px}
ul,ol{padding-left:22px}
li{margin:5px 0}
footer{border-top:1px solid var(--line);color:var(--muted);font-size:13.500px;padding:20px 0 36px}
@media(max-width:600px){h1{font-size:25px}table.facts th{width:auto;white-space:normal}}
`
