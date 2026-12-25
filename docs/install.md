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
