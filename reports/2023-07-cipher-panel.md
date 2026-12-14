# Cipher Panel: one long line at the end of a server script

| | |
|---|---|
| Date | first public reports July 2023 |
| Type | family, written from public sources only |
| Offered at | leaked and re-uploaded resources, according to the reports |
| Latch rating | defused rebuilds of this pattern: BACKDOOR 99/100 |
| Status | publicly known, see sources |

This report is based on public forum threads and tools, not on a sample we analysed
ourselves. Where only a single post claims something, it is marked as unconfirmed.

## In short

Cipher Panel is a backdoor sold to people who want control over other people's FiveM
servers. Server owners find a single, very long line of unreadable Lua in server
scripts they never touched. That line fetches code from the operator's server and runs
it with full server rights.

## How it gets onto a server

According to the Cfx.re thread, the affected servers had installed resources from leak
sites and unofficial re-uploads, not from Tebex or the official forum. Once one
infected resource runs, the line shows up in other resources as well. Reported places
include `mapmanager_server.lua`, `hardcap/server.lua` and server files of
illenium-appearance.

## What the code does

1. The names `PerformHttpRequest`, `assert` and `load` are not written out. They are
   built from `\x..` escape codes, so a search for "PerformHttpRequest" finds nothing.
2. Variable names are long random strings, one reported example has about 70 characters.
3. The line sends an HTTP request to the operator's server. A decoded address from the
   thread pointed to a path ending in `/v2_/stage3.php`.
4. The answer is passed to `load` and executed. From here on the operator decides what
   runs on the server.

The line sits at the end of an otherwise normal file, often after a long run of spaces,
so it is out of view in an editor.

## How to recognise it

- One very long line with `\x` escape codes in a server script you did not write.
- Strings named in public scanners: `Enchanced_Tabs`, `helpCode`, `helperServer`.
- Domains named in the block list of FivemCipherFinder: `cipher-panel[.]me`,
  `ciphercheats[.]com`, `keyx[.]club`, `docsfivem[.]com` (list incomplete).
- Unconfirmed, single reports: a file `SubAFiveM.exe` in the server folder and an added
  `@mysql-async` line in `fxmanifest.lua`.

Latch reports this pattern as `LUA-LOADER-001` (critical) together with the obfuscation
and hidden-code rules, and rates the resource as a backdoor:

    BACKDOOR 99/100  <resource>
      + runs code it downloads from the network
      + the call that runs the code is disguised
      + strings in the same file are written as escape codes

## If you have it

Deleting the line is not enough, several owners reported that it came back.

1. Stop the server.
2. Replace every resource with a clean copy from the original source. Do not clean
   files by hand.
3. Treat the machine as compromised: change database, rcon, txAdmin and FiveM licence
   keys.
4. Scan the fresh `resources` folder with Latch before the first start.

## Evidence and sources

- Cfx.re forum, "A weird line gets added to some resources" (July 2023): https://forum.cfx.re/t/a-weird-line-gets-added-to-some-resources/5142544
- FivemCipherFinder, strings and domain list: https://github.com/exersalza/FivemCipherFinder
- ericstolly/cipher, reverse-engineering notes: https://github.com/ericstolly/cipher

## Changes to this report

- 2026-12-14: first version.
