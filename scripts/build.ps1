# Build Consen - Scribble on Windows. Run: powershell -ExecutionPolicy Bypass -File scripts\build.ps1
# $env:VERSION='1.2.3' stamps that version; default comes from git tags.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')

function Need($cmd, $hint) {
  if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "'$cmd' not found. $hint" }
}
Need go   'Install Go from https://go.dev/dl/'
Need node 'Install Node.js >= 20 from https://nodejs.org/'
Need npm  'Install Node.js >= 20 from https://nodejs.org/'
Need git  'Install Git for Windows from https://git-scm.com/'

if (-not (Get-Command wails -ErrorAction SilentlyContinue)) {
  Write-Host 'wails not found; installing v2.17.3 ...'
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
  $env:PATH += ";" + (Join-Path (go env GOPATH) 'bin')
}

# Version shown in the About dialog (same rules as scripts/version.sh).
$version = $env:VERSION
if (-not $version) {
  # try/catch: with ErrorActionPreference=Stop, PowerShell 5 turns git's stderr into an error.
  try { $version = (git describe --tags --match 'v[0-9]*' --dirty 2>$null) } catch { $version = $null }
  if (-not $version) {
    $version = ((Get-Content backend\wails.json -Raw | ConvertFrom-Json).info.productVersion) + '-dev'
  }
}
$version = $version -replace '^v', ''
try { $commit = (git rev-parse --short HEAD 2>$null) } catch { $commit = '' }
$buildDate = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
$ldflags = "-X main.version=$version -X main.commit=$commit -X main.buildDate=$buildDate"
Write-Host "Version $version ($commit)"

# WebView2 ships with Windows 10/11. `-webview2 embed` bundles the bootstrapper so
# machines without it (older Windows, stripped images) install it on first run.
Push-Location frontend
npm ci
if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' }
Pop-Location

Push-Location backend
wails build -clean -platform windows/amd64 -webview2 embed -ldflags $ldflags @args
$wailsExit = $LASTEXITCODE
Pop-Location
if ($wailsExit -ne 0) { throw 'wails build failed' }
Write-Host 'Done. Output in build\bin\consen-scribble.exe'
