// latch sucht statisch nach Backdoors in FiveM-Ressourcen.
// Der gescannte Code wird nie ausgeführt, es wird nichts verändert und
// das Programm öffnet keine Netzverbindung.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"latch/internal/engine"
	"latch/internal/report"
	"latch/rules"
)

// version wird beim Release per -ldflags "-X main.version=..." aus dem Git-Tag gesetzt.
var version = "0.2.0-dev"

const usage = `latch %s – static backdoor scanner for FiveM resources

Usage:
  latch <folder|file|zip>          scan and open the report in the browser
                                   (same as dragging it onto latch.exe)
  latch scan <path> [options]      scan a resources folder
  latch verify <resource> [--name <n>] [--version <v>] [--db <dir>] [--json]
                                           compare a resource with a known original
  latch hashdb list [--db <dir>]
  latch hashdb add <dir> --name <n> --version <v> [--ref ..] [--source ..] [--license ..]
                                           write the hashes of a local original to the database
  latch rules                      list the loaded rules
  latch version

Options for scan:
  --json                 output JSON instead of text
  --html <file>          also write an HTML report (a single file, readable offline)
  --ignore <file>        ignore file for confirmed false positives
                         (default: .latchignore in the scanned folder, if present)
  --no-ignore            do not use an ignore file
  --rules <dir>          load additional rule files (*.json)
  --fail-on <level>      exit code 1 from this severity up: low, medium, high (default), critical, never
  --include-node-modules also scan node_modules (default: off)
  --files                also include the file list with parser status in the JSON

Exit codes: 0 = nothing found at or above the threshold, 1 = findings, 2 = error.
`

func main() {
	report.Version = version
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// splitArgs trennt Schalter und Positionsargumente, damit Schalter auch
// hinter dem Pfad stehen dürfen.
func splitArgs(args []string, boolFlags map[string]bool) (flags, pos []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(a, "=") && !boolFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return
}

func run(args []string, stdout, stderr io.Writer) int {
	// Doppelklick im Explorer (eigenes Fenster, keine Argumente) oder Ordner auf die
	// exe gezogen: einfacher Modus mit Übersicht und Bericht im Browser.
	// Im eigenen Fenster landet auch ein unbekanntes Argument (etwa ein verschobener
	// Ordner) im einfachen Modus, damit die Meldung lesbar bleibt.
	if isPathArg(args) || (ownConsole() && (len(args) == 0 || !isCommand(args[0]))) {
		return runInteractive(args, os.Stdin, stdout, ownConsole())
	}
	if len(args) == 0 {
		fmt.Fprintf(stderr, usage, version)
		return 2
	}
	switch args[0] {
	case "scan":
		return cmdScan(args[1:], stdout, stderr)
	case "rules":
		return cmdRules(args[1:], stdout, stderr)
	case "verify":
		return cmdVerify(args[1:], stdout, stderr)
	case "hashdb":
		return cmdHashDB(args[1:], stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprintf(stdout, usage, version)
		return 0
	}
	fmt.Fprintf(stderr, "Unknown command %q.\n\n", args[0])
	fmt.Fprintf(stderr, usage, version)
	return 2
}

func cmdScan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "")
	rulesDir := fs.String("rules", "", "")
	failOn := fs.String("fail-on", "high", "")
	nodeMods := fs.Bool("include-node-modules", false, "")
	withFiles := fs.Bool("files", false, "")
	htmlOut := fs.String("html", "", "")
	ignorePath := fs.String("ignore", "", "")
	noIgnore := fs.Bool("no-ignore", false, "")
	flags, pos := splitArgs(args, map[string]bool{"json": true, "include-node-modules": true, "files": true, "no-ignore": true})
	if err := fs.Parse(flags); err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "scan needs exactly one path. Example: latch scan ./resources")
		return 2
	}
	threshold := 0
	if *failOn != "never" {
		threshold = rules.SeverityRank(*failOn)
		if threshold == 0 {
			fmt.Fprintf(stderr, "--fail-on: unknown level %q\n", *failOn)
			return 2
		}
	}
	set, err := rules.Load(*rulesDir)
	if err != nil {
		fmt.Fprintln(stderr, "Rules:", err)
		return 2
	}
	var ignore *engine.IgnoreList
	if !*noIgnore {
		p := *ignorePath
		if p == "" {
			if auto := filepath.Join(pos[0], engine.IgnoreFileName); fileExists(auto) {
				p = auto
			}
		}
		if p != "" {
			if ignore, err = engine.LoadIgnore(p); err != nil {
				fmt.Fprintln(stderr, "Ignore file:", err)
				return 2
			}
		}
	}
	res, err := engine.Scan(pos[0], engine.Options{Rules: set, IncludeNodeModules: *nodeMods, KeepFiles: *withFiles, Ignore: ignore})
	if err != nil {
		fmt.Fprintln(stderr, "Scan:", err)
		return 2
	}
	for _, u := range ignore.Unused() {
		fmt.Fprintln(stderr, "Note: ignore entry no longer matches any finding –", u)
	}
	if *htmlOut != "" {
		f, err := os.Create(*htmlOut)
		if err != nil {
			fmt.Fprintln(stderr, "HTML report:", err)
			return 2
		}
		err = report.HTML(f, res, set)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			fmt.Fprintln(stderr, "HTML report:", err)
			return 2
		}
		fmt.Fprintln(stderr, "HTML report written:", *htmlOut)
	}
	if *asJSON {
		if err := report.JSON(stdout, res); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	} else {
		report.Text(stdout, res)
	}
	if threshold > 0 && engine.MaxSeverity(res.Findings) >= threshold {
		return 1
	}
	return 0
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func cmdRules(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rules", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rulesDir := fs.String("rules", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	set, err := rules.Load(*rulesDir)
	if err != nil {
		fmt.Fprintln(stderr, "Rules:", err)
		return 2
	}
	for _, r := range set.Rules {
		fmt.Fprintf(stdout, "%-20s %-9s %-15s %s\n", r.ID, r.Severity, r.Detector, r.Title)
	}
	return 0
}
