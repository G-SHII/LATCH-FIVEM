# Baut Scanner und latch-db für Windows und Linux nach dist\. Braucht nur Go, keine Fremdpakete.
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
New-Item -ItemType Directory -Force dist | Out-Null
$env:CGO_ENABLED = "0"
$env:GOARCH = "amd64"
$env:GOOS = "windows"; go build -trimpath -ldflags "-s -w" -o dist\latch-windows-amd64.exe .\cmd\latch
$env:GOOS = "linux";   go build -trimpath -ldflags "-s -w" -o dist\latch-linux-amd64 .\cmd\latch
$env:GOOS = "windows"; go build -trimpath -ldflags "-s -w" -o dist\latch-db-windows-amd64.exe .\cmd\latch-db
$env:GOOS = "linux";   go build -trimpath -ldflags "-s -w" -o dist\latch-db-linux-amd64 .\cmd\latch-db
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
Get-ChildItem dist | Select-Object Name, Length
