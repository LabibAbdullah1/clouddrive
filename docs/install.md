# Panduan Instalasi — Server (Linux) & Client Lokal (Windows)

## 1. Instalasi di Server Linux (VPS)

### Opsi A — Otomatis dengan `systemd` (`scripts/install-server.sh`)
1. Unggah `bin/clouddrive-server-linux-amd64` dan `scripts/install-server.sh` ke VPS.
2. Jalankan sebagai `root`:
   ```bash
   chmod +x scripts/install-server.sh
   sudo CLOUDDRIVE_ADMIN_USER=admin CLOUDDRIVE_ADMIN_PASS="GANTI_PASSWORD_KUAT" \
     ./scripts/install-server.sh ./bin/clouddrive-server-linux-amd64
   ```
3. Pasang **Caddy** (TLS otomatis) di depan port `127.0.0.1:8080`:
   ```caddyfile
   drive.example.com {
       reverse_proxy 127.0.0.1:8080
   }
   ```
4. Verifikasi:
   ```bash
   curl -s https://drive.example.com/readyz
   ```

### Opsi B — Docker Compose
Lihat [deploy.md](deploy.md) (`docker compose up -d --build`).

### Opsi C — Shared Hosting / cPanel Tanpa `sudo` (Paling Simpel via GitHub)

Sudah disediakan script otomatis **`scripts/install-shared.sh`** yang berjalan 100% **tanpa `sudo`** dan otomatis memasang binary ke `~/clouddrive/`:

1. **Di laptop (sekali saat rilis ke GitHub):**
   ```bash
   git tag v1.0.0
   git push origin main --tags
   ```
   GitHub Actions ([ci.yml](../.github/workflows/ci.yml)) otomatis menjalankan test, build static binary Linux/Windows, lalu menerbitkan **GitHub Release** (`clouddrive-server-linux-amd64`, `clouddrive.exe`, `SHA256SUMS.txt`).

2. **Di terminal shared hosting (1 perintah, tanpa `sudo`):**
   ```bash
   curl -fsSL https://raw.githubusercontent.com/USERNAME/NAMA_REPO/main/scripts/install-shared.sh \
     | GITHUB_REPO="USERNAME/NAMA_REPO" CLOUDDRIVE_ADMIN_USER="admin" CLOUDDRIVE_ADMIN_PASS="GANTI_PASSWORD_KUAT" bash
   ```
   *(Untuk **update versi**, cukup jalankan ulang perintah yang sama tanpa `CLOUDDRIVE_ADMIN_PASS` — script otomatis menghentikan server lama, mengganti binary, dan menyalakannya kembali.)*

   Atau jika binary sudah diunggah manual ke hosting:
   ```bash
   chmod +x scripts/install-shared.sh
   ./scripts/install-shared.sh ./bin/clouddrive-server-linux-amd64
   ```

3. **Salin 2 output yang dicetak script:**
   - **Cron Job cPanel (`*/5 * * * *`)** sebagai auto-restart/watchdog.
   - **`.htaccess`** di document root subdomain HTTPS Anda (butuh `mod_proxy` aktif).

4. **Perintah cepat operasional:**
   ```bash
   tail -n 50 ~/clouddrive/server.log        # cek log
   curl -s http://127.0.0.1:8080/readyz      # cek sehat
   pkill -f "$HOME/clouddrive/bin/clouddrive-server serve"  # stop
   ```

> **Catatan Hosting:** Pastikan folder `~/clouddrive` berada **di luar `public_html`**. Jika `.htaccess` flag `[P,L]` memicu error `500`, artinya `mod_proxy` dimatikan oleh penyedia hosting. Perhatikan juga **ToS/AUP** paket *"unlimited disk"*.

### Mengakses WebDAV (Opsional)
Endpoint tersedia di `https://drive.example.com/webdav/` menggunakan HTTP Basic Auth (`username` & `password` dari `init-user`). Setiap perubahan file lewat WebDAV otomatis tercatat ke `files` & `change_log` sehingga tersinkronisasi ke client Windows.

---

## 2. Instalasi di Lokal Windows (`scripts/install-client.ps1`)

Tidak memerlukan hak Administrator (*user-scope* di `%LOCALAPPDATA%\CloudDrive`).

```powershell
# 1. Install binary, config.json, default .syncignore, dan auto-start opsional
.\scripts\install-client.ps1 -ServerUrl "https://drive.example.com" -EnableAutoStart

# 2. Login sekali (token dienkripsi otomatis dengan Windows DPAPI)
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" login `
  -server "https://drive.example.com" `
  -username admin `
  -password "PASSWORD" `
  -client-id $env:COMPUTERNAME.ToLower()

# 3. Jalankan sinkronisasi (uji satu kali dulu, lalu daemon)
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" sync -once -config "$env:LOCALAPPDATA\CloudDrive\config.json"
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" sync -config "$env:LOCALAPPDATA\CloudDrive\config.json"
```

### Uninstall Client Windows
```powershell
.\scripts\uninstall-client.ps1
```
*(Folder sinkronisasi pengguna tidak dihapus.)*
