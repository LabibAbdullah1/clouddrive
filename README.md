<div align="center">
  <img src="web/public/icon.svg" alt="CloudDrive Logo" width="104" height="104" />
  <h1>CloudDrive</h1>
  <p>
    <strong>Self-hosted personal & multi-user cloud drive</strong> berbasis <strong>Go</strong> dan <strong>React</strong> — 1 binary Linux statis tanpa Node.js di hosting, lengkap dengan Web UI / PWA, Portal Berbagi, dan Virtual Drive Windows (<code>E:\</code>).
  </p>

  <p>
    <a href="https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml"><img src="https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <a href="https://github.com/LabibAbdullah1/clouddrive/releases/latest"><img src="https://img.shields.io/github/v/release/LabibAbdullah1/clouddrive" alt="Release" /></a>
    <img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go Version" />
    <img src="https://img.shields.io/badge/React-19%20%2B%20Vite%20%2B%20TS-61DAFB?logo=react&logoColor=black" alt="React" />
    <img src="https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-2E7D32" alt="Platform" />
    <img src="https://img.shields.io/badge/CGO-Disabled%20(Static%20Binary)-455A64" alt="CGO" />
    <a href="docs/audit-report.md"><img src="https://img.shields.io/badge/Security-2FA%20TOTP%20%7C%20bcrypt%20%7C%20DPAPI-1565C0" alt="Security" /></a>
  </p>
</div>

---

**CloudDrive** menyimpan seluruh data Anda penuh di server sendiri (VPS, Docker, maupun shared hosting cPanel tanpa `sudo`). Di Windows, file dapat di-mount sebagai drive virtual **`E:\`** dengan *streaming* ringan (cache lokal otomatis dibersihkan), atau diakses dari browser & HP sebagai **PWA** (*Add to Home Screen*).

## Fitur Utama

### Web UI & Share Portal (React Embedded + PWA)
- **Tertanam di 1 Binary Go** — shared hosting tetap **tidak membutuhkan Node.js**; hasil build `web/dist/` otomatis di-embed lewat `//go:embed`.
- **Responsif Penuh & Tema Light/Dark** — layout lebar penuh (*full-width*), *fluid grid* anti-mengecil dengan thumbnail gambar, tampilan List/Grid, drawer hamburger berlabel `Menu` di mobile, dan keyboard shortcut.
- **Operasi ala Windows Explorer** — menu aksi titik tiga (`⋮`), format ukuran manusiawi (`12 MB`), checkbox *multi-select*, Download banyak file sebagai **ZIP**, serta **Cut / Copy / Paste** untuk **file & folder** (anti-loop, tombol *Tempel di sini*, `Ctrl+X` / `Ctrl+C` / `Ctrl+V`).
- **Upload Folder Utuh & Progress Bar Real-Time** — dukung drag-and-drop dan `webkitdirectory` dengan struktur subfolder otomatis.
- **Preview & Editor In-Browser** — gambar, PDF, video, audio, teks/kode (`Ctrl+S`), `.docx` *read-only*, **Markdown preview**, dan **tabel CSV**.
- **Favorit, Terbaru, Sort & Filter** — tandai bintang file penting, lihat 20 file terbaru, urutkan (Nama, Ukuran, Tanggal), dan filter per tipe.
- **File Versioning (5 versi terakhir)** — setiap perubahan teks disimpan otomatis sebelum ditimpa sehingga bisa di-*rollback* kapan saja dari tab **Riwayat**.
- **Portal Berbagi Aman (`/s/{token}`)** — URL bertanda tangan HMAC-SHA256, akses *Viewer* atau *Editor*, folder navigasi & upload *File Drop*, proteksi password opsional, serta **One-Time / Limit Download Link** (`max_downloads`).
- **PWA (Progressive Web App)** — dapat dipasang di layar utama Android/iOS/Desktop (`manifest.webmanifest` + service worker shell cache tanpa menyimpan data sensitif).

### Multi-User, Kuota Privat, & Keamanan Server
- **Strict Multi-User Isolation** — Super Admin dapat membuat, mengatur kuota, mereset password, dan menghapus user dari menu **Pengguna**. Setiap user terisolasi penuh di `users/<username>/`; folder `users/` disembunyikan dari aplikasi `admin` (hanya terlihat via File Manager hosting/SSH).
- **Kuota Penyimpanan per User** — user non-admin hanya melihat kuota CloudDrive yang diberikan (mis. `5 GB` / `10 GB` / `100 GB`) baik di Web UI maupun di **Windows Explorer (`E:\`)**, sehingga ukuran disk asli hosting tetap privat. Upload melebihi kuota ditolak otomatis (`507 QUOTA_EXCEEDED`).
- **2FA / TOTP (Pure Go, RFC 6238)** — kompatibel dengan Google Authenticator / Authy untuk melindungi akun.
- **Manajemen Perangkat Aktif & Audit Log** — lihat dan putuskan perangkat login kapan saja; Super Admin memantau log aktivitas (login, gagal login, manajemen akun, share) di menu **Aktivitas**.
- **Sampah Aman & Auto-Purge** — tombol **Kosongkan Sampah** plus pembersihan otomatis file `.trash/` yang melewati masa retensi (30 hari).
- **CLI `reset-password`** — ganti password langsung dari terminal hosting (`clouddrive-server reset-password`) yang otomatis mencabut seluruh sesi lama.

### Backend & Sync Engine (`clouddrive-server` — Linux)
- **Single Static Binary (`CGO_ENABLED=0`)** dengan SQLite pure-Go (`modernc.org/sqlite`) & migrasi schema otomatis.
- **Resumable Chunked Upload** (4 MB/chunk), verifikasi **streaming SHA-256**, deduplikasi, `Idempotency-Key`, dan *atomic rename*.
- **WebDAV Anti Split-Brain (`/webdav/`)** dengan metadata hook (`syncedFS`) & injeksi kuota RFC 4331 per user.
- **Anti Brute-Force** (*progressive lockout* `1m -> 5m -> 15m`), `/healthz`, `/readyz`, structured JSON logging (`log/slog`), dan `reindex`.

### Client Desktop (`CloudDrive-Setup.exe` — Windows 10/11)
- **Virtual Drive Stream Mode (`E:\`)** via `rclone mount` + `WinFsp`: otomatis mengikuti huruf drive kosong/terakhir dan membersihkan cache lokal (`--vfs-cache-mode full`, batas default `1G` / `10m`).
- **CloudDrive Account (Pure Win32)** — jendela ringan di Start Menu & System Tray (`clouddrive-tray.exe -settings`) untuk melihat/mengubah domain, username, drive letter, dan password kapan saja.
- **Notifikasi Perubahan Password (`401`)** — tray menampilkan *Balloon Notification* saat password diubah di server; mengklik notifikasi langsung membuka jendela pengaturan akun.
- **Cek Pembaruan Otomatis** — item **"Cek Pembaruan..."** di menu klik kanan tray untuk mengecek rilis GitHub terbaru.
- **File Sistem Tersembunyi & Kredensial DPAPI** — `.syncignore` dan `.clouddrive-state.db*` otomatis diberi atribut *Hidden* di Windows dan disembunyikan dari Web UI; token API & password WebDAV disimpan terenkripsi dengan Windows DPAPI.

---

## Arsitektur Singkat

```mermaid
flowchart LR
    WEB["Browser / PWA\n(React + Vite + TS)"] <-->|"HTTPS / REST API v1"| API["clouddrive-server\n(Embedded UI + API + /webdav/)"]
    EX["Windows Explorer (E:\\)"] <--> RCL["rclone mount + WinFsp\n(Auto-clean VFS Cache)"]
    TRAY["clouddrive-tray.exe\n(Win32 Tray + Account + DPAPI)"] --> RCL
    TRAY <-->|"HTTPS / REST API v1"| API
    RCL <-->|"HTTPS / WebDAV + RFC 4331 Quota"| API
    API <--> DB["SQLite pure-Go\n(users, devices, files, audit, 2FA)"]
    API <--> FS["BlobStore (Local FS)\nPer-user isolation + .trash + .versions"]
```

---

## Download (GitHub Releases)

| Platform | File yang Diunduh | Keterangan |
| :--- | :--- | :--- |
| **Windows 10/11 (Client)** | **`CloudDrive-Setup.exe`** | Satu-satunya installer Windows (`clouddrive.exe`, `clouddrive-tray.exe`, shortcut *CloudDrive Account*, wizard koneksi server, auto-install `WinFsp` + `rclone`, & uninstaller bersih). |
| **Server Linux / Shared Hosting** | **`clouddrive-server-linux-amd64`** | Static binary Linux dengan Web UI React sudah tertanam (otomatis diunduh oleh `scripts/install-shared.sh`). |
| **Verifikasi Integrity** | **`SHA256SUMS.txt`** | Checksum SHA-256 untuk binary server. |

---

## Instalasi & Pembaruan Cepat

### Shared Hosting / cPanel (Tanpa `sudo`)
```bash
# Install baru (dengan admin pertama)
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh \
  | CLOUDDRIVE_ADMIN_USER="admin" CLOUDDRIVE_ADMIN_PASS="PASSWORD_KUAT" bash

# Update ke rilis terbaru (aman, data tidak terhapus)
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh | bash

# Reset password jika lupa (otomatis mencabut sesi perangkat lama)
~/clouddrive/bin/clouddrive-server reset-password \
  -data-dir ~/clouddrive/data \
  -username admin \
  -password "PASSWORD_BARU_KUAT"
```

---

## Dokumentasi Lengkap

- **[Panduan Instalasi (Server Linux, Shared Hosting Tanpa `sudo`, & Windows)](docs/install.md)**
- **[Panduan Deployment Produksi (Docker, VPS, `systemd`, Caddy HTTPS, & cPanel)](docs/deploy.md)**
- **[Spesifikasi REST API v1](docs/api-spec.md)**
- **[Laporan Audit Keamanan & Reliabilitas](docs/audit-report.md)**
- **[Product Requirements Document (PRD v2.0.0)](PRD.md)**

---

## Struktur Monorepo

```text
clouddrive/
├── assets/               # Icon aplikasi Windows (clouddrive.ico)
├── web/                  # Frontend React 19 + Vite + TypeScript + Tailwind CSS + PWA
├── shared/               # Kode bersama: pathsanitize lintas OS & API contract DTO
├── server/               # Backend Linux (REST API v1, WebDAV, SQLite, 2FA, BlobStore, embedded dist)
├── client/               # Client Windows (CLI, Tray & Account Win32, DPAPI, Syncer, Mount, Updater)
├── scripts/              # Installer server/client & helper build-web (.ps1 / .sh)
├── docs/                 # Dokumentasi instalasi, deploy, API spec, dan audit report
├── .github/workflows/    # CI/CD: build React, go vet, go test, cross-compile, & GitHub Releases
├── Dockerfile            # Multi-stage Node -> Go -> Alpine produksi minimal (non-root)
├── docker-compose.yml    # Orkestrasi server dengan persistent volume
└── go.work               # Go workspace multi-modul
```

---

## Pengembangan & Pengujian Lokal

```powershell
# 1. Build React Web UI & salin ke server/internal/webui/dist/
.\scripts\build-web.ps1

# 2. Jalankan static analysis dan seluruh unit test (shared, server, client)
go vet ./shared/... ./server/... ./client/...
go test -count=1 ./shared/... ./server/... ./client/...

# 3. Cross-compile binary statis (tanpa CGO)
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"
go build -trimpath -ldflags="-s -w" -o bin/clouddrive-server-linux-amd64 ./server/cmd/server

$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags="-s -w" -o bin/clouddrive.exe ./client/cmd/client
go build -trimpath -ldflags="-H windowsgui -s -w" -o bin/clouddrive-tray.exe ./client/cmd/tray
```
