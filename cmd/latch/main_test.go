package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const corpus = "../../testdata/corpus"

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestExitCodes(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"clean", []string{"scan", corpus + "/clean/ox_lib"}, 0},
		{"critical finding", []string{"scan", corpus + "/bad/l01_plain"}, 1},
		{"medium below threshold high", []string{"scan", corpus + "/bad/o01_entropy_blob"}, 0},
		{"medium with threshold medium", []string{"scan", corpus + "/bad/o01_entropy_blob", "--fail-on", "medium"}, 1},
		{"never", []string{"scan", corpus + "/bad/l01_plain", "--fail-on=never"}, 0},
		{"path missing", []string{"scan", corpus + "/gibt-es-nicht"}, 2},
		{"no path", []string{"scan"}, 2},
		{"unknown level", []string{"scan", corpus, "--fail-on", "schlimm"}, 2},
		{"unknown command", []string{"frobnicate"}, 2},
	}
	for _, c := range cases {
		if got, _, _ := runCLI(c.args...); got != c.want {
			t.Errorf("%s: exit code %d, expected %d", c.name, got, c.want)
		}
	}
}

func TestJSONOutput(t *testing.T) {
	code, out, _ := runCLI("scan", corpus+"/bad/l01_plain", "--json")
	if code != 1 {
		t.Fatalf("exit code %d", code)
	}
	var res struct {
		Findings []struct {
			File     string `json:"file"`
			Line     int    `json:"line"`
			RuleID   string `json:"rule_id"`
			Severity string `json:"severity"`
			Reason   string `json:"reason"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	if len(res.Findings) != 1 {
		t.Fatalf("%d findings, expected 1", len(res.Findings))
	}
	f := res.Findings[0]
	if f.File != "server.lua" || f.Line != 6 || f.RuleID != "LUA-LOADER-001" || f.Severity != "critical" || f.Reason == "" {
		t.Errorf("unexpected finding: %+v", f)
	}
}

func TestIgnoreFile(t *testing.T) {
	dir := t.TempDir()
	ign := filepath.Join(dir, "ignore.txt")
	content := "# confirmed false positive\nLUA-LOADER-001 server.lua:6   # test entry\nJS-LOADER-001 gibt/es/nicht.js\n"
	if err := os.WriteFile(ign, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI("scan", corpus+"/bad/l01_plain", "--ignore", ign)
	if code != 0 {
		t.Errorf("exit code %d, expected 0 (finding is ignored)\n%s", code, out)
	}
	if !strings.Contains(out, "Findings suppressed via the ignore file: 1") {
		t.Errorf("note about the suppressed finding is missing:\n%s", out)
	}
	if !strings.Contains(errOut, "gibt/es/nicht.js") {
		t.Errorf("stale entry is not reported:\n%s", errOut)
	}
	if code, _, _ := runCLI("scan", corpus+"/bad/l01_plain", "--ignore", ign, "--no-ignore"); code != 1 {
		t.Errorf("--no-ignore: exit code %d, expected 1", code)
	}
}

func TestHTMLReport(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bericht.html")
	if code, _, errOut := runCLI("scan", corpus+"/bad", "--html", out, "--fail-on", "never"); code != 0 {
		t.Fatalf("exit code %d: %s", code, errOut)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{"<!DOCTYPE html>", "LUA-LOADER-001", "CRITICAL", "Rules in this report"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML is missing %q", want)
		}
	}
	// offline: keine externen Verweise, kein Skript
	for _, bad := range []string{"<script", "http://", "https://cdn", "<link", "@import", "url("} {
		rest := html
		// Adressen in Fund-Schnipseln (example.invalid) sind erlaubt
		rest = strings.ReplaceAll(rest, "https://example.invalid", "")
		rest = strings.ReplaceAll(rest, "http://example.invalid", "")
		if strings.Contains(rest, bad) {
			t.Errorf("HTML contains %q but must work without external dependencies", bad)
		}
	}
	// kritische Funde stehen vor niedrigeren
	if strings.Index(html, "CRITICAL (") > strings.Index(html, "HIGH (") {
		t.Error("sort order: CRITICAL must come before HIGH")
	}
}

// Escrow-Dateien sind kein Fund, müssen aber je Ressource als nicht prüfbar ausgewiesen werden.
func TestEscrowReported(t *testing.T) {
	root := t.TempDir()
	res := filepath.Join(root, "gekauft")
	if err := os.MkdirAll(filepath.Join(res, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel string, data []byte) {
		if err := os.WriteFile(filepath.Join(res, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("fxmanifest.lua", []byte("fx_version 'cerulean'\ngame 'gta5'\nlua54 'yes'\nserver_scripts { 'server/*.lua' }\nescrow_ignore { 'config.lua' }\n"))
	write("config.lua", []byte("Config = { price = 10 }\n"))
	fxap := append([]byte("FXAP"), make([]byte, 64)...)
	write("server/main.lua", fxap)
	write("server/util.lua", fxap)

	code, out, errOut := runCLI("scan", root)
	if code != 0 {
		t.Fatalf("exit code %d, expected 0: %s", code, errOut)
	}
	if !strings.Contains(out, "NOT VERIFIABLE") || !strings.Contains(out, "gekauft") || !strings.Contains(out, "2 escrow-encrypted") {
		t.Errorf("text report does not show escrow:\n%s", out)
	}
	_, js, _ := runCLI("scan", root, "--json")
	var r struct {
		Unverifiable []struct {
			Resource string `json:"resource"`
			Escrow   int    `json:"escrow_files"`
		} `json:"unverifiable"`
		Stats struct {
			Escrow int `json:"escrow_files"`
		} `json:"stats"`
	}
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Unverifiable) != 1 || r.Unverifiable[0].Resource != "gekauft" || r.Unverifiable[0].Escrow != 2 || r.Stats.Escrow != 2 {
		t.Errorf("JSON: %+v", r)
	}
	html := filepath.Join(t.TempDir(), "b.html")
	runCLI("scan", root, "--html", html)
	data, _ := os.ReadFile(html)
	if !strings.Contains(string(data), "Not verifiable") || !strings.Contains(string(data), "gekauft") {
		t.Error("HTML report does not show escrow")
	}
}
