# Master PRD Blueprint: Adopsi Toolkit Operasional Koder iDRG ke `gocasemix`

- **Suite**: `idrg-coder-toolkit-adoption`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Target Repo**: `/Users/elfagam/gocasemix` (Go 1.26 Backend + PostgreSQL 16+ + Vue 3 / TypeScript / Tailwind CSS 3 / ECharts 5 Frontend)
- **Source Bundle**: *Panduan Koding iDRG untuk Koder RS* (Ebook + Bonus 1 Query DPJP A/B/C + Bonus 2 Tracker Pending & Penyebab Excel + Bonus 3 Ringkasan INA-CBG vs iDRG + Bonus 4 Checklist Kelengkapan Berkas RI + Kit Tambahan Self-Audit 8 Butir Pre-Submit Excel)
- **Status**: `DRAFT — Awaiting User Review & Phase Approval`

---

## 1. Architectural Invariants & Zero-PII Compliance Gate

Seluruh implementasi WAJIB mematuhi invarian berikut tanpa pengecualian:

1. **Zero-PII Compliance Gate (CKL-026 — HARD INVARIANT)**:
   - `gocasemix` menggunakan `no_sep` (`VARCHAR(40)`) sebagai satu-satunya kunci klaim di PostgreSQL. **DILARANG KERAS** menyimpan `no_rm`, `nama_pasien`, `nik`, `tgl_lahir`, `alamat`, atau nomor telepon di database, `audit_logs`, response API, maupun log aplikasi.
   - **Mapping Template Excel (Bonus 2 & Kit Self-Audit)**:
     - Template `.xlsx` resmi yang diunduh dari `gocasemix` mengganti kolom `No. RM` dengan **`No. SEP`** sebagai kolom kunci wajib.
     - **Import Parser Sanitization Gate (`backend/internal/xlsxkit`)**: Jika koder mengunggah file `.xlsx` yang masih memuat kolom PII (`No. RM`, `No RM`, `RM`, `Nama Pasien`, `Nama`, `NIK`, `Tgl Lahir`, `DOB`), parser **otomatis mengabaikan & membuang kolom tersebut di lapisan baca sel** (tidak pernah masuk struct, tidak pernah ditulis ke `audit_logs`, dan tidak pernah dicetak di pesan error). UI menampilkan banner konfirmasi: *"Kolom PII (No. RM / Nama) otomatis diabaikan demi kepatuhan Zero-PII. Pencocokan menggunakan No. SEP."*
     - Jika `No. SEP` kosong atau tidak ditemukan di tabel `claims`, baris ditolak dengan pesan error deterministik berbasis nomor baris Excel saja (tanpa menggemakan nilai sel PII).
   - **Mapping Formulir Cetak / Salin (Bonus 1 Query DPJP & Bonus 4 Checklist RI)**:
     - Output cetak (`@media print`) dan salin teks ke RME menyertakan `No. SEP`, `SMF`, dan `Kode DPJP`, serta menyediakan baris kosong **`No. RM: ________________`** untuk diisi manual di RME/berkas fisik rumah sakit (tidak pernah disimpan di `gocasemix`).
2. **OWASP Spreadsheet Formula Injection Protection**:
   - Seluruh ekspor `.xlsx` dan `.csv` wajib menyaring sel teks yang diawali `=`, `+`, `-`, `@`, `\t`, atau `\r` menggunakan pola `sanitizeCSVCell` (`backend/internal/handler/export.go`).
3. **Zero Breaking Changes & Dual Repository Parity**:
   - Migrasi database saat ini berada pada versi `000008_pending_nominal_nullable`. Migrasi baru WAJIB menggunakan nomor **`000009_idrg_coder_toolkit.up.sql`** dan **`000009_idrg_coder_toolkit.down.sql`** (bukan `000006` karena `000006` sudah terpakai oleh `d01_claim_evidence`).
   - Seluruh kolom tambahan pada tabel eksisting (`claim_pendings`, `dpjp_queries`) bersifat **additive & nullable / ber-default aman** agar API, dashboard D01–D14, dan unit test eksisting tetap 100% kompatibel.
   - Setiap method baru pada `repository.Repository` WAJIB diimplementasikan secara paralel pada **PostgreSQL** (`backend/internal/repository/postgres_toolkit.go`) dan **In-Memory Fallback** (`backend/internal/repository/memory_toolkit.go`).
4. **RBAC, SMF Isolation & Non-Punitive Governance**:
   - Semua endpoint operasional baru tetap melewati `middleware.Authenticate`, `middleware.RequireRoles` / `RequirePermission`, `middleware.EnforceSMFIsolation()` (untuk `KETUA_SMF`), `middleware.CSRFProtect()`, dan `middleware.RecordAudit`.
   - **Prinsip Non-Punitif**: Self-Audit 8 Butir (Modul A) dan Pelajaran Tim Pending (Modul B) dirancang sebagai alat bantu belajar & pencegahan sebelum kirim klaim, bukan alat sanksi individu. Koder (`KODER`) dapat menginput self-audit miliknya sendiri; agregat tim menyoroti *kategori temuan* dan *titik pencegahan* tertinggi.

---

## 2. Gap Analysis: Kondisi Eksisting `gocasemix` vs Toolkit Koder iDRG

| Modul Toolkit | Kondisi Eksisting di `gocasemix` | Kesenjangan (Gap) | Strategi Adopsi Arsitektural |
|---|---|---|---|
| **Modul A — Kit Self-Audit 8 Butir Pre-Submit** (D05) | Tabel `coding_audits` (`000001`) hanya menyimpan agregat bulanan per `(tahun, bulan, kode_koder, smf_code)` (`sampel`, `benar`, `salah_berdampak_tarif`, `kesalahan_utama`). Endpoint `POST /api/v1/coding-audits` hanya untuk `KEPALA_PENJAMINAN` & `VERIFIKATOR`. UI: modal `Input Audit Koding Bulanan (FRM-020)` di `KodingIdrgView.vue`. | Belum ada pencatatan **per-berkas (per-SEP)** 8 butir cek pra-submit oleh `KODER`, tidak ada perhitungan otomatis `jumlah_temuan`, tidak ada rekap non-punitif per kategori temuan, dan belum ada import/download template `.xlsx`. | Pertahankan `coding_audits` untuk audit bulanan resmi D05 FRM-020. Tambahkan tabel baru **`coding_self_audits`** (per-SEP, 8 butir cek, `jumlah_temuan` otomatis) + panel Self-Audit & `.xlsx` import/template di `KodingIdrgView.vue`. |
| **Modul B — Tracker Pending & Titik Pencegahan** (D03) | Tabel `claim_pendings` (`000001` + `000008` nullable `nilai_klaim`) sudah memiliki `no_sep`, `tgl_umpan_balik`, `kategori` (`ADMINISTRASI\|KODING\|MEDIS`), `penyebab`, `unit_asal`, `nilai_klaim`, `pic_name`, `tenggat_internal`, `tenggat_telaah_dpjp`, `tgl_selesai`, `hasil`, `catatan`. UI: `PendingUmurView.vue` sudah punya modal input, update, dan SEP autocomplete. | Belum ada field `jenis_pending` (5 kategori spesifik), `sumber_penyebab` (`INTERNAL` vs `EKSTERNAL`), `titik_pencegahan` (6 titik hulu), `pelajaran_untuk_tim`, `lama_penyelesaian_hari` otomatis, grafik analitik titik pencegahan, serta `.xlsx` import/export format Bonus 2. | Tambah 4 kolom nullable pada `claim_pendings` + seed `master_lists` + hitung `lama_penyelesaian_hari` secara deterministik (`tgl_selesai - tgl_umpan_balik`). Perluas form/tabel `PendingUmurView.vue` & tambahkan `.xlsx` import/export. |
| **Modul C — Format Query DPJP A/B/C & Etika Netral** (D08) | Tabel `dpjp_queries` (`000001`) memiliki `no_sep`, `waktu_query`, `smf_code`, `kode_dpjp`, `isu` (`VARCHAR(255)`), `waktu_jawab`, `kode_berubah`, `durasi_jam` (generated). UI: `QueryDpjpView.vue` sudah punya modal buat query & catat jawaban serta dashboard D08 SLA 48 jam. | Belum ada 3 format terstruktur (`FORMAT_A`, `FORMAT_B`, `FORMAT_C`), kolom `fakta_klinis` & `opsi_jawaban` netral (otomatis memuat *"Lainnya"* & *"Tidak dapat ditentukan secara klinis"*), guardrail peringatan kata tidak netral (tarif/severity/klaim), dan tombol Cetak/Salin Lembar Query Resmi. | Tambah kolom nullable (`format_query`, `fakta_klinis`, `opsi_jawaban JSONB`, `jawaban_dpjp`, `etika_netral_confirmed`) pada `dpjp_queries`. Pertahankan `isu` sebagai ringkasan wajib. Tambah linter etika netral & modal Print/Copy Zero-PII di `QueryDpjpView.vue`. |
| **Modul D — Daftar Periksa Kelengkapan Berkas RI Pre-Koding** (Bonus 4 -> D12) | Tab `QueryDpjpView.vue` menampung D08 dan D12 (`Kepatuhan Resume Medis RI ≤ 24 Jam` dari `claims.is_resume_24_jam`). Tidak ada tabel atau alur verifikasi kelengkapan berkas RI sebelum koding dimulai. | Belum ada checklist 9 butir umum RI (Bagian A) + Bagian B kondisional (`B1` Bedah, `B2` Persalinan, `B3` ICU/LOS Panjang), status `LENGKAP` vs `KURANG`, pencatatan pengembalian berkas resmi & tracking lama kembali, serta kontribusi KPI ke panel D12. | Tambahkan tabel baru **`ri_document_checklists`** terhubung ke `claims(no_sep)` (khusus `jenis_rawat = 'RI'`). Tampilkan sub-panel & modal Pre-Coding Gate di tab Dokumentasi (`QueryDpjpView.vue`) sebagai pendamping KPI D12. |
| **Modul E — Referensi Cepat INA-CBG vs iDRG** (Bonus 3) | `KodingIdrgView.vue` sudah memiliki D05–D07 dan toggle/flag `enable_idrg`, tetapi belum ada panduan ringkas operasional di dalam aplikasi. | Koder harus membuka PDF terpisah untuk mengecek perbandingan 7 aspek INA-CBG vs iDRG, 5 kebiasaan harian, 3 larangan keras, serta versi pedoman RS yang berlaku. | Tanpa tabel baru: seed 3 key di `system_settings` (`idrg_guideline_version`, `idrg_guideline_updated_at`, `idrg_guideline_notes`) + komponen slide-over drawer `IdrgQuickRefDrawer.vue` di `KodingIdrgView.vue`. |

---

## 3. Database Schema & Migration Design (`000009_idrg_coder_toolkit`)

File migrasi:
- `backend/migrations/000009_idrg_coder_toolkit.up.sql`
- `backend/migrations/000009_idrg_coder_toolkit.down.sql`

### 3.1 Additive Alterations on Existing Tables

1. **`claim_pendings` (Modul B)**:
   - `jenis_pending VARCHAR(32)` — `CHECK (jenis_pending IS NULL OR jenis_pending IN ('KEKURANGAN_DOKUMEN', 'DIAGNOSIS', 'PROSEDUR', 'ADMINISTRASI', 'BEDA_TAFSIR'))`
   - `sumber_penyebab VARCHAR(16)` — `CHECK (sumber_penyebab IS NULL OR sumber_penyebab IN ('INTERNAL', 'EKSTERNAL'))`
   - `titik_pencegahan VARCHAR(32)` — `CHECK (titik_pencegahan IS NULL OR titik_pencegahan IN ('CEK_KELENGKAPAN_BERKAS', 'PEMILIHAN_DIAGNOSIS', 'QUERY_DPJP', 'KESEPAKATAN_TIM', 'INPUT_SISTEM', 'LAINNYA'))`
   - `pelajaran_untuk_tim TEXT`
   - Index: `CREATE INDEX idx_pendings_prevention ON claim_pendings(titik_pencegahan, sumber_penyebab) WHERE titik_pencegahan IS NOT NULL;`
   - *(Catatan: `lama_penyelesaian_hari` dihitung di layer SQL/Go: `CASE WHEN tgl_selesai IS NOT NULL THEN (tgl_selesai - tgl_umpan_balik) ELSE NULL END` sebagai integer hari kalender, sekaligus mempertahankan indikator `is_overdue` berbasis hari kerja).*

2. **`dpjp_queries` (Modul C)**:
   - `format_query VARCHAR(40)` — `CHECK (format_query IS NULL OR format_query IN ('FORMAT_A_TIDAK_SPESIFIK', 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS', 'FORMAT_C_BERTENTANGAN'))`
   - `fakta_klinis TEXT`
   - `opsi_jawaban JSONB` — array of strings (pilihan klinis netral)
   - `jawaban_dpjp TEXT` — ringkasan jawaban klinis resmi DPJP
   - `etika_netral_confirmed BOOLEAN NOT NULL DEFAULT FALSE`
   - Index: `CREATE INDEX idx_dpjp_queries_format ON dpjp_queries(format_query) WHERE format_query IS NOT NULL;`

### 3.2 New Tables (Zero-PII)

3. **`coding_self_audits` (Modul A — Kit Self-Audit 8 Butir Pre-Submit)**:
   - `id BIGSERIAL PRIMARY KEY`
   - `no_sep VARCHAR(40) NOT NULL REFERENCES claims(no_sep) ON UPDATE CASCADE`
   - `tgl_audit DATE NOT NULL`
   - `tahun SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_audit)::SMALLINT) STORED`
   - `bulan SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_audit)::SMALLINT) STORED`
   - `smf_code VARCHAR(32) NOT NULL`
   - `kode_koder VARCHAR(32) NOT NULL`
   - 8 butir cek (`VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (... IN ('YA', 'TIDAK', 'NA'))`):
     1. `cek_du_konsisten` (DU konsisten dengan resume & sebab utama dirawat)
     2. `cek_ds_berbukti` (DS didukung bukti klinis/terapi/penunjang)
     3. `cek_ds_tidak_terlewat` (Tidak ada DS relevan yang terlewat)
     4. `cek_spesifik_query` (Sudah spesifik atau sudah di-query ke DPJP)
     5. `cek_kamus_im_benar` (Penggunaan Kamus IM / aturan koding sesuai)
     6. `cek_prosedur_sesuai` (Prosedur/tindakan sesuai laporan tindakan/OP)
     7. `cek_berkas_lengkap` (Berkas pendukung utama lengkap)
     8. `cek_grouper_wajar` (Hasil grouper wajar terhadap gambaran klinis)
   - `jumlah_temuan SMALLINT GENERATED ALWAYS AS ((CASE WHEN cek_du_konsisten='TIDAK' THEN 1 ELSE 0 END) + ... + (CASE WHEN cek_grouper_wajar='TIDAK' THEN 1 ELSE 0 END)) STORED`
   - `catatan_pembelajaran TEXT`
   - `status_pre_submit VARCHAR(16) NOT NULL DEFAULT 'SIAP_KIRIM' CHECK (status_pre_submit IN ('SIAP_KIRIM', 'PERLU_REVISI', 'SELESAI_REVISI'))`
   - `audited_by BIGINT REFERENCES users(id)`
   - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - Constraint: `UNIQUE (no_sep)` (upsert per SEP untuk mencegah duplikasi self-audit pada SEP yang sama; revisi memperbarui baris & mencatat `audit_logs`).
   - Indexes: `(tahun, bulan, smf_code)`, `(kode_koder, tahun, bulan)`.

4. **`ri_document_checklists` (Modul D — Daftar Periksa Kelengkapan Berkas RI Pre-Koding)**:
   - `id BIGSERIAL PRIMARY KEY`
   - `no_sep VARCHAR(40) NOT NULL UNIQUE REFERENCES claims(no_sep) ON UPDATE CASCADE`
   - `smf_code VARCHAR(32) NOT NULL`
   - `tgl_periksa DATE NOT NULL`
   - `tahun SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_periksa)::SMALLINT) STORED`
   - `bulan SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_periksa)::SMALLINT) STORED`
   - `bagian_a_items JSONB NOT NULL` — map 9 butir standar RI (`resume_medis_ttd`, `diagnosis_jelas`, `hasil_lab`, `hasil_radiologi`, `cppt_lengkap`, `daftar_obat`, `lembar_sep`, `informed_consent`, `surat_rujukan_spri`) masing-masing bernilai `ADA | KURANG | NA`
   - `kategori_khusus TEXT[] NOT NULL DEFAULT '{}'` — subset dari `{'BEDAH', 'PERSALINAN', 'ICU_LONG_LOS'}`
   - `bagian_b_items JSONB NOT NULL DEFAULT '{}'::jsonb` — item kondisional B1 (laporan OP, anestesi, PA), B2 (partograf/persalinan, resume bayi), B3 (catatan ICU/ventilator, alih rawat)
   - `jumlah_kurang SMALLINT NOT NULL DEFAULT 0 CHECK (jumlah_kurang >= 0)`
   - `status_berkas VARCHAR(16) NOT NULL CHECK (status_berkas IN ('LENGKAP', 'KURANG'))`
   - `unit_tujuan_kembali VARCHAR(80)` (wajib jika `status_berkas = 'KURANG'`)
   - `tgl_dikembalikan DATE`
   - `tgl_kembali_lengkap DATE`
   - `lama_kembali_hari SMALLINT GENERATED ALWAYS AS (CASE WHEN tgl_dikembalikan IS NOT NULL AND tgl_kembali_lengkap IS NOT NULL THEN (tgl_kembali_lengkap - tgl_dikembalikan)::SMALLINT ELSE NULL END) STORED`
   - `catatan TEXT`
   - `checked_by BIGINT REFERENCES users(id)`
   - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - Constraint: `chk_ri_return_after_send CHECK (tgl_kembali_lengkap IS NULL OR tgl_dikembalikan IS NULL OR tgl_kembali_lengkap >= tgl_dikembalikan)`.
   - Indexes: `(tahun, bulan, smf_code)`, `(status_berkas, tgl_dikembalikan) WHERE status_berkas = 'KURANG'`.

### 3.3 Seed Data (`master_lists` & `system_settings`)

- `master_lists`:
  - `JENIS_PENDING`: `KEKURANGAN_DOKUMEN`, `DIAGNOSIS`, `PROSEDUR`, `ADMINISTRASI`, `BEDA_TAFSIR`
  - `SUMBER_PENYEBAB`: `INTERNAL`, `EKSTERNAL`
  - `TITIK_PENCEGAHAN`: `CEK_KELENGKAPAN_BERKAS`, `PEMILIHAN_DIAGNOSIS`, `QUERY_DPJP`, `KESEPAKATAN_TIM`, `INPUT_SISTEM`, `LAINNYA`
- `system_settings`:
  - `idrg_guideline_version` (`STRING`, kategori `IDRG_REF`, default `'Pedoman Koding iDRG RS v1.0 (Adaptasi Kemenkes)'`)
  - `idrg_guideline_updated_at` (`STRING`, kategori `IDRG_REF`, default `'2026-01-01'`)
  - `idrg_guideline_notes` (`STRING`, kategori `IDRG_REF`, default `'Gunakan Kamus IM & kesepakatan komite medik RS sebagai acuan harian.'`)

---

## 4. API Contracts & RBAC Matrix

| Method & Endpoint | Modul | Roles Diizinkan | Catatan Kontrak & Zero-PII |
|---|---|---|---|
| `GET /api/v1/pendings/export.xlsx` | B | `DIREKSI`, `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Export Tracker Pending format Bonus 2 (Zero-PII, `No. SEP`, OWASP formula-safe). |
| `GET /api/v1/pendings/template.xlsx` | B | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Download template kosong `.xlsx` dengan dropdown validasi Excel. |
| `POST /api/v1/pendings/import.xlsx` | B | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Multipart `.xlsx` (max 5 MB, max 1.000 baris). Auto-strip kolom PII, validasi `no_sep` vs `claims`, return ringkasan `{imported, skipped, pii_columns_stripped, row_errors}`. |
| `POST /api/v1/pendings` & `PATCH /api/v1/pendings/{id}` | B | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Diperluas secara backward-compatible dengan field opsional `jenis_pending`, `sumber_penyebab`, `titik_pencegahan`, `pelajaran_untuk_tim`. |
| `POST /api/v1/dpjp-queries` & `PATCH /api/v1/dpjp-queries/{id}` | C | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Diperluas dengan `format_query`, `fakta_klinis`, `opsi_jawaban`, `jawaban_dpjp`, `etika_netral_confirmed`. Mengembalikan `ethics_warnings[]` jika terdeteksi frasa mengarah ke tarif/severity. |
| `GET /api/v1/coding-self-audits` | A | `PermDashboardCodingIDRG` + `EnforceSMFIsolation` | Daftar self-audit per-SEP + agregat non-punitif (`by_item_8`, `by_koder`, `total_berkas`, `zero_finding_pct`). |
| `POST /api/v1/coding-self-audits` | A | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Upsert self-audit 8 butir per `no_sep`. Auto-resolve `smf_code` dari `claims`. |
| `GET /api/v1/coding-self-audits/template.xlsx` | A | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Download template Kit Self-Audit 8 Butir (Zero-PII). |
| `POST /api/v1/coding-self-audits/import.xlsx` | A | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Bulk import `.xlsx` Kit Self-Audit 8 Butir dengan Zero-PII sanitizer. |
| `GET /api/v1/coding-self-audits/export.xlsx` | A | `DIREKSI`, `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Export rekap & detail self-audit (Zero-PII). |
| `GET /api/v1/ri-checklists` | D | `PermDashboardDocumentation` + `EnforceSMFIsolation` | Daftar checklist RI + summary KPI (`total_checked`, `lengkap_count`, `kurang_count`, `kelengkapan_pct`, `avg_lama_kembali_hari`, `by_missing_item`, `by_smf`). |
| `POST /api/v1/ri-checklists` | D | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Upsert checklist pre-koding RI (validasi `claim.JenisRawat == "RI"`). |
| `PATCH /api/v1/ri-checklists/{id}` | D | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Update status saat berkas kembali lengkap (`tgl_kembali_lengkap`, `status_berkas = 'LENGKAP'`). |

---

## 5. Phased Implementation Roadmap

### Phase 1: Foundation (`000009` Migration, `xlsxkit` Zero-PII Core) & Modul E (Referensi Cepat INA-CBG vs iDRG)
**Tujuan**: Menyiapkan fondasi skema DB, library Excel Zero-PII (`github.com/xuri/excelize/v2`), serta memberikan *quick win* langsung bagi koder berupa Referensi Cepat INA-CBG vs iDRG di `KodingIdrgView.vue`.

- [x] **1.1 Database Migration `000009_idrg_coder_toolkit`**: Buat `000009_idrg_coder_toolkit.up.sql` dan `.down.sql` (alter `claim_pendings`, `dpjp_queries`, create `coding_self_audits`, `ri_document_checklists`, seed `master_lists` & `system_settings`).
- [x] **1.2 Zero-PII Excel Utility Package (`backend/internal/xlsxkit/`)**: Tambahkan `github.com/xuri/excelize/v2` ke `backend/go.mod`; bangun helper generik `SanitizeCell`, `DetectAndStripPIIColumns`, `ValidateUploadSizeAndRows`, serta unit test ketat (`xlsxkit_test.go`) untuk memastikan kolom `No. RM`/`Nama`/`NIK` selalu dibuang & formula injection terblokir.
- [x] **1.3 Modul E — Referensi Cepat INA-CBG vs iDRG (`frontend/src/components/IdrgQuickRefDrawer.vue`)**:
  - Slide-over drawer ringkas yang dipanggil dari tombol **"Panduan Cepat iDRG"** di header `KodingIdrgView.vue` (`.no-print`).
  - Konten terstruktur 3 tab mini: (1) Perbandingan 7 Aspek INA-CBG vs iDRG, (2) 5 Kebiasaan Harian Koder iDRG, (3) 3 Larangan Keras & Etika Koding.
  - Menampilkan metadata versi pedoman RS dari `GET /api/v1/settings` (`idrg_guideline_version`, `idrg_guideline_updated_at`, `idrg_guideline_notes`), dapat diedit oleh `ADMIN_IT` / `KEPALA_PENJAMINAN` via pengaturan sistem.
- [x] **1.4 Acceptance Gate Phase 1**: Migrasi `up` & `down` bersih di PostgreSQL, `go test ./internal/xlsxkit/...` hijau 100%, `npm run type-check && npm run build` hijau, Drawer tampil rapi dan tidak ikut tercetak pada A4 print.

### Phase 2: Modul B — Tracker Pending & Titik Pencegahan (D03 + Bonus 2 Excel Import/Export)
**Tujuan**: Mengubah register pending eksisting menjadi alat analisis akar masalah & pencegahan hulu, lengkap dengan import/export `.xlsx` format Bonus 2 (Zero-PII).

- [ ] **2.1 Backend Repository & Metrics D03**:
  - Perluas `ClaimPendingRecord` di `backend/internal/repository/repository.go`, `postgres_w2.go`, dan `memory_w2.go` dengan `JenisPending`, `SumberPenyebab`, `TitikPencegahan`, `PelajaranUntukTim`, dan `LamaPenyelesaianHari`.
  - Perluas `metrics.ComputeD03` (`backend/internal/metrics/d03_d04.go`) untuk menghasilkan agregat `ByTitikPencegahan`, `BySumberPenyebab` (Internal vs Eksternal), `ByJenisPending`, dan `AvgLamaPenyelesaianHari`.
- [ ] **2.2 Backend Handlers & Bonus 2 `.xlsx` Endpoints**:
  - Perluas `CreatePending` & `PatchPending` di `backend/internal/handler/operational.go`.
  - Tambahkan `backend/internal/handler/pending_xlsx.go` (`ExportPendingsXLSX`, `DownloadPendingTemplateXLSX`, `ImportPendingsXLSX`) dan daftarkan di `router.go`.
  - Unit & integration tests di `handler_w2_test.go` + `pending_xlsx_test.go` (termasuk tes upload file berisi kolom `No. RM` untuk membuktikan Zero-PII auto-strip).
- [ ] **2.3 Frontend `PendingUmurView.vue` & `frontend/src/types/casemix.ts` / `api.ts`**:
  - Tambahkan field `Jenis Pending`, `Sumber Penyebab (Internal/Eksternal)`, `Titik Pencegahan`, dan `Pelajaran untuk Tim` pada modal Catat & Tindak Lanjut Pending (memanfaatkan `master_lists`).
  - Tambahkan kolom `Lama Selesai (Hari)` dan `Titik Pencegahan` pada tabel register pending.
  - Tambahkan visualisasi ringkas **"Distribusi Titik Pencegahan & Internal vs Eksternal"** (ECharts horizontal bar + badge rasio).
  - Tambahkan tombol **Unduh Template `.xlsx`**, **Impor `.xlsx`**, dan **Ekspor `.xlsx`** (dengan modal preview hasil impor & notifikasi Zero-PII).
- [ ] **2.4 Acceptance Gate Phase 2**: Semua tes backend & frontend hijau; round-trip export -> edit -> import `.xlsx` lolos tanpa PII tersimpan; `KETUA_SMF` tetap terisolasi per SMF.

### Phase 3: Modul C — Format Query DPJP A/B/C, Guardrail Etika Netral & Cetak Lembar Query (D08)
**Tujuan**: Menstandarkan kualitas query klarifikasi klinis ke DPJP sesuai Bonus 1 (Format A/B/C), mencegah *leading query* secara proaktif, dan memudahkan distribusi ke RME/DPJP.

- [ ] **3.1 Backend Schema Mapping & Ethics Linter (`backend/internal/metrics/query_ethics.go`)**:
  - Perluas `DPJPQueryRecord` di `repository.go`, `postgres_w2.go`, `memory_w2.go` dengan `FormatQuery`, `FaktaKlinis`, `OpsiJawaban`, `JawabanDPJP`, `EtikaNetralConfirmed`.
  - Implementasikan fungsi deterministik `LintQueryNeutrality(isu, faktaKlinis string, opsi []string) []string` yang mendeteksi kata/frasa non-netral (`tarif`, `rupiah`, `severity`, `naik kelas`, `upgrade`, `klaim lebih tinggi`, `biaya naik`, `cbg lebih tinggi`) dan mengembalikan peringatan edukatif.
  - Auto-ensure pada backend/frontend bahwa `opsi_jawaban` terstruktur selalu mencakup opsi terbuka *"Lainnya (mohon sebutkan)"* dan *"Tidak dapat ditentukan secara klinis"*.
  - Perluas `ComputeD08` (`backend/internal/metrics/d08.go`) dengan distribusi per `format_query` (`Format A/B/C`).
- [ ] **3.2 Frontend `QueryDpjpView.vue` + `DpjpQueryPrintModal.vue`**:
  - Upgrade modal **Buat Query Klarifikasi DPJP (FRM-003)** dengan pemilih template **Format A (Diagnosis Tidak Spesifik)**, **Format B (Temuan/Terapi Tanpa Diagnosis)**, dan **Format C (Dokumentasi Bertentangan)**.
  - Tambahkan input `Fakta Klinis Objektif`, daftar dinamis `Opsi Klinis Netral` (+2 opsi netral terkunci), banner **Guardrail Etika Netral** real-time, dan checkbox konfirmasi *"Saya memastikan query ini netral dan berbasis fakta klinis"*.
  - Tambahkan komponen **`DpjpQueryPrintModal.vue`**: tampilan cetak resmi FRM-003 + tombol **"Salin Teks untuk RME"** (Zero-PII, menyertakan `No. RM: ________` kosong untuk diisi di RME).
- [ ] **3.3 Acceptance Gate Phase 3**: `go test ./internal/metrics/... ./internal/handler/...` hijau; linter etika menangkap seluruh kata terlarang; cetak & copy-to-clipboard bekerja bersih tanpa kebocoran PII.

### Phase 4: Modul A — Kit Self-Audit 8 Butir Pre-Submit & Excel Import/Export (D05 Companion)
**Tujuan**: Memungkinkan koder melakukan self-audit 8 butir sebelum kirim klaim dan menampilkan analitik pembelajaran non-punitif di `KodingIdrgView.vue`.

- [ ] **4.1 Backend Repository, Metrics & Handlers (`coding_self_audits`)**:
  - Implementasikan CRUD & agregasi `ListCodingSelfAudits`, `UpsertCodingSelfAudit`, `ComputeSelfAuditSummary` di `postgres_toolkit.go`, `memory_toolkit.go`, dan `backend/internal/metrics/self_audit.go`.
  - Bangun handler `backend/internal/handler/self_audit.go` (JSON CRUD + `.xlsx` Template, Import, Export dengan Zero-PII gate) dan daftarkan di `router.go` (izin tulis diberikan ke `KODER`, `VERIFIKATOR`, `KEPALA_PENJAMINAN`).
- [ ] **4.2 Frontend `KodingIdrgView.vue` & `SelfAuditModal.vue`**:
  - Tambahkan sub-tab / section **"Self-Audit 8 Butir Pre-Submit (Non-Punitif)"** di `KodingIdrgView.vue` berdampingan dengan D05 FRM-020 resmi.
  - Form interaktif 8 butir (`Ya` / `Tidak` / `N/A`) dengan penghitung otomatis `Jumlah Temuan`, SEP autocomplete (reusing `SearchPendingClaims`), dan catatan pembelajaran.
  - Grafik **Top Temuan dari 8 Butir Self-Audit** (fokus perbaikan proses/pelatihan tim, bukan ranking hukuman) + tombol Template/Impor/Ekspor `.xlsx`.
- [ ] **4.3 Acceptance Gate Phase 4**: Role `KODER` dapat membuat & mengimpor self-audit miliknya, sementara `POST /api/v1/coding-audits` (FRM-020 resmi) tetap terkunci untuk `VERIFIKATOR` & `KEPALA_PENJAMINAN`; `jumlah_temuan` konsisten antara DB, API, dan Excel.

### Phase 5: Modul D — Daftar Periksa Kelengkapan Berkas RI Pre-Koding (Bonus 4 -> D12 Gate) & Hardening
**Tujuan**: Menutup celah hulu sebelum koding Rawat Inap dimulai dengan checklist 9 butir Bagian A + Bagian B1/B2/B3, melacak durasi pengembalian berkas kurang, dan memperkaya panel D12.

- [ ] **5.1 Backend Repository, Metrics & Handlers (`ri_document_checklists`)**:
  - Implementasikan `ListRIChecklists`, `GetRIChecklistByID`, `UpsertRIChecklist`, `UpdateRIChecklistReturn` di `postgres_toolkit.go` & `memory_toolkit.go`.
  - Validasi backend: `no_sep` WAJIB merujuk klaim `jenis_rawat = 'RI'`. Otomatis menghitung `jumlah_kurang` dan memaksa `status_berkas = 'KURANG'` jika ada item `KURANG` (serta mewajibkan `unit_tujuan_kembali` & `tgl_dikembalikan`).
  - Tambahkan `backend/internal/metrics/ri_checklist.go` dan handler `backend/internal/handler/ri_checklist.go`.
  - Integrasikan ringkasan Pre-Coding Completeness ke `GET /api/v1/dashboard/documentation` (field opsional `ri_pre_coding_checklist` agar kontrak D12 eksisting tidak berubah) serta tambahkan sinyal watchlist opsional untuk berkas `KURANG` yang belum kembali > 3 hari kerja.
- [ ] **5.2 Frontend `QueryDpjpView.vue` & `RiChecklistModal.vue`**:
  - Tambahkan sub-panel **"Pre-Coding Gate: Kelengkapan Berkas RI (Bonus 4)"** pada bagian D12 di `QueryDpjpView.vue`: KPI `% Berkas RI Lengkap Pre-Koding`, `Berkas Dikembalikan (Aktif)`, `Rata-rata Lama Kembali (Hari)`, dan daftar butir paling sering kurang.
  - Modal interaktif `RiChecklistModal.vue`: Bagian A (9 butir umum RI) + toggle kondisional Bagian B1 (Bedah), B2 (Persalinan), B3 (ICU/LOS Panjang), tombol cepat **"Tandai Kembali Lengkap"**, dan tombol cetak/salin daftar kekurangan berkas untuk dikirim ke unit asal (Zero-PII).
- [ ] **5.3 Final Verification & Security Audit**:
  - Jalankan full test suite (`go test ./...`), `npm run type-check && npm run build`, audit Zero-PII di seluruh endpoint & payload `.xlsx`, serta verifikasi A4 print layout.

---

## 6. Priority, Effort & Architectural Decisions Summary

| Urutan | Phase & Modul | Prioritas | Estimasi Effort | Dampak Operasional |
|---|---|---|---|---|
| 1 | **Phase 1**: Foundation (`000009` + `xlsxkit`) & **Modul E** (Ref Cepat iDRG) | P0 (Prasyarat + Quick Win) | ~1–1,5 hari | Menyiapkan skema & Zero-PII Excel engine + panduan cepat langsung dipakai koder. |
| 2 | **Phase 2**: **Modul B** (Tracker Pending + Titik Pencegahan + Excel Bonus 2) | P0 (Highest Daily ROI) | ~2 hari | Memperkaya alur kerja pending yang sudah aktif dipakai + eliminasi input ganda Excel. |
| 3 | **Phase 3**: **Modul C** (Query DPJP Format A/B/C + Etika Netral + Print/Copy) | P1 (High Clinical Impact) | ~1,5–2 hari | Mengurangi pending medis & menjaga kepatuhan etika koding anti-leading query. |
| 4 | **Phase 4**: **Modul A** (Self-Audit 8 Butir Pre-Submit + Excel Kit) | P1 (Preventive Quality) | ~2 hari | Menurunkan tingkat kesalahan koding sebelum klaim dikirim ke BPJS. |
| 5 | **Phase 5**: **Modul D** (Checklist Berkas RI Pre-Koding -> D12 Gate) | P2 (Upstream Completeness) | ~2 hari | Menutup bottleneck berkas RI tidak lengkap sebelum masuk antrean koder. |

### Keputusan Arsitektural Kunci untuk Konfirmasi User
1. **Migrasi Tunggal (`000009`) vs Bertahap**: Blueprint merekomendasikan 1 migrasi bersih `000009_idrg_coder_toolkit` di Phase 1 agar skema stabil dan bebas churn antar-phase (semua tabel/kolom baru bersifat additive/nullable).
2. **Kebijakan Zero-PII pada Upload Excel**: Saat user mengunggah file Excel yang masih memiliki kolom `No. RM` / `Nama Pasien`, sistem **otomatis membuang kolom PII tersebut** dan tetap memproses baris berbasis `No. SEP` (lebih ramah operasional dibanding menolak seluruh file), dengan peringatan eksplisit di UI.
3. **Pemisahan `coding_audits` (FRM-020) vs `coding_self_audits` (8 Butir)**: Keduanya dipisah agar angka resmi akurasi koding D05 (target ≥ 95% oleh Verifikator) tetap bersih dan tidak tercampur dengan catatan belajar mandiri (non-punitif) oleh Koder.
