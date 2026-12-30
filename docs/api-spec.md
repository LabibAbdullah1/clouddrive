# CloudDrive REST API v1 Specification

**Rilis Terbaru:** `v5.1.6` ([GitHub Releases](https://github.com/LabibAbdullah1/clouddrive/releases/latest))  
**Versi API:** `v1`  
**Base URL:** `https://<host>/api/v1`  
**Protokol:** HTTPS (TLS wajib pada produksi)  
**Format Payload:** `application/json` (kecuali upload chunk `application/octet-stream`, multipart upload, & download file/ZIP)

---

## 1. Standar Error Envelope

Semua respons non-`2xx` menggunakan format JSON konsisten:

```json
{
  "error": {
    "code": "CHUNK_CHECKSUM_MISMATCH",
    "message": "SHA-256 chunk tidak sesuai dengan header X-Chunk-SHA256",
    "retryable": true
  }
}
```

| HTTP Status | Contoh `code` | `retryable` | Arti |
| :--- | :--- | :--- | :--- |
| `400` | `INVALID_PATH`, `INVALID_REQUEST` | `false` | Input/path tidak valid atau melanggar path sanitizer |
| `401` | `UNAUTHORIZED`, `TOKEN_EXPIRED` | `false` | Perlu login ulang / kredensial salah |
| `403` | `FORBIDDEN` | `false` | Token/role tidak memiliki akses |
| `404` | `NOT_FOUND`, `UPLOAD_NOT_FOUND` | `false` | File/folder atau sesi upload tidak ditemukan / kedaluwarsa |
| `409` | `VERSION_CONFLICT`, `CASE_COLLISION` | `false` | `base_version` usang atau tabrakan nama case-insensitive |
| `410` | `GONE` | `false` | Link bersama kedaluwarsa atau batas download tercapai |
| `413` | `FILE_TOO_LARGE`, `QUOTA_EXCEEDED` | `false` | Melebihi batas ukuran atau kuota |
| `429` | `RATE_LIMITED` | `true` | Melebihi rate limit; hormati header `Retry-After` |
| `500` / `503` | `INTERNAL_ERROR`, `STORAGE_UNAVAILABLE` | `true` | Gangguan sementara server/disk |
| `507` | `QUOTA_EXCEEDED` | `false` | Kuota penyimpanan user/server penuh |

---

## 2. Health, Readiness & Client Release

| Method & Path | Auth | Keterangan |
| :--- | :--- | :--- |
| `GET /healthz` | Publik | Liveness probe proses server (`{ "status": "ok" }`). |
| `GET /readyz` | Publik | Readiness probe koneksi SQLite & izin tulis storage root. |
| `GET /api/v1/client/latest` | Bearer | Metadata rilis terbaru desktop installer Windows (`CloudDrive-Setup.exe`) dari GitHub Releases, di-cache in-memory 30 menit dengan fallback aman. |

---

## 3. Autentikasi, 2FA (TOTP) & Perangkat

Header standar untuk endpoint terproteksi:
```http
Authorization: Bearer <access_token_or_device_key>
X-Client-ID: <client_uuid>
```

| Method & Path | Auth | Keterangan |
| :--- | :--- | :--- |
| `POST /api/v1/auth/login` | Publik | Login multi-user (`username`, `password`, `client_id`, `device_name`, opsional `totp_code`). |
| `POST /api/v1/auth/logout` | Bearer | Mencabut sesi aktif perangkat saat ini. |
| `GET /api/v1/auth/me` | Bearer | Profil akun aktif (`user_id`, `username`, `role`, `quota_bytes`). |
| `POST /api/v1/auth/change-password` | Bearer | Mengganti password akun sendiri. |
| `GET /api/v1/auth/2fa/status` | Bearer | Status aktif/nonaktif 2FA TOTP. |
| `POST /api/v1/auth/2fa/setup` | Bearer | Membuat secret & URI OTPAuth untuk Google Authenticator/Authy. |
| `POST /api/v1/auth/2fa/enable` | Bearer | Memverifikasi kode TOTP dan mengaktifkan 2FA. |
| `POST /api/v1/auth/2fa/disable` | Bearer | Menonaktifkan 2FA akun. |
| `GET /api/v1/devices` | Bearer | Daftar perangkat/sesi aktif pengguna. |
| `DELETE /api/v1/devices/{client_id}` | Bearer | Mencabut kredensial perangkat tertentu. |

---

## 4. Admin Multi-User, Sistem & Audit *(Super Admin Only)*

| Method & Path | Keterangan |
| :--- | :--- |
| `GET /api/v1/admin/overview` | Statistik total user, user nonaktif, file aktif, sesi aktif, dan ruang disk server. |
| `GET /api/v1/admin/backup-db` | Unduh snapshot SQLite aman (`VACUUM INTO`) saat server berjalan. |
| `GET /api/v1/admin/users` | Daftar seluruh akun pengguna (mendukung paginasi/pencarian). |
| `POST /api/v1/admin/users` | Membuat akun user baru beserta kuota & ruang isolasi `users/<username>/`. |
| `PATCH /api/v1/admin/users/{user_id}/suspend` | Menonaktifkan sementara atau mengaktifkan kembali user. |
| `PATCH /api/v1/admin/users/{user_id}/username` | Mengubah username akun pengguna. |
| `PATCH /api/v1/admin/users/{user_id}/quota` | Mengubah kuota penyimpanan user (byte; `0` = tanpa batas). |
| `PATCH /api/v1/admin/users/{user_id}/password` | Mereset password user dan mencabut sesi lamanya. |
| `DELETE /api/v1/admin/users/{user_id}` | Menghapus akun pengguna. |
| `GET /api/v1/admin/audit` | Daftar log aktivitas sistem & pengguna. |

---

## 5. Delta Sync & Chunked Upload Engine

| Method & Path | Keterangan |
| :--- | :--- |
| `GET /api/v1/sync/manifest?cursor=<seq>&limit=<n>` | Daftar event perubahan (`upsert`, `rename`, `delete`) sejak `cursor` terakhir. Default `limit=200`, maks `1000`. |
| `POST /api/v1/upload/init` | Memulai sesi resumable chunked upload (`rel_path`, `expected_size`, `expected_sha256`, `base_version`, `chunk_size`). Mengembalikan `already_exists` jika hash identik sudah ada. |
| `PUT /api/v1/upload/chunk/{upload_id}?index=<n>` | Mengunggah chunk (`application/octet-stream`, opsional header `X-Chunk-SHA256`). |
| `GET /api/v1/upload/status/{upload_id}` | Daftar chunk yang sudah diterima untuk resume setelah putus koneksi. |
| `POST /api/v1/upload/complete` | Validasi seluruh chunk, streaming SHA-256, *atomic rename* ke storage, dan update metadata DB + `change_log`. |
| `DELETE /api/v1/upload/{upload_id}` | Membatalkan sesi upload dan membersihkan chunk sementara. |

---

## 6. File, Folder Atomik, Preview & Storage Insights

### Operasi File & Folder
| Method & Path | Keterangan |
| :--- | :--- |
| `GET /api/v1/storage/quota` | Pemakaian & batas kuota akun aktif (privat per user). |
| `GET /api/v1/storage/insights` | Breakdown ukuran per kategori, 15 file terbesar, dan deteksi duplikat via `sha256_hash` (file internal server otomatis disembunyikan). |
| `GET /api/v1/files` | Daftar file aktif dalam ruang akses user. |
| `POST /api/v1/files/create` | Membuat file teks baru (`rel_path`, `content`). |
| `POST /api/v1/files/upload` | Upload langsung dari Web UI (multipart/resumable). |
| `GET /api/v1/files/download?file_id=<id>` | Download file dengan dukungan HTTP `Range` (`206 Partial Content`) & `ETag`. |
| `POST /api/v1/files/download-zip` | Mengunduh beberapa file terpilih sekaligus sebagai arsip ZIP. |
| `POST /api/v1/files/copy` | Menyalin file ke folder tujuan. |
| `POST /api/v1/files/rename` | Memindahkan / mengganti nama file (`MoveBlob` terlebih dulu + rollback aman jika transaksi DB gagal). |
| `PUT /api/v1/files/{file_id}/content` | Menyimpan perubahan isi file teks/kode/Markdown dari editor Web UI. |
| `DELETE /api/v1/files/{file_id}?base_version=<v>` | Soft delete (masuk Sampah 30 hari) **sekaligus mencabut otomatis link bersama (`share_links`) terkait secara atomik**. |
| `GET /api/v1/files/trash` | Daftar file di Sampah beserta `purge_after`. |
| `DELETE /api/v1/files/trash` | Mengosongkan seluruh Sampah secara permanen. |
| `DELETE /api/v1/files/{file_id}/purge` | Menghapus permanen satu file dari Sampah. |
| `POST /api/v1/files/{file_id}/restore` | Memulihkan file dari Sampah. |
| `POST /api/v1/folders/move` | Memindahkan seluruh isi folder secara atomik. |
| `POST /api/v1/folders/copy` | Menyalin seluruh isi folder secara atomik. |
| `POST /api/v1/folders/rename` | Mengganti nama folder secara atomik. |
| `DELETE /api/v1/folders?path=<folder>` | Soft delete seluruh isi folder **sekaligus mencabut link bersama folder & subfolder di dalamnya**. |

### Thumbnail, Streaming Media, Preview & Ekstraksi
| Method & Path | Keterangan |
| :--- | :--- |
| `GET /api/v1/files/{file_id}/thumb` | Thumbnail JPEG cached pure-Go (sisi terpanjang 320px di `.thumbs/`). **File asli tidak diubah resolusinya.** |
| `POST /api/v1/files/{file_id}/media-token` | Membuat token streaming singkat untuk video/audio HTML5. |
| `GET /api/v1/files/stream` | Streaming video/audio dengan dukungan byte-range (`206 Partial Content`). |
| `GET /api/v1/files/{file_id}/preview-docx` | Ekstraksi teks `.docx` read-only pure-Go (tanpa LibreOffice). |
| `GET /api/v1/files/{file_id}/preview-xlsx` | Preview lembar `.xlsx` read-only pure-Go. |
| `GET /api/v1/files/{file_id}/preview-zip` | Daftar isi arsip `.zip` tanpa mengekstrak. |
| `POST /api/v1/files/{file_id}/extract-zip` | Ekstrak arsip `.zip` ke folder aktif (anti Zip Slip + cek kuota). |

### Favorit, Riwayat Versi & Catatan File
| Method & Path | Keterangan |
| :--- | :--- |
| `GET /api/v1/files/stars` | Daftar `file_id` favorit user. |
| `POST /api/v1/files/{file_id}/star` | Menandai file sebagai favorit. |
| `DELETE /api/v1/files/{file_id}/star` | Menghapus tanda favorit. |
| `GET /api/v1/files/{file_id}/versions` | Daftar versi file (5 versi terakhir). |
| `POST /api/v1/files/{file_id}/versions/{version}/restore` | Memulihkan versi file tertentu. |
| `GET /api/v1/files/{file_id}/comments` | Daftar catatan pada file. |
| `POST /api/v1/files/{file_id}/comments` | Menambahkan catatan pada file. |
| `DELETE /api/v1/files/{file_id}/comments/{comment_id}` | Menghapus catatan file. |

---

## 7. Sharing & Portal Publik (`/s/{token}`)

### Manajemen Share *(Bearer Auth)*
| Method & Path | Keterangan |
| :--- | :--- |
| `POST /api/v1/shares` | Membuat link bersama file/folder (permission `viewer`/`editor`, password opsional, `expires_at`, `max_downloads`). |
| `GET /api/v1/shares` | Daftar link aktif milik user (file yang sudah dihapus otomatis disaring). |
| `POST /api/v1/shares/claim` | Menyimpan link bersama ke menu **Dibagikan ke saya**. |
| `GET /api/v1/shares/received` | Daftar share yang disimpan di **Dibagikan ke saya**. |
| `DELETE /api/v1/shares/received/{share_id}` | Menghapus share dari daftar **Dibagikan ke saya**. |
| `PATCH /api/v1/shares/{share_id}` | Memperbarui permission, password, atau `allow_upload`. |
| `DELETE /api/v1/shares/{share_id}` | Mencabut link bersama. |

### Portal Publik HMAC-Signed *(Tanpa Bearer Token)*
- `GET /s/{token}` — Halaman portal berbagi (embedded React SPA).
- `POST /s/{token}/unlock` — Membuka proteksi password share.
- `GET /s/{token}/data` — Metadata & daftar isi share.
- `GET /s/{token}/download` — Unduh file dari share.
- `GET /s/{token}/zip` — Unduh folder/seleksi sebagai ZIP.
- `GET /s/{token}/preview-docx` — Preview `.docx` di portal share.
- *(Khusus `editor`)*: `POST /s/{token}/create`, `PUT /s/{token}/content`, `POST /s/{token}/rename`, `POST /s/{token}/rename-folder`, `DELETE /s/{token}/delete`, `DELETE /s/{token}/delete-folder` (ikut mencabut share link subfolder), `POST /s/{token}/upload`.

---

## 8. WebDAV (`/webdav/`)
- Menggunakan HTTP Basic Auth (`username` & `password` CloudDrive).
- Terbungkus `syncedFS` sehingga setiap `PUT`, `MOVE`, dan `DELETE` otomatis tercatat di SQLite & `change_log`.
- Menginjeksikan kuota penyimpanan privat per user (RFC 4331).
- Menyaring otomatis seluruh file internal/rahasia (`.syncignore`, `.keep`, `.thumbs`, `.chunks`, `.trash`, `.tmp`, `.versions`, `.share_secret`, `.clouddrive-state.db*`, `clouddrive.db*`, `server.log`) dari listing `Readdir`, `Stat`, dan akses baca `OpenFile`.
