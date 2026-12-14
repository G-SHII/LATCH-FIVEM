# Rules

Each rule is a JSON file in this folder. The files are embedded into the program;
with `--rules <dir>` the scanner additionally loads your own files (the same `id` replaces the bundled rule).

| Field | Meaning |
|---|---|
| `id` | rule ID, included in every finding |
| `detector` | which detector evaluates the rule (see below) |
| `severity` | `low`, `medium`, `high` or `critical` |
| `title`, `description` | texts for the report and the docs |
| `languages` | optional: `lua`, `js` |
| `params` | name lists and thresholds of the detector |

## Detectors

| Detector | Rule | What it looks for |
|---|---|---|
| `lua-loader` | LUA-LOADER-001 | HTTP response ends up in `load`/`loadstring` (data flow over the syntax tree) |
| `js-loader` | JS-LOADER-001 | network response ends up in `eval`/`Function`/`vm` (token level) |
| `obf-entropy` | OBF-ENTROPY-001 | data blocks: high entropy, hex block, escape chains |
| `obf-longline` | OBF-LONGLINE-001 | very long lines |
| `obf-hidden` | OBF-HIDDEN-001 | code behind long runs of whitespace |
| `secret-exfil` | SECRET-EXFIL-001 | server secret together with an outbound request |
| `exec-shell` | EXEC-SHELL-001 | `os.execute`, `io.popen`, `child_process` |
| `fs-write` | FS-WRITE-001 | writing to other resources or script files |
| `event-rce` | LUA-EVENT-RCE-001 | parameter of a network event ends up in `load` (Lua only; lower if the handler checks ACE permissions) |
| `ident-exfil` | IDENT-EXFIL-001 | player identifiers or tokens sent in an outbound request (Lua only) |
| `ace-grant` | ACE-GRANT-001 | admin rights granted via `ExecuteCommand` with fixed values (Lua only) |
| `spread` | SPREAD-001 | the same suspicious code in several resources |
| `regex` | IOC-MARKER-001 | freely definable patterns per line |

## Contributing

- **New name for an existing rule** (for example another HTTP function or another secret convar): add an entry to the matching list under `params`.
- **New pattern without Go code:** a new file with `"detector": "regex"` and a list `patterns` (regular expressions in Go syntax, checked line by line). Template: `ioc-markers.json`.
- **Always include:** a defused sample under `testdata/corpus/bad/` (domains only `example.invalid`), a clean counter-sample under `testdata/corpus/clean/gegenproben/` and the expectation in `testdata/manifest.json`. `go test ./...` must be green afterwards.
