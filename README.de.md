<div align="center">

<img src="docs/logo.png" width="96" alt="">

# Latch for FiveM

**Findet Backdoors in FiveM-Ressourcen, bevor dein Server sie ausführt.**

[![CI](https://github.com/G-SHII/LATCH-FIVEM/actions/workflows/ci.yml/badge.svg)](https://github.com/G-SHII/LATCH-FIVEM/actions/workflows/ci.yml)
![License: MIT](https://img.shields.io/badge/license-MIT-blue)
![Windows, Linux, macOS](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-555)
![No network](https://img.shields.io/badge/network-none-2ea44f)

[Schnellstart](#schnellstart) · [Was es findet](#was-es-findet) · [Wie es arbeitet](#wie-es-arbeitet) · [Kommandozeile](#kommandozeile) · [Berichte](reports/README.md) · [FAQ](#faq) · [English](README.md)

</div>

Ein Gratis-Autohändler, ein geleaktes MLO, ein „gefixtes“ HUD: Die meisten FiveM-Backdoors
kommen in einer Ressource, die jemand heruntergeladen hat. Sie warten nach dem Start ein
paar Sekunden, holen Code von einem fremden Server und führen ihn mit vollen Rechten auf
deinem aus. Latch liest jede Lua- und JS-Datei, bevor du den Server startest, und sagt dir,
welche das tun.

![Latch-Fenster nach dem Scan eines resources-Ordners](docs/window.jpg)

Im Beispiel stuft Latch `free_cardealer` mit 90 von 100 als Backdoor ein: Der angebliche
Update-Check führt aus, was der fremde Server zurückschickt, die Adresse ist als Liste
von Zeichencodes getarnt, damit sie keiner per Suche findet, und er wartet erst eine Weile,
bevor er loslegt. (`free_cardealer` ist eine harmlose, selbst geschriebene Probe, die
anderen Ressourcen sind echt.) Der zweite Fund, `io.popen` in
ox_doorlock, ist echt, aber harmlos: Es listet Tür-Dateien auf. Er bleibt ein Fund und
bekommt keine Backdoor-Einstufung.

## Schnellstart

1. [`latch-windows-amd64.exe`](https://github.com/G-SHII/LATCH-FIVEM/releases/latest/download/latch-windows-amd64.exe)
   herunterladen (Linux und macOS auf der [Release-Seite](https://github.com/G-SHII/LATCH-FIVEM/releases)).
2. Den `resources`-Ordner, eine einzelne Ressource oder eine heruntergeladene `.zip` draufziehen.
3. Fenster lesen. Der volle Bericht geht im Browser auf.

Keine Installation, kein Konto, kein Internet. Bei Doppelklick auf `latch.exe` fragt das
Programm nach dem Ordner, und nach jedem Scan kannst du den nächsten reinziehen. Die
Programmausgaben sind englisch.

<details>
<summary>Windows sagt „Der Computer wurde durch Windows geschützt“</summary>

Die Programme sind noch nicht signiert, deshalb warnt SmartScreen beim ersten Start.
Download mit `SHA256SUMS.txt` aus demselben Release abgleichen
(`Get-FileHash latch-windows-amd64.exe` in PowerShell), dann „Weitere Informationen“ und
„Trotzdem ausführen“.
</details>

<details>
<summary>Manche Virenscanner schlagen bei der .exe an</summary>

Am 15. Dezember 2026 meldeten 3 von 69 Scannern bei VirusTotal die Windows-Datei von v0.3.0:
Microsoft (`Trojan:Win32/Wacatac.B!ml`), Huorong (`Ransom/Bugbugo.a`) und Trapmine
(`Malicious.high.ml.score`). [Zum ganzen Ergebnis](https://www.virustotal.com/gui/file/93fdd46ab08f1e0ce856fba530836e7acf6dc186d57d02ba5b71a2196c2f447c).

Wir halten das für Fehlalarme. Die Namen bei Microsoft und Trapmine deuten auf
maschinelles Lernen hin, nicht auf einen bekannten Schädling, und die Datei ist nicht
signiert. Beweisen können wir dir das nicht, aber du kannst es nachprüfen: Das Release baut
[GitHub Actions](.github/workflows/release.yml) aus dem Quellcode in diesem Repository, und
du kannst Latch [selbst bauen](#selbst-bauen). Wenn dein Scanner die Datei blockiert und
du unsicher bist, starte sie nicht.
</details>

## Warum Latch

**Es liest nur.** Gescannter Code wird nie ausgeführt. Latch ändert und löscht nichts an
deinen Ressourcen und öffnet keine Netzverbindung. Der Bericht landet in
`%TEMP%\latch-reports`, nie im gescannten Ordner. Eine ZIP wird in einen temporären Ordner
entpackt, der nach dem Scan wieder weg ist.

**Es versteht den Code.** Lua und JS werden als Syntaxbaum gelesen und über Variablen,
Aliase, `_G["..."]`-Tricks, Hex- und Base64-Strings und über Dateigrenzen hinweg verfolgt.
Ein Nachlader, der auf drei Dateien verteilt ist, bleibt ein Fund.

**Es weiß, was FiveM ausführt.** Dateien, die nicht im Manifest stehen und die kein Skript
nachlädt (Build-Skripte, CI-Aktionen, Demo-Werkzeuge), werden auf niedrig gesetzt. Ein Fund
in Code, der wirklich läuft, bleibt voll.

**Es sagt nur „Backdoor“, wenn es sicher ist.** Ein einzelner Fund reicht dafür nie. Latch
zählt unabhängige Indizien zusammen, gefährliches Verhalten plus der Versuch, es zu
verstecken, zu einem Wert von 0 bis 100. Ab 75 heißt eine Ressource „likely backdoor“, ab
90 „backdoor“. Bei 47 beliebten freien Ressourcen bekam keine einzige eines der beiden
Etiketten. Latch kennt außerdem die Originaldateien von 22 beliebten Ressourcen: Sitzt ein
Nachlader in einer Datei, die vom Original abweicht, gilt das sofort als Backdoor. Wie streng das ist und wie es gemessen wird: [reports/README.md](reports/README.md)
(englisch).

**Es sagt dir, was es nicht sehen kann.** Escrow-verschlüsselte und binäre Dateien stehen je
Ressource als „not verifiable“ im Bericht, statt still als sauber zu gelten.

## An echten Ressourcen getestet

| Test | Ergebnis |
|---|---|
| 47 beliebte freie Ressourcen (ox, qb, qbx, ps, EasyAdmin, pma-voice und mehr), 1149 Dateien | 2,5 s, 0 kritisch, 2 hoch: beides echt riskanter Code, keine Backdoor |
| 28 Nachbauten von Backdoor-Familien aus öffentlichen Analysen | 26 gefunden |
| Testkorpus aus entschärften Proben und sauberen Gegenproben | alle erwarteten Treffer, kein falscher kritischer Fund |

Alle Proben sind selbst geschrieben und entschärft nach öffentlichen Beschreibungen
(Domains nur `example.invalid`). An echter Schadsoftware ist Latch nicht gemessen.

![HTML-Bericht von Latch](docs/report.png)

## Was es findet

| Muster | Beispiel |
|---|---|
| Nachlader | eine HTTP-Antwort landet in `load`, `loadstring`, `eval`, `Function` oder `vm` |
| Code-Ausführung über Netz-Events | ein Client kann Code schicken, den der Server ausführt; ACE-geschützte Admin-Tools zählen niedriger |
| Abfluss von Geheimnissen | rcon-Passwort, Lizenzschlüssel, Datenbankzugang oder Spielerkennungen gehen an eine fremde Adresse |
| Shell- und Dateizugriff | `os.execute`, `io.popen`, `child_process`, Schreiben in fremde Ressourcen |
| Fest verdrahtete Admin-Rechte | eine feste License- oder Steam-ID bekommt Rechte |
| Verschleierung | dichte Datenblöcke, sehr lange Zeilen, Code hinter langen Leerzeichenfolgen |
| Ausbreitung | derselbe verdächtige Code in mehreren Ressourcen |

Die volle Liste mit IDs und Schweregraden steht in [`rules/README.md`](rules/README.md).

### Grenzen

- Reine C2-Beacons (eine Anfrage nach Hause, ohne Code nachzuladen oder Geheimnisse mitzuschicken) erkennt Latch nicht.
- Die Regeln für Event-RCE, Kennungs-Abfluss und Admin-Rechte gibt es nur für Lua.
- Ein Fund ist ein Grund, den Code zu lesen, kein Beweis für eine Backdoor. Niedrige Funde sind meist minifizierte Web-Builds und normales Dateischreiben.

## Wie es arbeitet

| Ansatz | Wann er greift | Sieht Nachlader hinter Verschleierung | Führt fremden Code aus |
|---|---|---|---|
| Code von Hand lesen | vor dem Start | nur mit viel Zeit | nein |
| Anti-Backdoor-Ressourcen, die `PerformHttpRequest` abfangen | während der Server läuft | wenn der Nachlader zuschlägt | ja, die Backdoor läuft schon |
| Latch | vor dem Start | ja, über Syntaxbaum und Datenfluss | nein |

Latch und ein Laufzeit-Schutz schließen sich nicht aus. Latch ist die Kontrolle an der Tür.

## Kommandozeile

    latch <ordner|datei|zip>         wie Draufziehen auf latch.exe
    latch scan <pfad>                Textausgabe, Exit-Code für CI
    latch scan <pfad> --html bericht.html
    latch scan <pfad> --json
    latch verify <ressource>         mit einem bekannten Original vergleichen
    latch rules                      geladene Regeln auflisten

Jeder Fund nennt Datei, Zeile, Regel-ID, Schweregrad und einen Satz Begründung.

| Option | Wirkung |
|---|---|
| `--json` | Ausgabe als JSON |
| `--html <datei>` | zusätzlich HTML-Bericht, eine Datei, offline lesbar, nach Schweregrad sortiert |
| `--fail-on <stufe>` | ab welcher Stufe der Exit-Code 1 wird: `low`, `medium`, `high` (Standard), `critical`, `never` |
| `--ignore <datei>` | Ignore-Datei; ohne Angabe wird `.latchignore` im gescannten Ordner benutzt |
| `--no-ignore` | keine Ignore-Datei benutzen |
| `--rules <ordner>` | eigene Regeldateien dazuladen |
| `--include-node-modules` | `node_modules` mitscannen |

Exit-Codes: `0` nichts ab der Schwelle, `1` Funde, `2` Fehler (Pfad fehlt, kaputte Regel- oder Ignore-Datei).

### Ignore-Datei

Für bestätigte Fehlalarme. Eine Zeile je Eintrag, `#` leitet einen Kommentar ein:

    # <REGEL-ID oder *>  <pfad-glob>[:<zeile>]
    FS-WRITE-001   meine_logs/server/log.lua        # schreibt nur das eigene Logfile
    OBF-LONGLINE-001  **/web/dist/**                # Web-Builds
    *              [intern]/altlast/**

Pfade sind relativ zum gescannten Ordner. Einträge, die auf keinen Fund mehr passen, meldet der Scanner als Hinweis.

### CI

[`examples/github-actions/latch-scan.yml`](examples/github-actions/latch-scan.yml) ist ein
Beispiel-Workflow für GitHub Actions: scannt `resources/` bei jedem Push, lässt den Job bei
Funden ab `high` fehlschlagen und hängt den HTML-Bericht an.

### Abgleich mit Originalen

    latch verify <pfad-zur-ressource>
    latch hashdb list

vergleicht eine Ressource mit einem bekannten Original aus der Hash-Datenbank und meldet
geänderte, zusätzliche und fehlende Dateien. Hinterlegt sind 21 Ressourcen, die meisten mit
den letzten drei Releases. Die Datenbank pflegt das eigene Programm `latch-db`, das als
einziges ins Netz geht. Format und Pflege stehen in [`hashdb/README.md`](hashdb/README.md).

## FAQ

**Lädt Latch meine Ressourcen irgendwo hoch?**
Nein. Im Scanner steckt kein Netzwerkcode. Du kannst ihn auf einem Rechner ohne Internet laufen lassen.

**Kann es Escrow-verschlüsselte Ressourcen prüfen?**
Das kann kein statischer Scanner. Latch listet sie als „not verifiable“, damit du weißt,
bei welchen Ressourcen du dem Verkäufer vertrauen musst.

**Es meldet etwas in einer bekannten Ressource. Ist das eine Backdoor?**
Meistens nicht. Lies die Begründung und den Codeausschnitt. Ist es harmlos, trag es in
`.latchignore` ein. Wenn du eine echte Backdoor vermutest, steht in [SECURITY.md](SECURITY.md),
was du tun kannst.

**Warum steht bei einem Fund, er sei gesenkt, weil FiveM die Datei nicht ausführt?**
Die Datei steht weder im Manifest noch lädt ein Skript sie nach. Auf deinem Server kann sie
also nichts anrichten.

## Selbst bauen

    go build -o latch.exe ./cmd/latch

oder für Windows und Linux zusammen nach `dist/`:

    powershell -File scripts/build.ps1      # Windows
    sh scripts/build.sh                     # Linux, macOS, Git Bash

Es gibt keine Fremdpakete, nur die Go-Standardbibliothek. Icon, Versionsinfo und Manifest
von `latch.exe` und `latch-db.exe` stecken in `rsrc_windows_amd64.syso` in `cmd/latch` und
`cmd/latch-db`, das `go build` von selbst einbindet. Neu erzeugen (etwa für eine neue
Version) mit `sh scripts/winres.sh 0.3.0`, das holt sich das Werkzeug go-winres. Das Icon
zeichnet `go run ./scripts/mkicon cmd/latch/winres/icon.ico`.

### Regeln und Tests

Die Regeln liegen als JSON-Dateien in `rules/`, siehe [`rules/README.md`](rules/README.md).
Neue Muster kommen als Änderung an einer Regeldatei plus Probe und Gegenprobe im Korpus.

    go test ./...
    go test ./... -v -run 'Corpus|Blindtest'

läuft ohne Netz und gibt Treffer, Verpasste und Fehlalarme je Regel aus.

- `testdata/corpus` mit `testdata/manifest.json`: eigene Proben unter `bad/` (selbst geschrieben,
  entschärft, Domains nur `example.invalid`), saubere Gegenproben und ein Ausschnitt aus ox_lib
  (LGPL-3.0, Lizenztext liegt daneben).
- `testdata/blindtest` mit `testdata/blindtest-manifest.json`: 28 entschärfte Nachbauten echter
  Backdoor-Familien, Quellen je Familie im Manifest. Verpasste Proben sind ein Messergebnis, kein Testfehler.
- Die GPL-Dateien aus qb-core und esx_core liegen nicht im Repo. Wer den vollständigen Lauf will,
  holt sie von festen Commits nach `testdata/external` (nicht eingecheckt):

      sh scripts/fetch-testdata.sh

  Fehlt der Ordner, werden die Tests dafür übersprungen.

## Sicherheit

Lücken in Latch melden und was tun bei einem Backdoor-Fund: [SECURITY.md](SECURITY.md).

## Lizenz

MIT, siehe [`LICENSE`](LICENSE). Der Ausschnitt aus ox_lib unter `testdata/corpus/clean/ox_lib` bleibt LGPL-3.0.
