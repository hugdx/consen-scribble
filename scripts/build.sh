#!/usr/bin/env bash
# Build Consen - Scribble on macOS / Linux.
# VERSION=1.2.3 scripts/build.sh stamps that version; default comes from git tags.
set -euo pipefail
cd "$(dirname "$0")/.."

need() { command -v "$1" >/dev/null 2>&1 || { echo "error: '$1' not found. $2" >&2; exit 1; }; }

need go "Install Go from https://go.dev/dl/"
need node "Install Node.js >= 20 from https://nodejs.org/"
need npm "Install Node.js >= 20 from https://nodejs.org/"
need git "Install git >= 2.30"
if ! command -v wails >/dev/null 2>&1; then
  echo "wails not found; installing v2.17.3 ..."
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
  export PATH="$PATH:$(go env GOPATH)/bin"
fi

args=(-clean)
case "$(uname -s)" in
  Linux)
    need pkg-config "Debian/Ubuntu: sudo apt install pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev"
    if pkg-config --exists webkit2gtk-4.1; then
      args+=(-tags webkit2_41)
    elif ! pkg-config --exists webkit2gtk-4.0; then
      echo "error: webkit2gtk dev package missing." >&2
      echo "  Debian/Ubuntu: sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev" >&2
      echo "  Fedora:        sudo dnf install gtk3-devel webkit2gtk4.1-devel" >&2
      echo "  Arch:          sudo pacman -S gtk3 webkit2gtk-4.1" >&2
      exit 1
    fi
    ;;
  Darwin)
    need xcode-select "Run: xcode-select --install"
    args+=(-platform darwin/universal)
    ;;
esac

source scripts/version.sh
echo "Version $VERSION ($COMMIT)"
(cd frontend && npm ci)
(cd backend && wails build "${args[@]}" -ldflags "$GO_LDFLAGS" "$@")
echo "Done. Output in build/bin"
