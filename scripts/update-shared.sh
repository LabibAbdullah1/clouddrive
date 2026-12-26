#!/usr/bin/env bash
set -euo pipefail

# CloudDrive Server — Safe 1-Command Updater (Shared Hosting / Non-Root)
#
# Cara pakai (rilis terbaru):
#   curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/update-shared.sh | bash
#
# Atau tag tertentu:
#   bash scripts/update-shared.sh v5.1.7

TAG="${1:-latest}"
GITHUB_REPO="${GITHUB_REPO:-LabibAbdullah1/clouddrive}"
INSTALL_HOME="${CLOUDDRIVE_HOME:-$HOME/clouddrive}"
BIN_DIR="$INSTALL_HOME/bin"
BIN_PATH="$BIN_DIR/clouddrive-server"
NEW_BIN="$BIN_DIR/clouddrive-server.new"
BAK_BIN="$BIN_DIR/clouddrive-server.bak"
DATA_DIR="$INSTALL_HOME/data"
LOG_FILE="$INSTALL_HOME/server.log"
LISTEN_ADDR="${CLOUDDRIVE_ADDR:-127.0.0.1:8080}"
ENABLE_WEBDAV="${CLOUDDRIVE_WEBDAV:-true}"

mkdir -p "$BIN_DIR" "$DATA_DIR"

if [[ "$TAG" == "latest" ]]; then
  URL="https://github.com/${GITHUB_REPO}/releases/latest/download/clouddrive-server-linux-amd64"
else
  URL="https://github.com/${GITHUB_REPO}/releases/download/${TAG}/clouddrive-server-linux-amd64"
fi

echo "Mengunduh CloudDrive Server ($TAG) dari: $URL"
rm -f "$NEW_BIN"
curl -fsSL "$URL" -o "$NEW_BIN"
chmod +x "$NEW_BIN"

if [[ ! -s "$NEW_BIN" ]]; then
  echo "Error: file binary hasil unduhan kosong." >&2
  rm -f "$NEW_BIN"
  exit 1
fi

start_server() {
  nohup "$BIN_PATH" serve \
    -addr "$LISTEN_ADDR" \
    -data-dir "$DATA_DIR" \
    -webdav="$ENABLE_WEBDAV" \
    >> "$LOG_FILE" 2>&1 &
}

wait_ready() {
  local tries=10
  while (( tries > 0 )); do
    if curl -fsS "http://${LISTEN_ADDR}/readyz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
    (( tries-- ))
  done
  return 1
}

if pgrep -f "$BIN_PATH serve" >/dev/null 2>&1; then
  echo "Menghentikan server lama..."
  pkill -f "$BIN_PATH serve" || true
  sleep 1
fi

if [[ -f "$BIN_PATH" ]]; then
  cp -f "$BIN_PATH" "$BAK_BIN"
fi
mv -f "$NEW_BIN" "$BIN_PATH"

echo "Menjalankan server baru di $LISTEN_ADDR ..."
start_server

if wait_ready; then
  rm -f "$BAK_BIN"
  echo "Update selesai! /readyz:"
  curl -fsS "http://${LISTEN_ADDR}/readyz"
  echo ""
  exit 0
fi

echo "PERINGATAN: server baru gagal merespons /readyz. Melakukan rollback..." >&2
pkill -f "$BIN_PATH serve" || true
sleep 1
if [[ -f "$BAK_BIN" ]]; then
  mv -f "$BAK_BIN" "$BIN_PATH"
  start_server
  if wait_ready; then
    echo "Rollback berhasil, server lama kembali berjalan." >&2
  else
    echo "Rollback gagal. Periksa log: $LOG_FILE" >&2
  fi
fi
exit 1
