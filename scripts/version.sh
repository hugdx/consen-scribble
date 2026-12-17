#!/usr/bin/env bash
# Source this file: sets VERSION, COMMIT, BUILD_DATE and GO_LDFLAGS (the -X
# flags that stamp them into the binary; the About dialog shows them).
#   VERSION     env override, else the nearest v* git tag (v1.2.3 -> 1.2.3,
#               with -N-gHASH after it when HEAD is past the tag), else
#               backend/wails.json productVersion + "-dev".
_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${VERSION:-}" ]]; then
  VERSION="$(git -C "$_root" describe --tags --match 'v[0-9]*' --dirty 2>/dev/null | sed 's/^v//' || true)"
  if [[ -z "$VERSION" ]]; then
    VERSION="$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' "$_root/backend/wails.json")-dev"
  fi
fi
VERSION="${VERSION#v}"
COMMIT="${COMMIT:-$(git -C "$_root" rev-parse --short HEAD 2>/dev/null || true)}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
GO_LDFLAGS="-X main.version=$VERSION -X main.commit=$COMMIT -X main.buildDate=$BUILD_DATE"
export VERSION COMMIT BUILD_DATE GO_LDFLAGS
unset _root
