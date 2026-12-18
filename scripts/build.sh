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

# Common to every OS: v3 has no bundled build command, so nothing else builds the UI
# that backend/main.go embeds (frontend/dist).
(cd frontend && npm ci && npm run build)

mkdir -p build/bin
case "$(uname -s)" in
  Linux)
    # gtk3 selects GTK3 + WebKit2GTK 4.1 (v3 defaults to GTK4 + WebKitGTK 6.0).
    (cd backend && go build -tags production,gtk3 -trimpath -buildvcs=false \
      -ldflags "-w -s $GO_LDFLAGS" -o ../build/bin/consen-scribble "$@" .)
    ;;
  Darwin)
    need xcode-select "Run: xcode-select --install"
    need lipo "Install the Xcode command line tools: xcode-select --install"
    need codesign "Install the Xcode command line tools: xcode-select --install"
    PATH="$PATH:$(go env GOPATH)/bin"
    command -v wails3 >/dev/null 2>&1 || go install "github.com/wailsapp/wails/v3/cmd/wails3@$WAILS_VERSION"
    # Info.plist needs plain X.Y.Z (same rule as release.yml).
    NUMERIC="$(echo "$VERSION" | grep -oE '^[0-9]+\.[0-9]+\.[0-9]+' || echo 0.0.0)"
    scripts/stamp-assets.sh "$NUMERIC"
    # macOS 12.0 is the Wails v3 minimum.
    for arch in arm64 amd64; do
      (cd backend && CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=12.0 \
        CGO_CFLAGS=-mmacosx-version-min=12.0 CGO_LDFLAGS=-mmacosx-version-min=12.0 \
        GOARCH=$arch go build -tags production -trimpath -buildvcs=false \
        -ldflags "-w -s $GO_LDFLAGS" "$@" -o "../build/bin/consen-scribble-$arch" .)
    done
    app="build/bin/Consen - Scribble.app"
    rm -rf "$app"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    lipo -create -output "$app/Contents/MacOS/consen-scribble" \
      build/bin/consen-scribble-arm64 build/bin/consen-scribble-amd64
    cp build/.gen/darwin/Info.plist "$app/Contents/Info.plist"
    cp build/darwin/icons.icns "$app/Contents/Resources/icons.icns"
    rm -f build/bin/consen-scribble-arm64 build/bin/consen-scribble-amd64 build/bin/consen-scribble
    # arm64 refuses unsigned binaries: ad-hoc sign.
    codesign --force --deep -s - "$app"
    codesign --verify --deep --strict "$app"
    ;;
esac
echo "Done. Output in build/bin"
