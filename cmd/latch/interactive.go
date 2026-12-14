package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"latch/internal/engine"
	"latch/internal/report"
	"latch/rules"
)

// Einfacher Modus für Leute ohne Kommandozeile: Ordner auf latch.exe ziehen oder
// doppelklicken und einen Pfad einfügen. Der Bericht landet im Temp-Ordner, nie im
// gescannten Ordner, und geht im Browser auf. Gescannt wird genau wie bei `latch scan`.

// isPathArg meldet, ob die Argumente nur aus vorhandenen Ordnern bestehen (so übergibt
// der Explorer gezogene Ordner).
func isPathArg(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "scan", "rules", "verify", "hashdb", "version", "help":
		return false // Befehle gehen vor gleichnamige Ordner
	}
	for _, a := range args {
		st, err := os.Stat(a)
		if err != nil || !st.IsDir() {
			return false
		}
	}
	return true
}

type paint struct{ on bool }

func (p paint) c(code, s string) string {
	if !p.on {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Farben (24 Bit, Windows Terminal und die Konsole ab Windows 10 können das)
const (
	colBrand    = "38;2;94;234;212"
	colBrand2   = "38;2;56;189;248"
	colDim      = "38;2;140;150;160"
	colBold     = "1"
	colCritical = "38;2;255;95;95"
	colHigh     = "38;2;255;160;80"
	colMedium   = "38;2;240;200;70"
	colLow      = "38;2;130;170;210"
	colOK       = "38;2;80;220;120"
)

func sevColor(s string) string {
	switch s {
	case "critical":
		return colCritical
	case "high":
		return colHigh
	case "medium":
		return colMedium
	}
	return colLow
}

var bannerLines = []string{
	"  ██╗      █████╗ ████████╗ ██████╗██╗  ██╗",
	"  ██║     ██╔══██╗╚══██╔══╝██╔════╝██║  ██║",
	"  ██║     ███████║   ██║   ██║     ███████║",
	"  ██║     ██╔══██║   ██║   ██║     ██╔══██║",
	"  ███████╗██║  ██║   ██║   ╚██████╗██║  ██║",
	"  ╚══════╝╚═╝  ╚═╝   ╚═╝    ╚═════╝╚═╝  ╚═╝",
}

func banner(w io.Writer, p paint) {
	fmt.Fprintln(w)
	// Verlauf von Türkis nach Hellblau über die Zeilen
	from, to := [3]int{94, 234, 212}, [3]int{56, 189, 248}
	for i, l := range bannerLines {
		t := float64(i) / float64(len(bannerLines)-1)
		col := fmt.Sprintf("38;2;%d;%d;%d", lerp(from[0], to[0], t), lerp(from[1], to[1], t), lerp(from[2], to[2], t))
		fmt.Fprintln(w, p.c(col+";1", l))
	}
	fmt.Fprintln(w, p.c(colDim, "  for FiveM  ·  static backdoor scanner  ·  v"+version))
	fmt.Fprintln(w, p.c(colDim, "  Reads only. Never runs scanned code. No network."))
	fmt.Fprintln(w)
}

func lerp(a, b int, t float64) int { return a + int(float64(b-a)*t+0.5) }

// box zeichnet einen Kasten mit abgerundeten Ecken um die Zeilen.
func box(w io.Writer, p paint, col string, lines []string) {
	width := 0
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > width {
			width = n
		}
	}
	fmt.Fprintln(w, "  "+p.c(col, "╭"+strings.Repeat("─", width+4)+"╮"))
	for _, l := range lines {
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(l))
		fmt.Fprintln(w, "  "+p.c(col, "│")+"  "+p.c(col+";1", l)+pad+"  "+p.c(col, "│"))
	}
	fmt.Fprintln(w, "  "+p.c(col, "╰"+strings.Repeat("─", width+4)+"╯"))
}

// runInteractive scannt die Ordner, zeigt eine Übersicht und öffnet den HTML-Bericht.
// paths leer: nach einem Pfad fragen (Doppelklick).
func runInteractive(paths []string, stdin io.Reader, stdout io.Writer, ownWindow bool) int {
	p := paint{on: enableColors()}
	setTitle("Latch for FiveM")
	banner(stdout, p)
	in := bufio.NewReader(stdin)
	defer func() {
		if ownWindow {
			fmt.Fprint(stdout, p.c(colDim, "\n  Press Enter to close this window."))
			in.ReadString('\n')
		}
	}()

	if len(paths) == 0 {
		fmt.Fprintln(stdout, "  Drag your "+p.c(colBold, "resources")+" folder into this window and press Enter.")
		fmt.Fprintln(stdout, p.c(colDim, "  (Next time you can also drag the folder straight onto latch.exe.)"))
		fmt.Fprint(stdout, "\n  "+p.c(colBrand, "›")+" ")
		line, _ := in.ReadString('\n')
		line = strings.TrimSpace(line)
		line = strings.Trim(line, `"'`)
		if line == "" {
			fmt.Fprintln(stdout, "\n  No folder given.")
			return 2
		}
		st, err := os.Stat(line)
		if err != nil || !st.IsDir() {
			fmt.Fprintln(stdout, "\n  "+p.c(colCritical, "That is not a folder: ")+line)
			return 2
		}
		paths = []string{line}
		fmt.Fprintln(stdout)
	}

	set, err := rules.Load("")
	if err != nil {
		fmt.Fprintln(stdout, "  Rules:", err)
		return 2
	}
	worst := 0
	for _, dir := range paths {
		code := scanOneInteractive(dir, set, stdout, p)
		if code > worst {
			worst = code
		}
	}
	return worst
}

func scanOneInteractive(dir string, set *rules.Set, stdout io.Writer, p paint) int {
	abs, _ := filepath.Abs(dir)
	fmt.Fprintln(stdout, "  "+p.c(colBrand, "◆")+" Scanning "+p.c(colBold, abs))
	var ignore *engine.IgnoreList
	if auto := filepath.Join(dir, engine.IgnoreFileName); fileExists(auto) {
		ignore, _ = engine.LoadIgnore(auto)
	}
	res, err := engine.Scan(dir, engine.Options{Rules: set, Ignore: ignore})
	if err != nil {
		fmt.Fprintln(stdout, "  "+p.c(colCritical, "Scan failed: ")+err.Error())
		return 2
	}
	s := res.Stats
	fmt.Fprintf(stdout, "  %s %d resources, %d files in %d ms\n\n", p.c(colOK, "✓"), s.Resources, s.Files, s.DurationMillis)

	counts := map[string]int{}
	for _, f := range res.Findings {
		counts[f.Severity]++
	}
	serious := counts["critical"] + counts["high"]
	switch {
	case counts["critical"] > 0:
		box(stdout, p, colCritical, []string{
			fmt.Sprintf("▲ %d CRITICAL, %d HIGH", counts["critical"], counts["high"]),
			"Do not start the server with these resources",
			"before you have read the findings below.",
		})
	case serious > 0:
		box(stdout, p, colHigh, []string{
			fmt.Sprintf("▲ %d HIGH-RISK FINDING%s", serious, plural(serious)),
			"Read them before you start the server.",
		})
	default:
		lines := []string{"✓ NO HIGH-RISK FINDINGS"}
		if counts["medium"]+counts["low"] > 0 {
			lines = append(lines, fmt.Sprintf("%d medium and %d low findings are worth a look.", counts["medium"], counts["low"]))
		}
		box(stdout, p, colOK, lines)
	}
	fmt.Fprintln(stdout)

	// Balken je Schweregrad
	max := 1
	for _, n := range counts {
		if n > max {
			max = n
		}
	}
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		n := counts[sev]
		bar := strings.Repeat("█", (n*24+max-1)/max)
		if n == 0 {
			bar = p.c(colDim, "·")
		} else {
			bar = p.c(sevColor(sev), bar)
		}
		fmt.Fprintf(stdout, "  %s %3d  %s\n", p.c(sevColor(sev)+";1", fmt.Sprintf("%-8s", report.SeverityLabel(sev))), n, bar)
	}
	fmt.Fprintln(stdout)

	// die wichtigsten Funde direkt im Fenster
	shown := 0
	for _, f := range res.Findings {
		if f.Severity == "low" || shown >= 6 {
			continue
		}
		title := f.RuleID
		if r := set.ByID(f.RuleID); r != nil {
			title = r.Title
		}
		fmt.Fprintf(stdout, "  %s %s  %s\n", p.c(sevColor(f.Severity)+";1", fmt.Sprintf("%-8s", report.SeverityLabel(f.Severity))), title, p.c(colDim, fmt.Sprintf("%s:%d", f.File, f.Line)))
		shown++
	}
	if rest := len(res.Findings) - shown - counts["low"]; rest > 0 {
		fmt.Fprintf(stdout, "  %s\n", p.c(colDim, fmt.Sprintf("… and %d more in the report", rest)))
	}
	if len(res.Unverifiable) > 0 {
		n := 0
		for _, u := range res.Unverifiable {
			n += u.Escrow + u.Other
		}
		fmt.Fprintf(stdout, "  %s %d encrypted (escrow) or binary files cannot be checked by any scanner.\n", p.c(colMedium, "!"), n)
	}
	if shown > 0 || len(res.Unverifiable) > 0 {
		fmt.Fprintln(stdout)
	}

	// Bericht in den Temp-Ordner, nie in den gescannten Ordner
	outDir := filepath.Join(os.TempDir(), "latch-reports")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(stdout, "  Report:", err)
		return 2
	}
	name := fmt.Sprintf("latch-%s-%s.html", safeName(filepath.Base(abs)), time.Now().Format("20060102-150405"))
	out := filepath.Join(outDir, name)
	f, err := os.Create(out)
	if err == nil {
		err = report.HTML(f, res, set)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		fmt.Fprintln(stdout, "  Report:", err)
		return 2
	}
	if openBrowser(out) == nil {
		fmt.Fprintln(stdout, "  "+p.c(colBrand, "◆")+" Full report opened in your browser.")
	} else {
		fmt.Fprintln(stdout, "  "+p.c(colBrand, "◆")+" Full report:")
	}
	fmt.Fprintln(stdout, "    "+p.c(colDim, out))

	if serious > 0 {
		return 1
	}
	return 0
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "S"
}

// safeName macht aus einem Ordnernamen einen harmlosen Dateinamensteil.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "scan"
	}
	return b.String()
}

// openBrowser öffnet die Berichtsdatei mit dem Standardprogramm. Gestartet wird nur
// der Browser des Systems mit der eigenen Berichtsdatei, nie etwas aus dem Scan.
func openBrowser(path string) error {
	if os.Getenv("LATCH_NO_BROWSER") != "" {
		return fmt.Errorf("disabled")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}
