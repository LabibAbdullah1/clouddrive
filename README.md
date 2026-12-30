<div align="center">
  <img src="web/public/icon.svg" alt="CloudDrive Logo" width="104" height="104" />
  <h1>CloudDrive</h1>
  <p>
    <strong>Self-hosted personal & multi-user cloud drive</strong> berbasis <strong>Go</strong> dan <strong>React</strong>: 1 binary Linux statis tanpa Node.js di hosting, lengkap dengan Web UI / PWA, Portal Berbagi, dan Virtual Drive Windows (<code>E:\</code>).
  </p>

  <p>
    <a href="https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml"><img src="https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <a href="https://github.com/LabibAbdullah1/clouddrive/releases/latest"><img src="https://img.shields.io/github/v/release/LabibAbdullah1/clouddrive" alt="Release" /></a>
    <img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go Version" />
    <img src="https://img.shields.io/badge/React-19%20%2B%20Vite%20%2B%20TS-61DAFB?logo=react&logoColor=black" alt="React" />
    <img src="https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-2E7D32" alt="Platform" />
    <img src="https://img.shields.io/badge/CGO-Disabled%20(Static%20Binary)-455A64" alt="CGO" />
    <a href="docs/audit-report.md"><img src="https://img.shields.io/badge/Security-2FA%20TOTP%20%7C%20bcrypt%20%7C%20DPAPI-1565C0" alt="Security" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green" alt="License: MIT" /></a>
  </p>
</div>

---

**CloudDrive** menyimpan seluruh data Anda penuh di server sendiri (VPS, Docker, maupun shared hosting cPanel tanpa `sudo`). Di Windows, file dapat di-mount sebagai drive virtual **`E:\`** dengan *streaming* ringan (cache lokal otomatis dibersihkan), atau diakses dari browser & HP sebagai **PWA** (*Add to Home Screen*).

## Fitur Utama

### Web UI & Share Portal (React Embedded + PWA)
- **Tertanam di 1 Binary Go**: shared hosting tetap **tidak membutuhkan Node.js**; hasil build `web/dist/` otomatis di-embed lewat `//go:embed`.
- **Responsif Penuh & Tema Light/Dark**: layout lebar penuh (*full-width*), *fluid grid* dengan thumbnail gambar, tampilan List/Grid, drawer hamburger di mobile, dan halaman login multi-user yang bersih (dengan toggle lihat/sembunyikan password).
- **Operasi File & Folder Lengkap**: menu aksi titik tiga (`⋮`) untuk file & folder (**Buka, Download, Favoritkan, Ubah nama, Potong, Salin, Bagikan, Hapus**), format ukuran manusiawi (`12 MB`), checkbox *multi-select*, Download banyak file sebagai **ZIP**, serta **Cut / Copy / Paste** (`Ctrl+X` / `Ctrl+C` / `Ctrl+V`) dan **Drag & Drop** langsung ke folder atau breadcrumb.
- **Operasi Folder Atomik di Backend**: `POST /api/v1/folders/rename` dan `DELETE /api/v1/folders` memproses seluruh isi folder (termasuk penanda folder kosong `.keep`) dalam 1 request server yang cepat dan aman.
- **Quick Search & Produktivitas**: **Command Palette (`Ctrl+K`)** untuk lompat cepat ke file/folder mana pun, **Paste Upload (`Ctrl+V`)** screenshot langsung dari clipboard, dan upload folder utuh (`webkitdirectory`) dengan progress bar real-time.
- **Preview & Editor In-Browser**:
  - **Gambar** dengan navigasi galeri (`←` / `→` dan tombol Sebelumnya/Berikutnya).
  - **PDF, Video, & Audio** (HTML5 streaming).
  - **Teks / Kode (`Ctrl+S`)**, **Markdown preview**, dan **tabel CSV**.
  - **`.docx` read-only** & **`.xlsx` read-only** (ekstraksi XML ringan pure-Go tanpa LibreOffice).
  - **`.zip` preview & ekstrak** ke folder aktif (dilindungi dari Zip Slip dan batas ukuran/kuota).
- **Favorit, Terbaru, Sort, Filter, & Catatan**: tandai bintang item penting, lihat 20 file terbaru, urutkan (Default: Folder lalu ekstensi `0-9 A-Z`), **File Versioning** (5 versi terakhir + rollback), serta tab **Catatan** per file di `ViewerModal`.
- **Portal Berbagi Aman (`/s/{token}`)**: URL bertanda tangan HMAC-SHA256, akses *Viewer* atau *Editor* (termasuk buat, ubah nama, dan hapus folder), **QR Code SVG offline** (tanpa API pihak ketiga), proteksi password dengan pesan error inline (bukan halaman kosong), **One-Time / Limit Download Link** (`max_downloads`), serta menu **Dibagikan ke saya** bagi pengguna yang login.
- **Error Handler Terpadu**: halaman error HTML responsif (`403`, `404`, `410`, `429`) yang mengikuti tema Light/Dark untuk path tidak dikenal atau link invalid/kedaluwarsa, respons JSON rapi untuk endpoint API/AJAX, serta React `ErrorBoundary` di sisi client.
- **PWA (Progressive Web App)**: dapat dipasang di layar utama Android/iOS/Desktop (`manifest.webmanifest` + service worker *network-first* untuk HTML).

### Multi-User, Kuota Privat, & Keamanan Server
- **Strict Multi-User Isolation**: Super Admin dapat membuat, mengatur kuota, **menonaktifkan sementara (Suspend)**, mereset password, dan menghapus user dari menu **Pengguna**. Setiap user terisolasi penuh di `users/<username>/`; folder `users/` disembunyikan dari aplikasi `admin` (hanya terlihat via File Manager hosting/SSH).
- **Ringkasan Sistem & Backup DB 1-Klik**: halaman **Pengguna** menampilkan statistik total user, user nonaktif, total file aktif, sesi aktif, dan sisa disk hosting, serta tombol **Backup DB** (`VACUUM INTO`) yang aman saat server berjalan.
- **Login Multi-Perangkat di Web UI**: setiap browser/perangkat memiliki `client_id` unik (`web-<id>`) dan nama perangkat otomatis (mis. `Chrome di Windows`, `Safari di iOS`), sehingga bisa login bersamaan dari beberapa perangkat tanpa saling logout dan mencegah bentrok antar-user.
- **Kuota Penyimpanan per User**: user non-admin hanya melihat kuota CloudDrive yang diberikan (mis. `5 GB` / `10 GB` / `100 GB`) baik di Web UI maupun di **Windows Explorer (`E:\`)**, sehingga ukuran disk asli hosting tetap privat (`507 QUOTA_EXCEEDED`).
- **2FA / TOTP (Pure Go, RFC 6238)**, **Manajemen Perangkat Aktif**, & **Audit Log**: kompatibel dengan Google Authenticator / Authy; Super Admin memantau log aktivitas di menu **Aktivitas**.
- **Sampah Aman & Auto-Purge**: tombol **Kosongkan Sampah** plus pembersihan otomatis file `.trash/` yang melewati masa retensi (30 hari).
- **CLI `reset-password`**: ganti password langsung dari terminal hosting yang otomatis mencabut seluruh sesi lama.

### Backend & Sync Engine (`clouddrive-server` - Linux)
- **Single Static Binary (`CGO_ENABLED=0`)** dengan SQLite pure-Go (`modernc.org/sqlite`) & migrasi schema otomatis (`001` s.d. `009`).
- **Resumable Chunked Upload** (4 MB/chunk), verifikasi **streaming SHA-256**, deduplikasi, `Idempotency-Key`, dan *atomic rename*.
- **WebDAV Anti Split-Brain (`/webdav/`)** dengan metadata hook (`syncedFS`) & injeksi kuota RFC 4331 per user.
- **Anti Brute-Force** (*progressive lockout* `1m -> 5m -> 15m`), `/healthz`, `/readyz`, structured JSON logging (`log/slog`), dan `reindex`.

### Client Desktop (`CloudDrive-Setup.exe` - Windows 10/11)
- **Virtual Drive Stream Mode (`E:\`)** via `rclone mount` + `WinFsp`: otomatis mengikuti huruf drive kosong/terakhir dan membersihkan cache lokal (`--vfs-cache-mode full`, batas default `1G` / `10m`).
- **CloudDrive Account (Pure Win32)**: jendela ringan di Start Menu & System Tray (`clouddrive-tray.exe -settings`) untuk melihat/mengubah domain, username, drive letter, dan password kapan saja.
- **Notifikasi Perubahan Password (`401`)**: tray menampilkan *Balloon Notification* saat password diubah di server; mengklik notifikasi langsung membuka jendela pengaturan akun.
- **Cek Pembaruan Otomatis**: item **"Cek Pembaruan..."** di menu klik kanan tray untuk mengecek rilis GitHub terbaru.
- **File Sistem Tersembunyi & Kredensial DPAPI**: `.syncignore` dan `.clouddrive-state.db*` otomatis diberi atribut *Hidden* di Windows dan disembunyikan dari Web UI; token API & password WebDAV disimpan terenkripsi dengan Windows DPAPI.

---

## Arsitektur Singkat

```mermaid
flowchart LR
    WEB["Browser / PWA\n(React + Vite + TS)"] <-->|"HTTPS / REST API v1"| API["clouddrive-server\n(Embedded UI + API + /webdav/)"]
    EX["Windows Explorer (E:\\)"] <--> RCL["rclone mount + WinFsp\n(Auto-clean VFS Cache)"]
    TRAY["clouddrive-tray.exe\n(Win32 Tray + Account + DPAPI)"] --> RCL
    TRAY <-->|"HTTPS / REST API v1"| API
    RCL <-->|"HTTPS / WebDAV + RFC 4331 Quota"| API
    API <--> DB["SQLite pure-Go\n(users, devices, files, comments, audit, 2FA)"]
    API <--> FS["BlobStore (Local FS)\nPer-user isolation + .trash + .versions"]
```

---

## Download (GitHub Releases)

| Platform | File yang Diunduh | Keterangan |
| :--- | :--- | :--- |
| **Windows 10/11 (Client)** | **`CloudDrive-Setup.exe`** | Satu-satunya installer Windows (`clouddrive.exe`, `clouddrive-tray.exe`, shortcut *CloudDrive Account*, wizard koneksi server, auto-install `WinFsp` + `rclone`, & uninstaller bersih). |
| **Server Linux / Shared Hosting** | **`clouddrive-server-linux-amd64`** | Static binary Linux dengan Web UI React sudah tertanam (otomatis diunduh oleh `scripts/install-shared.sh` & `scripts/update-shared.sh`). |
| **Verifikasi Integrity** | **`SHA256SUMS.txt`** | Checksum SHA-256 untuk binary server. |

---

## Instalasi & Pembaruan Cepat

### Shared Hosting / cPanel (Tanpa `sudo`)
```bash
# Install baru (dengan admin pertama)
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh \
  | CLOUDDRIVE_ADMIN_USER="admin" CLOUDDRIVE_ADMIN_PASS="PASSWORD_KUAT" bash

# Update aman ke rilis terbaru (backup otomatis + rollback jika /readyz gagal)
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/update-shared.sh | bash

# Update ke tag versi tertentu (contoh: v5.2.0)
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/update-shared.sh | bash -s -- v5.2.0

# Reset password jika lupa (otomatis mencabut sesi perangkat lama)
~/clouddrive/bin/clouddrive-server reset-password \
  -data-dir ~/clouddrive/data \
  -username admin \
  -password "PASSWORD_BARU_KUAT"
```

### Konfigurasi Redis Opsional (cPanel / VPS)
Jika server Anda menyediakan Redis, tambahkan 1 baris environment variable berikut sebelum menjalankan server (jika tidak diisi atau Redis sedang tidak aktif, CloudDrive otomatis *fallback* ke mode in-memory/SQLite tanpa error):

```bash
# Unix Socket (umum di shared hosting cPanel)
export CLOUDDRIVE_REDIS_URL="unix:///home/USERNAME/redis/redis.sock"

# Atau TCP
export CLOUDDRIVE_REDIS_URL="redis://127.0.0.1:6379/0"
# Dengan password:
export CLOUDDRIVE_REDIS_URL="redis://:PASSWORD@127.0.0.1:6379/0"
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
├── scripts/              # Installer, updater (update-shared.sh), & helper build-web (.ps1 / .sh)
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

---

## Lisensi

Proyek ini dirilis di bawah lisensi [MIT](LICENSE).
