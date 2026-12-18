#!/usr/bin/env bash
# Run Consen - Scribble in development mode: Vite dev server + `go run`.
# No `production` tag, so Wails v3 proxies assets to Vite and devtools are on.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -d frontend/node_modules ] || (cd frontend && npm ci)
# The embed (all:frontend/dist) needs a dist directory to compile.
[ -d backend/frontend/dist ] || (cd frontend && npm run build)

(cd frontend && exec npm run dev -- --port 5173 --strictPort) &
vite=$!
trap 'kill "$vite" 2>/dev/null || true' EXIT

tags=()
[ "$(uname -s)" = "Linux" ] && tags=(-tags gtk3)
cd backend
FRONTEND_DEVSERVER_URL=http://localhost:5173 go run ${tags[@]+"${tags[@]}"} . "$@"
