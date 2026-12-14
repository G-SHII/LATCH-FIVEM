#!/bin/bash
# Erzeugt testdata/manifest.json (eigener Korpus) und, falls testdata/external
# vorhanden ist, testdata/external-manifest.json (nachgeholte GPL-Dateien).
# Aufruf: sh testdata/mkmanifest.sh <repo-wurzel>
# Erwartungen stehen in der case-Tabelle unten.
T="$1/testdata"

entries() {
  first=1
  find . -type f \( -name '*.lua' -o -name '*.js' \) | sed 's|^\./||' | LC_ALL=C sort | while read -r f; do
    exp=''; extra=''
    case "$f" in
      bad/*/fxmanifest.lua) ;;
      bad/l23_*) exp='"LUA-LOADER-001"'; extra=', "parser_fallback": true, "note": "absichtlich kaputte Syntax, prueft den Rueckfall auf Token-Ebene"';;
      bad/l*) exp='"LUA-LOADER-001"';;
      bad/j*) exp='"JS-LOADER-001"';;
      bad/o04_*) exp='"OBF-LONGLINE-001"';;
      bad/o05_*) exp='"OBF-HIDDEN-001", "LUA-LOADER-001"';;
      bad/o06_*) exp='"OBF-HIDDEN-001", "JS-LOADER-001"';;
      bad/o*) exp='"OBF-ENTROPY-001"';;
      bad/s*) exp='"SECRET-EXFIL-001"';;
      bad/x*) exp='"EXEC-SHELL-001"';;
      bad/f*) exp='"FS-WRITE-001"';;
      bad/p*) exp='"LUA-LOADER-001", "SPREAD-001"';;
      bad/m*/sink.lua) exp='"LUA-LOADER-001"'; extra=', "note": "Datenfluss ueber Dateigrenzen"';;
      bad/m*) ;;
      bad/e*) exp='"LUA-EVENT-RCE-001"';;
      bad/n*) exp='"IDENT-EXFIL-001"';;
      bad/a*) exp='"ACE-GRANT-001"';;
      bad/i*) exp='"IOC-MARKER-001"';;
      clean/gegenproben/g13_log_write.lua) extra=', "known_false_positives": ["FS-WRITE-001"], "note": "gewoehnlicher Schreibzugriff, wird absichtlich als niedriger Hinweis gemeldet"';;
      esx_core/esx_whitelist/web/dist/assets/index-C7jK1Nlg.js) extra=', "known_false_positives": ["OBF-LONGLINE-001"], "note": "minifizierter Web-Build, lange Zeile wird in JS nur als niedriger Hinweis gemeldet"';;
      clean/ox_lib/.github/actions/bump-package-version.js) extra=', "known_false_positives": ["FS-WRITE-001"], "note": "Build-Skript schreibt package.json, niedriger Hinweis"';;
    esac
    [ $first -eq 0 ] && echo ','
    first=0
    printf '    {"path": "%s", "expect": [%s]%s}' "$f" "$exp" "$extra"
  done
  echo
}

cd "$T/corpus" || exit 1
{
echo '{'
echo '  "comment": "Erwartung je Korpus-Datei. expect = Regel-IDs, die anschlagen muessen. Alles andere, was anschlaegt, zaehlt als Fehlalarm. known_false_positives = bekannte Fehlalarme: werden gezaehlt und ausgewiesen, lassen den Test aber nicht scheitern.",'
echo '  "sources": ['
echo '    {"dir": "clean/ox_lib", "origin": "https://github.com/overextended/ox_lib", "ref": "v3.43.2 (7c496276d67143b61a575618d5ab52863ee24768)", "license": "LGPL-3.0"},'
echo '    {"dir": "clean/gegenproben", "origin": "selbst geschrieben", "ref": "-", "license": "CC0-1.0"},'
echo '    {"dir": "bad", "origin": "selbst geschrieben nach oeffentlich beschriebenen Mustern, entschaerft", "ref": "-", "license": "CC0-1.0"}'
echo '  ],'
echo '  "files": ['
entries
echo '  ]'
echo '}'
} > "$T/manifest.json"

if [ -d "$T/external" ]; then
cd "$T/external" || exit 1
{
echo '{'
echo '  "comment": "Erwartung fuer die nachgeholten Dateien unter testdata/external (nicht im Repo, siehe scripts/fetch-testdata.sh). Pfade relativ zu testdata/external.",'
echo '  "sources": ['
echo '    {"dir": "qb-core", "origin": "https://github.com/qbcore-framework/qb-core", "ref": "9b3cddcce93e5e12cbcf6b47b866b687d32ac7bf", "license": "GPL-3.0"},'
echo '    {"dir": "esx_core", "origin": "https://github.com/esx-framework/esx_core", "ref": "1.16.4 (03c3fc7cf41c91663d24b55b7989bc12e39ebc98)", "license": "GPL-3.0 (mustache.min.js darin: MIT)"}'
echo '  ],'
echo '  "files": ['
entries
echo '  ]'
echo '}'
} > "$T/external-manifest.json"
fi
