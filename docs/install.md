# Panduan Instalasi Lengkap — Server & Client Windows (`v5.1.6`)

Panduan komprehensif untuk memasang **CloudDrive Server** (Linux VPS / Docker / Shared Hosting cPanel) dan **CloudDrive Desktop Client** (Windows 10/11) menggunakan rilis terbaru **[`v5.1.6`](https://github.com/LabibAbdullah1/clouddrive/releases/latest)**.

---

## Aset Rilis Terbaru (`v5.1.6`)
| File | Kegunaan |
| :--- | :--- |
| `clouddrive-server-linux-amd64` | Single static binary server Linux (termasuk embedded React SPA/PWA). |
| `CloudDrive-Setup.exe` | Installer Windows 10/11 (Virtual Drive `E:\` + Sync Folder + System Tray). |
| `SHA256SUMS.txt` | Checksum verifikasi integritas binary server. |

---

## 1. Instalasi Server Linux

### Opsi A — VPS Linux Otomatis dengan `systemd` (`scripts/install-server.sh`)
1. Unggah `clouddrive-server-linux-amd64` dan `scripts/install-server.sh` ke VPS.
2. Jalankan sebagai `root`:
   ```bash
   chmod +x scripts/install-server.sh
   sudo CLOUDDRIVE_ADMIN_USER=admin CLOUDDRIVE_ADMIN_PASS="GANTI_PASSWORD_KUAT" \
     ./scripts/install-server.sh ./clouddrive-server-linux-amd64
   ```
3. Pasang **Caddy** (TLS HTTPS otomatis) di depan port `127.0.0.1:8080`:
   ```caddyfile
   drive.domainanda.com {
       reverse_proxy 127.0.0.1:8080
   }
   ```
4. Verifikasi:
   ```bash
   curl -s https://drive.domainanda.com/readyz
   ```

### Opsi B — Docker Compose
```bash
git clone https://github.com/LabibAbdullah1/clouddrive.git
cd clouddrive
docker compose up -d --build
docker compose exec clouddrive /app/clouddrive-server init-user \
  -data-dir /data \
  -username admin \
  -password "GANTI_PASSWORD_KUAT"
```
Lihat [deploy.md](deploy.md) untuk konfigurasi reverse proxy TLS & environment variables lengkap.

### Opsi C — Shared Hosting / cPanel Tanpa `sudo`

1. **Instalasi pertama (1 perintah di terminal SSH hosting):**
   ```bash
   curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh \
     | CLOUDDRIVE_ADMIN_USER="admin" CLOUDDRIVE_ADMIN_PASS="GANTI_PASSWORD_KUAT" bash
   ```
   *(Script otomatis mengunduh rilis terbaru, memverifikasi `SHA256SUMS.txt`, memasang ke `~/clouddrive/`, dan membuat akun admin awal.)*

2. **Pasang Cron Job & `.htaccess` yang dicetak script:**
   - **Cron Job cPanel (`*/5 * * * *`)** sebagai *watchdog/auto-restart*.
   - **`.htaccess`** di document root subdomain HTTPS Anda (membutuhkan `mod_proxy`).

3. **Update versi server di hosting (tanpa kehilangan data):**
   ```bash
   curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/update-shared.sh | bash
   ```
   Atau jalankan ulang `install-shared.sh` tanpa `CLOUDDRIVE_ADMIN_PASS`.

4. **Aktifkan Redis opsional di cPanel** *(jika tersedia)*:
   Tambahkan sebelum perintah `serve` pada script/cron Anda:
   ```bash
   CLOUDDRIVE_REDIS_URL="unix:///home/USERNAME/redis/redis.sock"
   ```
   *(Ganti `USERNAME` dengan username akun cPanel Anda. Jika Redis sedang mati, CloudDrive otomatis fallback ke rate limiter in-memory.)*

5. **Perintah cepat operasional:**
   ```bash
   tail -n 50 ~/clouddrive/server.log                          # cek log terbaru
   curl -s http://127.0.0.1:8080/readyz                        # cek status server
   pkill -f "$HOME/clouddrive/bin/clouddrive-server serve"     # hentikan server
   ```

> **Catatan Hosting:** Folder `~/clouddrive` harus berada **di luar `public_html`**. Jika `.htaccess` memicu error `500`, pastikan `mod_proxy` aktif pada paket hosting Anda.

---

## 2. Instalasi Client Windows 10/11

### Opsi A — Installer Grafis (`CloudDrive-Setup.exe`) *(Direkomendasikan)*
Tidak memerlukan hak Administrator (*per-user* di `%LOCALAPPDATA%\CloudDrive\`).

1. **Unduh installer:**
   - Dari **Web UI CloudDrive** (di PC/laptop): klik **Aplikasi Desktop** di sidebar kiri bawah → klik **Unduh** (`CloudDrive-Setup.exe`).
   - Atau langsung dari [GitHub Releases (`v5.1.6`)](https://github.com/LabibAbdullah1/clouddrive/releases/latest).
2. **Jalankan `CloudDrive-Setup.exe`:**
   - Jika Windows SmartScreen muncul, klik *More info* → *Run anyway*.
   - Biarkan opsi **Install WinFsp & rclone** tercentang jika ingin menggunakan **Virtual Drive `E:\`**.
   - Pada halaman **Server Connection**, masukkan:
     - **Server URL:** alamat HTTPS CloudDrive Anda (mis. `https://drive.domainanda.com`).
     - **Username & Password:** akun CloudDrive **Anda sendiri** (bukan akun `admin` kecuali Anda memang admin).
     - **Preferred Drive Letter:** default `E:`.
3. **Selesai!**
   - CloudDrive otomatis berjalan di **system tray** (ikon awan di pojok kanan bawah dekat jam).
   - Drive virtual **`CloudDrive (E:)`** tampil di Windows Explorer dengan **ikon awan CloudDrive**.
   - Klik kanan ikon tray untuk melihat status **`Tersinkron`**, **5 riwayat aktivitas sync terakhir**, membuka **Pengaturan Akun**, atau **Cek Pembaruan**.

#### Update ke Versi Baru
Cukup jalankan `CloudDrive-Setup.exe` versi terbaru di atas instalasi yang sudah ada:
- Installer otomatis **menghentikan proses lama** (`clouddrive-tray.exe`, `clouddrive.exe`, dan hanya `rclone.exe` milik CloudDrive) sehingga **tidak pernah membuat 2 drive ganda**.
- Halaman kredensial **otomatis dilewati** dan file `config.json` + token DPAPI lama tetap utuh.
- File `.syncignore` lama di folder sync otomatis dibersihkan.

---

### Opsi B — Instalasi CLI Manual (`scripts/install-client.ps1`)
```powershell
# 1. Install binary, config.json, default syncignore (di %APPDATA%\CloudDrive), dan auto-start opsional
.\scripts\install-client.ps1 -ServerUrl "https://drive.domainanda.com" -EnableAutoStart

# 2. Login sekali (token dienkripsi otomatis dengan Windows DPAPI)
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" login `
  -server "https://drive.domainanda.com" `
  -username "<USERNAME>" `
  -password "<PASSWORD>" `
  -client-id $env:COMPUTERNAME.ToLower()

# 3. Jalankan sinkronisasi (uji satu kali dulu, lalu daemon)
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" sync -once -config "$env:LOCALAPPDATA\CloudDrive\config.json"
& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" sync -config "$env:LOCALAPPDATA\CloudDrive\config.json"
```

### Lokasi File Lokal Windows
| Lokasi | Isi |
| :--- | :--- |
| `%LOCALAPPDATA%\CloudDrive\bin\` | `clouddrive-tray.exe`, `clouddrive.exe`, `clouddrive.ico`. |
| `%LOCALAPPDATA%\CloudDrive\config.json` | Konfigurasi domain, drive letter, mode sync/mount, batas safety guard. |
| `%APPDATA%\CloudDrive\` | Token terenkripsi **DPAPI**, state SQLite (`state-<clientID>.db`), dan file **`syncignore`** custom. |
| `%USERPROFILE%\CloudDrive\` | Folder sync lokal (bersih dari `.syncignore`, `.keep`, dan state DB). |

> **Perlindungan Folder Masif:** Secara default `node_modules/`, `vendor/`, `dist/`, `build/`, `.git/`, `*.tmp`, `*.part`, `*.swp`, `~$*`, `Thumbs.db`, `desktop.ini`, `.DS_Store`, `.syncignore`, `.clouddrive-state.db*`, dan `.keep` selalu diabaikan. Meski file `%APPDATA%\CloudDrive\syncignore` dikosongkan atau dihapus, aturan pengaman default tetap aktif dan dibatasi *safety brake* `MaxUploadCount` (default `5.000` file baru per scan). Untuk membuka pengecualian non-internal secara sadar, tambahkan `!nama_folder/` pada `%APPDATA%\CloudDrive\syncignore`.

---

## 3. Uninstall Client Windows
Lewat **Settings → Apps → CloudDrive → Uninstall**, atau jalankan:
```powershell
.\scripts\uninstall-client.ps1
```
Proses uninstall:
- Menghentikan `clouddrive-tray.exe`, `clouddrive.exe`, dan **hanya** proses `rclone.exe` milik CloudDrive (tidak mengganggu `rclone` aplikasi lain).
- Menghapus auto-start, cache lokal, token DPAPI, registry icon `DriveIcons`, serta sisa `.syncignore` / `.clouddrive-state.db*`.
- **Tidak pernah menghapus data di server maupun folder file pengguna.**

---

## 4. Akses Mobile / PWA & WebDAV
- **Android / iOS (PWA):** Buka `https://drive.domainanda.com` di Chrome/Safari → pilih **Tambahkan ke Layar Utama (Install App)**. Mendukung upload latar belakang, preview fullscreen, dan tema gelap/terang otomatis.
- **WebDAV (`https://drive.domainanda.com/webdav/`):** Dapat diakses dengan Basic Auth akun CloudDrive Anda (atau aplikasi manajer file WebDAV di HP seperti *Solid Explorer*, *MixPlorer*, atau *Owlfiles*). File internal (`.syncignore`, `.keep`, `.thumbs`, dll.) disembunyikan otomatis.
