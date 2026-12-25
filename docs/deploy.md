# Panduan Deployment — CloudDrive Server v1.0.0

## Tier 1 (Direkomendasikan): VPS Linux / Docker + Caddy HTTPS

### 1. Jalankan dengan Docker Compose
```bash
docker compose up -d --build
docker compose exec clouddrive /app/clouddrive-server init-user -data-dir /data -username admin -password "GANTI_PASSWORD_KUAT"
```

### 2. Reverse Proxy TLS (Caddy)
Jangan ekspos port `8080` langsung ke publik tanpa HTTPS. Contoh `/etc/caddy/Caddyfile`:
```caddyfile
drive.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

### 3. Alternatif Tanpa Docker (`systemd`)
Upload binary statis `clouddrive-server-linux-amd64` ke `/usr/local/bin/clouddrive-server`, buat user non-root `clouddrive`, lalu buat `/etc/systemd/system/clouddrive.service`:
```ini
[Unit]
Description=CloudDrive Server
After=network.target

[Service]
User=clouddrive
ExecStart=/usr/local/bin/clouddrive-server serve -addr 127.0.0.1:8080 -data-dir /var/lib/clouddrive
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

### 4. Backup & Recovery
- Backup rutin direktori `/data` (khususnya `clouddrive.db` & `blobs/`).
- Jika file metadata SQLite rusak, jalankan:
  ```bash
  clouddrive-server reindex -data-dir /data
  ```

---

## Tier 2 (Bersyarat): Shared Hosting / cPanel
- Hanya gunakan jika penyedia hosting secara eksplisit mengizinkan *long-running process* via SSH dan menyediakan *reverse proxy* HTTPS.
- Simpan `clouddrive_data/` **di luar `public_html`** (mis. `~/clouddrive_data`).
- Hindari menempatkan SQLite WAL pada filesystem jaringan (NFS).
- **Peringatan ToS:** Banyak paket hosting *"unlimited disk"* melarang penggunaan akun untuk penyimpanan media/backup pribadi massal dan dapat melakukan suspensi.

---

## Setup Client Windows (`clouddrive.exe`)
```powershell
# 1. Login sekali (token dienkripsi otomatis dengan Windows DPAPI)
.\clouddrive.exe login -server https://drive.example.com -username admin -password "PASSWORD" -client-id pc-rumah -device-name "PC Rumah"

# 2. Buat config.json dari client\config.example.json (tanpa menyimpan token!)
# 3. Jalankan sinkronisasi daemon
.\clouddrive.exe sync -config .\config.json
```
