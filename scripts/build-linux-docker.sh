#!/usr/bin/env bash
# Build the Linux binary inside Docker: no GTK/WebKit dev packages and no sudo
# needed on the host (only Docker, Node.js and npm).
#   scripts/build-linux-docker.sh            -> build/bin/consen-scribble
#   scripts/build-linux-docker.sh --package  -> also .deb and .rpm in build/dist
set -euo pipefail
cd "$(dirname "$0")/.."

IMAGE=consen-scribble-linux-build:bookworm
PACKAGE=0
[[ "${1:-}" == "--package" ]] && PACKAGE=1

command -v docker >/dev/null || { echo "error: docker not found" >&2; exit 1; }
command -v npm >/dev/null || { echo "error: npm not found (Node.js >= 20)" >&2; exit 1; }

source scripts/version.sh
echo "==> Version $VERSION ($COMMIT)"

echo "==> Building frontend (host)"
(cd frontend && { [[ -d node_modules ]] || npm ci; } && npm run build)

echo "==> Preparing build image $IMAGE"
docker build -q -t "$IMAGE" -f scripts/docker/linux-build.Dockerfile scripts/docker >/dev/null

# Reuse the host's Go caches when present so rebuilds are fast.
GOMODCACHE_HOST="$(go env GOMODCACHE 2>/dev/null || echo "$HOME/go/pkg/mod")"
GOCACHE_HOST="$(go env GOCACHE 2>/dev/null || echo "$HOME/.cache/go-build")"
mkdir -p "$GOMODCACHE_HOST" "$GOCACHE_HOST" build/bin

echo "==> Compiling Go (container)"
# production = release build (no devtools); gtk3 selects GTK3 + WebKit2GTK 4.1
# (Wails v3 defaults to GTK4 + WebKitGTK 6.0).
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -e HOME=/tmp -e GOFLAGS=-buildvcs=false \
  -e GOMODCACHE=/gomod -e GOCACHE=/gocache \
  -v "$GOMODCACHE_HOST:/gomod" -v "$GOCACHE_HOST:/gocache" \
  -v "$PWD:/src" -w /src/backend \
  "$IMAGE" \
  go build -tags production,gtk3 -trimpath -buildvcs=false -ldflags "-w -s $GO_LDFLAGS" -o ../build/bin/consen-scribble .

echo "==> Built build/bin/consen-scribble"

if [[ $PACKAGE == 1 ]]; then
  scripts/package-linux.sh
fi
