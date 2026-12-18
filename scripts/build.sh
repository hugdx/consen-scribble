#!/usr/bin/env bash
# Build Consen - Scribble on macOS / Linux (Wails v3, plain `go build`).
# VERSION=1.2.3 scripts/build.sh stamps that version; default comes from git tags.
set -euo pipefail
cd "$(dirname "$0")/.."

need() { command -v "$1" >/dev/null 2>&1 || { echo "error: '$1' not found. $2" >&2; exit 1; }; }

need go "Install Go from https://go.dev/dl/"
need node "Install Node.js >= 20 from https://nodejs.org/"
need npm "Install Node.js >= 20 from https://nodejs.org/"
need git "Install git >= 2.30"

source scripts/version.sh
echo "Version $VERSION ($COMMIT)"

if [ "$(uname -s)" = "Linux" ]; then
    need pkg-config "Debian/Ubuntu: sudo apt install pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev"
    if ! pkg-config --exists webkit2gtk-4.1; then
      echo "error: webkit2gtk-4.1 dev package missing." >&2
      echo "  Debian/Ubuntu: sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev" >&2
      echo "  Fedora:        sudo dnf install gtk3-devel webkit2gtk4.1-devel" >&2
      echo "  Arch:          sudo pacman -S gtk3 webkit2gtk-4.1" >&2
      exit 1
    fi
fi

# Common to every OS: v3 has no `wails build`, so nothing else builds the UI
# that backend/main.go embeds (frontend/dist).
(cd frontend && npm ci && npm run build)

mkdir -p build/bin
case "$(uname -s)" in
  Linux)
    # gtk3 selects GTK3 + WebKit2GTK 4.1 (v3 defaults to GTK4 + WebKitGTK 6.0).
    (cd backend && go build -tags production,gtk3 -trimpath -buildvcs=false \
      -ldflags "-w -s $GO_LDFLAGS" -o ../build/bin/consen-scribble . "$@")
    ;;
  Darwin)
    need xcode-select "Run: xcode-select --install"
    echo "error: the macOS build is not migrated to Wails v3 yet." >&2
    exit 1
    ;;
esac
echo "Done. Output in build/bin"
