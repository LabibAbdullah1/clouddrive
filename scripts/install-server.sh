#!/usr/bin/env bash
set -euo pipefail

# CloudDrive Server Installer (Linux VPS with systemd)
# Usage:
#   sudo ./scripts/install-server.sh [path-to-clouddrive-server-linux-amd64]
# Optional env vars:
#   CLOUDDRIVE_ADDR=127.0.0.1:8080
#   CLOUDDRIVE_DATA_DIR=/var/lib/clouddrive
#   CLOUDDRIVE_ADMIN_USER=admin
#   CLOUDDRIVE_ADMIN_PASS=your-strong-password

BIN_SRC="${1:-./bin/clouddrive-server-linux-amd64}"
BIN_DST="/usr/local/bin/clouddrive-server"
SERVICE_USER="clouddrive"
LISTEN_ADDR="${CLOUDDRIVE_ADDR:-127.0.0.1:8080}"
DATA_DIR="${CLOUDDRIVE_DATA_DIR:-/var/lib/clouddrive}"
SERVICE_FILE="/etc/systemd/system/clouddrive.service"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "Error: jalankan script ini sebagai root (sudo)." >&2
  exit 1
fi

if [[ ! -f "$BIN_SRC" ]]; then
  echo "Error: binary tidak ditemukan di $BIN_SRC" >&2
  exit 1
fi

if ! id -u "$SERVICE_USER" >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin "$SERVICE_USER"
fi

mkdir -p "$DATA_DIR"
chown -R "$SERVICE_USER:$SERVICE_USER" "$DATA_DIR"
chmod 750 "$DATA_DIR"

install -m 0755 "$BIN_SRC" "$BIN_DST"

cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=CloudDrive Server
After=network.target

[Service]
Type=simple
User=${SERVICE_USER}
Group=${SERVICE_USER}
ExecStart=${BIN_DST} serve -addr ${LISTEN_ADDR} -data-dir ${DATA_DIR} -webdav=true
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=${DATA_DIR}

[Install]
WantedBy=multi-user.target
EOF

if [[ -n "${CLOUDDRIVE_ADMIN_PASS:-}" ]]; then
  ADMIN_USER="${CLOUDDRIVE_ADMIN_USER:-admin}"
  sudo -u "$SERVICE_USER" "$BIN_DST" init-user \
    -data-dir "$DATA_DIR" \
    -username "$ADMIN_USER" \
    -password "$CLOUDDRIVE_ADMIN_PASS"
fi

systemctl daemon-reload
systemctl enable --now clouddrive.service
systemctl status clouddrive.service --no-pager || true

echo ""
echo "CloudDrive Server terpasang!"
echo "  Binary   : $BIN_DST"
echo "  Data dir : $DATA_DIR"
echo "  Listen   : http://$LISTEN_ADDR (pasang reverse proxy TLS/Caddy di depannya!)"
echo "  Cek sehat: curl -s http://$LISTEN_ADDR/readyz"
