# CloudDrive

Self-hosted personal cloud drive written in Go: lightweight Linux server (`server/`) + Windows two-way sync client (`client/`) sharing API contracts and cross-OS path sanitization (`shared/`).

## Documentation
- [PRD v2.0.0](PRD.md)
- [REST API v1 Spec](docs/api-spec.md)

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
