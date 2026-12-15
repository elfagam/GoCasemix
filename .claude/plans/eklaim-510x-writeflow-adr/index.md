# Architecture Decision Record (ADR-EKLAIM-WRITE-001): Jalur B — Active Coding & Write-Flow Workspace E-Klaim Build 5.10.x

- **ADR ID**: `ADR-EKLAIM-WRITE-001`
- **Suite ID**: `eklaim-510x-writeflow-adr`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Status**: `PROPOSED_FOR_FOUNDER_SIGNOFF`
- **Supersedes / Extends**: Deferred Jalur B section in `.claude/plans/eklaim-510x-compliance/index.md`
- **Target System**: GoCasemix (`users` RBAC, `backend/internal/crypto/eklaim.go`, `backend/internal/worker/simrs/mysql_ro_adapter.go`, PostgreSQL Zero-PII CKL-026)
- **Application Code Impact**: **Zero** (dokumen keputusan arsitektural; eksekusi kode terkunci hingga *Hard Gate* Founder ditandatangani)

---

## 1. Executive Context & Scope 30+ Method Write-Flow E-Klaim 5.10.x

Jalur A (`eklaim-510x-compliance` & `eklaim-510x-drilldown`) telah menuntaskan integrasi **100% Read-Only** E-Klaim Build 5.10.x (KRIS, Top-Up, 17 Kode Ungroupable `36xxxxx`, 7 Aturan Audit Klinis, dan Drill-Down 1-Klik). Langkah strategis berikutnya adalah **Jalur B (Active Coding / Write-Flow Workspace)** agar Koder dan Kepala Penjaminan dapat melakukan input koding iDRG/INA-CBG, grouping Stage 1 & 2, validasi SITB, finalisasi, hingga pengiriman klaim langsung dari GoCasemix tanpa *context-switching* ke UI web E-Klaim.

Namun, Web Service E-Klaim 5.10.x mewajibkan dua elemen sensitif yang berpotensi berbenturan dengan Invarian Zero-PII GoCasemix (**CKL-026**):
1. **`coder_nik` (16-digit NIK Koder)** untuk method mutasi (`set_claim_data`, `claim_final`, `reedit_claim`, `delete_claim`, dll.).
2. **PII Pasien (`nomor_kartu`, `nama_pasien`, `tgl_lahir`, `gender`)** khusus untuk method registrasi/profil pasien (`new_claim`, `update_patient`, `claim_print`).

Untuk mengisolasi risiko privasi dan mempercepat nilai bisnis secara aman, 30+ method write-flow E-Klaim 5.10.x dipisahkan tegas ke dalam **2 Track**:

| Track | Nama & Boundary Privasi | Daftar Method E-Klaim 5.10.x | Kebutuhan PII Pasien | Kebutuhan `coder_nik` |
|---|---|---|---|---|
| **Track B1** *(Recommended First Wave)* | **Zero-PII Coding, Grouping & Dispatch Only** (Registrasi `new_claim` & `set_claim_data` tetap dilakukan oleh SIMRS Khanza) | `idrg_diagnosa_set`, `idrg_diagnosa_get`, `idrg_procedure_set`, `idrg_procedure_get`, `grouper` (Stage 1 & 2 `idrg`), `idrg_grouper_final`, `idrg_grouper_reedit`, `idrg_to_inacbg_import`, `inacbg_diagnosa_set`, `inacbg_diagnosa_get`, `inacbg_procedure_set`, `inacbg_procedure_get`, `grouper` (Stage 1 & 2 `inacbg`), `inacbg_grouper_final`, `inacbg_grouper_reedit`, `sitb_validate`, `sitb_invalidate`, `claim_final`, `reedit_claim`, `send_claim_individual`, `send_claim`, `get_claim_status` | **0% PII Pasien** (hanya `nomor_sep` + kode ICD-10/ICD-9-CM + `special_cmg`/topup) | Ya (`claim_final` / `reedit_claim` / `set_claim_data` bila diperlukan) |
| **Track B2** *(Optional Second Wave)* | **Full Claim Lifecycle & Print** (Ephemeral RAM Pass-Through dari SIMRS Khanza Read-Only) | `generate_claim_number`, `new_claim`, `update_patient`, `delete_patient`, `delete_claim`, `set_claim_data` (18 komponen `tarif_rs` + field klinis 20260112), `claim_print`, `pull_claim` | **Ephemeral RAM Only** (tarik on-the-fly dari SIMRS Khanza MySQL RO → kirim ke E-Klaim WS, 0 persistensi DB/log) | Ya (wajib) |

---

## 2. ADR Decision 1 — Tata Kelola `coder_nik` (Envelope-Encrypted Credential Vault)

### Pernyataan Masalah
`users` (`backend/migrations/000001_init_schema.up.sql`) hanya menyimpan `kode_koder VARCHAR(32)` (non-PII, mis. `KDR-01` atau hash `KDR-<8-hex>`). Sementara E-Klaim 5.10.x menolak `claim_final`/`set_claim_data` bila `coder_nik` tidak cocok dengan NIK 16-digit pegawai yang terdaftar di master user E-Klaim.

### Perbandingan Opsi Arsitektural

| Opsi | Mekanisme | Keamanan & Zero-PII | UX Koder | Keputusan |
|---|---|---|---|---|
| **Opsi A: Plaintext di `users`** | Tambah kolom `coder_nik VARCHAR(16)` plaintext di tabel `users` | **GAGAL** — melanggar CKL-026, ekspos NIK bila DB dump/backup bocor | Baik | **REJECTED** |
| **Opsi B: Input Manual per Sesi** | Koder mengetik 16-digit NIK setiap kali login/eksekusi (disimpan di memory session / form) | Baik, tapi rentan typo & *shoulder-surfing* | **Buruk (High Friction)** — menghambat throughput puluhan–ratusan SEP/hari | **REJECTED** |
| **Opsi C: Envelope-Encrypted AES-256-GCM Vault** | Tabel terpisah `user_eklaim_credentials` menyimpan ciphertext AES-256-GCM + nonce + `key_version`, dienkripsi menggunakan `EKLAIM_CREDENTIAL_MASTER_KEY` (32-byte hex terpisah dari `EKLAIM_SECRET_KEY`), didekripsi **hanya di RAM** saat marshaling request WS | **LULUS** — zero plaintext di PostgreSQL/backup/log/API response; rotasi kunci mudah via `key_version` | **Optimal (Zero Friction)** — 1× registrasi per Koder oleh Admin IT / Self-Enroll | **RECOMMENDED** |

### Spesifikasi Teknis Opsi C (Grounded di GoCasemix)
- **Skema Masa Depan (`000024_eklaim_credential_vault.up.sql` — saat disetujui)**:
  - `user_eklaim_credentials (user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, nik_ciphertext BYTEA NOT NULL, nik_nonce BYTEA NOT NULL, nik_hash CHAR(64) NOT NULL UNIQUE, key_version SMALLINT NOT NULL DEFAULT 1, verified_at TIMESTAMPTZ, updated_by BIGINT REFERENCES users(id), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`.
- **Isolasi Kunci Kriptografi**:
  - `EKLAIM_SECRET_KEY` (64 hex chars, `crypto/eklaim.go`) khusus untuk AES-256-CBC + HMAC-SHA256 transport E-Klaim WS.
  - `EKLAIM_CREDENTIAL_MASTER_KEY` (64 hex chars, env/Docker secret terpisah) khusus untuk AES-256-GCM *at-rest* vault `user_eklaim_credentials`.
- **RBAC & Zero-Leak Guarantee**:
  - Hanya user aktif dengan `users.role IN ('KODER', 'KEPALA_PENJAMINAN')` yang dapat memiliki dan memakai kredensial vault.
  - API manajemen kredensial **write-only** (`PUT /api/v1/users/me/eklaim-credential` atau `PUT /api/v1/admin/users/{id}/eklaim-credential`); `GET` hanya mengembalikan `{ configured: true, masked: "************1234" }` atau `{ configured: true, hash_prefix: "KDR-A1B2C3D4" }` — **tidak pernah** mengembalikan 16-digit NIK ke frontend atau `slog`.
  - Buffer byte hasil dekripsi di-zeroize (`clear(nikBytes)`) segera setelah `crypto.EncryptEKlaim` selesai membangun payload terenkripsi.

---

## 3. ADR Decision 2 — Batas Zero-PII & Ephemeral Pass-Through

```mermaid
flowchart LR
    subgraph B1["Track B1: 100% Zero-PII Coding & Grouping (Recommended Wave 1)"]
        UI1["Vue 3 Active Coding Workspace<br/>(no_sep, ICD-10, ICD-9-CM +N/#)"]
        API1["GoCasemix Write API<br/>(Advisory Lock + Business Guards)"]
        VLT["AES-256-GCM Vault<br/>(Decrypt coder_nik in RAM only)"]
        EK1["E-Klaim WS 5.10.x<br/>idrg_*, grouper, inacbg_*,<br/>sitb_validate, claim_final, send_claim"]
        UI1 --> API1
        VLT -.->|"RAM only"| API1
        API1 <-->|"AES-256-CBC + HMAC"| EK1
    end

    subgraph B2["Track B2: Optional Wave 2 (Ephemeral RAM Pass-Through)"]
        KHZ["SIMRS Khanza MySQL RO<br/>(mysql_ro_adapter.go)"]
        RAM["Go Backend Ephemeral RAM Bridge<br/>(0 DB Write, 0 Disk, 0 Log)"]
        EK2["E-Klaim WS 5.10.x<br/>new_claim, set_claim_data, claim_print"]
        KHZ -->|"On-the-fly PII in RAM"| RAM
        RAM -->|"Direct Encrypted POST"| EK2
    end
```

### Keputusan Track B1 (Recommended First Wave — 100% Zero-PII)
1. **Pembagian Tanggung Jawab dengan SIMRS Khanza**:
   - SIMRS Khanza tetap menjadi sumber kebenaran pendaftaran klaim (`new_claim` & `set_claim_data` awal).
   - GoCasemix mengeksekusi seluruh siklus koding & grouping berbasis `nomor_sep` tanpa pernah menyentuh PII pasien:
     - **iDRG Coding**: `idrg_diagnosa_set`, `idrg_procedure_set` (mendukung notasi `+N` multiplicity dan `#` separate setting/reset), `grouper` stage 1 (`grouper: "idrg", stage: "1"`).
     - **iDRG Stage 2 / Top-Up**: Menampilkan dropdown `topup_options` per `type` dari hasil Stage 1, mengirim pilihan pada Stage 2, serta mendukung `"#"` eksplisit untuk reset pilihan top-up.
     - **iDRG Final & Import**: `idrg_grouper_final`, `idrg_grouper_reedit`, dan `idrg_to_inacbg_import` (dengan penanganan khusus error `E2101` bila iDRG belum difinalisasi atau tidak kompatibel).
     - **INA-CBG Coding & Grouping**: `inacbg_diagnosa_set`, `inacbg_procedure_set`, `grouper` stage 1 & 2 (`special_cmg`), `inacbg_grouper_final`, `inacbg_grouper_reedit`.
     - **Compliance & Dispatch**: `sitb_validate` / `sitb_invalidate`, `claim_final`, `reedit_claim`, `send_claim_individual` / `send_claim`.
2. **Keuntungan Strategis**: 100% mempertahankan Zero-PII PostgreSQL (CKL-026) tanpa pengecualian kebijakan privasi pasien.

### Keputusan Track B2 (Optional Second Wave — Ephemeral RAM Pass-Through)
- Hanya diaktifkan jika RS memutuskan GoCasemix menggantikan modul bridging `new_claim` / `set_claim_data` / `claim_print` dari Khanza.
- **Aturan Wajib Ephemeral Pass-Through**:
  - Identitas pasien (`no_kartu`, `nama_pasien`, `tgl_lahir`, `gender`) ditarik *on-the-fly* melalui `backend/internal/worker/simrs/mysql_ro_adapter.go` langsung ke struct sementara di RAM, dienkripsi via `crypto.EncryptEKlaim`, lalu dikirim ke E-Klaim WS.
  - **Larangan Mutlak**: Dilarang menyimpan ke PostgreSQL, Redis, file temp, atau log error.
  - Untuk `claim_print`: PDF Base64 dari E-Klaim di-stream langsung ke `http.ResponseWriter` (`Content-Type: application/pdf`, `Cache-Control: no-store`, `Content-Disposition: inline`) hanya untuk role berwenang (`KODER`, `KEPALA_PENJAMINAN`, `VERIFIKATOR`) dan dicatat ke audit log tanpa isi PDF.

---

## 4. ADR Decision 3 — Guard Bisnis Wajib 5.10.x, Concurrency & Audit Trail

### 4.1 Hard Business Guards (Backend Enforced + UI Pre-Check)
Setiap endpoint mutasi Jalur B **WAJIB** menegakkan guard berikut di layer backend (tidak boleh hanya di frontend):
1. **Blokir `idrg_grouper_final` pada Kode `36xxxxx`**: Jika hasil grouping iDRG terakhir berstatus `UNGROUPABLE` atau cocok `InvalidIDRGCode` (`36[0-9]{5}`), tolak `idrg_grouper_final` dengan `422 UNGROUPABLE_IDRG_BLOCKED` beserta saran dari katalog 17 kode resmi.
2. **Blokir INA-CBG Stage 2 & `inacbg_grouper_final` pada Kode `X*`**: Jika hasil Stage 1 INA-CBG diawali `X` (`InvalidINACBGCode`), tolak Stage 2 / finalisasi dengan `422 UNGROUPABLE_INACBG_BLOCKED`.
3. **Blokir `claim_final` untuk TB Tanpa Validasi SITB**: Jika diagnosis aktif (iDRG atau INA-CBG) mengandung `A15.*`–`A19.*` dan status validasi SITB belum terkonfirmasi (`sitb_validated != true`), tolak `claim_final` dengan `422 TB_SITB_REQUIRED` dan arahkan ke aksi `sitb_validate`.
4. **Semantik Ketat `"#"` (Hapus/Reset) vs `""` (No-Op)**:
   - Payload kosong (`""` atau `nil`) pada field diagnosis/prosedur/top-up **tidak dikirim** (no-op) agar tidak menghapus data E-Klaim secara tidak sengaja.
   - Operasi hapus/reset total **wajib** memakai aksi eksplisit UI (konfirmasi pengguna) yang mengirim literal `"#"` sesuai spesifikasi E-Klaim 5.10.x.
5. **Larangan Naik Kelas Ilegal (`Kelas 3` & `vvip`)**:
   - Tolak `set_claim_data` / `claim_final` jika `upgrade_class_ind == 1` dan (`kelas_rawat == "3"` atau `upgrade_class_class == "vvip"` tanpa `upgrade_class_payor` yang sah sesuai regulasi BPJS).
6. **Penanganan `E2101` & Error Taxonomy**:
   - Semua write call menggunakan `EKlaimWSError` fail-fast (`E2001`–`E2066`, `E2101`) — **zero automatic retry** pada method mutasi non-idempoten untuk mencegah *double-mutation*.

### 4.2 Concurrency, Idempotency & Immutable Audit Trail
- **Per-SEP Advisory Lock**: Setiap mutasi SEP membungkus transaksi dengan `pg_advisory_xact_lock(hashtext('eklaim-write:' || no_sep))` untuk mencegah 2 koder memodifikasi SEP yang sama secara bersamaan (*race condition* / *lost update*).
- **Idempotency Key**: Header `Idempotency-Key` (UUIDv4 dari frontend) disimpan sementara (TTL 15 menit) untuk mencegah eksekusi ganda akibat *double-click* atau retry jaringan pada `claim_final` & `send_claim_individual`.
- **Immutable Zero-PII Audit Log (`eklaim_write_audit_logs`)**:
  - Mencatat: `id`, `no_sep`, `method`, `actor_user_id`, `actor_role`, `coder_hash_prefix`, `smf_code`, `request_summary_json` (hanya kode ICD/prosedur/stage — **0 PII**), `upstream_meta_code`, `upstream_error_no`, `duration_ms`, `created_at`.
  - Append-only (tanpa `UPDATE`/`DELETE` dari aplikasi) untuk kebutuhan audit SPI & BPJS.
- **Safety Feature Flag & Staging Whitelist**:
  - `ENABLE_EKLAIM_WRITE_FLOW=false` (default **OFF**).
  - `EKLAIM_WRITE_ALLOWLIST_SEPS` (opsional CSV SEP): saat uji coba awal di lingkungan staging/pilot, hanya SEP yang terdaftar di allowlist yang diizinkan melakukan write-flow; seluruh SEP lain otomatis ditolak dengan `403 WRITE_FLOW_NOT_ALLOWLISTED`.
  - **Hard Pre-Production Gate**: Wajib lulus uji E2E seluruh siklus (B1) pada instance **E-Klaim 5.10.x Staging/Sandbox** sebelum flag diaktifkan di produksi.

---

## 5. Roadmap Bertahap (B1 → B2 → B3)

| Gelombang | Fokus & Deliverable | Prasyarat Hard Gate |
|---|---|---|
| **Wave B1** *(Target Utama)* | Credential Vault AES-256-GCM (`000024`), `eklaim_write_audit_logs`, Write-Flow Adapter (`idrg_*`, `grouper` 1&2, `idrg_to_inacbg_import`, `inacbg_*`, `sitb_*`, `claim_final`, `reedit_claim`, `send_claim_individual`), 6 Hard Business Guards, & Active Coding Drawer di `/koding-idrg` | Persetujuan Founder pada Keputusan 1, 2 (Track B1), & 3 + Sandbox E-Klaim 5.10.x |
| **Wave B2** *(Opsional)* | Ephemeral RAM Pass-Through dari SIMRS Khanza RO untuk `generate_claim_number`, `new_claim`, `update_patient`, `set_claim_data` (18 `tarif_rs` + field klinis 20260112), & streaming `claim_print` | Persetujuan eksplisit Founder untuk Ephemeral PII Pass-Through + Audit Keamanan (Dirk) |
| **Wave B3** *(Optimasi)* | Batch `send_claim` terjadwal, rekonsiliasi otomatis `get_claim_status`, & integrasi penuh rekomendasi koding berbasis AI/Resume SIMRS → 1-klik `idrg_diagnosa_set` | Stabilitas Wave B1 di produksi ≥ 30 hari dengan 0 insiden integritas data |

---

## 6. Tabel Keputusan Founder (Sign-Off Checklist)

Mohon Founder Andy Vandaric menandai keputusan di bawah ini untuk membuka *Hard Gate* Jalur B:

| # | Keputusan Arsitektural | Opsi yang Direkomendasikan | Pilihan Founder |
|---|---|---|---|
| **D1** | **Tata Kelola `coder_nik`** | Opsi C: Envelope-Encrypted AES-256-GCM Vault (`user_eklaim_credentials` + `EKLAIM_CREDENTIAL_MASTER_KEY` terpisah, zero plaintext di DB/log/UI) | `[ ] Setuju Opsi C` / `[ ] Revisi` |
| **D2** | **Scope Gelombang Pertama** | **Track B1 Only** (100% Zero-PII: Coding, Grouping Stage 1&2, Import iDRG→INACBG, SITB, Final, Send; `new_claim`/`set_claim_data` tetap di Khanza) | `[ ] Setuju Track B1` / `[ ] Langsung B1+B2` |
| **D3** | **Kebijakan Track B2 (`new_claim`/`claim_print`)** | Ephemeral RAM Pass-Through (0 persistensi PII di PostgreSQL/disk/log) — ditunda ke Wave B2 | `[ ] Setuju Tunda ke B2` / `[ ] Tidak Diperlukan` |
| **D4** | **Hard Business Guards & Sandbox Gate** | Wajib 6 guard backend (blokir `36xxxxx`, `X*`, TB tanpa SITB, `#` eksplisit, larangan Kelas 3/`vvip`), advisory lock per SEP, `ENABLE_EKLAIM_WRITE_FLOW=false` default, & uji E2E di E-Klaim Staging sebelum produksi | `[ ] Setuju` / `[ ] Revisi` |
| **D5** | **Ketersediaan Environment Staging** | Konfirmasi ketersediaan URL & secret key E-Klaim 5.10.x Staging/Sandbox (atau daftar SEP uji) | `[ ] Tersedia` / `[ ] Perlu Koordinasi IT RS` |

> **Catatan Governance**: Setelah tabel di atas disetujui Founder, status dokumen akan ditingkatkan dari `PROPOSED_FOR_FOUNDER_SIGNOFF` menjadi `ACCEPTED` dan Daan akan menyusun Master PRD eksekusi terpisah untuk **Wave B1** (`eklaim-510x-writeflow-b1`).
