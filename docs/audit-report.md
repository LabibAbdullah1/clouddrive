# Laporan Audit Keamanan & Integritas — CloudDrive (`v5.1.6`)

**Tanggal Pembaruan:** 2026-12-30  
**Cakupan:** `shared/`, `server/`, `client/`, `web/`, konfigurasi deployment, dan skrip instalasi Windows/Linux.  
**Lisensi:** [MIT](../LICENSE)

---

## Ringkasan Temuan & Perbaikan

| ID | Keparahan | Area | Temuan | Status & Perbaikan |
| :--- | :--- | :--- | :--- | :--- |
| **AUD-01** | **High** | `server/internal/api/server.go` (`handleRename`) | Metadata SQLite diperbarui sebelum `MoveBlob`; jika move fisik gagal, DB dan disk tidak konsisten. | **FIXED** — Urutan dibalik menjadi `MoveBlob` lebih dulu, dengan rollback fisik jika `RenameFileTx` gagal. |
| **AUD-02** | **High** | `server/internal/webdav` | Potensi *split-brain* jika `/webdav/` menulis langsung ke disk tanpa update SQLite & `change_log`. | **FIXED** — Dibungkus `syncedFS` (`webdav.FileSystem`) yang memicu `UpsertFileTx`, `RenameFileTx`, dan `SoftDeleteFileTx` dengan `origin_client_id="webdav"`. |
| **AUD-03** | **Medium** | `server/internal/api/middleware.go` & `webdav/handler.go` | Map rate limiter per-IP tidak membersihkan key lama. | **FIXED** — Eviction otomatis saat entri > 1024. |
| **AUD-04** | **Medium** | `server/internal/api/middleware.go` & `webdav/handler.go` | Belum ada header keamanan dasar HTTP. | **FIXED** — Menambahkan `X-Content-Type-Options: nosniff` dan `Referrer-Policy: no-referrer`. |
| **AUD-05** | **Medium** | `server/cmd/server/main.go` | `http.Server` belum menetapkan `IdleTimeout`. | **FIXED** — Menambahkan `IdleTimeout: 120s` (tanpa memutus streaming file multi-GB). |
| **AUD-06** | **Low** | `client/cmd/client/main.go` | `.clouddrive-state.db` berada di dalam `syncDir`. | **FIXED** — Dipindahkan keluar dari folder sync pengguna ke `%APPDATA%\CloudDrive\` dengan migrasi otomatis (lihat **AUD-11**). |
| **AUD-07** | **Low (Advisory)** | Produksi HTTP/TLS | Basic Auth `/webdav/` & Bearer token `/api/v1/` mengirim kredensial di header HTTP. | **MITIGATED** — Wajib terminate TLS via reverse proxy (Caddy/Nginx/HTTPS hosting) sesuai [deploy.md](deploy.md). |
| **AUD-08** | **Low (Advisory)** | `server/internal/storage/local.go` | Symlink manual di dalam `blobs/` tidak dibuat oleh server namun dapat muncul jika diubah dari shell. | **NOTED** — Hindari membuat symlink manual di dalam `blobs/`. |
| **AUD-09** | **Medium** | `server/internal/api/storage_insights.go`, `web_handlers.go`, & `server/internal/webdav/handler.go` | File internal/rahasia (`.thumbs`, `.syncignore`, `.keep`, `.share_secret`, `.chunks`, `.clouddrive-state.db*`) berpotensi terbaca pada Storage Insights atau listing WebDAV (`CloudDrive (E:)`). | **FIXED** — Disaring via `isSystemSecretPath` & `filteredDir` (`isHiddenWebDAVEntry`) pada API, Storage Insights, dan seluruh direktori `/webdav/`. |
| **AUD-10** | **High** | `server/internal/db/store.go`, `ops_handlers.go`, & `share_portal.go` | Link bersama (`share_links`) tetap aktif/muncul setelah file atau folder sumber dihapus. | **FIXED** — `SoftDeleteFileTx` mencabut `share_links` & membersihkan `saved_shares` secara atomik; `RevokeShareLinksByFolderPrefix` mencabut link folder & subfolder; `ListShareLinks` menyaring file terhapus. |
| **AUD-11** | **High** | `client/internal/config`, `watcher`, `syncer` | Menghapus/mengosongkan `.syncignore` berisiko mematikan blokir `node_modules/`/`vendor/` dan membuat sync *freeze*; `.keep` ikut terunduh ke Windows. | **FIXED** — State DB & `syncignore` dipindah ke `%APPDATA%\CloudDrive\`; aturan user selalu di-*merge* di atas `DefaultIgnoreLines()`; file internal (`.keep`, `.syncignore`, `.clouddrive-state.db*`) hardcoded terblokir; `.keep` hanya membuat folder lokal kosong; ditambah safety brake `MaxUploadCount` (default `5.000`). |
| **AUD-12** | **Medium** | `server/internal/cache/redis.go` & `middleware.go` | Rate limiter in-memory ter-reset setiap server restart. | **FIXED** — Dukungan Redis opsional (`CLOUDDRIVE_REDIS_URL`, Unix socket/TCP) untuk rate limiter persisten, dengan fallback otomatis in-memory jika Redis tidak dikonfigurasi/mati. |
| **AUD-13** | **High** | `scripts/installer.iss`, `install-client.ps1`, `uninstall-client.ps1`, & `.github/workflows/ci.yml` | Update installer berisiko *file in use*, menimpa `config.json`, membuat mount ganda (`E:`/`F:`), selalu berversi `5.0.0`, dan `taskkill /IM rclone.exe` mematikan `rclone` milik aplikasi lain. | **FIXED** — `PrepareToInstall` menghentikan tray/CLI & hanya `rclone.exe` milik `CloudDrive`; `ShouldSkipPage` melewati kredensial & mempertahankan `config.json` saat update; versi otomatis di-stamp dari tag Git `v*`; uninstall hanya menghentikan `rclone.exe` milik CloudDrive dan membersihkan registry `DriveIcons`. |
| **AUD-14** | **Low** | Root repositori | Belum ada berkas lisensi eksplisit. | **FIXED** — Menambahkan berkas [LICENSE](../LICENSE) (**MIT License**). |

---

## Pemeriksaan Keamanan yang Lulus
- **SQL Injection:** Seluruh query SQL memakai *parameterized placeholders* (`?`).
- **Password & Token Storage:** Password di-hash dengan `bcrypt`; device API key disimpan sebagai `SHA-256` hash + prefix; token client Windows & WebDAV dienkripsi dengan **Windows DPAPI** (`CryptProtectData`); **2FA TOTP (RFC 6238)** tersedia pure-Go.
- **Isolasi Multi-User:** Setiap user non-admin terisolasi penuh pada `users/<username>/`, dengan kuota privat yang sama baik di Web UI maupun WebDAV (`RFC 4331`).
- **Path Traversal, Zip Slip & Reserved Names:** Teruji di `shared/pathsanitize/sanitize_test.go` dan handler ekstrak ZIP.
- **Streaming Memory Safety:** Upload/download menggunakan `io.Copy` / `io.MultiWriter` / `http.ServeContent` tanpa memuat seluruh file besar ke RAM.
- **Static Compilation & Reproducible Release:** Binary Linux (`clouddrive-server-linux-amd64`), Windows (`clouddrive.exe`, `clouddrive-tray.exe`), dan installer (`CloudDrive-Setup.exe`) dibangun otomatis via GitHub Actions dengan `CGO_ENABLED=0` dalam satu job rilis atomik (`publish-release`).
