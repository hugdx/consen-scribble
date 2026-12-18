#!/usr/bin/env bash
# Render the Wails v3 per-build assets (macOS Info.plist, Windows info.json /
# manifest / wails_tools.nsh) into build/.gen from build/config.yml.
# Usage: scripts/stamp-assets.sh <numeric-version>   (e.g. 1.2.3)
set -euo pipefail
cd "$(dirname "$0")/.."

version="${1:?usage: scripts/stamp-assets.sh <numeric-version>}"
command -v wails3 >/dev/null 2>&1 || {
  echo "error: 'wails3' not found. go install github.com/wailsapp/wails/v3/cmd/wails3@${WAILS_VERSION:-v3.1.0}" >&2
  exit 1
}

wails3 update build-assets -dir build/.gen -config build/config.yml \
  -name consen-scribble -binaryname consen-scribble -productversion "$version" -productdescription "Consen - Scribble" -silent
