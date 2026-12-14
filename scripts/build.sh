#!/bin/sh
# Baut Scanner und latch-db für Windows und Linux nach dist/. Braucht nur Go, keine Fremdpakete.
set -e
cd "$(dirname "$0")/.."
mkdir -p dist
export CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/latch-windows-amd64.exe ./cmd/latch
GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/latch-linux-amd64 ./cmd/latch
# latch-db ist das getrennte Werkzeug fuer die Hash-Datenbank (geht ins Netz, der Scanner nicht)
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/latch-db-windows-amd64.exe ./cmd/latch-db
GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/latch-db-linux-amd64 ./cmd/latch-db
ls -l dist
