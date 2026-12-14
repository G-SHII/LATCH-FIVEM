package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"sort"

	"latch/hashdb"
)

// cmdVerify gleicht eine Ressource mit einem bekannten Original ab.
func cmdVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbDir := fs.String("db", "", "")
	name := fs.String("name", "", "")
	version := fs.String("version", "", "")
	asJSON := fs.Bool("json", false, "")
	flags, pos := splitArgs(args, map[string]bool{"json": true})
	if err := fs.Parse(flags); err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "verify needs exactly one resource folder. Example: latch verify ./resources/qb-core")
		return 2
	}
	db, err := hashdb.Load(*dbDir)
	if err != nil {
		fmt.Fprintln(stderr, "Hash database:", err)
		return 2
	}
	resName := *name
	if resName == "" {
		abs, err := filepath.Abs(pos[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		resName = filepath.Base(abs)
	}
	diff, err := db.Verify(pos[0], resName, *version)
	if err != nil {
		fmt.Fprintln(stderr, "Verify:", err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(diff)
	} else {
		how := ""
		if diff.Guessed {
			how = " (version not given, best match)"
		}
		fmt.Fprintf(stdout, "%s against original %s%s\n", diff.Resource, diff.Version, how)
		if diff.Ref != "" {
			fmt.Fprintf(stdout, "Ref: %s, hashes from: %s\n", diff.Ref, diff.Origin)
		}
		list := func(title string, items []string) {
			if len(items) == 0 {
				return
			}
			fmt.Fprintf(stdout, "\n%s (%d):\n", title, len(items))
			for i, it := range items {
				if i == 40 {
					fmt.Fprintf(stdout, "  … and %d more\n", len(items)-40)
					break
				}
				fmt.Fprintf(stdout, "  %s\n", it)
			}
		}
		list("MODIFIED compared to the original", diff.Modified)
		list("ADDED, not present in the original", diff.Added)
		list("MISSING compared to the original", diff.Missing)
		fmt.Fprintf(stdout, "\n%d files unchanged, %d modified, %d added, %d missing.\n",
			diff.Same, len(diff.Modified), len(diff.Added), len(diff.Missing))
		if diff.Clean() {
			fmt.Fprintln(stdout, "No modified or added files.")
		} else {
			fmt.Fprintln(stdout, "Review the modified and added files: if a backdoor was planted, that is where it sits. Your own changes (config) show up here as well.")
		}
	}
	if diff.Clean() {
		return 0
	}
	return 1
}

// cmdHashDB verwaltet die Hash-Datenbank.
func cmdHashDB(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "hashdb needs a subcommand: add or list")
		return 2
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("hashdb list", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dbDir := fs.String("db", "", "")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		db, err := hashdb.Load(*dbDir)
		if err != nil {
			fmt.Fprintln(stderr, "Hash database:", err)
			return 2
		}
		names := make([]string, 0, len(db.Entries))
		for k := range db.Entries {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			e := db.Entries[k]
			for _, r := range e.Releases {
				fmt.Fprintf(stdout, "%-14s %-10s %5d files  %-10s %s\n", e.Resource, r.Version, len(r.Files), e.License, e.Source)
			}
		}
		return 0
	case "add":
		fs := flag.NewFlagSet("hashdb add", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dbDir := fs.String("db", "hashdb", "")
		name := fs.String("name", "", "")
		version := fs.String("version", "", "")
		ref := fs.String("ref", "", "")
		origin := fs.String("origin", "git-tree", "")
		source := fs.String("source", "", "")
		license := fs.String("license", "", "")
		flags, pos := splitArgs(args[1:], nil)
		if err := fs.Parse(flags); err != nil {
			return 2
		}
		if len(pos) != 1 || *name == "" || *version == "" {
			fmt.Fprintln(stderr, "Usage: latch hashdb add <dir> --name <resource> --version <version> [--ref <commit>] [--origin git-tree|release-zip] [--source <url>] [--license <spdx>] [--db <dir>]")
			return 2
		}
		path, n, err := hashdb.AddRelease(*dbDir, hashdb.Entry{Resource: *name, Source: *source, License: *license}, *version, *ref, *origin, pos[0])
		if err != nil {
			fmt.Fprintln(stderr, "hashdb add:", err)
			return 2
		}
		fmt.Fprintf(stdout, "%s %s: %d files written to %s.\n", *name, *version, n, path)
		return 0
	}
	fmt.Fprintf(stderr, "hashdb: unknown subcommand %q\n", args[0])
	return 2
}
