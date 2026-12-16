<div align="center">

<img src="docs/logo.png" width="96" alt="">

# Latch for FiveM

**Find backdoors in FiveM resources before your server runs them.**

[![CI](https://github.com/G-SHII/LATCH-FIVEM/actions/workflows/ci.yml/badge.svg)](https://github.com/G-SHII/LATCH-FIVEM/actions/workflows/ci.yml)
![License: MIT](https://img.shields.io/badge/license-MIT-blue)
![Windows, Linux, macOS](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-555)
![No network](https://img.shields.io/badge/network-none-2ea44f)

[Quick start](#quick-start) · [What it finds](#what-it-finds) · [How it works](#how-it-works) · [Command line](#command-line) · [Reports](reports/README.md) · [FAQ](#faq) · [Deutsch](README.de.md)

</div>

A free car dealer, a leaked MLO, a "fixed" HUD: most FiveM backdoors arrive inside a
resource someone downloaded. They wait a few seconds after start, fetch code from a
server and run it with full rights on yours. Latch reads every Lua and JS file before
you start the server and tells you which ones do that.

![Latch window after scanning a resources folder](docs/window.jpg)

In this example Latch rates `free_cardealer` as a backdoor, 90 out of 100: its "update
check" runs whatever the server sends back, the address is spelled out as a list of
character codes so nobody finds it by searching, and it waits a while before it starts.
(`free_cardealer` is a harmless sample we wrote ourselves, the other resources are real.)
The second finding, `io.popen` in
ox_doorlock, is real but harmless: it lists door files. It stays a finding and gets no
backdoor rating.

## Quick start

1. Download [`latch-windows-amd64.exe`](https://github.com/G-SHII/LATCH-FIVEM/releases/latest/download/latch-windows-amd64.exe)
   (Linux and macOS builds are on the [releases page](https://github.com/G-SHII/LATCH-FIVEM/releases)).
2. Drag your `resources` folder, a single resource or a downloaded `.zip` onto it.
3. Read the window. The full report opens in your browser.

No install, no account, no internet connection. Double-clicking `latch.exe` asks for a
folder instead, and after each scan you can drag in the next one.

<details>
<summary>Windows says "Windows protected your PC"</summary>

The programs are not code-signed yet, so SmartScreen warns on first start. Compare the
download with `SHA256SUMS.txt` from the same release
(`Get-FileHash latch-windows-amd64.exe` in PowerShell), then choose "More info" and
"Run anyway".
</details>

<details>
<summary>Some virus scanners flag the .exe</summary>

On 15 December 2026, 3 of 69 scanners on VirusTotal flagged the Windows build of v0.3.0:
Microsoft (`Trojan:Win32/Wacatac.B!ml`), Huorong (`Ransom/Bugbugo.a`) and Trapmine
(`Malicious.high.ml.score`). [See the full result](https://www.virustotal.com/gui/file/93fdd46ab08f1e0ce856fba530836e7acf6dc186d57d02ba5b71a2196c2f447c).

We believe these are false positives. The Microsoft and Trapmine names point to machine
learning verdicts, not to a known piece of malware, and the file is unsigned. We cannot
prove that to you, but you can check it: the release is built by
[GitHub Actions](.github/workflows/release.yml) from the source in this repository, and
you can [build it yourself](#build-from-source). If your scanner blocks the file and you
are not sure, do not run it.
</details>

## Why Latch

**It only reads.** Scanned code is never executed. Latch changes and deletes nothing in
your resources and opens no network connection. The report goes to
`%TEMP%\latch-reports`, never into the scanned folder. A zip is unpacked into a
temporary folder that is removed after the scan.

**It understands the code.** Lua and JS are parsed into syntax trees and followed through
variables, aliases, `_G["..."]` tricks, hex and base64 strings and across files, so a
loader split over three files is still one finding.

**It knows what FiveM runs.** Files that are not in the manifest and that no script loads
(build scripts, CI actions, demo tools) are lowered to low. A finding in code that actually
runs keeps its full severity.

**It says "backdoor" only when it is sure.** A single finding never earns that word.
Latch adds up independent signs, dangerous behaviour plus an attempt to hide it, into
a score out of 100. From 75 a resource is a "likely backdoor", from 90 a "backdoor".
On 47 popular free resources not one got either label. Latch also knows the original
files of 22 popular resources: a loader in a file that differs from the original is
rated as a backdoor straight away. How strict the rating is and
how it is measured: [reports/README.md](reports/README.md).

**It tells you what it cannot see.** Escrow-encrypted and binary files are listed per
resource as "not verifiable" instead of being silently counted as clean.

## Tested on real resources

| Test | Result |
|---|---|
| 47 popular free resources (ox, qb, qbx, ps, EasyAdmin, pma-voice and more), 1149 files | 2.5 s, 0 critical, 2 high: both real risky code, no backdoor |
| 28 rebuilds of backdoor families described in public analyses | 26 found |
| Test corpus of defused samples plus clean counter-samples | every expected hit, no false critical |

All samples are self-written, defused rebuilds of public descriptions (domains only
`example.invalid`). Latch has not been measured against live malware.

![Latch HTML report](docs/report.png)

## What it finds

| Pattern | Example |
|---|---|
| Remote code loaders | an HTTP response ends up in `load`, `loadstring`, `eval`, `Function` or `vm` |
| Code execution through network events | a client can send code that the server runs; ACE-protected admin tools are rated lower |
| Leaking secrets | rcon password, license key, database credentials or player identifiers sent to an outside address |
| Shell and file access | `os.execute`, `io.popen`, `child_process`, writes into other resources |
| Hard-coded admin rights | a fixed license or Steam ID gets permissions |
| Obfuscation | dense data blocks, very long lines, code hidden behind long runs of whitespace |
| Spreading | the same suspicious code in several resources |

The full list with IDs and severities is in [`rules/README.md`](rules/README.md).

### Known limits

- Plain C2 beacons (a request home without loading code or leaking secrets) are not detected.
- The rules for event RCE, identifier leaks and admin rights exist for Lua only.
- A finding is a reason to read the code, not proof of a backdoor. Low findings are mostly minified web builds and ordinary file writes.

## How it works

| Approach | When it acts | Sees loaders behind obfuscation | Runs untrusted code |
|---|---|---|---|
| Reading the code by hand | before start | only with a lot of time | no |
| Anti-backdoor resources that hook `PerformHttpRequest` | while the server runs | when the loader actually fires | yes, the backdoor is already running |
| Latch | before start | yes, via syntax trees and data flow | no |

Latch and a runtime guard do not exclude each other. Latch is the check at the door.

## Command line

    latch <folder|file|zip>          same as dragging onto latch.exe
    latch scan <path>                text output, exit code for CI
    latch scan <path> --html report.html
    latch scan <path> --json
    latch verify <resource>          compare with a known original release
    latch rules                      list the loaded rules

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

[`examples/github-actions/latch-scan.yml`](examples/github-actions/latch-scan.yml) scans
your server repository on every push and fails the build on high findings.

### Compare with originals

    latch verify <path-to-resource>
    latch hashdb list

compares a resource with a known original release and reports modified, added and
missing files. The database covers 21 resources and is maintained by the separate
program `latch-db`, the only part that accesses the network. See
[`hashdb/README.md`](hashdb/README.md).

## FAQ

**Does Latch upload my resources anywhere?**
No. The scanner has no network code at all. You can run it on a machine without internet.

**Can it check escrow-encrypted resources?**
No static scanner can. Latch lists them as "not verifiable", so you know which resources
you have to trust the seller for.

**It found something in a well-known resource. Is that a backdoor?**
Usually not. Read the reason line and the code snippet. If it is legitimate, add it to
`.latchignore`. If you think it is a real backdoor, see [SECURITY.md](SECURITY.md).

**Why does a finding say it was lowered because FiveM does not run the file?**
The file is neither in the manifest nor loaded by any script, so it cannot do anything
on your server.

## Build from source

    go build -o latch ./cmd/latch

or for Windows and Linux together into `dist/`:

    sh scripts/build.sh

There are no third-party packages, only the Go standard library. Icon, version info and
manifest of `latch.exe` and `latch-db.exe` come from `rsrc_windows_amd64.syso` in
`cmd/latch` and `cmd/latch-db`, which `go build` picks up by itself. To rebuild them (for
example for a new version) run `sh scripts/winres.sh 0.3.0`; the icon is drawn by
`go run ./scripts/mkicon cmd/latch/winres/icon.ico`.

### Rules and tests

The rules are JSON files in `rules/`, see [`rules/README.md`](rules/README.md). New patterns
come as a change to a rule file plus a sample and a clean counter-sample in the corpus.

    go test ./...
    go test ./... -v -run 'Corpus|Blindtest'

runs offline and prints hits, misses and false positives per rule. `testdata/corpus` holds
self-written, defused samples and clean counter-samples; `testdata/blindtest` holds 28
rebuilds of real backdoor families with sources.

## Security

How to report a bypass, and what to do when you find a backdoor in a resource:
[SECURITY.md](SECURITY.md).

## License

MIT, see [`LICENSE`](LICENSE). The excerpt from ox_lib under `testdata/corpus/clean/ox_lib`
remains LGPL-3.0.
