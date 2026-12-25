# CloudDrive

[![CI](https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml/badge.svg)](https://github.com/LabibAbdullah1/clouddrive/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/LabibAbdullah1/clouddrive)](https://github.com/LabibAbdullah1/clouddrive/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-2E7D32)](https://github.com/LabibAbdullah1/clouddrive/releases/latest)
[![CGO](https://img.shields.io/badge/CGO-Disabled%20(Static%20Binary)-455A64)](https://go.dev/)
[![Security](https://img.shields.io/badge/Auth-bcrypt%20%7C%20SHA--256%20%7C%20DPAPI-1565C0)](docs/audit-report.md)

**CloudDrive** adalah sistem *personal cloud drive* mandiri (*self-hosted*) berbasis **Go** yang dirancang ringan, stabil, dan aman — memadukan backend Linux statis (`CGO_ENABLED=0`) dengan client desktop Windows (System Tray & Virtual Drive Stream **`E:\`**).

Seluruh data tersimpan penuh di server Anda; di PC Windows file dapat di-mount secara *online-only streaming* (cache lokal otomatis dibersihkan) atau disinkronkan dua arah (*two-way sync*) dengan perlindungan data berlapis.

---

## Fitur Utama

### Server (`clouddrive-server` — Linux)
- **Single Static Binary (`CGO_ENABLED=0`)** dengan SQLite pure-Go (`modernc.org/sqlite`) & migrasi schema otomatis (*embedded*).
- **Resumable Chunked Upload** (default 4 MB/chunk) dengan verifikasi **streaming SHA-256** (`io.MultiWriter`), `X-Chunk-SHA256`, *instant deduplication*, `Idempotency-Key`, dan **atomic rename**.
- **Monotonic Change Log Cursor (`change_seq`)** untuk delta sync yang kebal terhadap *clock skew*.
- **HTTP Range Download (`206 Partial Content`)** untuk *resume* download & *streaming* media.
- **WebDAV Anti Split-Brain (`/webdav/`)** dengan metadata hook (`syncedFS`) sehingga perubahan lewat WebDAV langsung tercatat ke `files` & `change_log`.
- **Real Server Disk Quota (RFC 4331)** membaca kapasitas nyata disk server (`syscall.Statfs` di Linux) dan menampilkannya di Windows Explorer.
- **Soft Delete / Trash (30 hari)**, background orphan-chunk sweeper, `/healthz`, `/readyz`, structured JSON logging (`log/slog`), dan subcommand recovery `reindex`.

### Client (`clouddrive-tray.exe` & `clouddrive.exe` — Windows)
- **Virtual Drive Stream Mode (`E:\`)** via `rclone mount` + `WinFsp`: otomatis mencari huruf drive kosong (`E:`..`Z:`), mengingat huruf terakhir, memverifikasi mount benar-benar aktif, dan membersihkan cache lokal otomatis (`--vfs-cache-mode writes`, default `1G` / `10m`).
- **Windows System Tray Pure Win32** (tanpa jendela terminal hitam `-H windowsgui`): *Open Virtual Drive*, *Mount / Unmount*, *Open Sync Folder*, *Sync Now*, *Pause / Resume*, *Open Config*, *View Log*, *Quit*.
- **Two-Way Sync Engine (Opsional)**: `fsnotify` watcher + debounce, `.syncignore`, echo suppression, **3-way conflict** (`.conflict-*`), **rename heuristic**, dan **mass-delete safety guard**.
- **Keamanan Kredensial Windows DPAPI**: token API & password WebDAV dienkripsi dengan `CryptProtectData` — tidak pernah disimpan plaintext di `config.json`.
- **Uninstall Bersih & Aman**: menghentikan tray & unmount `rclone`, menghapus sisa lokal tanpa pernah menyentuh data di server.

---

## Arsitektur Singkat

```mermaid
flowchart LR
    EX["Windows Explorer (E:\\)"] <--> RCL["rclone mount + WinFsp\n(Auto-clean VFS Cache)"]
    TRAY["clouddrive-tray.exe\n(Win32 Tray + DPAPI)"] --> RCL
    TRAY <-->|"HTTPS / REST API v1"| API["clouddrive-server\n(REST API + /webdav/)"]
    RCL <-->|"HTTPS / WebDAV + RFC 4331 Quota"| API
    API <--> DB["SQLite pure-Go\n(files + change_log)"]
    API <--> FS["BlobStore (Local FS)\nAtomic Rename + Sweeper"]
```

---

## Download (GitHub Releases)

| Platform | File yang Diunduh | Keterangan |
| :--- | :--- | :--- |
| **Windows 10/11 (Client)** | **`CloudDrive-Setup.exe`** | Satu-satunya installer Windows (sudah berisi `clouddrive.exe`, `clouddrive-tray.exe`, icon, wizard koneksi server, auto-install `WinFsp` + `rclone`, & uninstaller resmi). |
| **Server Linux / Shared Hosting** | **`clouddrive-server-linux-amd64`** | Static binary Linux (otomatis diunduh oleh `scripts/install-shared.sh`). |
| **Verifikasi Integrity** | **`SHA256SUMS.txt`** | Checksum SHA-256 untuk binary server. |

---

## Dokumentasi Lengkap

Seluruh panduan instalasi, konfigurasi, API, dan audit dipisahkan agar rapi dan mudah dicari:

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
├── shared/               # Kode bersama: pathsanitize lintas OS & API contract DTO
├── server/               # Backend Linux (REST API v1, WebDAV syncedFS, SQLite, BlobStore)
├── client/               # Client Windows (CLI, System Tray Win32, DPAPI, Syncer, Mount)
├── scripts/              # Installer server (systemd/shared) & Windows (Inno Setup/PS1)
├── docs/                 # Dokumentasi instalasi, deploy, API spec, dan audit report
├── .github/workflows/    # CI/CD: go vet, go test, cross-compile, & GitHub Releases
├── Dockerfile            # Multi-stage image produksi minimal (non-root)
├── docker-compose.yml    # Orkestrasi server dengan persistent volume
└── go.work               # Go workspace multi-modul
```

---

## Pengembangan & Pengujian Lokal

```powershell
# Jalankan static analysis dan seluruh test (shared, server, client)
go vet ./shared/... ./server/... ./client/...
go test -count=1 -v ./shared/... ./server/... ./client/...

# Build binary statis (tanpa CGO)
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"
go build -trimpath -ldflags="-s -w" -o bin/clouddrive-server-linux-amd64 ./server/cmd/server

$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags="-s -w" -o bin/clouddrive.exe ./client/cmd/client
go build -trimpath -ldflags="-H windowsgui -s -w" -o bin/clouddrive-tray.exe ./client/cmd/tray
```
