# Tests and builds both programs. Needs Go (https://go.dev/dl). Run from this folder.
# They go in "bin" unless you name another folder: .\build.ps1 -Out ..
param([string]$Out = "bin")
$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"
go test ./tracker
if ($LASTEXITCODE) { exit 1 }
go build -tags production -trimpath -ldflags "-s -w -H windowsgui" -o (Join-Path $Out "Metamer Dashboard.exe") .
if ($LASTEXITCODE) { exit 1 }
go build -trimpath -ldflags "-s -w" -o (Join-Path $Out "Metamer Website.exe") ./cmd/website
if ($LASTEXITCODE) { exit 1 }
"Built in $Out"
