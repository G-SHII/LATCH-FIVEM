# Latch for FiveM

Statischer Scanner, der Backdoors in FiveM-Ressourcen sucht. Er liest nur:
gescannter Code wird nie ausgeführt, an den Ressourcen wird nichts geändert oder gelöscht,
und das Programm öffnet keine Netzverbindung.

![HTML-Bericht von Latch](docs/report.png)

## Herunterladen

Fertige Programme für Windows, Linux und macOS hängen an jedem Release, dazu `SHA256SUMS.txt`.
Die Programmausgaben sind englisch.

Funde in Dateien, die FiveM nie ausführt (Build-Skripte, CI-Aktionen, Demo-Werkzeuge, die nicht im Manifest stehen und die kein Skript nachlädt), werden auf niedrig gesetzt. Lädt ein Skript so eine Datei nach, bleibt der Fund voll.

Sicherheitslücken in Latch melden und was tun bei einem Backdoor-Fund: [SECURITY.md](SECURITY.md).

## Bauen

    go build -o latch.exe ./cmd/latch

oder für Windows und Linux zusammen nach `dist/`:

    powershell -File scripts/build.ps1      # Windows
    sh scripts/build.sh                     # Linux, macOS, Git Bash

Es gibt keine Fremdpakete, nur die Go-Standardbibliothek.

Icon, Versionsinfo und Manifest von `latch.exe` und `latch-db.exe` stecken in
`rsrc_windows_amd64.syso` in `cmd/latch` und `cmd/latch-db`, das `go build` von selbst einbindet. Neu erzeugen
(etwa für eine neue Version) mit `sh scripts/winres.sh 0.3.0`, das holt sich das
Werkzeug go-winres. Das Icon zeichnet `go run ./scripts/mkicon cmd/latch/winres/icon.ico`.

## Benutzen

Unter Windows geht's ohne Kommandozeile: den `resources`-Ordner, eine einzelne Ressource
oder eine heruntergeladene `.zip` auf `latch.exe` ziehen. Ein Fenster zeigt das Ergebnis,
der volle Bericht geht im Browser auf. Bei Doppelklick auf `latch.exe` fragt das Programm
nach dem Ordner, und nach jedem Scan kannst du den nächsten reinziehen. Der Bericht landet
in `%TEMP%\latch-reports`, nie im gescannten Ordner. Eine ZIP wird in einen temporären
Ordner entpackt, der nach dem Scan wieder weg ist; die ZIP selbst bleibt unverändert.
Im Terminal geht dasselbe mit `latch <ordner oder zip>`.

Die Programme sind noch nicht signiert, deshalb kann Windows SmartScreen beim ersten Start
warnen. Download mit `SHA256SUMS.txt` abgleichen, dann „Weitere Informationen“ und
„Trotzdem ausführen“.

    latch scan <pfad-zu-resources>
    latch scan <pfad> --json
    latch scan <pfad> --html bericht.html
    latch rules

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

`examples/github-actions/latch-scan.yml` ist ein Beispiel-Workflow für GitHub Actions:
baut den Scanner, scannt `resources/`, lässt den Job bei Funden ab `high` fehlschlagen und hängt den HTML-Bericht an.

## Regeln

Die Regeln liegen als JSON-Dateien in `rules/`, siehe `rules/README.md`.
Neue Muster kommen als Änderung an einer Regeldatei plus Probe und Gegenprobe im Korpus.

## Abgleich mit Originalen

    latch verify <pfad-zur-ressource>
    latch hashdb list

vergleicht eine Ressource mit einem bekannten Original aus der Hash-Datenbank und meldet
geänderte, zusätzliche und fehlende Dateien. Hinterlegt sind 21 Ressourcen, die meisten mit
den letzten drei Releases. Die Datenbank pflegt das eigene Programm `latch-db`, das als einziges
ins Netz geht. Format und Pflege stehen in `hashdb/README.md`.

## Tests und Testdaten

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

## Lizenz

MIT, siehe `LICENSE`. Der Ausschnitt aus ox_lib unter `testdata/corpus/clean/ox_lib` bleibt LGPL-3.0.
