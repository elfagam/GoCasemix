# Panduan Sistem Casemix_RSAS (iDRG & Anti-Fraud JKN)

Dokumen ini merangkum seluruh komponen operasional dan analitik dari sistem referensi **Casemix_RSAS** di RSUD Prof. dr. H. Aloei Saboe (RSAS):

1. **Dashboard Koder & Casemix RS (iDRG) Automation System**
2. **Dashboard Pencegahan Kecurangan (Fraud) JKN Rumah Sakit**
3. **Katalog Dokumen Operasional & Konvensi Penamaan (Formulir, Checklist, Register, Dashboard, dan Template)**

> **Keterkaitan Dokumen:** Spesifikasi arsitektur web *live*, jadwal implementasi bertahap (Q1 2027), dan keputusan teknis praimplementasi dijelaskan pada [rencana_pengembangan_casemix_idrg_2027.md](./rencana_pengembangan_casemix_idrg_2027.md).

---

## Bagian 1: Dashboard Koder & Casemix RS (iDRG)

### 1.1 Paket & Alur Kerja

Sistem ini dirancang untuk memantau kinerja klaim JKN secara mingguan dan bulanan—mulai dari klaim *pending*, umur klaim dan risiko kedaluwarsa, akurasi koding, simulasi transisi iDRG vs INA-CBG, kepatuhan dokumentasi DPJP, *cost gap*, piutang, hingga produktivitas koder.

- **File Template:** `Dashboard_Koder_Casemix_RS.xlsx` (berisi `SETTING`, `LIST`, 8 sheet `DATA_`, dan 14 sheet rumus `D01`–`D14`).
- **File Interaktif:** `Dashboard_Koder_Casemix_RS.html` (6 tab interaktif, filter lintas grafik, *watchlist*, dan narasi Jawaban Singkat otomatis; diproses lokal di *browser* tanpa mengunggah data ke *server* luar).

### 1.2 Parameter Kunci (`SETTING`)

| Parameter | Acuan Standar | Fungsi |
| :--- | :--- | :--- |
| Target Rasio Pending (maks.) | ≤ 5% | Garis target grafik rasio pending |
| Target Akurasi Koding | ≥ 95% | Garis target akurasi tim & per koder (`D05`) |
| Target Resume ≤ 1x24 jam | ≥ 90% | Target kepatuhan dokumentasi rawat inap per SMF (`D12`) |
| Tenggat Internal Pending Admin/Koding | 3 hari | `Tgl Umpan Balik + N hari` |
| Tenggat Internal Pending Medis | 5 hari | Khusus pending kategori Medis (butuh telaah DPJP) |
| Batas Respons Query DPJP | 48 jam | Batas ketepatan respons *query* (`D08`) |
| Jangka Waktu Pembayaran setelah BA | 15 hari | `Tgl BA + N hari` (disesuaikan PKS BPJS) |
| Batas Kedaluwarsa Klaim | 180 hari | Batas sejak pulang untuk episode belum terkirim (`D04`) |
| Ambang LOS Panjang Rawat Inap | 10 hari | Penanda episode LOS panjang (`D11`) |
| Hari Peringatan Dini | 14 hari | Penanda temuan segera jatuh tempo di *watchlist* |

> **Catatan Standar Hari:** Konvensi eksak hari kalender vs hari kerja (termasuk penyelarasan tenggat internal pending medis 5 hari dengan telaah medis DPJP 2 hari kerja pada `FRM-016`) serta batas hari kategori warna umur klaim `D04` dikunci pada Gate Fase 0 di `rencana_pengembangan_casemix_idrg_2027.md`.

### 1.3 Struktur 8 Sheet Input (`DATA_`)

Header berada di **baris 5** dan data dimulai di **baris 6** (kolom biru = input; kolom abu-abu = rumus otomatis):

1. **`DATA_KLAIM` (1 baris = 1 SEP):** No. SEP, Tgl Pulang, Jenis Rawat, SMF, Kelas, Koder, Kelompok Kasus, Severity INA-CBG, Tarif INA-CBG, Severity iDRG *(opsional)*, Tarif iDRG Simulasi *(opsional)*, Biaya Riil RS, LOS, Resume ≤ 24 Jam, Readmisi ≤ 30 Hari, Tgl Kirim Klaim, Status Klaim, Nilai Disetujui.
2. **`DATA_PENDING`:** No, No. SEP (harus identik dengan `DATA_KLAIM`), Tgl Umpan Balik, Kategori, Penyebab, Unit Asal, Nilai Klaim, PIC, Tgl Selesai, Hasil.
3. **`DATA_QUERY`:** No, Waktu Query (`dd/mm/yyyy HH:mm`), SMF, DPJP, Isu, Waktu Jawab, Kode Berubah.
4. **`DATA_AUDIT`:** Bulan, Tahun, Koder, Sampel, Benar, Salah Berdampak Tarif, Kesalahan Utama.
5. **`DATA_DISPUTE`:** No, Tgl Ajukan, Pokok Perbedaan, SMF, Jumlah Kasus, Nilai Diajukan, Tingkat, Status, Nilai Disetujui, Tgl Keputusan.
6. **`DATA_BAYAR`:** Bulan Pelayanan, Tahun, Nilai Diajukan, Nilai Disetujui BA, Tgl Kirim, Tgl BA, Nilai Dibayar, Tgl Bayar.
7. **`DATA_TEMUAN`:** ID, Tanggal, Sumber, Temuan (tanpa identitas pasien), Kategori, Nilai Dampak, PIC, Tenggat, Status.
8. **`DATA_KODER`:** Bulan, Tahun, Koder, Jenjang, Hari Kerja, Berkas RI Dikoding, Berkas RJ Dikoding, Pending Dijawab, Jam Lembur.

### 1.4 Pemetaan 14 Dashboard (`D01`–`D14`) ke 6 Tab Web

| Kode | Nama Dashboard | Tab Web | Sumber Data |
| :--- | :--- | :--- | :--- |
| `D01` | Ringkasan Kinerja Klaim JKN | Ringkasan | `DATA_KLAIM`, `DATA_AUDIT` |
| `D02` | Status Klaim Bulanan (Layak, Pending, Dispute) | Ringkasan | `DATA_KLAIM` |
| `D03` | Klaim Pending per Penyebab dan Unit | Pending & Umur | `DATA_PENDING`, `DATA_DISPUTE` |
| `D04` | Umur Klaim dan Risiko Kedaluwarsa | Pending & Umur | `DATA_KLAIM` |
| `D05` | Akurasi Koding per Koder | Koding & iDRG | `DATA_AUDIT` |
| `D06` | Simulasi Tarif iDRG vs INA-CBG | Koding & iDRG | `DATA_KLAIM` |
| `D07` | Distribusi Severity Level | Koding & iDRG | `DATA_KLAIM` |
| `D08` | Query Koder dan Respons DPJP | Dokumentasi | `DATA_QUERY` |
| `D09` | Cost Gap per Kasus dan per SMF | Biaya & Piutang | `DATA_KLAIM` |
| `D10` | Rekonsiliasi dan Piutang Klaim | Biaya & Piutang | `DATA_BAYAR` |
| `D11` | Length of Stay dan Readmisi | Biaya & Piutang | `DATA_KLAIM` |
| `D12` | Kelengkapan Resume Medis per SMF | Dokumentasi | `DATA_KLAIM`, `DATA_QUERY` |
| `D13` | Temuan Audit dan Potensi Kecurangan | Audit & SDM | `DATA_TEMUAN` |
| `D14` | Produktivitas dan Beban Kerja Koder | Audit & SDM | `DATA_KODER` |

---

## Bagian 2: Dashboard Pencegahan Kecurangan (Fraud) JKN RS

### 2.1 Prinsip & Paket

Alat pemantauan Tim Pencegahan Kecurangan JKN (Tim PK-JKN) sesuai **Permenkes No. 16 Tahun 2019**.

- **Prinsip Utama:** *Red flag* dan penandaan adalah sinyal untuk ditelusuri, bukan bukti kecurangan. Kesimpulan, sanksi, dan pengembalian dana hanya ditetapkan melalui investigasi dan keputusan Direktur.
- **Privasi Data (Zero PII):** Dilarang memasukkan nama pasien, NIK, nama pelapor, atau terlapor ke dalam Excel/Dashboard (gunakan kode DPJP, kode WBS, kode kasus, dan kode pihak).
- **File Template:** `Dashboard_Fraud_JKN_RS.xlsx` (`SETTING`, `LIST`, 12 sheet `DATA_`, 6 sheet rumus `D01`–`D06`).
- **File Interaktif:** `Dashboard_Fraud_JKN_RS.html` (7 tab interaktif offline).
- **Status Integrasi Web:** Pada implementasi *Live Web Dashboard* Q1 2027, modul penuh Anti-Fraud JKN (`DSH-001`–`DSH-006`) tetap berjalan menggunakan paket Excel/HTML offline (di luar cakupan Gelombang 1–3) atau masuk fase pengembangan lanjutan pasca-Q1 2027; hanya ringkasan temuan audit & sinyal potensi kecurangan (`D13`) yang ditampilkan pada *Live Web Dashboard* Casemix.

### 2.2 Pemetaan 6 Dashboard (`DSH-001`–`DSH-006`) & 7 Tab

| Kode | Sheet Excel | Tab HTML | Sumber Data Utama |
| :--- | :--- | :--- | :--- |
| `DSH-001` | `D01_RINGKASAN` | Ringkasan Program; Risiko, Edukasi & Tindak Lanjut | Gabungan seluruh indikator, `DATA_RISIKO`, `DATA_EDUKASI`, `DATA_TINDAKLANJUT` |
| `DSH-002` | `D02_RED_FLAGS` | Red Flags Klaim | `DATA_REDFLAG` (`FRD-REG-004`) |
| `DSH-003` | `D03_SEVERITY_READMISI` | Severity & Readmisi | `DATA_KLAIM` (agregat bulanan per SMF) |
| `DSH-004` | `D04_AUDIT_KLAIM` | Audit Klaim Internal | `DATA_AUDIT` (`FRD-FRM-007`) |
| `DSH-005` | `D05_LAPORAN_INVESTIGASI` | WBS, Investigasi & Sanksi | `DATA_WBS`, `DATA_INVESTIGASI`, `DATA_SANKSI`, `DATA_PENGADUAN` |
| `DSH-006` | `D06_EKSTERNAL_PENGEMBALIAN` | Temuan Eksternal & Pengembalian | `DATA_EKSTERNAL`, `DATA_PENGEMBALIAN` |

### 2.3 Siklus Data Bulanan Tim PK-JKN

- **Tanggal 1–5:** Tarik data klaim bulan lalu; isi `DATA_KLAIM` per SMF.
- **Tanggal 5–10:** Analisis *red flag*; salin ke `DATA_REDFLAG`; perbarui tanggal laporan di `SETTING`.
- **Tanggal 10–25:** Audit sampel acak & berbasis risiko; isi `DATA_AUDIT` per berkas.
- **Saat Terjadi:** Catat laporan WBS, investigasi, sanksi, pemeriksaan eksternal, pengembalian, dan pengaduan pada hari yang sama.
- **Sebelum Tanggal 15:** Muat Excel ke HTML, susun Laporan Bulanan Tim (`FRD-TPL-004`), dan simpan arsip bulanan sebagai bukti keberfungsian tim untuk Dinkes/Tim PK-JKN/BPKP.

---

## Bagian 3: Katalog Dokumen Operasional & Konvensi Penamaan

### 3.1 Konvensi Penamaan (Namespace) & Disambiguasi Kode Lintas-Modul

Untuk menghindari tabrakan nomor antara dokumen operasional **Unit Casemix (iDRG)** dan **Tim PK-JKN (Anti-Fraud JKN)**, seluruh referensi menggunakan konvensi *namespace* berikut:

- **Modul Casemix (iDRG):** Menggunakan kode baku tanpa awalan modul (`FRM-xxx`, `CKL-xxx`, `REG-xxx`, `TPL-xxx`, dan dashboard `D01`–`D14`).
- **Modul Anti-Fraud JKN (Tim PK-JKN):** Menggunakan awalan **`FRD-`** untuk dokumen pendukung (`FRD-FRM-xxx`, `FRD-REG-xxx`, `FRD-TPL-xxx`) dan kode dashboard `DSH-001`–`DSH-006`.

| Kode Baru (Namespace) | Kode Lama (Excel Anti-Fraud) | Modul Pemilik | Nama Dokumen | Disambiguasi terhadap Modul Casemix |
| :--- | :--- | :--- | :--- | :--- |
| `FRD-REG-004` | `REG-004` | Anti-Fraud JKN | Register Red Flags Klaim (`DATA_REDFLAG`) | Berbeda dari `REG-004` Casemix (Kasus Koding Paralel INA-CBG dan iDRG) |
| `FRD-FRM-007` | `FRM-007` | Anti-Fraud JKN | Formulir Audit Klaim Internal Tim PK-JKN (`DATA_AUDIT`) | Berbeda dari seri `FRM` Casemix (audit koding Casemix menggunakan `FRM-020`) |
| `FRD-TPL-004` | `TPL-004` | Anti-Fraud JKN | Template Laporan Bulanan Tim PK-JKN | Berbeda dari `TPL-004` Casemix (Program Kerja Tahunan Unit Casemix) |

### 3.2 Formulir Casemix (`FRM`)

- `FRM-001` — Lembar Kerja Koding Rawat Inap (Diagnosis, Prosedur, Reseleksi, Hasil Grouping INA-CBG & iDRG)
- `FRM-002` — Lembar Kerja Koding Rawat Jalan
- `FRM-003` — Query Koder kepada DPJP (tenggat 2x24 jam)
- `FRM-004` — Klarifikasi Diagnosis dan Tindakan (bila ada pertentangan antar dokumen)
- `FRM-006` — Lembar Kerja Koding Paralel INA-CBG dan iDRG (penyebab beda: `D` Dokumentasi, `S` Spesifisitas, `A` Aturan Grouper)
- `FRM-010` — Pengajuan Special CMG dan Top Up
- `FRM-011` — Rekap Pengajuan Klaim Bulanan
- `FRM-016` — Telaah Medis Klaim Pending oleh DPJP (tenggat 2 hari kerja)
- `FRM-017` — Pengajuan Klaim Dispute
- `FRM-020` — Lembar Audit Koding Internal
- `FRM-023` — Pernyataan Kerahasiaan dan Integritas Koder
- `FRM-024` — Permintaan Akses Aplikasi E-Klaim dan SIMRS
- `FRM-025` — Permintaan Pelepasan Informasi Rekam Medis
- `FRM-026` — Rekap Kinerja Harian Koder
- `FRM-027` — Analisis Cost Gap per Kasus
- `FRM-028` — Umpan Balik Dokumentasi kepada SMF
- `FRM-029` — Evaluasi Kompetensi Koder
- `FRM-030` — Usulan Perbaikan Clinical Pathway

### 3.3 Checklist Casemix (`CKL`)

- `CKL-007` — Penetapan Diagnosis Utama & Reseleksi
- `CKL-008` — Koding Diagnosis Sekunder dan Komorbiditas
- `CKL-009` — Koding Prosedur
- `CKL-010` — Severity Level iDRG (verifikasi 100% Severity III)
- `CKL-011` — Koding Paralel INA-CBG dan iDRG
- `CKL-017` — Validasi File Klaim Sebelum Pengiriman (anti-duplikasi SEP)
- `CKL-019` — Jawaban Klaim Pending
- `CKL-020` — Berkas Pendukung Dispute
- `CKL-026` — Kepatuhan Kerahasiaan Data Klaim (perilaku, akun pribadi, review akses triwulanan, *backup* terenkripsi)
- `CKL-027` — Kesiapan Rumah Sakit Menuju iDRG (SDM, koding paralel ≥ 95%, simulasi tarif, sinkronisasi kode)
- `CKL-028` — Onboarding Koder Baru

### 3.4 Register Casemix (`REG`)

> **Catatan:** Item bertanda *(tambahan fase web/operasional)* merupakan register operasional yang disinkronkan dari rencana implementasi *Live Web Dashboard* (`rencana_pengembangan_casemix_idrg_2027.md`).

- `REG-003` — Query Koder dan Status Respons DPJP
- `REG-004` — Kasus Koding Paralel INA-CBG dan iDRG
- `REG-008` — Special CMG dan Top Up
- `REG-011` — Pemantauan Klaim Pending Masuk *(tambahan fase web/operasional — sumber `claim_pendings` bersama `REG-012`)*
- `REG-012` — Jawaban Pending dan Hasilnya
- `REG-013` — Pengajuan dan Status Klaim Dispute *(tambahan fase web/operasional — sumber `claim_disputes`)*
- `REG-015` — Rekonsiliasi dan Piutang Klaim JKN *(tambahan fase web/operasional — sumber `claim_reconciliations` / `D10`)*
- `REG-017` — Cost Gap per Kasus dan per SMF
- `REG-019` — Audit Koding Internal dan Akurasi per Koder
- `REG-022` — Pelatihan dan Kompetensi Koder (target ≥ 20 jam/tahun)
- `REG-023` — Pembaruan Regulasi Casemix & iDRG Kemenkes/BPJS *(tambahan fase web/operasional — ditinjau triwulanan)*
- `REG-024` — Hak Akses Aplikasi E-Klaim, SIMRS, dan Casemix Hub *(tambahan fase web/operasional — dari `FRM-024`, ditinjau triwulanan)*
- `REG-025` — Lesson Learned Klaim

### 3.5 Template Casemix (`TPL`)

> **Catatan:** Item bertanda *(tambahan fase web/operasional)* merupakan template operasional yang disinkronkan dari rencana implementasi *Live Web Dashboard* (`rencana_pengembangan_casemix_idrg_2027.md`).

- `TPL-001` — SK Pembentukan Unit Casemix / Instalasi Penjaminan
- `TPL-003` — Uraian Tugas Koder dan Verifikator Internal
- `TPL-004` — Program Kerja Tahunan Unit Casemix
- `TPL-005` — Rencana Transisi Rumah Sakit ke iDRG
- `TPL-008` — Surat Pengajuan Klaim Dispute
- `TPL-013` — Bahan Paparan / Laporan Kinerja Klaim kepada Direksi *(tambahan fase web/operasional — digunakan pada paparan baseline Gelombang 1)*
- `TPL-015` — Laporan Cost Gap dan Rekomendasi Kendali Biaya Triwulanan
- `TPL-017` — Laporan Simulasi Dampak iDRG Bulanan
- `TPL-018` — Laporan Tahunan Unit Casemix
- `TPL-019` — Materi Sosialisasi Resume Medis untuk DPJP (15 Menit)
- `TPL-020` — Materi Edukasi Dokumentasi untuk Perawat
- `TPL-021` — Materi Orientasi Koder Baru
- `TPL-022` — Bahan Paparan Kinerja Klaim di Rapat Komite Medik
- `TPL-023` — Memo Umpan Balik Dokumentasi kepada SMF
- `TPL-025` — Jadwal Penutupan Klaim Bulanan
- `TPL-026` — Pembagian Beban Kerja Koder Mingguan
- `TPL-027` — Rencana Pelatihan Koder Tahunan
- `TPL-029` — Pakta Integritas Koder dan Tim Casemix
- `TPL-030` — Daftar Kode Diagnosis dan Prosedur Tersering Rumah Sakit
