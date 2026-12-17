#!/usr/bin/env bash
# Run Consen - Scribble in development mode (hot reload).
set -euo pipefail
cd "$(dirname "$0")/.."
command -v wails >/dev/null 2>&1 || export PATH="$PATH:$(go env GOPATH)/bin"
command -v wails >/dev/null 2>&1 || { echo "error: wails not found (go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3)" >&2; exit 1; }
args=()
if [ "$(uname -s)" = "Linux" ] && command -v pkg-config >/dev/null 2>&1 && pkg-config --exists webkit2gtk-4.1; then
  args+=(-tags webkit2_41)
fi
[ -d frontend/node_modules ] || (cd frontend && npm ci)
cd backend
exec wails dev "${args[@]}" "$@"
