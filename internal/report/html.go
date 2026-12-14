package report

import (
	"html/template"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

// Version steht in der Fußzeile des Berichts, main setzt sie.
var Version = "dev"

type htmlTile struct {
	Severity, Label string
	Count, Pct      int
}

type htmlRes struct {
	Name                        string
	Critical, High, Medium, Low int
}

type htmlVerdict struct {
	engine.Verdict
	Label string
}

type htmlData struct {
	Verdicts     []htmlVerdict
	Strong       int
	StrongTop    string
	Resources    []htmlRes
	MoreRes      int
	Version      string
	Verdict      string // critical, high, ok
	Serious      int
	Tiles        []htmlTile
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
		Root:         ShortHome(res.Root),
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
	d.Version = Version
	d.Serious = d.Counts["critical"] + d.Counts["high"]
	switch {
	case d.Counts["critical"] > 0:
		d.Verdict = "critical"
	case d.Counts["high"] > 0:
		d.Verdict = "high"
	default:
		d.Verdict = "ok"
	}
	maxN := 1
	for _, n := range d.Counts {
		if n > maxN {
			maxN = n
		}
	}
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		n := d.Counts[sev]
		pct := n * 100 / maxN
		if n > 0 && pct < 4 {
			pct = 4
		}
		d.Tiles = append(d.Tiles, htmlTile{sev, SeverityLabel(sev), n, pct})
	}
	d.Resources, d.MoreRes = resourceTable(res.Findings, 15)
	for _, v := range StrongVerdicts(res.Verdicts) {
		d.Verdicts = append(d.Verdicts, htmlVerdict{v, VerdictLabel(v.Level)})
	}
	d.Strong = len(d.Verdicts)
	if d.Strong > 0 {
		d.StrongTop = d.Verdicts[0].Level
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
:root { color-scheme: light dark;
  --bg:#f3f5f8; --card:#ffffff; --card2:#f7f9fb; --text:#141a21; --muted:#5b6672; --line:#e1e6ec;
  --brand:#0f9f8f; --brand2:#0284c7; --code:#eef2f6; --shadow:0 1px 2px rgba(16,24,40,.06), 0 4px 16px rgba(16,24,40,.06);
  --critical:#d92d20; --high:#e2620c; --medium:#a37a00; --low:#3b6a96; --ok:#12925a;
  --critical-bg:#fdecea; --high-bg:#fff1e6; --medium-bg:#fff8db; --low-bg:#eaf2fa; --ok-bg:#e7f8ef; }
@media (prefers-color-scheme: dark) {
  :root { --bg:#0c1014; --card:#141a20; --card2:#192129; --text:#e7ecf1; --muted:#93a1af; --line:#243039;
    --brand:#5eead4; --brand2:#38bdf8; --code:#0f151b; --shadow:0 1px 2px rgba(0,0,0,.4), 0 8px 24px rgba(0,0,0,.25);
    --critical:#ff6b6b; --high:#ffa05a; --medium:#f0c84a; --low:#86b4dc; --ok:#4ade80;
    --critical-bg:#3a1416; --high-bg:#3a2210; --medium-bg:#33290a; --low-bg:#132434; --ok-bg:#0f2e1d; }
}
* { box-sizing:border-box; }
body { margin:0; background:var(--bg); color:var(--text); font:15px/1.55 system-ui, "Segoe UI", Roboto, sans-serif; }
.hero { background:linear-gradient(120deg, #0b3b3a 0%, #0f5f6b 45%, #0b4a7a 100%); color:#e8fbf8; padding:28px 16px 84px; }
.hero-in, main { max-width:1040px; margin:0 auto; }
.brand { display:flex; align-items:center; gap:14px; }
.brand svg { width:44px; height:44px; flex:none; }
.wordmark { font-size:26px; font-weight:800; letter-spacing:.06em; line-height:1; }
.wordmark span { font-weight:500; letter-spacing:.02em; opacity:.75; font-size:15px; margin-left:8px; }
.meta { margin-top:14px; font-size:13px; opacity:.8; }
.meta .path { color:#e8fbf8; }
main { padding:0 16px 64px; margin-top:-60px; }
.verdict { display:flex; gap:18px; align-items:center; background:var(--card); border-radius:14px; padding:22px 24px; box-shadow:var(--shadow); border:1px solid var(--line); border-left:6px solid var(--ok); }
.verdict.critical { border-left-color:var(--critical); } .verdict.high { border-left-color:var(--high); }
.verdict .icon { width:52px; height:52px; border-radius:50%; display:grid; place-items:center; font-size:26px; font-weight:800; flex:none; background:var(--ok-bg); color:var(--ok); }
.verdict.critical .icon { background:var(--critical-bg); color:var(--critical); }
.verdict.high .icon { background:var(--high-bg); color:var(--high); }
.verdict h1 { margin:0; font-size:21px; line-height:1.3; }
.verdict p { margin:4px 0 0; color:var(--muted); }
.tiles { display:grid; grid-template-columns:repeat(4, 1fr); gap:12px; margin:16px 0 6px; }
@media (max-width:640px) { .tiles { grid-template-columns:repeat(2, 1fr); } .verdict { flex-direction:column; align-items:flex-start; } }
.tile { background:var(--card); border:1px solid var(--line); border-radius:12px; padding:14px 16px 12px; box-shadow:var(--shadow); }
.tile .n { font-size:30px; font-weight:800; line-height:1.1; }
.tile .l { font-size:12px; font-weight:700; letter-spacing:.08em; color:var(--muted); }
.tile .bar { height:4px; border-radius:2px; background:var(--line); margin-top:10px; overflow:hidden; }
.tile .bar i { display:block; height:100%; border-radius:2px; }
.tile.critical .n, .tile.critical .l { color:var(--critical); } .tile.critical .bar i { background:var(--critical); }
.tile.high .n, .tile.high .l { color:var(--high); } .tile.high .bar i { background:var(--high); }
.tile.medium .n, .tile.medium .l { color:var(--medium); } .tile.medium .bar i { background:var(--medium); }
.tile.low .n, .tile.low .l { color:var(--low); } .tile.low .bar i { background:var(--low); }
.tile.zero .n, .tile.zero .l { color:var(--muted); opacity:.7; }
.chips { display:flex; flex-wrap:wrap; gap:6px 8px; margin:14px 0 0; padding:0; list-style:none; }
.chips li { background:var(--card); border:1px solid var(--line); border-radius:999px; padding:3px 11px; font-size:12.5px; color:var(--muted); }
h2 { font-size:15px; font-weight:800; letter-spacing:.06em; margin:36px 0 12px; display:flex; align-items:center; gap:10px; }
h2::after { content:""; flex:1; height:1px; background:var(--line); }
h2.critical { color:var(--critical); } h2.high { color:var(--high); } h2.medium { color:var(--medium); } h2.low { color:var(--low); }
.muted { color:var(--muted); }
.path { font-family:ui-monospace, "Cascadia Code", Consolas, monospace; font-size:13px; overflow-wrap:anywhere; }
.finding { background:var(--card); border:1px solid var(--line); border-radius:12px; padding:14px 16px; margin:0 0 10px; box-shadow:var(--shadow); position:relative; overflow:hidden; }
.finding::before { content:""; position:absolute; left:0; top:0; bottom:0; width:4px; background:var(--low); }
.finding.critical::before { background:var(--critical); } .finding.high::before { background:var(--high); } .finding.medium::before { background:var(--medium); }
.head { display:flex; flex-wrap:wrap; gap:8px 10px; align-items:center; }
.badge { font-size:11px; font-weight:800; letter-spacing:.08em; padding:3px 8px; border-radius:6px; }
.critical .badge { color:var(--critical); background:var(--critical-bg); } .high .badge { color:var(--high); background:var(--high-bg); }
.medium .badge { color:var(--medium); background:var(--medium-bg); } .low .badge { color:var(--low); background:var(--low-bg); }
.rule { font-family:ui-monospace, "Cascadia Code", Consolas, monospace; font-size:12.5px; color:var(--muted); }
.title { font-weight:700; }
.where { margin-top:6px; }
.res { display:inline-block; font-size:12px; background:var(--card2); border:1px solid var(--line); border-radius:6px; padding:0 7px; margin-left:6px; color:var(--muted); font-family:system-ui, "Segoe UI", sans-serif; }
.reason { margin:8px 0 0; }
pre { background:var(--code); border:1px solid var(--line); border-radius:8px; padding:10px 12px; margin:10px 0 0; overflow-x:auto; font:12.5px/1.5 ui-monospace, "Cascadia Code", Consolas, monospace; }
table { border-collapse:separate; border-spacing:0; width:100%; background:var(--card); border:1px solid var(--line); border-radius:12px; overflow:hidden; box-shadow:var(--shadow); }
th, td { text-align:left; padding:10px 14px; border-bottom:1px solid var(--line); vertical-align:top; }
th { font-size:12px; letter-spacing:.06em; text-transform:uppercase; color:var(--muted); font-weight:700; background:var(--card2); }
tr:last-child td { border-bottom:0; }
td.num, th.num { text-align:right; width:90px; font-variant-numeric:tabular-nums; font-weight:700; }
td.num.critical { color:var(--critical); } td.num.high { color:var(--high); } td.num.medium { color:var(--medium); } td.num.low { color:var(--low); }
details.low > summary { cursor:pointer; list-style:none; }
details.low > summary::-webkit-details-marker { display:none; }
details.low > summary h2::before { content:"▸"; transition:transform .15s; }
details.low[open] > summary h2::before { transform:rotate(90deg); }
details.low > summary .muted { font-size:13px; font-weight:400; letter-spacing:0; }
.verdict-card { display:flex; gap:18px; background:var(--critical-bg); border:1px solid var(--critical); border-radius:12px; padding:16px 18px; margin:0 0 10px; box-shadow:var(--shadow); }
.verdict-card.likely { background:var(--high-bg); border-color:var(--high); }
.verdict-card .score { flex:none; width:78px; text-align:center; align-self:center; color:var(--critical); }
.verdict-card.likely .score { color:var(--high); }
.verdict-card .score b { font-size:34px; line-height:1; display:block; }
.verdict-card .score span { font-size:12px; font-weight:700; opacity:.8; }
.vbadge { font-size:11px; font-weight:800; letter-spacing:.08em; padding:3px 8px; border-radius:6px; background:var(--critical); color:#fff; }
.verdict-card.likely .vbadge { background:var(--high); }
ul.signals { list-style:none; padding:0; margin:8px 0 0; }
ul.signals li { margin:2px 0; }
ul.signals b { display:inline-block; min-width:36px; font-variant-numeric:tabular-nums; color:var(--muted); }
.ok { background:var(--card); border:1px solid var(--line); border-radius:12px; padding:20px; }
footer { max-width:1040px; margin:0 auto; padding:0 16px 40px; font-size:12.5px; color:var(--muted); }
</style>
</head>
<body>
<header class="hero"><div class="hero-in">
  <div class="brand">
    <svg viewBox="0 0 48 48" aria-hidden="true">
      <path d="M24 3 6 10v12c0 11.5 7.7 20.6 18 23 10.3-2.4 18-11.5 18-23V10L24 3z" fill="none" stroke="#5eead4" stroke-width="3" stroke-linejoin="round"/>
      <rect x="15" y="21" width="18" height="13" rx="3" fill="#38bdf8"/>
      <path d="M18.5 21v-3.5a5.5 5.5 0 0 1 11 0" fill="none" stroke="#5eead4" stroke-width="3" stroke-linecap="round"/>
      <circle cx="24" cy="27.5" r="2" fill="#0b3b3a"/>
    </svg>
    <div class="wordmark">LATCH<span>for FiveM · scan report</span></div>
  </div>
  <div class="meta">{{.Generated}} · <span class="path">{{.Root}}</span></div>
</div></header>

<main>
<section class="verdict {{.Verdict}}">
  {{if eq .Verdict "ok"}}<div class="icon">✓</div>
  <div><h1>No high-risk findings</h1>
  <p>{{if .Total}}{{.Total}} finding{{if ne .Total 1}}s{{end}} of medium or low severity below. Worth a look, rarely a backdoor.{{else}}Nothing suspicious found in the files Latch can read.{{end}}</p></div>
  {{else if .Strong}}<div class="icon">!</div>
  <div><h1>{{if eq .StrongTop "confirmed"}}Backdoor found in {{.Strong}} resource{{if ne .Strong 1}}s{{end}}{{else}}{{.Strong}} resource{{if ne .Strong 1}}s look{{else}} looks{{end}} like a backdoor{{end}}</h1>
  <p>Do not start the server. Remove or replace the resources listed below, then scan again.</p></div>
  {{else}}<div class="icon">!</div>
  <div><h1>{{.Serious}} high-risk finding{{if ne .Serious 1}}s{{end}}{{if eq .Verdict "critical"}}{{if gt .Serious (index .Counts "critical")}}, {{index .Counts "critical"}} of them critical{{else}}, all critical{{end}}{{end}}</h1>
  <p>Read the findings below before you start the server with these resources.</p></div>{{end}}
</section>

<div class="tiles">
{{range .Tiles}}  <div class="tile {{.Severity}}{{if not .Count}} zero{{end}}"><div class="n">{{.Count}}</div><div class="l">{{.Label}}</div><div class="bar"><i style="width:{{.Pct}}%"></i></div></div>
{{end}}</div>
<ul class="chips">
<li>{{.Stats.Resources}} resources</li>
<li>{{.Stats.Files}} files ({{.Stats.LuaFiles}} Lua, {{.Stats.JSFiles}} JS)</li>
<li>{{.Stats.DurationMillis}} ms</li>
<li>Lua parser: {{.Stats.LuaParsed}} of {{.Stats.LuaFiles}} as syntax tree, {{.Stats.LuaFallback}} via token-level fallback, {{.Stats.Skipped}} not readable</li>
<li>JS parser: {{.Stats.JSParsed}} of {{.Stats.JSFiles}} as syntax tree, {{.Stats.JSFallback}} via token-level fallback</li>
{{if .Stats.Suppressed}}<li>Findings suppressed via the ignore file: {{.Stats.Suppressed}}</li>{{end}}
{{if .Stats.NotRunLowered}}<li>Findings lowered to low because FiveM does not run the file: {{.Stats.NotRunLowered}}</li>{{end}}
{{if .Stats.DevFolderLow}}<li>Low findings in development folders (.github, .vscode, .idea) not shown: {{.Stats.DevFolderLow}}</li>{{end}}
</ul>

{{if .Verdicts}}
<h2 class="critical">Backdoor assessment</h2>
<p class="muted">A single finding never puts a resource here. Listed are resources where several independent signs come together: dangerous behaviour plus an attempt to hide it. Score out of 100; from 75 "likely", from 90 "backdoor".</p>
{{range .Verdicts}}
<div class="verdict-card {{.Level}}">
  <div class="score"><b>{{.Score}}</b><span>/100</span></div>
  <div>
    <div class="head"><span class="vbadge">{{.Label}}</span><span class="title">{{.Resource}}</span></div>
    <div class="where path">{{.File}}:{{.Line}}</div>
    <ul class="signals">{{range .Signals}}<li><b>+{{.Points}}</b> {{.Text}}</li>{{end}}</ul>
  </div>
</div>
{{end}}
{{end}}

{{if .Resources}}
<h2>Check these resources first</h2>
<table class="res-table">
<tr><th>Resource</th><th class="num">Critical</th><th class="num">High</th><th class="num">Medium</th><th class="num">Low</th></tr>
{{range .Resources}}<tr><td class="path">{{.Name}}</td><td class="num critical">{{if .Critical}}{{.Critical}}{{end}}</td><td class="num high">{{if .High}}{{.High}}{{end}}</td><td class="num medium">{{if .Medium}}{{.Medium}}{{end}}</td><td class="num low">{{if .Low}}{{.Low}}{{end}}</td></tr>
{{end}}</table>
{{if .MoreRes}}<p class="muted">{{.MoreRes}} more resource{{if ne .MoreRes 1}}s{{end}} with findings, see the list below.</p>{{end}}
{{end}}

{{if .Unverifiable}}
<h2>Not verifiable</h2>
<p class="muted">No finding, but no all-clear either: these files are encrypted (Asset Escrow) or binary. No static scanner can see what is inside them.</p>
<table><tr><th>Resource</th><th>Escrow-encrypted</th><th>Otherwise not readable</th></tr>
{{range .Unverifiable}}<tr><td>{{.Resource}}</td><td>{{.Escrow}}</td><td>{{.Other}}</td></tr>
{{end}}</table>
{{end}}

{{range .Groups}}
{{$sev := .Severity}}
{{if eq $sev "low"}}<details class="low"{{if eq $.Total (len .Findings)}} open{{end}}>
<summary><h2 class="low">{{.Label}} ({{len .Findings}}) <span class="muted">mostly minified web builds and ordinary file writes</span></h2></summary>
{{else}}<h2 class="{{$sev}}">{{.Label}} ({{len .Findings}})</h2>{{end}}
{{range .Findings}}
<div class="finding {{$sev}}">
  <div class="head">
    <span class="badge">{{.Label}}</span>
    <span class="title">{{.Title}}</span>
    <span class="rule">{{.RuleID}}</span>
  </div>
  <div class="where path">{{.File}}:{{.Line}}{{if .Resource}}<span class="res">{{.Resource}}</span>{{end}}</div>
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
<footer>Latch for FiveM {{.Version}} · The scan is purely static: nothing was executed or modified, no network was used. A finding is a reason to read the code, not proof of a backdoor.</footer>
</body>
</html>`))

// ShortHome ersetzt den Benutzerordner durch ~, damit ein geteilter Bericht nicht den
// Windows-Benutzernamen verrät.
func ShortHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if rel == "." {
			return "~"
		}
		return "~" + string(filepath.Separator) + rel
	}
	return p
}

// resourceTable listet Ressourcen mit mindestens einem mittleren Fund, die schlimmsten
// zuerst. Ressourcen nur mit niedrigen Funden bleiben weg, sonst wird die Tabelle bei
// großen Servern lang und nichtssagend. Mehr als max werden nur gezählt.
func resourceTable(findings []engine.Finding, max int) ([]htmlRes, int) {
	by := map[string]*htmlRes{}
	for _, f := range findings {
		name := f.Resource
		if name == "" {
			name = "(outside any resource)"
		}
		r := by[name]
		if r == nil {
			r = &htmlRes{Name: name}
			by[name] = r
		}
		switch f.Severity {
		case "critical":
			r.Critical++
		case "high":
			r.High++
		case "medium":
			r.Medium++
		default:
			r.Low++
		}
	}
	var list []htmlRes
	for _, r := range by {
		if r.Critical+r.High+r.Medium > 0 {
			list = append(list, *r)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Critical != b.Critical {
			return a.Critical > b.Critical
		}
		if a.High != b.High {
			return a.High > b.High
		}
		if a.Medium != b.Medium {
			return a.Medium > b.Medium
		}
		return a.Name < b.Name
	})
	more := 0
	if len(list) > max {
		more = len(list) - max
		list = list[:max]
	}
	return list, more
}
