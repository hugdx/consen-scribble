#!/usr/bin/env bash
# Build Consen - Scribble (Gio UI, plain `go build`) on macOS / Linux.
# VERSION=1.2.3 scripts/build.sh stamps that version; default comes from git tags.
# On Linux the binary needs cgo (X11 + EGL); see scripts/build-linux-docker.sh
# for a build that needs nothing but Docker on the host.
set -euo pipefail
cd "$(dirname "$0")/.."

need() { command -v "$1" >/dev/null 2>&1 || { echo "error: '$1' not found. $2" >&2; exit 1; }; }

need go "Install Go from https://go.dev/dl/"
need git "Install git >= 2.30"

source scripts/version.sh
echo "Version $VERSION ($COMMIT)"

# The Gio window toolkit talks to X11 / EGL through cgo on Linux.
if [ "$(uname -s)" = "Linux" ]; then
    need pkg-config "Debian/Ubuntu: sudo apt install pkg-config"
    missing=""
    need "${CC:-cc}" "Debian/Ubuntu: sudo apt install build-essential"
    for mod in x11 x11-xcb xcursor xfixes xkbcommon xkbcommon-x11 egl \
               wayland-client wayland-cursor wayland-egl; do
        pkg-config --exists "$mod" || missing="$missing $mod"
    done
    # Gio compiles against the Vulkan headers (the library is dlopen()ed at
    # runtime, so only the header is needed here).
    echo '#include <vulkan/vulkan.h>' | "${CC:-cc}" -E -x c - >/dev/null 2>&1 \
        || missing="$missing vulkan-headers"
    if [ -n "$missing" ]; then
        echo "error: missing development packages for:$missing" >&2
        echo "  Debian/Ubuntu: sudo apt install libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev libwayland-dev libegl-dev libvulkan-dev" >&2
        echo "  Fedora:        sudo dnf install libX11-devel libxkbcommon-devel libxkbcommon-x11-devel libXcursor-devel libXfixes-devel wayland-devel mesa-libEGL-devel vulkan-headers" >&2
        echo "  Arch:          sudo pacman -S libx11 libxkbcommon libxkbcommon-x11 libxcursor libxfixes wayland mesa vulkan-headers" >&2
        echo "  Or build without installing anything: scripts/build-linux-docker.sh" >&2
        exit 1
    fi
fi

mkdir -p build/bin
case "$(uname -s)" in
  Linux)
    (cd gioproto && go build -trimpath -buildvcs=false \
      -ldflags "-w -s $GO_LDFLAGS" -o ../build/bin/consen-scribble "$@")
    ;;
  Darwin)
    need xcode-select "Run: xcode-select --install"
    need lipo "Install the Xcode command line tools: xcode-select --install"
    need codesign "Install the Xcode command line tools: xcode-select --install"
    # Info.plist needs plain X.Y.Z (same rule as release.yml).
    NUMERIC="$(echo "$VERSION" | grep -oE '^[0-9]+\.[0-9]+\.[0-9]+' || echo 0.0.0)"
    # macOS 12.0 is the oldest release worth supporting.
    for arch in arm64 amd64; do
      (cd gioproto && CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=12.0 \
        CGO_CFLAGS=-mmacosx-version-min=12.0 CGO_LDFLAGS=-mmacosx-version-min=12.0 \
        GOARCH=$arch go build -trimpath -buildvcs=false \
        -ldflags "-w -s $GO_LDFLAGS" "$@" -o "../build/bin/consen-scribble-$arch" .)
    done
    app="build/bin/Consen - Scribble.app"
    rm -rf "$app"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    lipo -create -output "$app/Contents/MacOS/consen-scribble" \
      build/bin/consen-scribble-arm64 build/bin/consen-scribble-amd64
    sed "s/__VERSION__/$NUMERIC/g" build/darwin/Info.plist > "$app/Contents/Info.plist"
    cp build/darwin/icons.icns "$app/Contents/Resources/icons.icns"
    rm -f build/bin/consen-scribble-arm64 build/bin/consen-scribble-amd64
    # arm64 refuses unsigned binaries: ad-hoc sign.
    codesign --force --deep -s - "$app"
    codesign --verify --deep --strict "$app"
    ;;
  *)
    echo "error: unsupported host $(uname -s); use scripts/build.ps1 on Windows" >&2
    exit 1
    ;;
esac
echo "Done. Output in build/bin"