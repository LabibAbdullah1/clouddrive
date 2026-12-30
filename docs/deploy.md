# Panduan Deployment — CloudDrive Server (`v5.1.6`)

**Rilis Terbaru:** [`v5.1.6`](https://github.com/LabibAbdullah1/clouddrive/releases/latest) (`clouddrive-server-linux-amd64`, `CloudDrive-Setup.exe`, `SHA256SUMS.txt`).  
CloudDrive Server dikemas sebagai **1 binary Linux statis (`CGO_ENABLED=0`)** dengan React 19 SPA/PWA tertanam di dalamnya — **tidak memerlukan Node.js di server produksi**.

---

## Daftar Environment Variables

| Variabel | Default | Keterangan |
| :--- | :--- | :--- |
| `CLOUDDRIVE_ADDR` | `127.0.0.1:8080` | Alamat & port bind HTTP server (letakkan di belakang reverse proxy HTTPS). |
| `CLOUDDRIVE_DATA_DIR` | `./data` | Direktori database SQLite (`clouddrive.db`), `blobs/`, `.chunks/`, `.trash/`, `.thumbs/`. **Wajib di luar `public_html`.** |
| `CLOUDDRIVE_REDIS_URL` | *(kosong)* | **Opsional.** URL Redis untuk rate limiter persisten (contoh Unix socket: `unix:///home/USERNAME/redis/redis.sock`, atau TCP: `redis://127.0.0.1:6379/0`). Jika kosong/mati, otomatis fallback ke in-memory. |
| `CLOUDDRIVE_WEBDAV` | `true` | Aktifkan/nonaktifkan endpoint `/webdav/`. |
| `CLOUDDRIVE_CLIENT_REPO` | `LabibAbdullah1/clouddrive` | Repo GitHub sumber rilis desktop untuk endpoint `/api/v1/client/latest`. |
| `CLOUDDRIVE_CLIENT_DOWNLOAD_URL` | *(otomatis)* | URL fallback unduhan installer Windows jika GitHub API tidak dapat dijangkau. |

---

## Tier 1 (Direkomendasikan): VPS Linux / Docker + Caddy HTTPS

### 1. Jalankan dengan Docker Compose
File [docker-compose.yml](../docker-compose.yml) menyimpan data persisten di `./clouddrive_data:/data` dan mem-bind ke `127.0.0.1:8080`:
```bash
docker compose up -d --build
docker compose exec clouddrive /app/clouddrive-server init-user \
  -data-dir /data \
  -username admin \
  -password "GANTI_PASSWORD_KUAT"
```

### 2. Reverse Proxy TLS (Caddy)
Jangan ekspos port `8080` langsung ke publik tanpa HTTPS. Contoh `/etc/caddy/Caddyfile`:
```caddyfile
drive.domainanda.com {
    reverse_proxy 127.0.0.1:8080
}
```

### 3. Alternatif Tanpa Docker (`systemd`)
Upload binary `clouddrive-server-linux-amd64` ke `/usr/local/bin/clouddrive-server`, buat user non-root `clouddrive`, lalu buat `/etc/systemd/system/clouddrive.service`:
```ini
[Unit]
Description=CloudDrive Server
After=network.target

[Service]
User=clouddrive
Environment=CLOUDDRIVE_ADDR=127.0.0.1:8080
Environment=CLOUDDRIVE_DATA_DIR=/var/lib/clouddrive
# Opsional Redis:
# Environment=CLOUDDRIVE_REDIS_URL=redis://127.0.0.1:6379/0
ExecStart=/usr/local/bin/clouddrive-server serve
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now clouddrive
```

---

## Tier 2: Shared Hosting / cPanel Tanpa `sudo`

- Gunakan [install-shared.sh](../scripts/install-shared.sh) untuk instalasi pertama, atau [update-shared.sh](../scripts/update-shared.sh) untuk pembaruan cepat.
- Simpan `~/clouddrive` dan `~/clouddrive_data` **di luar `public_html`**.
- **Redis Opsional di cPanel:** jika akun cPanel menyediakan Redis socket (mis. `/home/USERNAME/redis/redis.sock`), tambahkan `CLOUDDRIVE_REDIS_URL="unix:///home/USERNAME/redis/redis.sock"` pada perintah/cron start server.
- **Catatan Penting:**
  - Hindari menempatkan SQLite WAL pada filesystem jaringan (NFS).
  - Perhatikan **ToS/AUP** penyedia hosting terkait penyimpanan media/backup pribadi massal.

---

## Pemeliharaan, Backup & Pemulihan
- **Backup DB 1-klik:** Super Admin dapat mengunduh snapshot SQLite aman (`VACUUM INTO`) langsung dari halaman **Pengguna** di Web UI (`GET /api/v1/admin/backup-db`).
- **Auto-Cleanup Server:** Server secara otomatis membersihkan file orphan di `.chunks/` dan file `.trash/` yang melewati masa retensi 30 hari.
- **Cache Thumbnail (`.thumbs/`):** Thumbnail JPEG 320px di-cache lokal dan dapat dihapus kapan saja tanpa memengaruhi file asli.
- **Reset Password Darurat (CLI):**
  ```bash
  clouddrive-server reset-password -data-dir /data -username <USERNAME> -password "PASSWORD_BARU"
  ```
- **Reindex Database (jika SQLite rusak/perlu sinkronisasi ulang dari disk):**
  ```bash
  clouddrive-server reindex -data-dir /data
  ```
- **Cek Kesehatan:**
  ```bash
  curl -s https://drive.domainanda.com/healthz
  curl -s https://drive.domainanda.com/readyz
  ```

---

## Distribusi Client Windows (`CloudDrive-Setup.exe`)
Pengguna tidak perlu mencari link GitHub secara manual:
1. Buka **Web UI CloudDrive** di **laptop/PC Windows**.
2. Klik menu **Aplikasi Desktop** di bagian bawah sidebar.
3. Klik **Unduh** (`CloudDrive-Setup.exe` versi terbaru otomatis diambil dari `/api/v1/client/latest`), lalu salin **URL Server** & **Username** akun masing-masing.
*(Saat dibuka di HP/PWA, tombol unduh `.exe` otomatis disembunyikan dan menampilkan informasi untuk menggunakan PC Windows.)*
