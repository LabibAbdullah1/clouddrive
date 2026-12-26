#!/usr/bin/env bash
set -euo pipefail

# CloudDrive Server — Simple Non-Root Installer (Shared Hosting / cPanel)
# Tidak memerlukan sudo / root!
#
# Cara pakai (dari GitHub Release):
#   curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh | bash
#
# Atau dari file binary lokal:
#   ./scripts/install-shared.sh ./bin/clouddrive-server-linux-amd64
#
# Variabel opsional:
#   GITHUB_REPO="LabibAbdullah1/clouddrive"
#   CLOUDDRIVE_HOME="$HOME/clouddrive"
#   CLOUDDRIVE_ADDR="127.0.0.1:8080"
#   CLOUDDRIVE_WEBDAV="true"
#   CLOUDDRIVE_ADMIN_USER="admin"
#   CLOUDDRIVE_ADMIN_PASS="password-kuat"

GITHUB_REPO="${GITHUB_REPO:-LabibAbdullah1/clouddrive}"
INSTALL_HOME="${CLOUDDRIVE_HOME:-$HOME/clouddrive}"
BIN_DIR="$INSTALL_HOME/bin"
BIN_PATH="$BIN_DIR/clouddrive-server"
DATA_DIR="$INSTALL_HOME/data"
LOG_FILE="$INSTALL_HOME/server.log"
LISTEN_ADDR="${CLOUDDRIVE_ADDR:-127.0.0.1:8080}"
ENABLE_WEBDAV="${CLOUDDRIVE_WEBDAV:-true}"
LOCAL_BIN="${1:-./bin/clouddrive-server-linux-amd64}"

mkdir -p "$BIN_DIR" "$DATA_DIR"

# 1. Stop instance lama jika sedang berjalan (aman untuk update)
if pgrep -f "$BIN_PATH serve" >/dev/null 2>&1; then
  echo "Menghentikan instance lama..."
  pkill -f "$BIN_PATH serve" || true
  sleep 1
fi

# 2. Ambil binary: dari file lokal atau GitHub Release terbaru
if [[ -f "$LOCAL_BIN" ]]; then
  echo "Memasang binary lokal: $LOCAL_BIN"
  cp -f "$LOCAL_BIN" "$BIN_PATH"
elif [[ -n "${GITHUB_REPO:-}" ]]; then
  URL="https://github.com/${GITHUB_REPO}/releases/latest/download/clouddrive-server-linux-amd64"
  echo "Mengunduh binary dari: $URL"
  curl -fsSL "$URL" -o "$BIN_PATH"
else
  echo "Error: binary lokal tidak ditemukan ($LOCAL_BIN) dan GITHUB_REPO belum diset." >&2
  echo "Contoh: GITHUB_REPO=\"username/clouddrive\" bash scripts/install-shared.sh" >&2
  exit 1
fi

chmod +x "$BIN_PATH"

# 3. Buat user admin pertama bila CLOUDDRIVE_ADMIN_PASS diberikan
if [[ -n "${CLOUDDRIVE_ADMIN_PASS:-}" ]]; then
  ADMIN_USER="${CLOUDDRIVE_ADMIN_USER:-admin}"
  "$BIN_PATH" init-user \
    -data-dir "$DATA_DIR" \
    -username "$ADMIN_USER" \
    -password "$CLOUDDRIVE_ADMIN_PASS" || true
fi

# 4. Jalankan server di background tanpa sudo
echo "Menjalankan CloudDrive Server di $LISTEN_ADDR ..."
nohup "$BIN_PATH" serve \
  -addr "$LISTEN_ADDR" \
  -data-dir "$DATA_DIR" \
  -webdav="$ENABLE_WEBDAV" \
  >> "$LOG_FILE" 2>&1 &

sleep 1

# 5. Cek kesehatan server
if command -v curl >/dev/null 2>&1; then
  echo -n "Status /readyz: "
  curl -fsS "http://${LISTEN_ADDR}/readyz" || echo "(belum merespons, cek $LOG_FILE)"
  echo ""
fi

echo ""
echo "=== CloudDrive Server Berhasil Terpasang (Tanpa sudo) ==="
echo "  Binary  : $BIN_PATH"
echo "  Data    : $DATA_DIR"
echo "  Log     : $LOG_FILE"
echo "  Listen  : http://$LISTEN_ADDR"
echo ""
if [[ -z "${CLOUDDRIVE_ADMIN_PASS:-}" ]]; then
  echo "Buat user admin pertama:"
  echo "  $BIN_PATH init-user -data-dir $DATA_DIR -username admin -password \"PASSWORD_KUAT\""
  echo ""
fi
echo "Reset password user (jika lupa password, otomatis cabut sesi lama):"
echo "  $BIN_PATH reset-password -data-dir $DATA_DIR -username admin -password \"PASSWORD_BARU_KUAT\""
echo ""
echo "Tambahkan di cPanel -> Cron Jobs (setiap 5 menit: */5 * * * *) sebagai auto-restart:"
echo "  pgrep -f \"$BIN_PATH serve\" >/dev/null || nohup $BIN_PATH serve -addr $LISTEN_ADDR -data-dir $DATA_DIR -webdav=$ENABLE_WEBDAV >> $LOG_FILE 2>&1 &"
echo ""
echo "Tambahkan di .htaccess (folder subdomain HTTPS Anda):"
echo "  RewriteEngine On"
echo "  RewriteCond %{HTTPS} !=on"
echo "  RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [L,R=301]"
echo "  RewriteRule ^(.*)\$ http://${LISTEN_ADDR}/\$1 [P,L]"
