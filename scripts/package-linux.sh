#!/usr/bin/env bash
# Package build/bin/consen-scribble as .deb and .rpm with nfpm. The packages declare
# GTK3 / WebKitGTK 4.1 / git as dependencies, so apt/dnf install them
# automatically: users never install WebKit by hand.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ -x build/bin/consen-scribble ]] || { echo "error: build/bin/consen-scribble missing; run scripts/build-linux-docker.sh first" >&2; exit 1; }

NFPM_VERSION=v2.43.0
if ! command -v nfpm >/dev/null; then
  echo "==> Installing nfpm $NFPM_VERSION"
  go install "github.com/goreleaser/nfpm/v2/cmd/nfpm@$NFPM_VERSION"
  export PATH="$PATH:$(go env GOPATH)/bin"
fi

# Version: VERSION env, else derived from git tags (see scripts/version.sh).
source scripts/version.sh
# Architecture of the binary: ARCH env, else the host's (Go naming).
case "${ARCH:-$(uname -m)}" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "error: unsupported ARCH ${ARCH:-$(uname -m)}" >&2; exit 1 ;;
esac
config="$(mktemp)"
trap 'rm -f "$config"' EXIT
sed "s/^arch: .*/arch: $ARCH/" packaging/linux/nfpm.yaml > "$config"

mkdir -p build/dist
for fmt in deb rpm; do
  nfpm package --config "$config" --packager "$fmt" --target build/dist/
done
ls -l build/dist
