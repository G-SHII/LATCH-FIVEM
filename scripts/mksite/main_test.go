package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	title, body := render("# A: b\n\n| | |\n|---|---|\n| Date | x |\n\nText with `co<de>` and [link](other.md)\nsecond line.\n\n- one\n  more\n- two\n\n    code <x>\n\n1. first\n2. second\n")
	if title != "A: b" {
		t.Fatal(title)
	}
	for _, want := range []string{
		`<table class="facts"><tr><th>Date</th><td>x</td></tr></table>`,
		`<p>Text with <code>co&lt;de&gt;</code> and <a href="other.html">link</a> second line.</p>`,
		"<li>one more</li>\n<li>two</li>",
		"<pre>code &lt;x&gt;</pre>",
		"<ol>\n<li>first</li>\n<li>second</li>\n</ol>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
}

// Die echten Berichte müssen sich bauen lassen: ohne Skripte, ohne fremde Dateien,
// und alle Verweise zwischen den Seiten müssen ein Ziel haben.
func TestBuildReports(t *testing.T) {
	out := t.TempDir()
	if err := build("../../reports", out); err != nil {
		t.Fatal(err)
	}
	pages, _ := filepath.Glob(filepath.Join(out, "*.html"))
	if len(pages) < 3 {
		t.Fatalf("pages: %v", pages)
	}
	for _, p := range pages {
		data, _ := os.ReadFile(p)
		s := string(data)
		for _, bad := range []string{"<script", "url(", ".md\"", "<img", "@import"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains %q", filepath.Base(p), bad)
			}
		}
		for _, m := range strings.Split(s, `href="`)[1:] {
			u := m[:strings.Index(m, `"`)]
			if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "#") {
				continue
			}
			if _, err := os.Stat(filepath.Join(out, u)); err != nil {
				t.Errorf("%s links to missing %s", filepath.Base(p), u)
			}
		}
	}
}
