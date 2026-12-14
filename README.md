# Latch for FiveM

Static scanner that looks for backdoors in FiveM resources. It only reads:
scanned code is never executed, nothing in your resources is changed or deleted,
and the scanner opens no network connection.

Deutsche Fassung: [README.de.md](README.de.md)

![Latch HTML report](docs/report.png)

## What it finds

- Remote loaders in Lua and JS: an HTTP response ends up in `load`, `loadstring`, `eval`, `Function` or `vm`, also through aliases, `_G["..."]`, hex and base64 strings, and across several files of one resource
- Code execution through network events, with ACE-protected admin tools reported at a lower severity
- Server secrets (rcon password, license key, database credentials) or player identifiers sent to an outside address
- Shell access (`os.execute`, `io.popen`, `child_process`) and writes into other resources
- Hard-coded admin permissions
- Obfuscation: dense data blocks, very long lines, code hidden behind long runs of whitespace
- The same suspicious code in several resources, a sign of spreading

Escrow-encrypted files cannot be read by any static scanner. Latch lists them per resource as "not verifiable".

Findings in files that FiveM never runs (build scripts, CI actions, demo tools that are not in the manifest and that no script loads) are lowered to low. If a script loads such a file, the finding keeps its full severity.

## Known limits

- Plain C2 beacons (a request to a foreign address without loading code or leaking secrets) are not detected.
- The rules for event RCE, identifier exfiltration and admin permissions exist for Lua only.
- All test samples are self-written, defused rebuilds of publicly described patterns. Latch has not been measured against live malware.
- A finding is a reason to read the code, not proof of a backdoor. Low findings are mostly minified web builds and ordinary file writes.

## Download

Prebuilt programs for Windows, Linux and macOS are attached to each release, with `SHA256SUMS.txt`.

## Build

    go build -o latch ./cmd/latch

or for Windows and Linux together into `dist/`:

    sh scripts/build.sh

Icon, version info and manifest of `latch.exe` and `latch-db.exe` come from
`rsrc_windows_amd64.syso` in `cmd/latch` and `cmd/latch-db`, which `go build` picks up by itself. To rebuild them
(for example for a new version) run `sh scripts/winres.sh 0.3.0`; the icon is drawn by
`go run ./scripts/mkicon cmd/latch/winres/icon.ico`.

There are no third-party packages, only the Go standard library.

## Usage

No command line needed on Windows: drag your `resources` folder, a single resource
or a downloaded `.zip` onto `latch.exe`. A window shows the result and the full report
opens in your browser. Double-clicking `latch.exe` asks for the folder instead, and
after each scan you can drag in the next one. The report is saved to
`%TEMP%\latch-reports`, never into the scanned folder. A zip is unpacked into a
temporary folder that is removed after the scan; the zip itself stays untouched.
The same works with `latch <folder or zip>` in a terminal.

The programs are not code-signed yet, so Windows SmartScreen may warn on first start.
Check the download against `SHA256SUMS.txt`, then choose "More info" and "Run anyway".

    latch scan <path-to-resources>
    latch scan <path> --json
    latch scan <path> --html report.html
    latch rules

Every finding names file, line, rule ID, severity and one sentence of reasoning.

| Option | Effect |
|---|---|
| `--json` | output JSON |
| `--html <file>` | also write an HTML report, a single file, readable offline, sorted by severity |
| `--fail-on <level>` | exit code 1 from this severity up: `low`, `medium`, `high` (default), `critical`, `never` |
| `--ignore <file>` | ignore file; without it `.latchignore` in the scanned folder is used |
| `--no-ignore` | do not use an ignore file |
| `--rules <dir>` | load additional rule files |
| `--include-node-modules` | also scan `node_modules` |

Exit codes: `0` nothing at or above the threshold, `1` findings, `2` error.

### Ignore file

For confirmed false positives. One entry per line, `#` starts a comment:

    # <RULE-ID or *>  <path-glob>[:<line>]
    FS-WRITE-001      my_logs/server/log.lua     # only writes its own log file
    OBF-LONGLINE-001  **/web/dist/**             # web builds

Paths are relative to the scanned folder.

### CI

`examples/github-actions/latch-scan.yml` is a sample workflow for GitHub Actions.

## Compare with originals

    latch verify <path-to-resource>
    latch hashdb list

compares a resource with a known original release and reports modified, added and missing files.
The database covers 21 resources and is maintained by the separate program `latch-db`,
the only part that accesses the network. See `hashdb/README.md`.

## Rules

The rules are JSON files in `rules/`, see `rules/README.md`.
New patterns come as a change to a rule file plus a sample and a clean counter-sample in the corpus.

## Tests

    go test ./...
    go test ./... -v -run 'Corpus|Blindtest'

runs offline and prints hits, misses and false positives per rule. `testdata/corpus` holds
self-written, defused samples (domains only `example.invalid`) and clean counter-samples;
`testdata/blindtest` holds 28 rebuilds of real backdoor families with sources.

## Security

How to report a bypass, and what to do when you find a backdoor in a resource: [SECURITY.md](SECURITY.md).

## License

MIT, see `LICENSE`. The excerpt from ox_lib under `testdata/corpus/clean/ox_lib` remains LGPL-3.0.
