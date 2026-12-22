# Build Consen - Scribble (Gio UI) on Windows.
# Run: powershell -ExecutionPolicy Bypass -File scripts\build.ps1 [-Arch amd64|arm64] [-Nsis]
# $env:VERSION='1.2.3' stamps that version; default comes from git tags.
# -Nsis also builds build\bin\consen-scribble-<arch>-installer.exe (needs makensis).
param(
  [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
  [switch]$Nsis
)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')

function Need($cmd, $hint) {
  if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "'$cmd' not found. $hint" }
}
Need go  'Install Go from https://go.dev/dl/'
Need git 'Install Git for Windows from https://git-scm.com/'
if ($Nsis) { Need makensis 'Install NSIS from https://nsis.sourceforge.io/' }

$goBin = Join-Path (go env GOPATH) 'bin'
if ($env:PATH -notlike "*$goBin*") { $env:PATH += ";$goBin" }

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
# The names below are the package-level variables in gioproto/main.go.
$ldflags = "-X main.buildVersion=$version -X main.gitCommit=$commit -X main.buildTime=$buildDate"
# VERSIONINFO / NSIS need plain X.Y.Z.
$numeric = if ($version -match '^\d+\.\d+\.\d+') { $Matches[0] } else { '0.0.0' }
Write-Host "Version $version ($commit), $Arch"

New-Item -ItemType Directory -Force build\bin | Out-Null
$exe = Join-Path (Get-Location) 'build\bin\consen-scribble.exe'

# The exe icon comes from a .syso built from icon.ico by rsrc; the Go linker only
# picks it up when the file name matches GOARCH. The .syso files for amd64/arm64 are
# committed, so plain `go build` embeds the icon too; regenerate only when stale.
$ico = 'build\windows\icon.ico'
$syso = "gioproto\rsrc_windows_$Arch.syso"
if (-not (Test-Path $ico)) {
  Write-Host "$ico missing; building without an exe icon"
} elseif (-not (Test-Path $syso) -or (Get-Item $ico).LastWriteTime -gt (Get-Item $syso).LastWriteTime) {
  if (-not (Get-Command rsrc -ErrorAction SilentlyContinue)) {
    Write-Host 'rsrc not found; installing it (embeds the exe icon) ...'
    go install github.com/akavel/rsrc@latest
    if ($LASTEXITCODE -ne 0) { throw 'installing rsrc failed' }
  }
  rsrc -ico $ico -arch $Arch -o $syso
  if ($LASTEXITCODE -ne 0) { throw 'rsrc failed' }
}

Push-Location gioproto
$savedGoarch = $env:GOARCH; $savedCgo = $env:CGO_ENABLED
try {
  $env:GOARCH = $Arch
  $env:CGO_ENABLED = '0' # the Gio app talks to Direct3D through syscalls; no cgo needed
  go build -trimpath -buildvcs=false -ldflags "-w -s -H windowsgui $ldflags" -o $exe .
  if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
} finally {
  $env:GOARCH = $savedGoarch; $env:CGO_ENABLED = $savedCgo
  Pop-Location
}

if ($Nsis) {
  # project.nsi is standalone: it takes the binary, version and arch as -D flags.
  makensis `
    "-DAPP_BINARY=$exe" `
    "-DPRODUCT_VERSION=$numeric" `
    "-DINSTALLER_ARCH=$Arch" `
    build\windows\nsis\project.nsi
  if ($LASTEXITCODE -ne 0) { throw 'makensis failed' }
  $installer = "build\bin\consen-scribble-$Arch-installer.exe"
  if (-not (Test-Path $installer)) { throw "expected installer not found: $installer" }
  Write-Host "Done. Installer: $installer"
}
Write-Host "Done. Output in $exe"