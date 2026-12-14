package report

import (
	"html/template"
	"io"
	"time"

	"latch/internal/engine"
	"latch/rules"
)

type htmlFinding struct {
	engine.Finding
	Label string
	Title string
}

type htmlGroup struct {
	Severity string
	Label    string
	Findings []htmlFinding
}

type htmlRule struct {
	ID, Label, Severity, Title, Description string
	Count                                   int
}

type htmlData struct {
	Root         string
	Generated    string
	Stats        engine.Stats
	Unverifiable []engine.Unverifiable
	Total        int
	Counts       map[string]int
	Groups       []htmlGroup
	Rules        []htmlRule
}

// HTML schreibt einen Bericht als eine einzige Datei ohne externe Abhängigkeiten
// (kein Skript, keine Schrift, kein Bild aus dem Netz), sortiert nach Schweregrad.
func HTML(w io.Writer, res *engine.Result, set *rules.Set) error {
	d := htmlData{
		Root:         res.Root,
		Generated:    time.Now().Format("2006-01-02 15:04"),
		Stats:        res.Stats,
		Unverifiable: res.Unverifiable,
		Total:        len(res.Findings),
		Counts:       map[string]int{},
	}
	perRule := map[string]int{}
	groups := map[string]*htmlGroup{}
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		groups[sev] = &htmlGroup{Severity: sev, Label: SeverityLabel(sev)}
	}
	for _, f := range res.Findings {
		d.Counts[f.Severity]++
		perRule[f.RuleID]++
		title := ""
		if r := set.ByID(f.RuleID); r != nil {
			title = r.Title
		}
		if g := groups[f.Severity]; g != nil {
			g.Findings = append(g.Findings, htmlFinding{f, SeverityLabel(f.Severity), title})
		}
	}
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		if len(groups[sev].Findings) > 0 {
			d.Groups = append(d.Groups, *groups[sev])
		}
	}
	for _, r := range set.Rules {
		if perRule[r.ID] > 0 {
			d.Rules = append(d.Rules, htmlRule{r.ID, SeverityLabel(r.Severity), r.Severity, r.Title, r.Description, perRule[r.ID]})
		}
	}
	return htmlTmpl.Execute(w, d)
}

var htmlTmpl = template.Must(template.New("report").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Latch report</title>
<style>
:root { color-scheme: light dark; --bg:#f6f7f9; --card:#fff; --text:#1c2024; --muted:#5d6670; --line:#dde1e6;
  --critical:#b3261e; --high:#c2570c; --medium:#8a6d00; --low:#44617b; --code:#f0f2f5; }
@media (prefers-color-scheme: dark) {
  :root { --bg:#14171a; --card:#1d2125; --text:#e6e8ea; --muted:#9aa4ae; --line:#2e353c;
    --critical:#ff8a80; --high:#ffab70; --medium:#e6c84f; --low:#8fb4d6; --code:#262b31; }
}
* { box-sizing: border-box; }
body { margin:0; background:var(--bg); color:var(--text); font:15px/1.5 system-ui, "Segoe UI", sans-serif; }
main { max-width: 1000px; margin: 0 auto; padding: 24px 16px 64px; }
h1 { font-size: 22px; margin: 0 0 4px; }
h2 { font-size: 17px; margin: 32px 0 12px; }
.muted { color: var(--muted); }
.path { font-family: ui-monospace, Consolas, monospace; font-size: 13px; overflow-wrap: anywhere; }
.tiles { display:flex; flex-wrap:wrap; gap:12px; margin: 20px 0 8px; }
.tile { background:var(--card); border:1px solid var(--line); border-radius:8px; padding:10px 16px; min-width:120px; }
.tile b { display:block; font-size:24px; line-height:1.2; }
.tile.critical b { color:var(--critical); } .tile.high b { color:var(--high); }
.tile.medium b { color:var(--medium); } .tile.low b { color:var(--low); }
.finding { background:var(--card); border:1px solid var(--line); border-left-width:5px; border-radius:6px; padding:12px 14px; margin:0 0 10px; }
.finding.critical { border-left-color:var(--critical); } .finding.high { border-left-color:var(--high); }
.finding.medium { border-left-color:var(--medium); } .finding.low { border-left-color:var(--low); }
.head { display:flex; flex-wrap:wrap; gap:8px 12px; align-items:baseline; }
.badge { font-size:12px; font-weight:700; letter-spacing:.03em; }
.critical .badge { color:var(--critical); } .high .badge { color:var(--high); }
.medium .badge { color:var(--medium); } .low .badge { color:var(--low); }
.rule { font-family: ui-monospace, Consolas, monospace; font-size:13px; }
.reason { margin:6px 0 0; }
pre { background:var(--code); border-radius:4px; padding:8px 10px; margin:8px 0 0; overflow-x:auto; font:12.5px/1.45 ui-monospace, Consolas, monospace; }
table { border-collapse:collapse; width:100%; background:var(--card); border:1px solid var(--line); border-radius:8px; }
th, td { text-align:left; padding:8px 12px; border-bottom:1px solid var(--line); vertical-align:top; }
th { font-size:13px; color:var(--muted); font-weight:600; }
tr:last-child td { border-bottom:0; }
ul.stats { list-style:none; padding:0; margin:12px 0 0; }
ul.stats li { margin:2px 0; }
details.low > summary { cursor:pointer; font-size:17px; font-weight:700; margin:32px 0 12px; }
details.low > summary .muted { font-size:14px; font-weight:400; }
.ok { background:var(--card); border:1px solid var(--line); border-radius:8px; padding:20px; }
</style>
</head>
<body>
<main>
<h1>Latch report</h1>
<div class="muted">Generated on {{.Generated}}</div>
<div class="path">{{.Root}}</div>

<div class="tiles">
  <div class="tile critical"><b>{{index .Counts "critical"}}</b>critical</div>
  <div class="tile high"><b>{{index .Counts "high"}}</b>high</div>
  <div class="tile medium"><b>{{index .Counts "medium"}}</b>medium</div>
  <div class="tile low"><b>{{index .Counts "low"}}</b>low</div>
</div>
<ul class="stats muted">
<li>{{.Stats.Resources}} resources, {{.Stats.Files}} files ({{.Stats.LuaFiles}} Lua, {{.Stats.JSFiles}} JS) in {{.Stats.DurationMillis}} ms.</li>
<li>Lua parser: {{.Stats.LuaParsed}} of {{.Stats.LuaFiles}} as syntax tree, {{.Stats.LuaFallback}} via token-level fallback, {{.Stats.Skipped}} not readable.</li>
<li>JS parser: {{.Stats.JSParsed}} of {{.Stats.JSFiles}} as syntax tree, {{.Stats.JSFallback}} via token-level fallback.</li>
{{if .Stats.Suppressed}}<li>Findings suppressed via the ignore file: {{.Stats.Suppressed}}.</li>{{end}}
{{if .Stats.NotRunLowered}}<li>Findings lowered to low because FiveM does not run the file: {{.Stats.NotRunLowered}}.</li>{{end}}
{{if .Stats.DevFolderLow}}<li>Low findings in development folders (.github, .vscode, .idea) not shown: {{.Stats.DevFolderLow}}.</li>{{end}}
<li>The scan is purely static: nothing was executed or modified.</li>
</ul>
{{if .Unverifiable}}
<h2>Not verifiable</h2>
<p class="muted">No finding, but no all-clear either: these files are encrypted (Asset Escrow) or binary. No static scanner can see what is inside them.</p>
<table><tr><th>Resource</th><th>Escrow-encrypted</th><th>Otherwise not readable</th></tr>
{{range .Unverifiable}}<tr><td>{{.Resource}}</td><td>{{.Escrow}}</td><td>{{.Other}}</td></tr>
{{end}}</table>
{{end}}

{{if not .Total}}<div class="ok">No findings.</div>{{end}}

{{range .Groups}}
{{$sev := .Severity}}
{{if eq $sev "low"}}<details class="low"{{if eq $.Total (len .Findings)}} open{{end}}>
<summary>{{.Label}} ({{len .Findings}}) <span class="muted">mostly minified web builds and ordinary file writes</span></summary>
{{else}}<h2>{{.Label}} ({{len .Findings}})</h2>{{end}}
{{range .Findings}}
<div class="finding {{$sev}}">
  <div class="head">
    <span class="badge">{{.Label}}</span>
    <span class="rule">{{.RuleID}}</span>
    <span>{{.Title}}</span>
  </div>
  <div class="path">{{.File}}:{{.Line}}{{if .Resource}} <span class="muted">· resource {{.Resource}}</span>{{end}}</div>
  <p class="reason">{{.Reason}}</p>
  {{if .Snippet}}<pre>{{.Snippet}}</pre>{{end}}
</div>
{{end}}
{{if eq $sev "low"}}</details>{{end}}
{{end}}

{{if .Rules}}
<h2>Rules in this report</h2>
<table>
<tr><th>Rule</th><th>Severity</th><th>Findings</th><th>Meaning</th></tr>
{{range .Rules}}<tr><td class="rule">{{.ID}}</td><td>{{.Label}}</td><td>{{.Count}}</td><td><b>{{.Title}}.</b> {{.Description}}</td></tr>
{{end}}
</table>
{{end}}
</main>
</body>
</html>
`))
