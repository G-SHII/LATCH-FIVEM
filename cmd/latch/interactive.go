package main

import (
	"archive/zip"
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

func isCommand(a string) bool {
	switch a {
	case "scan", "rules", "verify", "hashdb", "version", "help", "-h", "--help", "-help":
		return true
	}
	return false
}

// isPathArg meldet, ob die Argumente nur aus vorhandenen Ordnern oder Dateien bestehen
// (so übergibt der Explorer, was auf die exe gezogen wurde).
func isPathArg(args []string) bool {
	if len(args) == 0 || isCommand(args[0]) {
		return false // Befehle gehen vor gleichnamige Ordner
	}
	for _, a := range args {
		if _, err := os.Stat(a); err != nil {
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

// runInteractive scannt die übergebenen Pfade, zeigt je eine Übersicht und öffnet den
// HTML-Bericht. Im eigenen Fenster fragt es danach nach dem nächsten Ordner, bis man
// nur Enter drückt; so schließt sich das Fenster nie, bevor man etwas lesen konnte.
func runInteractive(paths []string, stdin io.Reader, stdout io.Writer, ownWindow bool) int {
	p := paint{on: enableColors()}
	setTitle("Latch for FiveM")
	banner(stdout, p)
	in := bufio.NewReader(stdin)

	set, err := rules.Load("")
	if err != nil {
		fmt.Fprintln(stdout, "  Rules:", err)
		if ownWindow {
			fmt.Fprint(stdout, p.c(colDim, "\n  Press Enter to close this window."))
			in.ReadString('\n')
		}
		return 2
	}
	worst, scanned := 0, 0
	scan := func(path string) {
		code := scanTarget(path, set, stdout, p)
		if code > worst {
			worst = code
		}
		scanned++
	}
	for _, path := range paths {
		scan(path)
	}
	if len(paths) > 0 && !ownWindow {
		return worst
	}
	for {
		if scanned == 0 {
			fmt.Fprintln(stdout, "  Drag your "+p.c(colBold, "resources")+" folder (or a .zip) into this window and press Enter.")
			fmt.Fprintln(stdout, p.c(colDim, "  Next time you can also drag it straight onto latch.exe."))
		} else {
			fmt.Fprintln(stdout, p.c(colDim, "\n  Drag another folder or .zip here and press Enter, or just press Enter to close."))
		}
		fmt.Fprint(stdout, "\n  "+p.c(colBrand, "›")+" ")
		line, err := in.ReadString('\n')
		line = strings.Trim(strings.TrimSpace(line), `"'`)
		if line == "" {
			return worst
		}
		fmt.Fprintln(stdout)
		scan(line)
		if err != nil {
			return worst
		}
	}
}

// scanTarget nimmt einen Ordner, eine einzelne Datei oder eine ZIP-Datei.
func scanTarget(path string, set *rules.Set, stdout io.Writer, p paint) int {
	abs, _ := filepath.Abs(path)
	st, err := os.Stat(abs)
	if err != nil {
		fmt.Fprintln(stdout, "  "+p.c(colCritical, "Not found: ")+abs)
		return 2
	}
	if st.IsDir() {
		return scanOneInteractive(abs, abs, set, stdout, p)
	}
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".zip":
		tmp, err := os.MkdirTemp("", "latch-zip-")
		if err != nil {
			fmt.Fprintln(stdout, "  "+p.c(colCritical, "Cannot unpack: ")+err.Error())
			return 2
		}
		// nur der eigene Entpackordner wird wieder entfernt, die ZIP bleibt unberührt
		defer os.RemoveAll(tmp)
		fmt.Fprintln(stdout, "  "+p.c(colBrand, "◆")+" Unpacking "+p.c(colBold, filepath.Base(abs))+p.c(colDim, " (into a temporary folder, nothing is run)"))
		if err := unzipSafe(abs, tmp); err != nil {
			fmt.Fprintln(stdout, "  "+p.c(colCritical, "Cannot unpack: ")+err.Error())
			return 2
		}
		return scanOneInteractive(tmp, abs, set, stdout, p)
	case ".rar", ".7z", ".tar", ".gz":
		fmt.Fprintln(stdout, "  "+p.c(colMedium, "Latch can open .zip files only. ")+"Unpack "+filepath.Base(abs)+" first and drag the folder here.")
		return 2
	}
	return scanOneInteractive(abs, abs, set, stdout, p)
}

// scanOneInteractive scannt dir; shown ist der Name, unter dem der Scan im Fenster und
// im Bericht erscheint (bei ZIPs die ZIP-Datei statt des Entpackordners).
func scanOneInteractive(dir, shown string, set *rules.Set, stdout io.Writer, p paint) int {
	fmt.Fprintln(stdout, "  "+p.c(colBrand, "◆")+" Scanning "+p.c(colBold, report.ShortHome(shown)))
	var ignore *engine.IgnoreList
	if auto := filepath.Join(dir, engine.IgnoreFileName); fileExists(auto) {
		ignore, _ = engine.LoadIgnore(auto)
	}
	stop := spinner(stdout, p)
	res, err := engine.Scan(dir, engine.Options{Rules: set, Ignore: ignore})
	stop()
	if err != nil {
		fmt.Fprintln(stdout, "  "+p.c(colCritical, "Scan failed: ")+err.Error())
		return 2
	}
	res.Root = shown
	s := res.Stats
	fmt.Fprintf(stdout, "  %s %d resources, %d files in %d ms\n\n", p.c(colOK, "✓"), s.Resources, s.Files, s.DurationMillis)

	counts := map[string]int{}
	for _, f := range res.Findings {
		counts[f.Severity]++
	}
	serious := counts["critical"] + counts["high"]
	strong := report.StrongVerdicts(res.Verdicts)
	switch {
	case len(strong) > 0:
		head := fmt.Sprintf("▲ BACKDOOR FOUND IN %d RESOURCE%s", len(strong), plural(len(strong)))
		if strong[0].Level != "confirmed" {
			head = fmt.Sprintf("▲ %d RESOURCE%s LOOK%s LIKE A BACKDOOR", len(strong), plural(len(strong)), map[bool]string{true: "S", false: ""}[len(strong) == 1])
		}
		box(stdout, p, colCritical, []string{
			head,
			"Do not start the server. Remove or replace what is",
			"listed below, then scan again.",
		})
		fmt.Fprintln(stdout)
		for i, v := range strong {
			if i == 5 {
				fmt.Fprintf(stdout, "  %s\n", p.c(colDim, fmt.Sprintf("… and %d more in the report", len(strong)-5)))
				break
			}
			fmt.Fprintf(stdout, "  %s %s  %s\n", p.c("48;2;200;40;40;38;2;255;255;255;1", fmt.Sprintf(" %s %d/100 ", report.VerdictLabel(v.Level), v.Score)), p.c(colBold, v.Resource), p.c(colDim, fmt.Sprintf("%s:%d", v.File, v.Line)))
			for _, s := range v.Signals {
				fmt.Fprintf(stdout, "      %s %s\n", p.c(colCritical, "+"), s.Text)
			}
		}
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
	listed := 0
	for _, f := range res.Findings {
		if f.Severity == "low" || listed >= 6 {
			continue
		}
		title := f.RuleID
		if r := set.ByID(f.RuleID); r != nil {
			title = r.Title
		}
		fmt.Fprintf(stdout, "  %s %s  %s\n", p.c(sevColor(f.Severity)+";1", fmt.Sprintf("%-8s", report.SeverityLabel(f.Severity))), title, p.c(colDim, fmt.Sprintf("%s:%d", f.File, f.Line)))
		listed++
	}
	if rest := len(res.Findings) - listed - counts["low"]; rest > 0 {
		fmt.Fprintf(stdout, "  %s\n", p.c(colDim, fmt.Sprintf("… and %d more in the report", rest)))
	}
	if len(res.Unverifiable) > 0 {
		n := 0
		for _, u := range res.Unverifiable {
			n += u.Escrow + u.Other
		}
		fmt.Fprintf(stdout, "  %s %d encrypted (escrow) or binary files cannot be checked by any scanner.\n", p.c(colMedium, "!"), n)
	}
	if listed > 0 || len(res.Unverifiable) > 0 {
		fmt.Fprintln(stdout)
	}

	// Bericht in den Temp-Ordner, nie in den gescannten Ordner
	outDir := filepath.Join(os.TempDir(), "latch-reports")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(stdout, "  Report:", err)
		return 2
	}
	name := fmt.Sprintf("latch-%s-%s.html", safeName(strings.TrimSuffix(filepath.Base(shown), filepath.Ext(shown))), time.Now().Format("20060102-150405"))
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
	fmt.Fprintln(stdout, "    "+p.c(colDim, report.ShortHome(out)))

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

// spinner zeigt bei langen Scans eine Drehanzeige mit Zeit. Nur mit Farben, also nur
// in einer echten Konsole; erst nach 300 ms, damit schnelle Scans ruhig bleiben.
func spinner(w io.Writer, p paint) (stop func()) {
	if !p.on {
		return func() {}
	}
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		start := time.Now()
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		drawn := false
		for i := 0; ; i++ {
			select {
			case <-done:
				if drawn {
					fmt.Fprint(w, "\r\x1b[2K")
				}
				return
			case <-t.C:
				if el := time.Since(start); el > 300*time.Millisecond {
					fmt.Fprintf(w, "\r  %s %s", p.c(colBrand, frames[i%len(frames)]), p.c(colDim, fmt.Sprintf("reading files… %.1f s", el.Seconds())))
					drawn = true
				}
			}
		}
	}()
	return func() { close(done); <-finished }
}

// Grenzen gegen ZIP-Bomben
const (
	zipMaxFiles = 50000
	zipMaxBytes = 2 << 30
)

// unzipSafe entpackt nur reguläre Dateien, lehnt Pfade außerhalb von dst ab und
// begrenzt Anzahl und Gesamtgröße. Ausgeführt wird nichts.
func unzipSafe(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) > zipMaxFiles {
		return fmt.Errorf("more than %d files in the zip", zipMaxFiles)
	}
	var total int64
	for _, f := range zr.File {
		if !f.Mode().IsRegular() {
			continue // Ordner, Links und Sonderdateien
		}
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, "\\", "/"))
		if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
			return fmt.Errorf("unsafe path in zip: %s", f.Name)
		}
		target := filepath.Join(dst, name)
		if rel, err := filepath.Rel(dst, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe path in zip: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(rc, zipMaxBytes-total+1))
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		total += n
		if total > zipMaxBytes {
			return fmt.Errorf("zip unpacks to more than %d MB", zipMaxBytes>>20)
		}
	}
	return nil
}
