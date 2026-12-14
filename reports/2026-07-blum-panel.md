# Blum Panel: a "control panel" resource that is the backdoor

| | |
|---|---|
| Date | public warning July 2026 |
| Type | family, written from public sources only |
| Offered at | advertised as a server control panel (also as "Warden Panel") |
| Latch rating | not measured on a sample yet |
| Status | publicly known, see sources |

This report is based on one public warning on the Cfx.re forum and has not been checked
against a sample by us. Read it as a summary of that warning.

## In short

Blum Panel is advertised as a panel to manage a FiveM server. The resource you install
for it is a loader: it waits, downloads JavaScript from the operator's server and runs
it. The warning says the second stage can steal logins and run system commands; that
part was not shown in the post and is unconfirmed.

## What the code does

1. It looks like a normal resource and uses ordinary calls such as
   `GetCurrentResourceName`.
2. It writes a fixed marker into `GlobalState` so that it runs only once.
3. It waits about 20 seconds after start.
4. It downloads JavaScript over HTTPS and runs it with `eval`. If the first address
   fails, it tries two more.
5. Strings are hidden with XOR and character codes (`String.fromCharCode`).

## How to recognise it

- JS in a resource that combines `require("https").get`, `eval` or `new Function` and
  `String.fromCharCode`.
- Domains named in the warning: `blum-panel[.]me`, `warden-panel[.]me`.
- Unconfirmed: marker names `miaus` / `miauss`.

Latch detects the download-then-`eval` chain as `JS-LOADER-001` (critical). Together
with the character-code strings that gives a rating of "likely backdoor" or higher.
The two domains are in the marker list of Latch.

## If you have it

Stop the server, delete the resource, block the domains, and change every password
that was used on that machine from a clean device (rcon, txAdmin, database, Discord).

## Evidence and sources

- Cfx.re forum warning: https://forum.cfx.re/t/warning-blum-panel-blum-panel-me-warden-panel-me-is-a-malicious-backdoor-remote-code-loader-hidden-in-resources/5415839

## Changes to this report

- 2026-12-14: first version.
