# Rencana Pengembangan Casemix Data Hub & Live Dashboard (Persiapan iDRG Q1 2027)

- **Instansi:** RSUD Prof. dr. H. Aloei Saboe (RSAS)
- **Target Implementasi:** Kuartal I (Q1) 2027
- **Arsitektur:** Opsi B — Full Live Web Dashboard (Tanpa Ketergantungan Generator Excel)
- **Tech Stack:** Backend Golang, Frontend Vue + Vite, Database Casemix Hub (PostgreSQL/MySQL — dikunci di Gate Fase 0), 3-API Integrasi (API SIMRS Read-Only Khanza, API E-Klaim AES-256, API V-Klaim BPJS Kesehatan)
- **Dokumen Referensi:** [casemix_rsas_guide.md](./casemix_rsas_guide.md) (Katalog dokumen, parameter `SETTING`, struktur `DATA_`, dan pemetaan `D01`–`D14`)

---

## 1. Tujuan & Ruang Lingkup Arsitektur

Membangun aplikasi jembatan (*Casemix Data Hub*) dan *Live Web Dashboard* internal rumah sakit untuk mendukung persiapan transisi **iDRG 2027**, kendali mutu koding, penurunan klaim *pending*, pemantauan *cost gap*, kepatuhan dokumentasi klinis (Resume Medis ≤ 1x24 jam & Query DPJP), serta **rekonsiliasi piutang klaim** antara Instalasi Penjaminan (Casemix) dan Bagian Keuangan.

### 1.1 Batasan Ruang Lingkup (Casemix iDRG vs Anti-Fraud JKN)

- **Dalam Cakupan Rilis Q1 2027 (Gelombang 1–3):** Modul penuh **Casemix iDRG (`D01`–`D14`)**, termasuk pencatatan dan pemantauan ringkasan temuan audit serta sinyal awal potensi kecurangan pada **`D13` (`DATA_TEMUAN` / `audit_findings`)**.
- **Di Luar Cakupan Rilis Q1 2027 (Fase Lanjutan Pasca-Q1 2027):** Modul penuh **Pencegahan Kecurangan (Anti-Fraud) JKN (`DSH-001`–`DSH-006`)**—mencakup *Whistleblowing System* (WBS), Investigasi, Penetapan Sanksi, Pengaduan, Temuan Eksternal, dan Pengembalian Dana (`FRD-REG-004`, `FRD-FRM-007`, `FRD-TPL-004`)—tetap beroperasi menggunakan paket Excel/HTML offline (`Dashboard_Fraud_JKN_RS.xlsx` & `Dashboard_Fraud_JKN_RS.html`) sesuai [casemix_rsas_guide.md](./casemix_rsas_guide.md), dan direncanakan untuk evaluasi integrasi pada fase lanjutan pasca-Q1 2027.

### 1.2 Prinsip Keamanan, Privasi & Keberlanjutan Layanan

1. **Isolasi Layanan Klinis:** Penarikan data SIMRS Khanza wajib melalui API *read-only* yang mengarah ke *server* terpisah (*read-replica*), bukan membebani *database* produksi utama.
2. **Zero PII (Privasi Pasien):** Seluruh data yang disimpan di *database* Casemix Hub, ditampilkan pada grafik/*watchlist*, maupun dicetak ke PDF/CSV dilarang memuat Nama Pasien, NIK, nomor kartu peserta, atau alamat—hanya menggunakan **No. SEP** dan **Kode DPJP** (mengacu pada standar `CKL-026`).
3. **Pemisahan Worker API:** Sinkronisasi API SIMRS Khanza (lokal), API E-Klaim AES-256 (lokal), dan API V-Klaim BPJS (eksternal/internet) berjalan pada 3 *background worker* independen agar gangguan satu sistem tidak melumpuhkan sistem lain.
4. **RBAC & Audit Trail:** Akun pribadi per pengguna tanpa berbagi kata sandi, diajukan melalui `FRM-024`, dicatat pada `REG-024` untuk review triwulanan, serta mencatat *audit log* setiap perubahan data.

---

## 2. Peta Jalan Pengembangan (Phased Release — 1 Fase Fondasi + 3 Gelombang)

| Fase / Gelombang | Rentang Waktu | Fokus Utama | Deliverable Utama |
| :--- | :--- | :--- | :--- |
| **Fase 0: Fondasi & Infrastruktur** | 15 – 21 Des 2026 | Kesiapan *read-replica*, endpoint baru API Khanza, skema DB Casemix, kredensial API, & SK/Rencana Transisi (`TPL-005`). | Endpoint `/api/v1/casemix/episodes` aktif; DB Casemix siap; `TPL-005` disahkan Direksi. |
| **Gelombang 1: Data Hulu & Baseline** | 22 Des 2026 – 25 Jan 2027 | 3 *Worker* API Golang, RBAC, Master `SETTING`/`LIST`, Tab Ringkasan (`D01`, `D02`), Cost Gap & LOS (`D09`, `D11`), Resume ≤ 24 Jam (`D12`). | Dashboard *live* perdana tayang; paparan *baseline* Cost Gap & Resume ≤ 24 jam ke Direksi & Komite Medik. |
| **Gelombang 2: Operasional Casemix & iDRG** | 26 Jan – 22 Feb 2027 | Form operasional (`Pending`, `Dispute`, `Query DPJP`, `Koding Paralel iDRG`), Tab Pending & Umur (`D03`, `D04`), Koding & iDRG (`D05`–`D07`), Dokumentasi (`D08`). | Unit Casemix bekerja penuh di web; simulasi dampak iDRG & *severity drop* terpantau. |
| **Gelombang 3: Rekonsiliasi, Audit & SDM** | 23 Feb – 25 Mar 2027 | Modul Rekonsiliasi & Piutang (`D10` / `REG-015`), Audit & Temuan (`D13`), Produktivitas Koder (`D14`), Cetak PDF & Export CSV Keuangan/SPI, Audit Keamanan. | Seluruh 14 dashboard lengkap; rekonsiliasi Casemix–Keuangan berjalan; evaluasi kesiapan iDRG (`CKL-027`). |

---

## 3. Keputusan Teknis & Aturan Bisnis (Gate Fase 0)

> **Status Gate Fase 0:** **TERKUNCI (LOCKED)** sesuai Master PRD Blueprint di [`../.claude/plans/casemix-idrg-2027/index.md`](../.claude/plans/casemix-idrg-2027/index.md) beserta spesifikasi teknis [`erd_postgres.md`](../.claude/plans/casemix-idrg-2027/erd_postgres.md), [`api_contracts.md`](../.claude/plans/casemix-idrg-2027/api_contracts.md), dan [`metrics_d01_d14.md`](../.claude/plans/casemix-idrg-2027/metrics_d01_d14.md).

- [x] **1. Penguncian Tech Stack:** Database utama **PostgreSQL 16+**, lapisan agregasi **PostgreSQL Materialized Views (`REFRESH MATERIALIZED VIEW CONCURRENTLY`) + Summary Tables** (tanpa Redis), dan frontend **Vue 3 + TypeScript + Vite + Tailwind CSS + Apache ECharts** dalam struktur monorepo (Docker Compose + opsi *single-binary*).
- [x] **2. Kontrak API & Skema Data:** Spesifikasi `GET /api/v1/casemix/episodes` (*pluggable* `SIMRSProvider`: HTTP API utama, Direct Read-Only MySQL *read-replica*, dan Mock dev) dikunci; seluruh nilai moneter wajib **`BIGINT`** (rupiah utuh, dilarang `FLOAT`/`DOUBLE`); strategi *idempotency/upsert* berbasis `no_sep`, *exponential backoff retry*, *rate-limit*, dan kepemilikan kolom untuk 3 *worker* API telah ditetapkan.
- [x] **3. Aturan Zero PII vs Readmisi ≤ 30 Hari:** Perhitungan `is_readmisi_30_hari` & `hari_sejak_pulang_terakhir` dikunci di sisi sumber (**SIMRS Khanza / query read-replica**); `casemix_hub` tidak menyimpan No. RM, NIK, Nama Pasien, No. Kartu BPJS, maupun alamat (*Zero PII* total, termasuk strip PII *in-memory* pada Worker C V-Klaim).
- [x] **4. Batas Umur Klaim (`D04`) & Standar Hari:** Ambang `D04` konfigurabel via `system_settings` dengan default **Hijau `0–30`**, **Kuning `31–60`**, **Oranye `61–120`**, **Merah `121–180`**, **Kedaluwarsa `>180` hari** (**hari kalender**); **hari kalender** berlaku untuk umur klaim & jatuh tempo BPJS (`D04`, `D10`), sedangkan **hari kerja** (memperhitungkan tabel `public_holidays`) berlaku untuk SLA internal pending (3 hari kerja Admin/Koding; 5 hari kerja Medis yang mencakup 2 hari kerja pertama telaah DPJP `FRM-016`).
- [x] **5. Feature Flag iDRG & Acuan Rumus `D01`–`D14`:** *Feature flag* `ENABLE_IDRG` dengan *graceful fallback* pada `D06`–`D07` saat kolom iDRG `NULL` serta client kriptografi asli + Mock Adapter (Worker B E-Klaim & Worker C V-Klaim) telah dikunci, disertai rumus matematis formal dan *unit test vectors* `D01`–`D14` pada `metrics_d01_d14.md`.

---

## 4. Rincian Langkah & Task Pengembangan

### Fase 0: Fondasi, Infrastruktur & Tata Kelola Awal (15 – 21 Des 2026)

#### Infrastruktur & Database
- [ ] Verifikasi *server* API SIMRS *read-only* benar-benar terhubung ke *database read-replica* Khanza (bukan DB produksi).
- [ ] Siapkan *database* khusus `casemix_hub` (PostgreSQL/MySQL sesuai keputusan Gate Fase 0) dan jadwalkan *backup* harian terenkripsi.
- [ ] Konfigurasi *environment variables* (`.env`) di *server* untuk menyimpan kredensial API SIMRS, *Secret Key* AES-256 E-Klaim, serta `ConsID`/`SecretKey`/`UserKey` V-Klaim (dilarang *hardcode* di Git).
- [ ] Atur isolasi jaringan / *IP whitelisting* antar *server* internal (API Khanza, E-Klaim, dan Casemix Hub).

#### API SIMRS Read-Only (Khanza)
- [ ] Verifikasi nama tabel & kolom aktual di Khanza RSAS (`bridging_sep`, `reg_periksa`, `kamar_inap`, `billing`, `resume_pasien_ranap`, `dokter`, `spesialis`).
- [ ] Pastikan *timestamp* finalisasi/tanda tangan elektronik DPJP pada tabel resume medis digunakan sebagai acuan hitung `is_resume_24_jam`.
- [ ] Tambah endpoint `GET /api/v1/casemix/episodes` (dengan *pagination* & batas rentang tanggal) dan `GET /api/v1/casemix/episodes/{no_sep}` tanpa data PII pasien.
- [ ] Pastikan *index* database aktif pada `kamar_inap(tgl_keluar)`, `reg_periksa(no_rkm_medis, status_lanjut)`, dan `billing(no_rawat)`.

#### Tata Kelola Non-IT (Manajemen & Casemix)
- [ ] Ajukan dan sahkan **Rencana Transisi iDRG (`TPL-005`)** oleh Direktur RSAS.
- [ ] Tetapkan 2–3 SMF rawat inap prioritas beserta *Champion CDI*.
- [ ] Susun daftar akun awal pengguna & *service account* menggunakan `FRM-024` untuk dicatat pada `REG-024`.

---

### Gelombang 1: Sinkronisasi 3-API & Dashboard Data Hulu (22 Des 2026 – 25 Jan 2027)

#### Backend (Golang)
- [ ] Buat migrasi skema tabel inti: `claims` (kolom iDRG diset *nullable*, kolom moneter bertipe `BIGINT`/`NUMERIC`), `settings`, `master_lists`, `users`, `sync_logs`, dan `audit_logs`.
- [ ] Bangun **Worker A (SIMRS Read-Only):** tarik episode pulang, SMF, biaya riil, LOS, readmisi ≤ 30 hari, dan resume ≤ 24 jam secara *incremental*.
- [ ] Bangun **Worker B (E-Klaim AES-256):** modul kriptografi AES-256-CBC + HMAC-SHA256; tarik kelompok kasus, *severity*, dan tarif INA-CBG dengan pola *adapter* (siap ditambah *endpoint* iDRG saat tersedia) serta *rate limiting*.
- [ ] Bangun **Worker C (V-Klaim BPJS):** modul dekripsi AES-256 + dekompresi LZ-String; *worker* asinkron terjadwal untuk *update* `status_klaim` & `nilai_disetujui` serta pembuangan PII sejak *ingestion*.
- [ ] Bangun sistem autentikasi & RBAC (Direksi, Kepala Penjaminan, Ketua SMF terfilter per SMF, Koder, Verifikator, Keuangan, Admin IT).
- [ ] Bangun *summary tables* / *materialized views* atau *caching layer* (Redis) sesuai keputusan Gate Fase 0 untuk agregasi cepat `D01`, `D02`, `D09`, `D11`, `D12`.
- [ ] Tulis *automated unit test* untuk seluruh rumus indikator utama (Cost Gap, ALOS, Readmisi, Resume ≤ 24 jam).

#### Frontend (Vue + Vite)
- [ ] Setup *project scaffold* Vue + Vite, *routing*, manajemen *state*, pustaka grafik (Chart.js / ECharts sesuai keputusan Gate Fase 0), dan *interceptor* autentikasi.
- [ ] Bangun halaman Login, Manajemen Pengguna (RBAC), Monitoring Status 3 Worker, serta halaman Pengaturan (`SETTING` & `LIST`).
- [ ] Bangun **Tab Ringkasan (`D01`, `D02`):** KPI nilai klaim diajukan vs disetujui, status klaim bulanan, dan struktur *Watchlist* prioritas.
- [ ] Bangun **Tab Biaya & Piutang — Bagian 1 (`D09` Cost Gap, `D11` LOS & Readmisi):** grafik kelompok kasus paling merugi dan tren ALOS/readmisi per SMF.
- [ ] Bangun **Tab Dokumentasi — Bagian 1 (`D12` Resume ≤ 24 Jam):** grafik kepatuhan per SMF terhadap target 90%.

#### QA & Operasional
- [ ] UAT Gelombang 1 dengan data riil Desember 2026 bersama Koordinator Koder.
- [ ] Paparan *baseline* Cost Gap & Resume ≤ 24 Jam ke Direksi (`TPL-013`) dan Komite Medik (`TPL-022`).

---

### Gelombang 2: Operasional Casemix & Persiapan iDRG (26 Jan – 22 Feb 2027)

#### Backend (Golang)
- [ ] Tambah tabel & API CRUD untuk `claim_pendings` (`REG-011`/`REG-012`), `claim_disputes` (`REG-013`), `dpjp_queries` (`REG-003`), dan `coding_audits` (`REG-019`).
- [ ] Bangun *endpoint* input & pembaruan **Koding Paralel iDRG (`FRM-006` / `REG-004`)** pada tabel `claims` (kode, severity, tarif simulasi iDRG, kategori penyebab beda `D`/`S`/`A`).
- [ ] Bangun logika hitung otomatis: tenggat internal pending (3 hari admin/koding, 5 hari medis), umur klaim belum terkirim (Hijau/Kuning/Oranye/Merah/Kedaluwarsa), SLA respons *query* DPJP (48 jam), *severity turun di iDRG*, dan *unit test* rumus.

#### Frontend (Vue + Vite)
- [ ] Bangun form kerja operasional (*auto-fill* via No. SEP): Input Pending, Update Hasil Pending, Input Dispute, Input Query DPJP, dan Form Koding Paralel iDRG.
- [ ] Bangun **Tab Pending & Umur (`D03`, `D04`):** filter chip kategori, pareto penyebab & unit asal, umur klaim belum terkirim per SMF, dan daftar pending terbuka.
- [ ] Bangun **Tab Koding & iDRG (`D05`, `D06`, `D07`):** akurasi per koder, simulasi tarif iDRG vs INA-CBG per SMF, deteksi *severity turun*, dan distribusi *severity* I/II/III (dengan *graceful fallback* jika iDRG belum aktif).
- [ ] Lengkapi **Tab Dokumentasi (`D08` Query DPJP):** ketepatan respons ≤ 48 jam, rata-rata jam respons, dan daftar *query* terbuka lewat batas.
- [ ] Hubungkan sinyal merah Pending, Umur Klaim > 60 hari, Dispute > 60 hari, dan Query > 48 jam ke **Watchlist Tab Ringkasan**.

#### Tata Kelola Non-IT
- [ ] Pelatihan iDRG seluruh koder & verifikator (`REG-022`).
- [ ] Mulai koding paralel (`REG-004`) pada 2–3 SMF prioritas (atau segera saat *grouper* iDRG tersedia) serta aktivasi SLA *query* DPJP 48 jam.

---

### Gelombang 3: Rekonsiliasi Keuangan, Audit, SDM & Go-Live Penuh (23 Feb – 25 Mar 2027)

#### Backend (Golang)
- [ ] Tambah tabel & API `claim_reconciliations` (`REG-015` / `D10`), `audit_findings` (`DATA_TEMUAN` / `D13`), dan `coder_productivities` (`DATA_KODER` / `D14`).
- [ ] Terapkan aturan validasi ketat Rekonsiliasi:
  - Pemisahan hak akses: Casemix mengisi Pengajuan & BA; Keuangan mengisi `nilai_dibayar` & `tgl_bayar`.
  - Validasi wajib isi `penjelasan_selisih` jika `nilai_diajukan - nilai_disetujui_ba != 0` sebelum *closing* bulanan.
  - Perhitungan otomatis jatuh tempo pembayaran (`tgl_ba + N hari` sesuai PKS di `SETTING`) dan nilai piutang.
- [ ] Bangun *endpoint* ekspor CSV khusus Bagian Keuangan & SPI untuk rekonsiliasi piutang bulanan (tetap *Zero PII*).

#### Frontend (Vue + Vite)
- [ ] Bangun modul **Rekonsiliasi & Piutang (`D10`):** alur persetujuan berjenjang (`DRAFT` → `VERIFIED_KEU` → `APPROVED_CMX`), status jatuh tempo, dan umur piutang.
- [ ] Bangun **Tab Audit & SDM (`D13`, `D14`):** daftar temuan audit/verifikasi/sinyal *fraud* lintas tahun beserta tenggat, serta produktivitas (RI/RJ per hari) dan jam lembur koder.
- [ ] Bangun fitur **Cetak PDF (`@media print`)** yang rapi per tab untuk lampiran rapat Direksi bulanan dan arsip audit.
- [ ] Bangun mesin narasi **"Jawaban Singkat"** otomatis di setiap tab berdasarkan data yang sedang tampil.

#### Keamanan, UAT Akhir & Evaluasi Q1 2027
- [ ] Uji penetrasi ringan / audit keamanan: cek celah kebocoran PII, validasi RBAC antar peran (termasuk isolasi data antar SMF), dan verifikasi *audit trail*.
- [ ] Uji coba *closing* rekonsiliasi bulanan bersama Bagian Keuangan (siklus tanggal 6–20).
- [ ] Lakukan review hak akses (`REG-024`) dan evaluasi akhir menggunakan **Checklist Kesiapan Rumah Sakit Menuju iDRG (`CKL-027`)** serta **Checklist Kerahasiaan Data Klaim (`CKL-026`)**.

---

## 5. Siklus Operasional & Evaluasi Berkelanjutan (Iterate)

- **Mingguan (Casemix + IT):** Tinjau *Watchlist* merah di Tab Ringkasan (pending lewat tenggat, piutang lewat jatuh tempo, berkas belum terkirim > 60 hari, *query* DPJP > 48 jam) dan cek kesehatan `sync_logs` 3 API.
- **Bulanan (Direksi & Komite Medik):** Paparan kinerja bulanan dari Tab Ringkasan, evaluasi *Cost Gap* untuk *review clinical pathway* (`FRM-030`), serta pengiriman memo umpan balik dokumentasi (`TPL-023` / `FRM-028`) ke SMF.
- **Triwulanan:** Audit hak akses aplikasi (`REG-024`), pembaruan regulasi iDRG Kemenkes/BPJS (`REG-023`), serta evaluasi kesiapan iDRG (`CKL-027`).
