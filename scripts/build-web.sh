#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/web"
npm ci
npm run build
rm -rf "$ROOT/server/internal/webui/dist"
cp -R "$ROOT/web/dist" "$ROOT/server/internal/webui/dist"
echo "Synced web/dist -> server/internal/webui/dist"
