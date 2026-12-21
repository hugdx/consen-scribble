#!/usr/bin/env bash
# Chạy app Consen - Scribble (Gio) để phát triển: `scripts/dev.sh [thư-mục-repo]`.
set -euo pipefail
cd "$(dirname "$0")/.."
cd gioproto
exec go run . "$@"