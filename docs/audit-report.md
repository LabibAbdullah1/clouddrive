# Laporan Audit Mendalam — CloudDrive v1.0 / M4

**Tanggal Audit:** 2026-12-25  
**Cakupan:** `shared/`, `server/`, `client/`, konfigurasi deployment, dan skrip instalasi.

---

## Ringkasan Temuan & Perbaikan

| ID | Keparahan | Area | Temuan | Status & Perbaikan |
| :--- | :--- | :--- | :--- | :--- |
| **AUD-01** | **High** | `server/internal/api/server.go` (`handleRename`) | Metadata SQLite diperbarui lebih dulu sebelum `MoveBlob`; jika move fisik gagal (permission/disk error), DB dan disk menjadi tidak konsisten. | **FIXED** — Urutan dibalik menjadi `MoveBlob` lebih dulu, dan jika `RenameFileTx` gagal maka file fisik di-rollback ke lokasi awal. |
| **AUD-02** | **High** | `server/internal/webdav` (baru) | Potensi *split-brain* jika `/webdav/` menulis langsung ke disk tanpa memperbarui metadata SQLite & `change_log`. | **FIXED** — Dibungkus `syncedFS` (`webdav.FileSystem`) yang memicu `UpsertFileTx`, `RenameFileTx`, dan `SoftDeleteFileTx` dengan `origin_client_id="webdav"`. |
| **AUD-03** | **Medium** | `server/internal/api/middleware.go` & `webdav/handler.go` | Map rate limiter per-IP tidak pernah membersihkan key lama (potensi kebocoran memori jika terjadi rotasi IP brute-force). | **FIXED** — Eviction otomatis key kadaluwarsa saat jumlah entri > 1024. |
| **AUD-04** | **Medium** | `server/internal/api/middleware.go` & `webdav/handler.go` | Belum ada header keamanan dasar HTTP. | **FIXED** — Menambahkan `X-Content-Type-Options: nosniff` dan `Referrer-Policy: no-referrer`. |
| **AUD-05** | **Medium** | `server/cmd/server/main.go` | `http.Server` belum menetapkan `IdleTimeout`. | **FIXED** — Menambahkan `IdleTimeout: 120s` (tetap membiarkan `ReadTimeout`/`WriteTimeout` unset agar streaming file multi-GB tidak terputus). |
| **AUD-06** | **Low** | `client/cmd/client/main.go` | `.clouddrive-state.db` berada di dalam `syncDir` dan berpotensi ikut ter-upload jika `.syncignore` tidak memuatnya. | **FIXED** — Pola `.clouddrive-state.db*` sudah ditambahkan ke `DefaultIgnoreMatcher()` dan `default.syncignore`. |
| **AUD-07** | **Low (Advisory)** | Produksi HTTP/TLS | Basic Auth pada `/webdav/` dan Bearer token pada `/api/v1/` mengirim kredensial pada header HTTP. | **MITIGATED** — Wajib terminate TLS via reverse proxy (Caddy/Nginx) sesuai [deploy.md](deploy.md); server default bind ke `127.0.0.1:8080` pada `docker-compose.yml` dan `systemd`. |
| **AUD-08** | **Low (Advisory)** | `server/internal/storage/local.go` | `safeBlobPath` memvalidasi `filepath.Abs` + `pathsanitize.Sanitize`; symlink di dalam `blobs/` tidak dibuat oleh server namun dapat muncul jika diubah manual dari shell. | **NOTED** — Hindari membuat symlink manual di dalam `blobs/`. Pertimbangkan `filepath.EvalSymlinks` tambahan jika hosting multi-tenant. |

---

## Pemeriksaan Yang Lulus
- **SQL Injection:** Seluruh query SQL pada `server/internal/db/store.go` dan `client/internal/db/sqlite.go` memakai *parameterized placeholders* (`?`).
- **Password & Token Storage:** Password user di-hash dengan `bcrypt` (cost 12 di `init-user`); device API key disimpan sebagai `SHA-256` hash + prefix; token client Windows dienkripsi via **DPAPI** (`CryptProtectData`).
- **Path Traversal & Reserved Names:** Teruji di `shared/pathsanitize/sanitize_test.go` (`../`, `..\`, null byte, drive letter, `CON`/`NUL`/`COM1`–`COM9`, trailing dot/space, invalid UTF-8).
- **Streaming Memory Safety:** Upload/download menggunakan `io.Copy` / `io.MultiWriter` / `http.ServeContent` tanpa `io.ReadAll` pada blob file.
- **Static Compilation:** Ketiga binary dibangun bersih dengan `CGO_ENABLED=0`.
