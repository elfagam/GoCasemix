# Master PRD Blueprint — Casemix Data Hub & Live Web Dashboard (iDRG Q1 2027)

- **Instansi:** RSUD Prof. dr. H. Aloei Saboe (RSAS)
- **Target Go-Live:** Kuartal I (Q1) 2027 (Fase 0 + Gelombang 1–3)
- **Status Dokumen:** **READY FOR APPROVAL — Revised per Critic Review (C1–C6 Resolved)**
- **Arsitek Sistem:** Daan Soedirman (System Architect — Divisi 1)
- **Dokumen Terkait (Suite Blueprint):**
  1. [index.md](./index.md) — Master PRD Blueprint, Arsitektur, Keamanan, Worker & DAG Eksekusi
  2. [erd_postgres.md](./erd_postgres.md) — Skema Database PostgreSQL, Indeks & Materialized Views
  3. [api_contracts.md](./api_contracts.md) — Kontrak API Eksternal (SIMRS, E-Klaim, V-Klaim) & REST API Internal
  4. [metrics_d01_d14.md](./metrics_d01_d14.md) — Rumus Matematis Eksak `D01`–`D14`, Unit Test Vectors & Narasi Otomatis
- **Referensi Sumber:**
  - [casemix_rsas_guide.md](../../../semua_file_md_casemix_rsas/casemix_rsas_guide.md)
  - [rencana_pengembangan_casemix_idrg_2027.md](../../../semua_file_md_casemix_rsas/rencana_pengembangan_casemix_idrg_2027.md)

---

## 1. Ringkasan Eksekutif & Batasan Ruang Lingkup

### 1.1 Tujuan Sistem
Membangun **Casemix Data Hub & Live Web Dashboard** (Opsi B — *Full Live Web Dashboard* tanpa ketergantungan generator Excel) sebagai pusat analitik dan operasional Unit Casemix / Instalasi Penjaminan RSAS untuk:
1. Memantau kinerja klaim JKN *real-time/near-real-time* (`D01`–`D14`) melintasi 3 sumber data: **SIMRS Khanza (Read-Only)**, **E-Klaim Kemenkes (AES-256)**, dan **V-Klaim BPJS Kesehatan**.
2. Mendukung persiapan transisi **INA-CBG menuju iDRG 2027** (koding paralel `FRM-006`/`REG-004`, simulasi tarif `D06`, deteksi *severity drop* `D07`).
3. Menurunkan klaim *pending*, mencegah klaim kedaluwarsa (> 180 hari), mempercepat respons *query* DPJP (≤ 48 jam) & Resume Medis (≤ 24 jam), serta mengendalikan *Cost Gap* per SMF.
4. Menyediakan alur **Rekonsiliasi & Piutang Klaim (`D10` / `REG-015`)** yang auditable antara Unit Casemix dan Bagian Keuangan dengan pemisahan wewenang (*segregation of duties*).

### 1.2 Batasan Ruang Lingkup (In-Scope vs Out-of-Scope)

| Kategori | Cakupan | Keterangan |
| :--- | :--- | :--- |
| **IN-SCOPE (Rilis Q1 2027)** | Modul penuh **Casemix iDRG (`D01`–`D14`)** pada 6 Tab Web + CRUD Operasional (`Pending`, `Dispute`, `Query DPJP`, `Audit Koding`, `Koding Paralel iDRG`, `Rekonsiliasi Piutang`, `Temuan Audit D13`, `Produktivitas Koder D14`) + Cetak PDF + Export CSV Keuangan/SPI + Narasi Otomatis "Jawaban Singkat". | Mencakup ringkasan temuan audit & sinyal awal potensi kecurangan pada **`D13` (`audit_findings`)**. |
| **OUT-OF-SCOPE (Pasca-Q1 2027)** | Modul penuh **Pencegahan Kecurangan (Anti-Fraud) JKN (`DSH-001`–`DSH-006`)**: *Whistleblowing System* (WBS), Investigasi, Penetapan Sanksi, Pengaduan, Temuan Eksternal, dan Pengembalian Dana (`FRD-REG-004`, `FRD-FRM-007`, `FRD-TPL-004`). | Tetap berjalan pada paket Excel/HTML offline (`Dashboard_Fraud_JKN_RS.xlsx` & `.html`) sesuai `casemix_rsas_guide.md`. Evaluasi integrasi dilakukan pasca-Q1 2027. |

---

## 2. Sepuluh Keputusan Arsitektur & Aturan Bisnis Terkunci

Seluruh keputusan berikut bersifat **mengikat (RFC 2119: MUST)** untuk seluruh fase implementasi:

| No | Domain | Keputusan Final | Invarian / Alasan Teknis |
| :--- | :--- | :--- | :--- |
| **1** | **Database Utama** | **PostgreSQL 16+** | Semua kolom moneter WAJIB `BIGINT` (rupiah utuh, `1 = Rp 1`). **DILARANG** `FLOAT`, `DOUBLE PRECISION`, atau `REAL` untuk nilai rupiah/tarif/biaya/piutang. Rasio/persentase menggunakan `NUMERIC(10,4)`. |
| **2** | **Agregasi & Caching** | **PostgreSQL Materialized Views (`CONCURRENTLY`) + Summary Tables** | Tanpa Redis untuk menekan kompleksitas operasional RS. Setiap MV wajib memiliki `UNIQUE INDEX` agar `REFRESH MATERIALIZED VIEW CONCURRENTLY` tidak memblokir pembacaan dashboard. |
| **3** | **Integrasi SIMRS Khanza (Worker A)** | **Pluggable Adapter (`SIMRSProvider`)** | Kontrak utama: HTTP API `GET /api/v1/casemix/episodes`. Mendukung adapter *direct read-only* MySQL *read-replica* Khanza dan Mock Adapter untuk dev/CI. Dilarang menyentuh DB produksi Khanza. |
| **4** | **Zero PII vs Readmisi ≤ 30 Hari** | **Kalkulasi Readmisi di Sumber (SIMRS/Replica)** | `casemix_hub` hanya menerima `is_readmisi_30_hari` (`BOOLEAN`) dan `hari_sejak_pulang_terakhir` (`SMALLINT`, nullable). **Nol** No. RM, NIK, No. Kartu BPJS, Nama Pasien, dan Alamat di DB, log, API, maupun ekspor `casemix_hub`. |
| **5** | **E-Klaim, V-Klaim & iDRG** | **Client Kriptografi Asli + Mock/Simulator + Feature Flag `ENABLE_IDRG`** | Worker B: AES-256-CBC + HMAC-SHA256. Worker C: AES-256-CBC + LZ-String. `ENABLE_IDRG=false` mengaktifkan *graceful fallback* pada `D06` & `D07` saat kolom iDRG `NULL`. |
| **6** | **Rumus Eksak `D01`–`D14`** | **Spesifikasi Matematis Formal (`metrics_d01_d14.md`)** | Seluruh rumus pembilang/penyebut, *division-by-zero*, dan *unit test vectors* dikunci sebagai acuan `go test` backend. |
| **7** | **Ambang `D04` & Standar Hari** | **Konfigurabel via `system_settings` + `public_holidays`** | Default `D04`: Hijau `0–30`, Kuning `31–60`, Oranye `61–120`, Merah `121–180`, Kedaluwarsa `>180` hari (**hari kalender**). SLA internal & telaah DPJP menggunakan **hari kerja** (memperhitungkan `public_holidays`). |
| **8** | **Frontend Stack** | **Vue 3 + TypeScript + Vite + Tailwind CSS + Apache ECharts** | Mendukung cetak PDF bersih via `@media print`, *cross-filtering* antar grafik, dan mesin narasi otomatis "Jawaban Singkat" deterministik per tab. |
| **9** | **Autentikasi & RBAC** | **Standalone Auth di `casemix_hub`** | Argon2id (fallback bcrypt) + HttpOnly Cookie JWT Access Token (15m) + Rotating Refresh Token (7d) + RBAC 7 peran + isolasi SMF + pemisahan wewenang Casemix vs Keuangan + `audit_logs` immutable. |
| **10** | **Struktur Repo & Deployment** | **Monorepo + Docker Compose + Single-Binary Option** | Struktur `backend/`, `frontend/`, `docs/`, `deploy/`. Docker Compose menjalankan PostgreSQL + Go API/Workers + Nginx/Vue; mendukung kompilasi *single-binary* (`go:embed` dist Vue) untuk instalasi ringan di server internal RS. |

---

## 3. Topologi Sistem & Struktur Monorepo

### 3.1 Topologi Arsitektur Sistem

```mermaid
flowchart LR
    subgraph RS_LAN["Jaringan Internal RSAS (IP Whitelisted)"]
        KHANZA_REP[("SIMRS Khanza\nMySQL Read-Replica")]
        KHANZA_API["API SIMRS Read-Only\n/api/v1/casemix/episodes"]
        EKLAIM["Server E-Klaim Lokal\nAES-256-CBC + HMAC-SHA256"]
        KHANZA_REP --> KHANZA_API
    end

    subgraph EXT["Jaringan Eksternal"]
        VKLAIM["API V-Klaim BPJS\nAES-256 + LZ-String"]
    end

    subgraph HUB["Casemix Data Hub (Docker Compose / Single Binary)"]
        WA["Worker A\nSIMRSProvider\n(HTTP / MySQL-RO / Mock)"]
        WB["Worker B\nEKlaimProvider\n(Crypto / Mock)"]
        WC["Worker C\nVKlaimProvider\n(Crypto+LZ / Mock)"]
        PG[("PostgreSQL 16+\ncasemix_hub\n+ Materialized Views")]
        API["Go REST API\nAuth + RBAC + Metrics Engine\n+ Export CSV"]
        WEB["Nginx / Vue 3 SPA\nTailwind + ECharts + Print PDF"]

        KHANZA_API --> WA
        KHANZA_REP -.->|"Opsional Direct RO"| WA
        EKLAIM --> WB
        VKLAIM --> WC

        WA -->|"Upsert by no_sep\n(Zero PII)"| PG
        WB -->|"Upsert INA-CBG/iDRG"| PG
        WC -->|"Upsert Status/Disetujui\n(Strip PII in-memory)"| PG
        PG -->|"REFRESH MV CONCURRENTLY"| PG
        PG <--> API
        API <--> WEB
    end

    USERS["Pengguna Internal RSAS\n(Direksi, Casemix, SMF, Koder, Keuangan, IT)"] <--> WEB
```

### 3.2 Struktur Direktori Monorepo

```text
/Users/elfagam/gocasemix/
├── backend/
│   ├── cmd/
│   │   ├── server/main.go          # HTTP API + Embedded Workers + Opsional Static SPA
│   │   └── migrate/main.go         # CLI migrasi database & seed awal
│   ├── internal/
│   │   ├── config/                 # Env loader & Feature Flag (ENABLE_IDRG)
│   │   ├── domain/                 # Entitas inti, error domain, tipe moneter (int64 IDR)
│   │   ├── repository/postgres/    # Query SQL (pgx/v5), migrasi, MV refresh
│   │   ├── auth/                   # Argon2id, JWT HttpOnly, Refresh rotation, RBAC, SMF guard
│   │   ├── calendar/               # Kalkulator Hari Kalender vs Hari Kerja + public_holidays
│   │   ├── metrics/                # Rumus eksak D01–D14 + Narasi Jawaban Singkat + Unit Tests
│   │   ├── worker/
│   │   │   ├── scheduler.go        # Scheduler 3 worker independen + backoff + circuit breaker
│   │   │   ├── simrs/              # SIMRSProvider: http_adapter.go, mysql_ro_adapter.go, mock_adapter.go
│   │   │   ├── eklaim/             # EKlaimProvider: crypto.go, client.go, mock_adapter.go
│   │   │   └── vklaim/             # VKlaimProvider: crypto_lz.go, client.go, mock_adapter.go
│   │   ├── service/                # Business logic (reconciliation state machine, pendings, dll.)
│   │   └── http/
│   │       ├── middleware/         # Auth, RBAC, CSRF, AuditTrail, ZeroPII Response Guard
│   │       └── handler/            # Handler /api/v1/* & CSV Export
│   ├── migrations/                 # File SQL migrasi bernomor (0001_init.up.sql, dst.)
│   ├── go.mod
│   └── Dockerfile
├── frontend/
│   ├── src/
│   │   ├── api/                    # Typed HTTP client (axios/fetch) + interceptor refresh token
│   │   ├── stores/                 # Pinia stores (auth, filters, settings, dashboard)
│   │   ├── components/
│   │   │   ├── charts/             # Wrapper Apache ECharts responsif & print-friendly
│   │   │   ├── common/             # FilterBar, NarrativeBox ("Jawaban Singkat"), WatchlistBadge
│   │   │   └── forms/              # Form Pending, Dispute, Query DPJP, Paralel iDRG, Rekonsiliasi
│   │   ├── views/
│   │   │   ├── LoginView.vue
│   │   │   ├── tabs/               # 6 Tab: Ringkasan, PendingUmur, KodingIDRG, Dokumentasi, BiayaPiutang, AuditSDM
│   │   │   └── admin/              # Users/RBAC, Settings/Holidays, WorkerMonitor, AuditLogs
│   │   ├── styles/print.css        # Aturan @media print untuk PDF Direksi
│   │   └── router/index.ts
│   ├── package.json
│   └── Dockerfile
├── deploy/
│   ├── docker-compose.yml          # PostgreSQL 16 + Go Backend + Nginx Frontend
│   ├── nginx.conf                  # Reverse proxy /api/v1 -> backend, static SPA, security headers
│   └── .env.example                # Template environment variables (tanpa secret asli)
├── docs/                           # Dokumentasi operasional & API
└── .claude/plans/casemix-idrg-2027/
    ├── index.md
    ├── erd_postgres.md
    ├── api_contracts.md
    └── metrics_d01_d14.md
```

---

## 4. Arsitektur Keamanan, Privasi (Zero PII) & Tata Kelola

### 4.1 Invarian Zero PII (`CKL-026`)
1. **Kolom Terlarang Absolut:** `casemix_hub` DILARANG menyimpan, menerima (di DB), mencatat ke log, menampilkan di UI, atau mengekspor ke CSV/PDF atribut berikut:
   - `nama_pasien`, `nik`, `no_ktp`, `no_rkm_medis` (No. RM), `no_kartu` (No. Kartu BPJS), `alamat_pasien`, `tgl_lahir`, `no_telp`.
2. **Pengenal yang Diizinkan:** Hanya `no_sep`, `kode_dpjp` (kode anonim/internal dokter, bukan nama lengkap jika kebijakan RS mensyaratkan anonimitas, atau kode + gelar SMF sesuai `LIST`), `kode_koder`, `smf_code`, `unit_asal`.
3. **Pembuangan PII di Ingestion (Worker C V-Klaim):** Respons V-Klaim BPJS mengandung objek `peserta` (`nama`, `noKartu`, `noMR`). Struct deserialisasi Golang di Worker C **tidak mendefinisikan** field PII tersebut (diabaikan oleh `encoding/json`) dan raw payload V-Klaim **DILARANG** ditulis ke `sync_logs` atau stdout.
4. **Readmisi ≤ 30 Hari Tanpa PII:** Dihitung pada sisi SIMRS Khanza / SQL *read-replica* menggunakan `no_rkm_medis` internal Khanza, lalu hanya mengirimkan boolean `is_readmisi_30_hari` dan integer `hari_sejak_pulang_terakhir` ke `casemix_hub`.
5. **Validasi Pengaman Lapis Kedua:** Middleware pengujian & CI test memeriksa bahwa seluruh struct respons HTTP dan ekspor CSV tidak memiliki tag JSON terlarang (`nik`, `no_rm`, `no_rkm_medis`, `nama_pasien`, `no_kartu`, `alamat`).

### 4.2 Autentikasi Standalone
- **Password Hashing:** `Argon2id` (`time=3, memory=64MB, threads=4, keyLen=32`).
- **Session Token:**
  - `access_token`: JWT (`HS256`/`EdDSA`), TTL **15 menit**, disimpan pada cookie `HttpOnly; Secure; SameSite=Lax; Path=/api`.
  - `refresh_token`: Random 256-bit opaque token (hash SHA-256 disimpan di `user_refresh_tokens`), TTL **7 hari**, dengan **Refresh Token Rotation** & *reuse detection* (jika token lama dipakai ulang, seluruh sesi keluarga token dicabut).
- **Proteksi CSRF:** Double-submit cookie (`X-CSRF-Token` header untuk semua request `POST/PUT/PATCH/DELETE`).
- **Manajemen Akun (`FRM-024` & `REG-024`):** Akun pribadi per pengguna, dilarang akun bersama. Mendukung kolom `last_access_review_at` untuk audit akses triwulanan.

### 4.3 Matriks RBAC (7 Peran)

| Fitur / Modul | `ADMIN_IT` | `DIREKSI` | `KEPALA_PENJAMINAN` | `KETUA_SMF` | `KODER` | `VERIFIKATOR` | `KEUANGAN` |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| Dashboard `D01`–`D02` (Ringkasan) | Read | Read | Read | Read *(SMF sendiri)* | Read | Read | Read |
| Dashboard `D03`–`D04` (Pending & Umur) | Read | Read | Read | Read *(SMF sendiri)* | Read | Read | Read |
| Dashboard `D05`–`D07` (Koding & iDRG) | Read | Read | Read | Read *(SMF sendiri)* | Read | Read | - |
| Dashboard `D08`, `D12` (Dokumentasi & Query) | Read | Read | Read | Read *(SMF sendiri)* | Read | Read | - |
| Dashboard `D09`, `D11` (Cost Gap & LOS) | Read | Read | Read | Read *(SMF sendiri)* | Read | Read | Read |
| Dashboard `D10` (Rekonsiliasi & Piutang) | Read | Read | Read | - | - | Read | Read |
| Dashboard `D13`–`D14` (Audit & SDM Koder) | Read | Read | Read | - | Read *(D14 sendiri)* | Read | - |
| CRUD Pending, Dispute, Query DPJP | - | - | Write | - | Write | Write | - |
| CRUD Koding Paralel iDRG (`FRM-006`) | - | - | Write | - | Write | Write | - |
| CRUD Audit Koding (`D05`) & Temuan (`D13`) | - | - | Write | - | - | Write | - |
| CRUD Produktivitas Koder (`D14`) | - | - | Write | - | - | Write | - |
| Rekonsiliasi: Input Pengajuan & BA (`DRAFT`) | - | - | Write | - | - | Write | - |
| Rekonsiliasi: Input Bayar & `VERIFIED_KEU` | - | - | - | - | - | - | **Write** |
| Rekonsiliasi: Finalisasi `APPROVED_CMX` | - | - | **Approve** | - | - | - | - |
| Export CSV Keuangan / SPI | - | Read | Read | - | - | - | Read |
| Pengaturan (`SETTING`, `LIST`, Libur) | Write | - | Write | - | - | - | - |
| Manajemen User, RBAC & Trigger Worker | **Write** | - | Read (`REG-024`) | - | - | - | - |
| Lihat `audit_logs` | Read | Read | Read | - | - | - | - |

### 4.4 Isolasi Data SMF (Row-Level Enforcement)
- Pengguna dengan peran `KETUA_SMF` WAJIB memiliki `smf_code` non-null pada tabel `users`.
- Pada lapisan middleware/service backend (bukan hanya frontend), setiap query dashboard dan daftar klaim bagi `KETUA_SMF` secara otomatis menimpa parameter filter `smf_code = authUser.SMFCode`. Upaya mengirim query parameter `?smf_code=LAIN` diabaikan atau ditolak dengan `403 Forbidden`.

### 4.5 Workflow Rekonsiliasi & Pemisahan Wewenang (`D10` / `REG-015`)
Alur status bulanan per periode `(tahun, bulan_pelayanan)` bersifat *state machine* ketat:
1. **`DRAFT`:** Dibuat dan diisi oleh **Casemix (`KEPALA_PENJAMINAN` / `VERIFIKATOR`)** untuk `nilai_diajukan`, `nilai_disetujui_ba`, `tgl_kirim`, `tgl_ba`.
   - **Validasi Wajib:** Jika `nilai_diajukan - nilai_disetujui_ba != 0`, field `penjelasan_selisih` WAJIB terisi minimal 10 karakter sebelum dapat diajukan ke `VERIFIED_KEU` atau disetujui.
2. **`VERIFIED_KEU`:** Hanya **Bagian Keuangan (`KEUANGAN`)** yang dapat mengisi `nilai_dibayar` & `tgl_bayar` serta mengubah status `DRAFT -> VERIFIED_KEU`. Keuangan dilarang mengubah `nilai_diajukan` atau `nilai_disetujui_ba`.
3. **`APPROVED_CMX` (Closed):** Hanya **`KEPALA_PENJAMINAN`** yang dapat melakukan *closing* akhir `VERIFIED_KEU -> APPROVED_CMX`. Setelah `APPROVED_CMX`, baris terkunci (*read-only*). Pembukaan kembali (`reopen` ke `DRAFT`) hanya bisa dilakukan oleh `KEPALA_PENJAMINAN` dengan wajib mencatat `alasan_reopen` ke `audit_logs`.

---

## 5. Strategi Sinkronisasi 3 Worker Independen

Ketiga *background worker* berjalan pada goroutine/scheduler terpisah dengan *context* dan *error domain* independen:

| Atribut | Worker A (SIMRS Khanza) | Worker B (E-Klaim Lokal) | Worker C (V-Klaim BPJS) |
| :--- | :--- | :--- | :--- |
| **Interval Default** | Tiap 15 menit (incremental) + Full reconcile harian 02:00 WITA | Tiap 30 menit (untuk SEP aktif/baru dari Worker A) | Tiap 60 menit (atau 2x sehari sesuai kuota BPJS) |
| **Watermark** | `updated_since` (`TIMESTAMPTZ`) pada `sync_checkpoints` | Daftar `no_sep` dengan `eklaim_synced_at IS NULL` atau `simrs_updated_at > eklaim_synced_at` | Rentang `tgl_pulang` (`DATE`) + jenis rawat pada `sync_checkpoints` |
| **Idempotency** | `INSERT ... ON CONFLICT (no_sep) DO UPDATE` hanya pada kolom domain SIMRS | `UPDATE claims SET ... WHERE no_sep = $1` hanya pada kolom domain E-Klaim/iDRG | `UPDATE claims SET status_klaim = ..., nilai_disetujui = ... WHERE no_sep = $1` hanya pada kolom domain V-Klaim |
| **Rate Limit** | Token bucket: 10 req/detik (halaman 500 baris) | Token bucket: 5 req/detik (menjaga CPU server E-Klaim lokal) | Token bucket: 2 req/detik (menghormati kuota API BPJS) |
| **Retry Policy** | Exponential backoff: 2s, 4s, 8s, 16s, 32s (+ jitter ±20%), max 5x | Sama; error dekripsi / key salah langsung *fail-fast* (tanpa retry) | Sama; HTTP 429 menghormati `Retry-After`; circuit breaker buka setelah 5 kegagalan beruntun (cooldown 10 menit) |
| **Refresh MV** | Memicu debounced `REFRESH MATERIALIZED VIEW CONCURRENTLY` (min jeda 60 detik) | Sama | Sama |

**Kepemilikan Kolom (*Column Ownership*):**
Agar 3 worker tidak saling menimpa data, setiap worker hanya berhak memperbarui subset kolom miliknya pada tabel `claims`:
- **Worker A:** `tgl_pulang`, `jenis_rawat`, `smf_code`, `kelas_rawat`, `kode_dpjp`, `biaya_riil_rs`, `los_hari`, `is_resume_24_jam`, `resume_signed_at`, `is_readmisi_30_hari`, `hari_sejak_pulang_terakhir`, `simrs_updated_at`.
- **Worker B:** `kode_koder`, `kelompok_kasus`, `ina_cbg_code`, `severity_inacbg`, `tarif_inacbg`, `tgl_kirim_klaim`, *(dan jika `ENABLE_IDRG=true` & tersedia)* `idrg_code`, `severity_idrg`, `tarif_idrg_simulasi`. Worker B juga mempromosikan `status_klaim` dari `'BELUM_KIRIM'` → `'TERKIRIM'` **hanya** ketika `tgl_kirim_klaim IS NOT NULL AND status_klaim = 'BELUM_KIRIM'` (dilarang menimpa status hasil Worker C seperti `LAYAK`, `PENDING`, `DISPUTE`, atau `TIDAK_LAYAK`).
- **Worker C:** `status_klaim`, `nilai_disetujui`, `tgl_verifikasi_bpjs`, `vklaim_synced_at`.

---

## 6. Phased Execution DAG & Master Checklist

Implementasi mengikuti 4 fase berurutan sesuai peta jalan Q1 2027. Tidak ada fase berikutnya yang boleh dimulai sebelum **Verification Gate** fase sebelumnya lulus 100%.

```mermaid
flowchart TD
    P0["Phase 0: Fondasi, Repo, Schema DB & Adapter Kontrak"]
    P1["Phase 1 (Gelombang 1): 3 Workers, Auth/RBAC, MV & Dashboard D01, D02, D09, D11, D12"]
    P2["Phase 2 (Gelombang 2): CRUD Operasional, Paralel iDRG & Dashboard D03–D08 + Watchlist"]
    P3["Phase 3 (Gelombang 3): Rekonsiliasi D10, Audit D13, SDM D14, Print PDF, CSV, Narasi & Hardening"]

    P0 --> P1 --> P2 --> P3
```

### Phase 0: Fondasi, Struktur Monorepo, Skema PostgreSQL & Kontrak Adapter
**Target Files:**
- `deploy/docker-compose.yml`, `deploy/nginx.conf`, `deploy/.env.example`
- `backend/go.mod`, `backend/cmd/server/main.go`, `backend/cmd/migrate/main.go`
- `backend/internal/config/config.go`, `backend/internal/calendar/business_days.go`
- `backend/migrations/0001_init_core.up.sql`, `0002_operational_tables.up.sql`, `0003_materialized_views.up.sql`, `0004_seed_defaults.up.sql`
- `frontend/package.json`, `frontend/vite.config.ts`, `frontend/tsconfig.json`, `frontend/tailwind.config.js`

**Checklist:**
- [x] Inisialisasi monorepo (`backend/`, `frontend/`, `deploy/`, `docs/`) & Docker Compose (PostgreSQL 16 + Go + Nginx).
- [x] Implementasi migrasi SQL lengkap sesuai `erd_postgres.md` (termasuk semua constraint `BIGINT`, indeks `UNIQUE(no_sep)`, dan seed `system_settings` + `roles`).
- [x] Implementasi package `internal/calendar` (Hari Kalender vs Hari Kerja + `public_holidays`) beserta *unit test*.
- [x] Definisikan Go interfaces `SIMRSProvider`, `EKlaimProvider`, `VKlaimProvider` beserta Mock Adapters realistis untuk dev/CI.

**Verification Gate Phase 0:**
- `docker compose up -d postgres` + migrasi up/down bersih tanpa error.
- `go test ./internal/calendar/...` lulus 100%.
- Verifikasi skema DB: nol kolom bertipe `FLOAT`/`DOUBLE`/`REAL`, nol kolom PII terlarang.

---

### Phase 1 (Gelombang 1): 3 Workers, Auth/RBAC & Dashboard Data Hulu (`D01`, `D02`, `D09`, `D11`, `D12`)
**Target Files:**
- `backend/internal/auth/{password.go,jwt.go,middleware.go,rbac.go}`
- `backend/internal/worker/{scheduler.go,simrs/*,eklaim/*,vklaim/*}`
- `backend/internal/metrics/{d01_d02.go,d09_d11.go,d12.go,metrics_test.go}`
- `backend/internal/http/handler/{auth.go,users.go,settings.go,sync.go,dashboard_w1.go}`
- `frontend/src/{api/*,stores/*,views/LoginView.vue,views/admin/*,views/tabs/RingkasanTab.vue,views/tabs/BiayaPiutangTab.vue,views/tabs/DokumentasiTab.vue}`

**Checklist:**
- [ ] Implementasi Standalone Auth (Argon2id, HttpOnly Cookie JWT, Refresh Rotation, CSRF) & RBAC 7 peran + Isolasi SMF.
- [ ] Implementasi **Worker A** (`HTTP` + `MySQL-RO` + `Mock`), **Worker B** (`AES-256-CBC + HMAC-SHA256` + `Mock`), dan **Worker C** (`AES-256 + LZ-String` + `Mock` + strip PII in-memory).
- [ ] Implementasi *debounced* `REFRESH MATERIALIZED VIEW CONCURRENTLY` dan endpoint monitoring `/api/v1/sync/status`.
- [ ] Implementasi API & *unit test* rumus `D01`, `D02`, `D09`, `D11`, `D12` sesuai *test vectors* `metrics_d01_d14.md`.
- [ ] Implementasi Frontend Vue 3 + ECharts: Login, Manajemen User/RBAC, Pengaturan (`SETTING`/`LIST`/`public_holidays`), Worker Monitor, Tab Ringkasan (`D01`, `D02`), Biaya & Piutang Bagian 1 (`D09`, `D11`), Dokumentasi Bagian 1 (`D12`).

**Verification Gate Phase 1:**
- `go test ./...` lulus termasuk uji kriptografi E-Klaim/V-Klaim, isolasi SMF, dan *test vectors* `D01`, `D02`, `D09`, `D11`, `D12`.
- Uji integrasi 3 worker menggunakan Mock Adapter menghasilkan data di PostgreSQL dan refresh MV `CONCURRENTLY` sukses.
- `npm run build` frontend lulus tanpa error TypeScript.

---

### Phase 2 (Gelombang 2): Operasional Casemix, Koding Paralel iDRG & Dashboard `D03`–`D08` + Watchlist
**Target Files:**
- `backend/internal/service/{pending.go,dispute.go,dpjp_query.go,coding_audit.go,idrg_parallel.go,watchlist.go}`
- `backend/internal/metrics/{d03_d04.go,d05_d07.go,d08.go,metrics_w2_test.go}`
- `backend/internal/http/handler/{operational.go,dashboard_w2.go}`
- `frontend/src/components/forms/{PendingForm.vue,DisputeForm.vue,QueryDPJPForm.vue,IDRGParallelForm.vue}`
- `frontend/src/views/tabs/{PendingUmurTab.vue,KodingIDRGTab.vue,DokumentasiTab.vue}`

**Checklist:**
- [ ] Implementasi CRUD API `claim_pendings`, `claim_disputes`, `dpjp_queries`, `coding_audits`, `idrg_parallel_cases` dengan *auto-lookup* via `no_sep` dan pencatatan `audit_logs`.
- [ ] Implementasi kalkulator otomatis: tenggat pending (3 hari kerja Admin/Koding, 5 hari kerja Medis selaras telaah DPJP 2 hari kerja `FRM-016`), umur klaim `D04` (5 bucket warna dari `system_settings`), SLA respons *query* DPJP (48 jam), dan deteksi *severity drop* iDRG.
- [ ] Implementasi `ENABLE_IDRG` *feature flag* & *graceful fallback* pada API dan UI `D06`–`D07`.
- [ ] Implementasi Frontend: Form operasional + Tab Pending & Umur (`D03`, `D04`), Tab Koding & iDRG (`D05`–`D07`), Lengkapi Tab Dokumentasi (`D08`), dan hubungkan seluruh sinyal merah ke **Watchlist Tab Ringkasan**.

**Verification Gate Phase 2:**
- `go test ./...` lulus untuk seluruh *test vectors* `D03`–`D08`, termasuk skenario `ENABLE_IDRG=false` (kolom iDRG `NULL`) dan `ENABLE_IDRG=true`.
- Verifikasi *end-to-end* form input operasional memperbarui MV dan sinyal Watchlist.

---

### Phase 3 (Gelombang 3): Rekonsiliasi Keuangan (`D10`), Audit (`D13`), SDM (`D14`), Print PDF, Export CSV & Hardening
**Target Files:**
- `backend/internal/service/{reconciliation.go,audit_finding.go,coder_workload.go,export_csv.go}`
- `backend/internal/metrics/{d10.go,d13_d14.go,narrative.go,metrics_w3_test.go}`
- `backend/internal/http/handler/{reconciliation.go,dashboard_w3.go,export.go}`
- `frontend/src/views/tabs/{BiayaPiutangTab.vue,AuditSDMTab.vue}`
- `frontend/src/components/common/NarrativeBox.vue`, `frontend/src/styles/print.css`

**Checklist:**
- [ ] Implementasi state machine Rekonsiliasi `DRAFT -> VERIFIED_KEU -> APPROVED_CMX`, pemisahan peran Casemix vs Keuangan, validasi wajib `penjelasan_selisih`, dan kalkulasi jatuh tempo pembayaran (`tgl_ba + N hari kalender`).
- [ ] Implementasi CRUD & Dashboard `D10` (Rekonsiliasi & Piutang), `D13` (Temuan Audit & Sinyal Potensi Kecurangan), dan `D14` (Produktivitas & Beban Kerja Koder).
- [ ] Implementasi Export CSV Keuangan/SPI (*Zero PII* tervalidasi) dan Cetak PDF (`@media print`) per tab untuk paparan Direksi.
- [ ] Implementasi mesin narasi otomatis **"Jawaban Singkat"** pada 6 tab web.
- [ ] Audit keamanan & hardening: verifikasi zero PII pada seluruh endpoint/CSV/log, uji penetrasi RBAC & isolasi SMF, verifikasi *single-binary build* & Docker Compose production.

**Verification Gate Phase 3 (Go-Live Readiness):**
- Seluruh 14 dashboard (`D01`–`D14`) lulus *unit test* + *integration test*.
- Uji RBAC membuktikan `KEUANGAN` tidak bisa memodifikasi pengajuan Casemix, `KEPALA_PENJAMINAN` tidak bisa mengisi `nilai_dibayar`, dan `KETUA_SMF` tidak bisa membaca data SMF lain.
- Audit `CKL-026` (Kerahasiaan Data) dan `CKL-027` (Kesiapan iDRG) lulus 100%.
