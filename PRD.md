# PRD — CloudDrive (Go-Based Self-Hosted Storage & Windows Sync Client)

**Versi Dokumen:** 2.0.0  
**Status:** Approved Baseline (M0 Ready)  
**Target Platform:** Server Linux (AMD64/ARM64) & Client Windows 10/11 (AMD64)  
**Stack Utama:** Go 1.22+, Pure-Go SQLite (`modernc.org/sqlite`), `chi`, `fsnotify`, Windows System Tray  
**Arsitektur:** Monorepo (`server/`, `client/`, `docs/`)

> **Ringkasan Revisi v2.0.0:**  
> Revisi ini menyelesaikan kontradiksi hosting vs long-running binary, mengeliminasi risiko *split-brain* WebDAV dan *data loss* pada sync engine, mengganti delta cursor berbasis timestamp ke *monotonic sequence*, menambahkan arsitektur keamanan lintas OS, NFR terukur, serta siklus pengembangan bertahap (M0–M4) dengan *Definition of Done* dan *Test Matrix*.

---

## 1. Visi & Latar Belakang Produk
Membangun sistem penyimpanan awan pribadi (*self-hosted personal cloud drive*) yang ringan, stabil, dan tahan gangguan jaringan agar file di server Linux dapat disinkronkan dua arah secara mulus ke PC Windows layaknya **Google Drive for Desktop** — tanpa ketergantungan pada layanan cloud pihak ketiga yang mahal.

Sistem terdiri dari dua aplikasi terpisah namun terintegrasi dalam satu monorepo:
1. **`clouddrive-server` (Linux Server):** Binary Go statis ringan yang mengelola autentikasi, metadata & `change_log`, *chunked upload* streaming, download `Range`, *soft delete*, dan *background housekeeping*.
2. **`clouddrive-client` (Windows Desktop):** Aplikasi background daemon + system tray di Windows yang mengelola sinkronisasi dua arah (*two-way sync*), `.syncignore`, antrean offline persisten, deteksi konflik 3-way, dan pengamanan kredensial lokal.

---

## 2. Tujuan, Non-Tujuan, & Target Deployment

### Tujuan (Goals v1.0)
* Menyediakan sinkronisasi folder dua arah yang andal antara PC Windows dan server Linux.
* Memastikan jejak RAM & CPU server tetap minimal (aman untuk VPS kecil 1–2 GB RAM / container terbatas).
* Mendukung upload file besar secara stabil dan *resumable* melalui **chunked upload** (default 4 MB/chunk) + verifikasi **streaming SHA-256** tanpa *re-read* disk ganda.
* Mencegah pemborosan *inode* dan bandwidth melalui `.syncignore`, *deduplication check*, dan *rename heuristic*.
* Menjamin keamanan data melalui *3-way conflict detection*, *atomic rename*, *soft delete* 30 hari, dan *mass-delete safety guard*.

### Non-Tujuan (Non-Goals v1.0 — Digeser ke M4 / v1.5+)
* **Virtual Drive Mounting (`Z:\`)** berbasis Windows WebClient/WinFsp/`cfapi.dll` (tidak masuk v1.0 untuk mencegah *scope creep* dan *limit 50 MB* bawaan Windows WebClient).
* **WebDAV Read/Write penuh** di v1.0 (hanya diaktifkan di M4 setelah dibungkus custom `webdav.FileSystem` dengan hook metadata DB untuk mencegah *split-brain*).
* UI Desktop berat berbasis Wails/React di v1.0 (v1.0 fokus ke **System Tray + Settings sederhana/config**; Wails UI opsional di M4).
* Kolaborasi multi-user real-time, public sharing kompleks, dan aplikasi mobile (Android/iOS).

### Deployment Tiers (Klarifikasi Hosting)
| Tier | Lingkungan | Status | Catatan Teknis |
| :--- | :--- | :--- | :--- |
| **Tier 1 (Utama)** | VPS Linux (1 vCPU, 1–2 GB RAM) / Docker / Container dengan persistent disk lokal | **Direkomendasikan** | Mendukung long-running Go binary, reverse proxy TLS (Caddy/Nginx), dan SQLite WAL stabil. |
| **Tier 2 (Bersyarat)** | Shared Hosting / cPanel dengan akses SSH & izin proses daemon | **Opsional / Terbatas** | Wajib cek batas CloudLinux LVE (EP, NPROC, I/O), hindari SQLite WAL pada mount NFS, dan patuhi **ToS/AUP penyedia hosting** (paket *"unlimited disk"* umumnya melarang penggunaan untuk backup/storage media massal). |

---

## 3. Keputusan Arsitektur Utama (ADR Ringkas)

| ID | Keputusan | Alasan |
| :--- | :--- | :--- |
| **ADR-01** | **Pure-Go SQLite (`modernc.org/sqlite`)** sebagai DB default v1.0 | Kompilasi statis `CGO_ENABLED=0` benar-benar berfungsi (`mattn/go-sqlite3` butuh CGO). Akses DB dibungkus repository interface agar adapter MySQL/MariaDB mudah ditambah di M4. |
| **ADR-02** | **Interface `BlobStore`** pada storage layer | Default implementasi menulis ke disk lokal (di luar `public_html`), namun arsitektur siap diperluas ke S3-compatible (Cloudflare R2, Backblaze B2, MinIO) tanpa mengubah sync engine. |
| **ADR-03** | **Monotonic Cursor (`change_seq`)** menggantikan `?since=<timestamp>` | Timestamp rentan *clock skew* dan missed update saat write terjadi pada milidetik yang sama. Tabel `change_log` dengan `BIGINT` autoincrement menjamin urutan konsisten. |
| **ADR-04** | **Streaming SHA-256 + Atomic Rename** | Saat `upload/complete`, server menggabungkan chunk sambil menghitung SHA-256 dalam satu pass (`io.MultiWriter`), lalu memindahkan file via `os.Rename` pada filesystem yang sama. |
| **ADR-05** | **Echo Suppression + 3-Way Conflict** | Setiap event membawa `origin_client_id` dan `base_version` agar upload tidak memicu re-download (*infinite loop*) dan update normal tidak salah ditandai sebagai konflik. |
| **ADR-06** | **Pemisahan WebDAV dari v1.0** | Mencegah *split-brain* antara file di disk dan indeks SQLite sampai `webdav.FileSystem` custom dengan hook transaksi selesai di M4. |

---

## 4. Arsitektur Sistem

```mermaid
flowchart LR
    subgraph Client["Windows Client (clouddrive.exe)"]
        W["fsnotify Watcher + Debounce (800ms) + .syncignore"]
        E["Sync Engine (3-way Diff + Rename Heuristic + Safety Guard)"]
        Q["Persistent Queue (Upload/Download + Rate Limit)"]
        LDB["Local SQLite (pure-Go)"]
        CRED["Windows Credential Manager / DPAPI"]
        TRAY["System Tray UI & Notifications"]
        W --> E
        E <--> LDB
        E <--> Q
        Q <--> CRED
        TRAY <--> E
    end

    subgraph Server["Linux Server (clouddrive-server)"]
        API["REST API v1 (chi + Auth + Rate Limit)"]
        LOG["Structured Log (log/slog) + /healthz /readyz"]
        ST["BlobStore (Local FS, Atomic Rename, Streaming SHA-256)"]
        SWEEP["Background Sweeper (Orphan Chunks & Trash 30d)"]
        DB["Metadata DB (SQLite pure-Go + change_log)"]
        API --> ST
        API --> DB
        API --> LOG
        SWEEP --> ST
        SWEEP --> DB
    end

    Q <-->|"HTTPS / TLS + Monotonic Cursor + 4MB Chunks"| API
```

---

## 5. Spesifikasi Kebutuhan Fungsional

### 5.1 Server (`clouddrive-server`)

#### 1. Autentikasi, Token, & Keamanan
* **Password Hashing:** `argon2id` (atau `bcrypt` cost ≥ 12) untuk password user.
* **Token Lifecycle:** Login menghasilkan access token jangka pendek (mis. 1 jam) + refresh token yang dapat di-revoke.
* **API Key / Device Token:** Disimpan dalam format *hash* `SHA-256` di database dengan prefix identifikasi (mis. `cd_live_...`), mendukung pencabutan per perangkat (`client_id`).
* **TLS Wajib:** Dokumentasi dan default config mewajibkan HTTPS (via reverse proxy Caddy/Nginx atau TLS native).
* **Brute-Force Protection:** Rate limiting per IP/username pada endpoint login.
* **Path Sanitizer Lintas OS:** Menolak `../`, `..\`, null byte (`\x00`), path absolut, *symlink escape* (`filepath.EvalSymlinks` harus tetap di dalam root storage), dan nama terlarang Windows (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`).

#### 2. Indeks Metadata & Monotonic Change Log
* Tabel utama:
  * `files`: `file_id` (UUID), `rel_path` (normalized NFC), `rel_path_lower` (untuk deteksi case-collision), `size_bytes`, `sha256_hash`, `version` (INT), `updated_at`, `is_deleted`.
  * `change_log`: `seq` (BIGINT AUTOINCREMENT), `file_id`, `event_type` (`upsert` / `delete` / `rename`), `rel_path`, `version`, `sha256_hash`, `size_bytes`, `origin_client_id`, `created_at`.
  * `upload_sessions`: `upload_id`, `client_id`, `rel_path`, `expected_size`, `expected_sha256`, `base_version`, `chunk_size`, `idempotency_key`, `status`, `expires_at`.
* Endpoint `GET /api/v1/sync/manifest?cursor=<seq>&limit=<n>` mengembalikan perubahan berurutan sejak `seq` beserta `next_cursor` dan `has_more`.

#### 3. Chunked Upload Engine (Resumable & Atomic)
* `POST /api/v1/upload/init` (mendukung `Idempotency-Key` & *instant-dedup check* jika hash identik sudah ada di storage) → mengembalikan `upload_id`, `chunk_size`, atau status `already_exists`.
* `PUT /api/v1/upload/chunk/:upload_id?index=<n>` → menyimpan chunk sementara ke `<storage_root>/.chunks/<upload_id>/<index>.part`. Mendukung header opsional `X-Chunk-SHA256` agar chunk corrupt langsung ditolak dan di-retry satuan.
* `GET /api/v1/upload/status/:upload_id` → mengembalikan daftar index chunk yang sudah diterima (untuk resume setelah koneksi putus).
* `POST /api/v1/upload/complete` → menggabungkan chunk secara streaming sambil menghitung SHA-256 (`io.MultiWriter`), membandingkan dengan `expected_sha256`, memeriksa `base_version` (optimistic locking → HTTP `409 Conflict` jika versi server sudah berubah), lalu melakukan **atomic rename** ke path permanen dan menulis entry `change_log`.
* `DELETE /api/v1/upload/:upload_id` → membatalkan sesi dan membersihkan chunk sementara.

#### 4. Download, Streaming, Delete, & Recovery
* `GET /api/v1/files/download?file_id=...` mendukung HTTP `Range` (`206 Partial Content`) untuk resume download dan streaming.
* `DELETE /api/v1/files/:file_id` bersifat **soft delete** dengan retensi 30 hari di Trash.
* `POST /api/v1/files/:file_id/restore` memulihkan file dari Trash.
* `POST /api/v1/files/rename` melakukan pemindahan/rename atomik tanpa upload ulang.
* **Background Sweeper:** Membersihkan folder `.chunks/` yang melewati TTL (default 24 jam) dan menghapus permanen file Trash > 30 hari.
* **CLI Recovery:** Subcommand `clouddrive-server reindex` untuk membangun ulang metadata SQLite dari disk fisik jika DB rusak.

#### 5. Observability & Kontrak Error
* Endpoint `GET /healthz` (liveness) dan `GET /readyz` (cek koneksi DB & izin tulis storage).
* Logging terstruktur menggunakan `log/slog` (level `debug`/`info`/`warn`/`error`, format JSON untuk produksi).
* Graceful shutdown menangani `SIGINT`/`SIGTERM` dengan timeout drain request aktif.
* Semua error API menggunakan JSON envelope standar `{ "error": { "code", "message", "retryable" } }` (detail di [api-spec.md](file:///d:/DATA%20LABIB/clouddrive/docs/api-spec.md)).

---

### 5.2 Client Windows (`clouddrive-client`)

1. **Konfigurasi & Penyimpanan Kredensial:**
   * File `config.json` menyimpan URL server, `client_id`, folder sync lokal, interval polling, batas rate limit, dan threshold safety guard.
   * Token/API Key **tidak disimpan plaintext** di `config.json`; gunakan **Windows Credential Manager / DPAPI**.
2. **Watcher, Debounce, & Ignore Rules:**
   * `fsnotify` dengan **debounce 500–1500 ms** dan **pemeriksaan file lock** sebelum membaca file (mencegah upload file setengah tertulis dari Word/Excel/browser download).
   * `.syncignore` default menyaring: `node_modules/`, `.git/`, `vendor/`, `*.tmp`, `*.part`, `~$*`, `Thumbs.db`, `desktop.ini`.
3. **Engine Sinkronisasi Dua Arah (Sync Core):**
   * **Delta Polling** memakai `cursor` (`change_seq`), default setiap 30 detik (dengan backoff eksponensial saat offline).
   * **Echo Suppression:** Mengabaikan event `change_log` yang berasal dari `client_id` sendiri atau yang `sha256_hash`-nya sama dengan `last_synced_hash` lokal.
   * **3-Way Conflict Resolution:** Membandingkan `base_version`/`base_hash` terhadap state lokal dan server. Jika kedua sisi berubah, simpan salinan lokal sebagai `<nama>.conflict-<YYYYMMDD-HHMMSS>-<client_short>.<ext>` agar tidak ada data hilang.
   * **Case-Collision Policy:** Karena Linux *case-sensitive* dan Windows NTFS *case-insensitive*, client mendeteksi tabrakan `rel_path_lower` dan menandai file collision dengan peringatan tray alih-alih saling menimpa.
   * **Rename / Move Heuristic:** Mendeteksi kombinasi event `delete` + `create` berdekatan dengan ukuran & hash sama untuk memanggil endpoint `/files/rename` (menghemat bandwidth besar).
   * **Mass-Delete Safety Guard:** Jika terdeteksi penghapusan lokal > 20% total file atau > 100 file dalam satu siklus (mis. drive/folder kosong karena salah mount), sync otomatis **pause** dan meminta konfirmasi user di tray.
4. **Antrean Persisten, Resume, & Rate Limit:**
   * Upload/download queue tersimpan di SQLite lokal agar tetap aman setelah restart PC.
   * Batas konkurensi default (mis. 2 chunk paralel) dan opsi *bandwidth throttling* upload/download.
5. **System Tray & Notifikasi (v1.0):**
   * Indikator status: *Idle*, *Syncing (progress % & kecepatan)*, *Paused*, *Offline*, *Warning (Conflict / Collision / Safety Guard)*, *Error*.
   * Menu: *Open Sync Folder*, *Pause/Resume Sync*, *Force Rescan*, *View Recent Activity*, *Open Settings*, *Quit*.

---

## 6. Target Non-Fungsional (NFR) Terukur

| Metrik | Target v1.0 |
| :--- | :--- |
| **RAM Server (Idle)** | ≤ 64 MB |
| **RAM Server (Upload/Download Aktif)** | ≤ 256 MB (strict streaming, dilarang `io.ReadAll` pada blob file) |
| **Ukuran Chunk Default** | 4 MB (rentang konfigurasi: 2–10 MB) |
| **TTL Orphan Chunks** | 24 jam (dapat dikonfigurasi) |
| **Retensi Trash (Soft Delete)** | 30 hari |
| **Ukuran File Maksimal** | ≥ 10 GB per file (selama ruang disk & kuota mencukupi) |
| **Recovery Time DB Rusak** | Reindex penuh ≤ 5 menit per 50.000 file metadata (target indikatif) |
| **Build Output** | Static binary `CGO_ENABLED=0` Linux AMD64 & Windows AMD64 |

---

## 7. Siklus Pengembangan (Development Cycle: M0–M4)

```mermaid
flowchart LR
    M0["M0: Foundation & Spec\n(PRD v2.0, API Spec, Schema, Sanitizer)"]
    M1["M1: Server Core MVP\n(Auth, Chunked Upload, Cursor, Healthz)"]
    M2["M2: Client Sync Core\n(CLI, SQLite, Watcher, 3-Way Conflict)"]
    M3["M3: Hardening & v1.0 GA\n(System Tray, DPAPI, Safety Guard, CI/CD)"]
    M4["M4: Post-v1.0\n(WebDAV Hook, Wails UI, MySQL, S3/WinFsp)"]
    M0 --> M1 --> M2 --> M3 --> M4
```

| Fase | Ruang Lingkup | Exit Criteria (Definition of Done) |
| :--- | :--- | :--- |
| **M0 — Foundation** | Finalisasi `PRD.md` v2.0, `docs/api-spec.md`, skema migrasi SQLite (`embed`), standar error JSON, dan package `pathsanitize` lintas OS. | Spesifikasi API disetujui; unit test path sanitizer (traversal, symlink, reserved names Windows, Unicode NFC) lulus 100%. |
| **M1 — Server MVP** | Auth + API key hash, rate limit, `upload/init`, `chunk`, `status`, `complete` (streaming SHA-256 + atomic rename), `cursor` manifest, `Range` download, soft delete/restore, sweeper, `/healthz`, `/readyz`, `reindex`. | Build `CGO_ENABLED=0` Linux sukses; test upload 500 MB + putus koneksi + resume + kill-test lolos tanpa korup atau OOM. |
| **M2 — Client Core (CLI)** | Local SQLite state, `fsnotify` + debounce + lock check + `.syncignore`, antrean persisten, echo suppression, 3-way conflict, case-collision check, rename heuristic. | Uji E2E 2 client Windows ↔ 1 server lulus: offline/reconnect, edit paralel (conflict), rename folder besar, ignore `node_modules`. |
| **M3 — Hardening & v1.0 GA** | System tray Windows, Credential Manager/DPAPI, mass-delete safety guard, `log/slog`, CI/CD GitHub Actions (cross-compile + SHA-256 checksum release), panduan deploy VPS & cPanel bersyarat. | Soak test 24 jam tanpa memory leak; metrik NFR RAM terpenuhi; seluruh skenario Test Matrix hijau. |
| **M4 — Post-v1.0** | WebDAV custom `FileSystem` dengan metadata hook (anti split-brain), Wails UI modern, adapter MySQL/MariaDB, `BlobStore` S3/R2, dan riset Virtual Drive (`WinFsp` / `cfapi.dll`). | Rilis modular tanpa memutus kompatibilitas API v1. |

---

## 8. Strategi Pengujian (Test Matrix)

* **Unit Tests (`go test ./...`):**
  * Path sanitizer (`../`, `..\`, null byte, symlink escape, `CON`/`NUL`, Unicode NFC/NFD).
  * `.syncignore` matcher dan Windows case-collision detector.
  * Diff engine & 3-way conflict decision table.
* **Integration Tests:**
  * Upload multi-chunk dengan koneksi putus di tengah, retry chunk corrupt (`X-Chunk-SHA256`), `Idempotency-Key`, dan `409 Conflict` pada `base_version` usang.
  * Orphan chunk sweeper menghapus direktori lewat TTL tanpa menyentuh sesi aktif.
  * Download `Range` (`206`) & graceful shutdown saat transfer aktif.
* **End-to-End (E2E) Sync Tests:**
  * Dua client Windows ke satu server: propagasi create/update/delete, echo suppression (tidak ada ping-pong download), konflik paralel, rename folder besar, dan blokir mass-delete oleh safety guard.
* **Performance & Resilience Tests:**
  * Upload file 500 MB–1 GB sambil memantau peak heap RAM server (`pprof` / `runtime.MemStats`).
  * Simulasi DB corrupt → `clouddrive-server reindex` memulihkan indeks.

---

## 9. Risk Register & Mitigasi

| Risiko | Probabilitas | Dampak | Mitigasi |
| :--- | :--- | :--- | :--- |
| Akun shared hosting di-suspend karena ToS *"unlimited disk"* | Sedang–Tinggi | Tinggi | Rekomendasikan VPS/Docker sebagai Tier 1; sediakan abstraksi `BlobStore` ke R2/B2. |
| Kehilangan data akibat delete massal tak sengaja | Rendah | Kritis | Mass-delete safety guard di client + soft delete 30 hari di server. |
| Infinite sync loop / konflik palsu | Sedang | Tinggi | `origin_client_id`, `last_synced_hash`, `change_seq` cursor, dan 3-way `base_version`. |
| Disk server penuh oleh upload gagal | Sedang | Tinggi | TTL orphan `.chunks/` 24 jam + kuota temp upload + sweeper periodik. |
| Tabrakan nama file case-sensitive (Linux) vs case-insensitive (Windows) | Sedang | Sedang | Normalisasi NFC + indeks `rel_path_lower` + penandaan collision aman tanpa overwrite. |

---

## 10. Struktur Monorepo Target

```text
clouddrive/
├── server/
│   ├── cmd/server/main.go        # Entrypoint server & subcommand (serve, reindex)
│   ├── internal/
│   │   ├── api/                  # REST API v1 handlers, middleware, auth, rate limit
│   │   ├── storage/              # BlobStore interface, local FS, chunk assembler, sweeper
│   │   ├── pathsanitize/         # Cross-OS path validation & symlink guard
│   │   ├── db/                   # Repository interface, SQLite pure-Go, embedded migrations
│   │   └── webdav/               # [M4] WebDAV wrapper dengan metadata hook
│   ├── config.example.yaml
│   └── go.mod
├── client/
│   ├── cmd/client/main.go        # Entrypoint Windows daemon / system tray
│   ├── internal/
│   │   ├── watcher/              # fsnotify, debounce, lock check, .syncignore
│   │   ├── syncer/               # 3-way diff, queue, conflict, rename heuristic, safety guard
│   │   ├── uploader/             # Chunked HTTP uploader & streaming SHA-256
│   │   ├── credentials/          # Windows Credential Manager / DPAPI wrapper
│   │   ├── api/                  # HTTP client ke server REST API v1
│   │   └── db/                   # Local SQLite state (pure-Go)
│   ├── configs/
│   │   └── default.syncignore
│   └── go.mod
├── docs/
│   └── api-spec.md               # Kontrak REST API v1 (baseline M0)
├── .github/workflows/            # CI/CD test, cross-compile, release checksum (M3)
└── PRD.md
```

```