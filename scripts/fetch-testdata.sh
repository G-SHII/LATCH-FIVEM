#!/bin/sh
# Holt die GPL-lizenzierten Testdateien aus qb-core und esx_core von festen
# Commits nach testdata/external (nicht eingecheckt). Braucht git und Netz.
# Der Scanner selbst geht nie ins Netz, das hier ist nur ein Hilfswerkzeug.
#
# Aufruf:  sh scripts/fetch-testdata.sh
# Ohne Netz, aus vorhandenen Klonen:
#          LATCH_MIRROR=/pfad/mit/qb-core/und/esx_core sh scripts/fetch-testdata.sh
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LIST="$ROOT/testdata/external-files.txt"
DEST="$ROOT/testdata/external"
WORK="$(mktemp -d)"

url_of() {
  case "$1" in
    qb-core)  echo "https://github.com/qbcore-framework/qb-core" ;;
    esx_core) echo "https://github.com/esx-framework/esx_core" ;;
  esac
}
ref_of() {
  case "$1" in
    qb-core)  echo "9b3cddcce93e5e12cbcf6b47b866b687d32ac7bf" ;;
    esx_core) echo "03c3fc7cf41c91663d24b55b7989bc12e39ebc98" ;;
  esac
}

for repo in qb-core esx_core; do
  src="$(url_of "$repo")"
  if [ -n "${LATCH_MIRROR:-}" ]; then src="$LATCH_MIRROR/$repo"; fi
  ref="$(ref_of "$repo")"
  echo "hole $repo @ $ref aus $src"
  git init -q "$WORK/$repo"
  git -C "$WORK/$repo" -c core.autocrlf=false fetch -q --depth 1 "$src" "$ref"
  git -C "$WORK/$repo" -c core.autocrlf=false -c advice.detachedHead=false checkout -q FETCH_HEAD
done

n=0
TAB="$(printf '\t')"
while IFS="$TAB" read -r repo from to; do
  case "$repo" in ''|'#'*) continue ;; esac
  mkdir -p "$DEST/$(dirname "$to")"
  cp "$WORK/$repo/$from" "$DEST/$to"
  n=$((n + 1))
done < "$LIST"
echo "$n Dateien nach testdata/external kopiert."
echo "Arbeitsordner $WORK kann weg."
