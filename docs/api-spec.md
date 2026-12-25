# CloudDrive REST API v1 Specification (Baseline M0)

**Versi API:** `v1`  
**Base URL:** `https://<host>/api/v1`  
**Protokol:** HTTPS (TLS wajib pada produksi)  
**Format Payload:** `application/json` (kecuali upload chunk `application/octet-stream` & download file)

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
| `401` | `UNAUTHORIZED`, `TOKEN_EXPIRED` | `false` | Perlu login ulang / refresh token |
| `403` | `FORBIDDEN` | `false` | Token tidak memiliki akses |
| `404` | `NOT_FOUND`, `UPLOAD_NOT_FOUND` | `false` | File atau sesi upload tidak ditemukan / kedaluwarsa |
| `409` | `VERSION_CONFLICT`, `CASE_COLLISION` | `false` | `base_version` usang atau tabrakan nama case-insensitive |
| `413` | `FILE_TOO_LARGE`, `QUOTA_EXCEEDED` | `false` | Melebihi batas ukuran atau kuota disk |
| `429` | `RATE_LIMITED` | `true` | Melebihi rate limit; hormati header `Retry-After` |
| `500` / `503` | `INTERNAL_ERROR`, `STORAGE_UNAVAILABLE` | `true` | Gangguan sementara server/disk |

---

## 2. Health & Readiness

### `GET /healthz` *(tanpa auth)*
Liveness probe proses server.
* `200 OK`: `{ "status": "ok" }`

### `GET /readyz` *(tanpa auth)*
Readiness probe koneksi database & izin tulis storage root.
* `200 OK`: `{ "status": "ready", "db": "ok", "storage": "ok" }`
* `503 Service Unavailable` jika DB/storage bermasalah.

---

## 3. Autentikasi & Device Token

Header standar untuk endpoint terproteksi:
```http
Authorization: Bearer <access_token_or_device_key>
X-Client-ID: <client_uuid>
```

### `POST /auth/login`
* **Body:** `{ "username": "...", "password": "...", "client_id": "uuid", "device_name": "PC-Kantor" }`
* **Response `200 OK`:**
  ```json
  {
    "access_token": "...",
    "refresh_token": "...",
    "expires_in": 3600,
    "client_id": "uuid"
  }
  ```

### `POST /auth/refresh`
* **Body:** `{ "refresh_token": "..." }`
* **Response `200 OK`:** Access token baru + rotated refresh token.

### `POST /auth/logout` *(auth)*
* Mencabut refresh token aktif untuk perangkat tersebut.

### `DELETE /auth/devices/:client_id` *(auth)*
* Mencabut seluruh kredensial & API key perangkat tertentu.

---

## 4. Delta Sync (Monotonic Cursor)

### `GET /sync/manifest?cursor=<seq>&limit=<n>` *(auth)*
* `cursor` (default `0`): sequence `change_seq` terakhir yang sudah diproses client.
* `limit` (default `200`, max `1000`): batas jumlah event per halaman.
* **Response `200 OK`:**
  ```json
  {
    "events": [
      {
        "seq": 1042,
        "file_id": "f_8a1c...",
        "event_type": "upsert",
        "rel_path": "Documents/report.pdf",
        "size_bytes": 10485760,
        "sha256_hash": "e3b0c442...",
        "version": 3,
        "origin_client_id": "c_other_pc",
        "updated_at": "2026-12-25T13:20:00Z"
      }
    ],
    "next_cursor": 1042,
    "has_more": false
  }
  ```

---

## 5. Chunked Upload Engine

### `POST /upload/init` *(auth)*
Header opsional: `Idempotency-Key: <uuid>`

* **Body:**
  ```json
  {
    "rel_path": "Videos/demo.mp4",
    "expected_size": 52428800,
    "expected_sha256": "a1b2c3...",
    "base_version": 2,
    "chunk_size": 4194304
  }
  ```
* **Response `200 OK` (Upload dibutuhkan):**
  ```json
  {
    "status": "initialized",
    "upload_id": "up_9f8e...",
    "chunk_size": 4194304,
    "total_chunks": 13,
    "expires_at": "2026-12-26T13:20:00Z"
  }
  ```
* **Response `200 OK` (Instant dedup — file identik sudah ada di server):**
  ```json
  {
    "status": "already_exists",
    "file_id": "f_8a1c...",
    "version": 3,
    "seq": 1043
  }
  ```
* **Catatan:** `base_version = 0` untuk file baru. Jika path sudah ada dengan versi berbeda saat `init` atau `complete`, server mengembalikan `409 VERSION_CONFLICT`.

### `PUT /upload/chunk/:upload_id?index=<n>` *(auth)*
* **Headers:**
  * `Content-Type: application/octet-stream`
  * `X-Chunk-SHA256: <hex>` *(opsional, direkomendasikan)*
* **Response `200 OK`:**
  ```json
  { "upload_id": "up_9f8e...", "index": 0, "received_bytes": 4194304 }
  ```

### `GET /upload/status/:upload_id` *(auth)*
* Digunakan client saat resume setelah jaringan putus.
* **Response `200 OK`:**
  ```json
  {
    "upload_id": "up_9f8e...",
    "status": "in_progress",
    "received_chunks": [0, 1, 2, 4],
    "total_chunks": 13,
    "expires_at": "2026-12-26T13:20:00Z"
  }
  ```

### `POST /upload/complete` *(auth)*
Header opsional: `Idempotency-Key: <uuid>`

* **Body:** `{ "upload_id": "up_9f8e..." }`
* Server melakukan:
  1. Validasi seluruh chunk lengkap.
  2. Penggabungan streaming sambil menghitung SHA-256 (`io.MultiWriter`).
  3. Verifikasi `expected_sha256` & `base_version`.
  4. **Atomic rename** ke penyimpanan permanen.
  5. Transaksi DB memperbarui `files` & menambah baris `change_log`.
* **Response `200 OK`:**
  ```json
  {
    "file_id": "f_8a1c...",
    "rel_path": "Videos/demo.mp4",
    "version": 3,
    "seq": 1044,
    "sha256_hash": "a1b2c3...",
    "size_bytes": 52428800
  }
  ```

### `DELETE /upload/:upload_id` *(auth)*
* Membatalkan sesi dan segera membersihkan chunk sementara.
* **Response `204 No Content`**

---

## 6. Download, Rename, & Trash

### `GET /files/download?file_id=<id>` *(auth)*
* Mendukung HTTP `Range: bytes=<start>-<end>`.
* Mengembalikan `200 OK` atau `206 Partial Content`, header `ETag: "<sha256>"`, `Accept-Ranges: bytes`, dan `Content-Length`.

### `POST /files/rename` *(auth)*
* **Body:**
  ```json
  {
    "file_id": "f_8a1c...",
    "new_rel_path": "Videos/archive/demo-final.mp4",
    "base_version": 3
  }
  ```
* **Response `200 OK`:** `{ "file_id": "...", "rel_path": "...", "version": 4, "seq": 1045 }`

### `DELETE /files/:file_id?base_version=<v>` *(auth)*
* Soft delete (pindah ke Trash selama 30 hari).
* **Response `200 OK`:** `{ "file_id": "...", "is_deleted": true, "seq": 1046, "purge_after": "2027-01-24T13:20:00Z" }`

### `POST /files/:file_id/restore` *(auth)*
* Memulihkan file dari Trash.
* **Response `200 OK`:** `{ "file_id": "...", "rel_path": "...", "version": 5, "seq": 1047 }`
