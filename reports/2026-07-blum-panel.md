# Blum Panel: a "control panel" whose resource is the backdoor

| | |
|---|---|
| Date | public warning 21 July 2026, earliest payload reported for November 2024 |
| Type | family, written from public sources only |
| Offered at | a site that calls itself a FiveM control panel; carried by free and leaked scripts |
| Latch rating | not measured on a sample yet |
| Status | publicly known, see sources |

This report summarises two public sources: a warning on the Cfx.re forum and an
analysis published on GitHub by a server team. We have read both, but we have not
analysed a sample ourselves. Where the two sources disagree, both versions are given.
The analysis also names people and customers; we leave that out here.

## In short

Blum Panel, called "Blum Panel / Warden Panel" in the analysis, presents itself as a
control panel for FiveM servers. According to the analysis it is sold as a
subscription to people who want control over other people's servers, and it is built
on code from Cipher Panel. What ends up in the
resources folder is a loader: it downloads JavaScript from the operator's server and
runs it. According to both sources the downloaded code can run system commands and
read files; the forum warning also names stolen browser logins and Discord tokens.

## How it gets onto a server

The analysis names free and leaked scripts as the usual way in. The loader hides in
files that look like build tooling, for example `yarn_builder.js`,
`webpack_builder.js` or `babel_config.js`, and in Lua files protected with Luraph.

## What the code does

1. It looks like a normal resource and uses ordinary calls such as
   `GetCurrentResourceName` and `onResourceStop`.
2. It sets a marker in `GlobalState`. The analysis names `GlobalState.miauss` and
   `GlobalState.ggWP`.
3. It waits before it does anything. The forum warning says about 20 seconds; the
   analysis lists other delays (about 2, 3 and 32 seconds), so this differs by version.
4. It downloads code from the operator's server and runs it with `eval`. The forum
   warning describes three addresses tried in order, the analysis more than 20
   fallback addresses.
5. Strings are hidden with XOR and character codes (`String.fromCharCode`,
   `charCodeAt`).
6. According to the analysis it spreads: a dropper is copied into more than 40
   resource files, and `fxmanifest.lua`, `server.cfg` and txAdmin files are changed,
   including an added admin entry in `admins.json`.

## How to recognise it

- JS in a resource that combines a download, `eval` and `String.fromCharCode`.
- Build-tool file names (`yarn_builder.js`, `webpack_builder.js`, `babel_config.js`)
  in a resource that has no build step.
- Domains named in the sources: `blum-panel[.]me`, `warden-panel[.]me`, `9ns1[.]com`,
  `fivems[.]lt`, `jking[.]lt`.
- An admin in txAdmin's `admins.json` that nobody on the team created.

Latch detects the download-then-`eval` chain as `JS-LOADER-001` (critical). Together
with the character-code strings or with copies in other resources that gives a rating
of "likely backdoor" or higher. The domains and the two `GlobalState` markers are in
Latch's marker list.

## If you have it

1. Stop the server and remove the affected resources. Because it spreads, replace all
   resources with clean copies rather than deleting one file.
2. Reinstall txAdmin from the official release and check `admins.json`.
3. Block the domains.
4. Change every password used on that machine from a clean device (rcon, txAdmin,
   database, Discord). The analysis recommends reinstalling Windows if the server
   process ran with admin rights.
5. Scan the fresh `resources` folder with Latch before the first start.

## Evidence and sources

- Cfx.re forum warning (21 July 2026): https://forum.cfx.re/t/warning-blum-panel-blum-panel-me-warden-panel-me-is-a-malicious-backdoor-remote-code-loader-hidden-in-resources/5415839
- Independent analysis: https://github.com/ImJer/blum-panel-fivem-backdoor-analysis

## Changes to this report

- 2026-12-14: first version.
- 2026-12-14: checked against both sources. Removed the claim that the marker makes
  it run only once. Added entry path, spreading, txAdmin changes and further domains
  from the analysis.
