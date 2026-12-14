#!/bin/sh
# Erzeugt cmd/latch/rsrc_windows_amd64.syso (Icon, Versionsinfo, Manifest), das
# "go build" für Windows automatisch einbindet. Aufruf: sh scripts/winres.sh 0.3.0
# Das Werkzeug go-winres liegt in tools/ oder wird per "go run" geholt.
set -e
cd "$(dirname "$0")/.."
v="${1#v}"
[ -n "$v" ] || { echo "usage: sh scripts/winres.sh <version>" >&2; exit 2; }
# Windows will vier Zahlen: 0.3.0-rc1 -> 0.3.0.0
num=$(printf '%s' "$v" | sed 's/[^0-9.].*$//; s/\.$//')
case "$num" in *.*.*.*) ;; *.*.*) num="$num.0" ;; *.*) num="$num.0.0" ;; *) num="$num.0.0.0" ;; esac
if [ -x tools/go-winres.exe ]; then w=tools/go-winres.exe
elif [ -x tools/go-winres ]; then w=tools/go-winres
else w="go run github.com/tc-hib/go-winres@v0.3.3"; fi
$w make --in cmd/latch/winres/winres.json --out cmd/latch/rsrc --arch amd64 \
  --file-version "$num" --product-version "$v"
ls -l cmd/latch/rsrc_windows_amd64.syso
