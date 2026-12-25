# CloudDrive

Self-hosted personal cloud drive written in Go: lightweight Linux server (`server/`) + Windows two-way sync client (`client/`) sharing API contracts and cross-OS path sanitization (`shared/`).

## Documentation
- [PRD v2.0.0](PRD.md)
- [REST API v1 Spec](docs/api-spec.md)
- [Install Guide (VPS, Shared Hosting, Windows)](docs/install.md)
- [Audit Report](docs/audit-report.md)

## Download (GitHub Releases — Tanpa Bingung)
| Platform | File yang Diunduh |
| :--- | :--- |
| **Windows 10/11 (Client)** | **`CloudDrive-Setup.exe`** *(satu-satunya installer Windows — sudah berisi `clouddrive.exe`, `clouddrive-tray.exe`, & icon)* |
| **Server Linux / Shared Hosting** | **`clouddrive-server-linux-amd64`** *(otomatis diunduh oleh `install-shared.sh`)* |

## Quick Install (Shared Hosting, Tanpa `sudo`)
```bash
curl -fsSL https://raw.githubusercontent.com/LabibAbdullah1/clouddrive/main/scripts/install-shared.sh \
  | CLOUDDRIVE_ADMIN_USER="admin" CLOUDDRIVE_ADMIN_PASS="GANTI_PASSWORD_KUAT" bash
```

## Structure
- `shared/` — Cross-OS path sanitizer (`pathsanitize`) & API DTO contracts (`contract`).
- `server/` — Linux static binary (`clouddrive-server`), embedded SQLite migrations, REST API v1.
- `client/` — Windows daemon / system tray (`clouddrive.exe`), watcher, sync engine, `.syncignore`.
- `docs/` — Technical specifications.

## Quick Verification
```powershell
go test ./shared/... ./server/... ./client/...
go build -o bin/clouddrive-server.exe ./server/cmd/server
go build -o bin/clouddrive.exe ./client/cmd/client
```
powershell -ExecutionPolicy Bypass -File .\scripts\install-client.ps1 -ServerUrl "https://clouddrive.subly.my.id" -EnableAutoStart

& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" login `
  -server "https://clouddrive.subly.my.id" `
  -username admin `
  -password "LabibCloudDrive01" `
  -client-id $env:COMPUTERNAME.ToLower()

& "$env:LOCALAPPDATA\CloudDrive\bin\clouddrive.exe" sync -once -config "$env:LOCALAPPDATA\CloudDrive\config.json"