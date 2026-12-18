# Build Consen - Scribble on Windows (Wails v3, plain `go build`).
# Run: powershell -ExecutionPolicy Bypass -File scripts\build.ps1 [-Arch amd64|arm64] [-Nsis]
# $env:VERSION='1.2.3' stamps that version; default comes from git tags.
# -Nsis also builds build\bin\consen-scribble-<arch>-installer.exe (needs makensis).
# The portable exe does not embed WebView2; the installer installs it.
param(
  [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
  [switch]$Nsis
)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')

function Need($cmd, $hint) {
  if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "'$cmd' not found. $hint" }
}
Need go   'Install Go from https://go.dev/dl/'
Need node 'Install Node.js >= 20 from https://nodejs.org/'
Need npm  'Install Node.js >= 20 from https://nodejs.org/'
Need git  'Install Git for Windows from https://git-scm.com/'
if ($Nsis) { Need makensis 'Install NSIS from https://nsis.sourceforge.io/' }

$wailsVersion = 'v3.1.0' # keep in sync with backend/go.mod, scripts/version.sh and the WAILS_VERSION in both workflows
$goBin = Join-Path (go env GOPATH) 'bin'
if ($env:PATH -notlike "*$goBin*") { $env:PATH += ";$goBin" }
if (-not (Get-Command wails3 -ErrorAction SilentlyContinue)) {
  Write-Host "wails3 not found; installing $wailsVersion ..."
  go install "github.com/wailsapp/wails/v3/cmd/wails3@$wailsVersion"
  if ($LASTEXITCODE -ne 0) { throw 'installing wails3 failed' }
}

# Version shown in the About dialog (same rules as scripts/version.sh).
$version = $env:VERSION
if (-not $version) {
  # try/catch: with ErrorActionPreference=Stop, PowerShell 5 turns git's stderr into an error.
  try { $version = (git describe --tags --match 'v[0-9]*' --dirty 2>$null) } catch { $version = $null }
  if (-not $version) {
    $cfgVersion = (Select-String -Path build\config.yml -Pattern '^  version: *"([^"]*)"').Matches[0].Groups[1].Value
    $version = "$cfgVersion-dev"
  }
}
$version = $version -replace '^v', ''
try { $commit = (git rev-parse --short HEAD 2>$null) } catch { $commit = '' }
$buildDate = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
$ldflags = "-X main.version=$version -X main.commit=$commit -X main.buildDate=$buildDate"
# VERSIONINFO / NSIS need plain X.Y.Z.
$numeric = if ($version -match '^\d+\.\d+\.\d+') { $Matches[0] } else { '0.0.0' }
Write-Host "Version $version ($commit), $Arch"

# v3 has no bundled build command: build the UI that backend/main.go embeds.
Push-Location frontend
npm ci
if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' }
npm run build
if ($LASTEXITCODE -ne 0) { throw 'npm run build failed' }
Pop-Location

# Render info.json / manifest / wails_tools.nsh into build\.gen.
wails3 update build-assets -dir build/.gen -config build/config.yml `
  -name consen-scribble -binaryname consen-scribble -productversion $numeric -productdescription 'Consen - Scribble' -silent
if ($LASTEXITCODE -ne 0) { throw 'wails3 update build-assets failed' }

New-Item -ItemType Directory -Force build\bin | Out-Null
$exe = Join-Path (Get-Location) 'build\bin\consen-scribble.exe'
try {
  wails3 generate syso -arch $Arch -icon build/windows/icon.ico `
    -manifest build/.gen/windows/wails.exe.manifest -info build/.gen/windows/info.json `
    -out "backend/wails_windows_$Arch.syso"
  if ($LASTEXITCODE -ne 0) { throw 'wails3 generate syso failed' }

  Push-Location backend
  $savedGoarch = $env:GOARCH; $savedCgo = $env:CGO_ENABLED
  try {
    $env:GOARCH = $Arch
    $env:CGO_ENABLED = '0' # v3 on Windows needs no cgo; lets arm64 cross-build on an amd64 runner
    go build -tags production -trimpath -buildvcs=false -ldflags "-w -s -H windowsgui $ldflags" -o $exe .
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
  } finally {
    $env:GOARCH = $savedGoarch; $env:CGO_ENABLED = $savedCgo
    Pop-Location
  }
} finally {
  Remove-Item backend\*.syso -ErrorAction SilentlyContinue
}

if ($Nsis) {
  $nsisDir = 'build\.gen\windows\nsis'
  New-Item -ItemType Directory -Force $nsisDir | Out-Null
  Copy-Item build\windows\nsis\project.nsi $nsisDir -Force
  # project.nsi refers to ..\icon.ico, i.e. build\.gen\windows\icon.ico.
  Copy-Item build\windows\icon.ico build\.gen\windows\icon.ico -Force
  wails3 generate webview2bootstrapper -dir $nsisDir
  if ($LASTEXITCODE -ne 0) { throw 'wails3 generate webview2bootstrapper failed' }
  # Keep the v2 installed exe name "Consen - Scribble.exe" so an in-place upgrade
  # replaces the old exe (pins keep working) and the WebView2 data dir
  # (%APPDATA%\<exe name>) stays the one the uninstaller removes.
  # project.nsi/wails_tools.nsh define PRODUCT_EXECUTABLE under !ifndef, so -D wins.
  $exeName = '-DPRODUCT_EXECUTABLE=Consen - Scribble.exe'
  $binArg = if ($Arch -eq 'arm64') { "-DARG_WAILS_ARM64_BINARY=$exe" } else { "-DARG_WAILS_AMD64_BINARY=$exe" }
  Push-Location $nsisDir
  try {
    makensis $exeName $binArg project.nsi
    if ($LASTEXITCODE -ne 0) { throw 'makensis failed' }
  } finally { Pop-Location }
  $installer = "build\bin\consen-scribble-$Arch-installer.exe"
  if (-not (Test-Path $installer)) { throw "expected installer not found: $installer" }
  Write-Host "Done. Installer: $installer"
}
Write-Host 'Done. Output in build\bin\consen-scribble.exe'
