# Kontrak API Eksternal (3 Worker) & REST API Internal (`casemix_hub`)

- **Base Path Internal:** `/api/v1`
- **Format:** `application/json; charset=utf-8` (ISO-8601 UTC `RFC3339` untuk timestamp, `YYYY-MM-DD` untuk tanggal)
- **Tipe Moneter JSON:** Seluruh nominal rupiah dikirim sebagai **integer 64-bit (`int64` / Rupiah utuh)** — DILARANG angka desimal *floating-point* untuk rupiah.
- **Invarian Zero PII:** Seluruh kontrak request/response, header, dan CSV export **DILARANG** memuat `nama_pasien`, `nik`, `no_rkm_medis`, `no_kartu`, `alamat`, atau `tgl_lahir`.

---

## 1. Kontrak Adapter Eksternal (Pluggable Interfaces)

### 1.1 Worker A — `SIMRSProvider` (SIMRS Khanza Read-Only)

```go
type SIMRSProvider interface {
    FetchEpisodes(ctx context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error)
    FetchEpisodeBySEP(ctx context.Context, noSEP string) (*SIMRSEpisode, error)
    HealthCheck(ctx context.Context) error
}
```
Tiga implementasi adapter yang didukung via `SIMRS_ADAPTER_MODE=http|mysql_ro|mock`:
1. **`http` (Kontrak Utama Produksi):** Memanggil API SIMRS Khanza Read-Only.
2. **`mysql_ro` (Alternatif Direct Read-Replica):** Koneksi `SELECT`-only ke *read-replica* MySQL Khanza (user DB hanya punya hak `SELECT` pada `bridging_sep`, `reg_periksa`, `kamar_inap`, `billing`, `resume_pasien_ranap`, `dokter`, `spesialis`). Perhitungan `is_readmisi_30_hari` & `hari_sejak_pulang_terakhir` dilakukan di dalam SQL *subquery* atas `no_rkm_medis` **tanpa pernah memasukkan `no_rkm_medis` ke klausa `SELECT`**.
3. **`mock` (Dev/CI):** Generator episode deterministik untuk pengujian lokal dan CI/CD.

#### Kontrak HTTP Utama: `GET /api/v1/casemix/episodes`
- **Auth:** `Authorization: Bearer <SIMRS_API_TOKEN>` + IP Whitelist internal.
- **Query Parameters:**
  - `updated_since` *(opsional, RFC3339)*: Watermark incremental untuk menarik episode yang berubah sejak sinkronisasi terakhir.
  - `tgl_pulang_from` *(opsional, YYYY-MM-DD)* & `tgl_pulang_to` *(opsional, YYYY-MM-DD)*: Batas rentang tanggal maksimal **93 hari** per permintaan (mengembalikan `400 Bad Request` jika > 93 hari).
  - `jenis_rawat` *(opsional)*: `RI` | `RJ`.
  - `cursor` *(opsional, opaque string)* atau `page` *(int ≥ 1)* + `limit` *(int, default 200, maks 500)*.
- **Response `200 OK` (Zero PII):**
```json
{
  "data": [
    {
      "no_sep": "1801R0010127V000123",
      "tgl_pulang": "2027-01-12",
      "jenis_rawat": "RI",
      "smf_code": "PENYAKIT_DALAM",
      "kelas_rawat": "KELAS_2",
      "kode_dpjp": "DPJP-PD-04",
      "biaya_riil_rs": 8450000,
      "los_hari": 6,
      "is_resume_24_jam": true,
      "resume_signed_at": "2027-01-12T18:15:00+08:00",
      "is_readmisi_30_hari": true,
      "hari_sejak_pulang_terakhir": 19,
      "simrs_updated_at": "2027-01-12T18:20:00+08:00"
    }
  ],
  "pagination": {
    "next_cursor": "eyJ0cyI6IjIwMjctMDEtMTJUMTg6MjA6MDBaIiwic2VwIjoiMTgwMVIwMDEwMTI3VjAwMDEyMyJ9",
    "has_more": true,
    "limit": 200
  }
}
```
- **Endpoint Tunggal:** `GET /api/v1/casemix/episodes/{no_sep}` mengembalikan satu objek `data` yang identik.
- **Kode Error:** `400` (rentang > 93 hari / parameter invalid), `401`/`403` (token/IP ditolak), `404` (SEP tidak ditemukan), `429` (rate limit), `503` (replica lag / maintenance).

#### Referensi Logika SQL Readmisi ≤ 30 Hari di Sisi SIMRS / MySQL Read-Replica (Zero PII Output, Valid `ONLY_FULL_GROUP_BY`, Mendukung RI & RJ)
```sql
-- no_rkm_medis HANYA dipakai dalam subquery korelasi, TIDAK PERNAH dikembalikan ke aplikasi Go.
-- Agregasi kamar_inap dan billing dipisahkan per no_rawat agar bebas Cartesian product & valid ONLY_FULL_GROUP_BY.
WITH ki_agg AS (
    SELECT
        no_rawat,
        MIN(tgl_masuk) AS tgl_masuk_awal,
        MAX(tgl_keluar) AS tgl_keluar_akhir,
        MAX(CONCAT(tgl_keluar, ' ', jam_keluar)) AS waktu_keluar_akhir
    FROM kamar_inap
    WHERE tgl_keluar IS NOT NULL
    GROUP BY no_rawat
),
bill_agg AS (
    SELECT
        no_rawat,
        CAST(COALESCE(SUM(totalbiaya), 0) AS SIGNED) AS biaya_riil_rs
    FROM billing
    GROUP BY no_rawat
)
SELECT
    s.no_sep,
    CASE WHEN rp.status_lanjut = 'Ranap' THEN ki.tgl_keluar_akhir ELSE rp.tgl_registrasi END AS tgl_pulang,
    CASE WHEN rp.status_lanjut = 'Ranap' THEN 'RI' ELSE 'RJ' END AS jenis_rawat,
    sp.kd_sps AS smf_code,
    CASE s.klsrawat
        WHEN '1' THEN 'KELAS_1'
        WHEN '2' THEN 'KELAS_2'
        WHEN '3' THEN 'KELAS_3'
        ELSE 'NON_KELAS'
    END AS kelas_rawat,
    d.kd_dokter AS kode_dpjp,
    COALESCE(b.biaya_riil_rs, 0) AS biaya_riil_rs,
    CASE
        WHEN rp.status_lanjut = 'Ranap' THEN GREATEST(DATEDIFF(ki.tgl_keluar_akhir, ki.tgl_masuk_awal), 1)
        ELSE 0
    END AS los_hari,
    CASE
        WHEN rp.status_lanjut = 'Ranap' AND rpr.signed_at IS NOT NULL
            THEN (TIMESTAMPDIFF(HOUR, ki.waktu_keluar_akhir, rpr.signed_at) <= 24)
        WHEN rp.status_lanjut = 'Ranap' THEN FALSE
        ELSE NULL
    END AS is_resume_24_jam,
    rpr.signed_at AS resume_signed_at,
    CASE
        WHEN rp.status_lanjut = 'Ranap' THEN EXISTS (
            SELECT 1 FROM reg_periksa rp_prev
            JOIN ki_agg ki_prev ON ki_prev.no_rawat = rp_prev.no_rawat
            WHERE rp_prev.no_rkm_medis = rp.no_rkm_medis
              AND rp_prev.status_lanjut = 'Ranap'
              AND rp_prev.no_rawat <> rp.no_rawat
              AND ki_prev.tgl_keluar_akhir < ki.tgl_masuk_awal
              AND DATEDIFF(ki.tgl_masuk_awal, ki_prev.tgl_keluar_akhir) BETWEEN 1 AND 30
        )
        ELSE FALSE
    END AS is_readmisi_30_hari,
    CASE
        WHEN rp.status_lanjut = 'Ranap' THEN (
            SELECT MIN(DATEDIFF(ki.tgl_masuk_awal, ki_prev.tgl_keluar_akhir))
            FROM reg_periksa rp_prev
            JOIN ki_agg ki_prev ON ki_prev.no_rawat = rp_prev.no_rawat
            WHERE rp_prev.no_rkm_medis = rp.no_rkm_medis
              AND rp_prev.status_lanjut = 'Ranap'
              AND rp_prev.no_rawat <> rp.no_rawat
              AND ki_prev.tgl_keluar_akhir < ki.tgl_masuk_awal
              AND DATEDIFF(ki.tgl_masuk_awal, ki_prev.tgl_keluar_akhir) BETWEEN 1 AND 30
        )
        ELSE NULL
    END AS hari_sejak_pulang_terakhir,
    GREATEST(
        COALESCE(rpr.signed_at, TIMESTAMP('1970-01-01 00:00:00')),
        COALESCE(CAST(ki.waktu_keluar_akhir AS DATETIME), CONCAT(rp.tgl_registrasi, ' ', rp.jam_reg))
    ) AS simrs_updated_at
FROM bridging_sep s
JOIN reg_periksa rp ON rp.no_rawat = s.no_rawat
LEFT JOIN ki_agg ki ON ki.no_rawat = rp.no_rawat
LEFT JOIN bill_agg b ON b.no_rawat = rp.no_rawat
LEFT JOIN resume_pasien_ranap rpr ON rpr.no_rawat = rp.no_rawat
JOIN dokter d ON d.kd_dokter = rp.kd_dokter
JOIN spesialis sp ON sp.kd_sps = d.kd_sps
WHERE (
    (rp.status_lanjut = 'Ranap' AND ki.tgl_keluar_akhir BETWEEN ? AND ?)
    OR (rp.status_lanjut = 'Ralan' AND rp.tgl_registrasi BETWEEN ? AND ?)
);
```

---

### 1.2 Worker B — `EKlaimProvider` (E-Klaim Kemenkes AES-256-CBC + HMAC-SHA256)

```go
type EKlaimProvider interface {
    GetClaimData(ctx context.Context, noSEP string) (*EKlaimGroupingResult, error)
    HealthCheck(ctx context.Context) error
}
```
- **Protokol Kriptografi Asli (Sesuai Spesifikasi INACBG/E-Klaim):**
  - Kunci 256-bit (64 karakter hex) dari env `EKLAIM_SECRET_KEY`.
  - **Enkripsi:** `IV = random(16 bytes)` → `ciphertext = AES-256-CBC(plaintext, key, IV)` → `signature = HMAC-SHA256(ciphertext, key)[:10]` → `Base64(signature || IV || ciphertext)`.
  - **Dekripsi:** Strip header/footer `----BEGIN ENCRYPTED DATA----` → Base64 decode → pisahkan `sig[0:10]`, `iv[10:26]`, `cipher[26:]` → verifikasi `hmac.Equal(sig, HMAC-SHA256(cipher, key)[:10])` → dekripsi AES-256-CBC + PKCS7 unpad.
- **Method yang Dipanggil:** `get_claim_data` dengan payload `{"metadata":{"method":"get_claim_data"},"data":{"nomor_sep":"..."}}`.
- **Feature Flag `ENABLE_IDRG`:**
  - Jika `ENABLE_IDRG=false` atau respons E-Klaim belum memiliki blok `idrg_grouper`, field `idrg_code`, `severity_idrg`, dan `tarif_idrg_simulasi` dikembalikan sebagai `nil` (`NULL` di PostgreSQL).
  - Tidak pernah menghasilkan error *unmarshal* apabila node iDRG absen.
- **Mode Adapter (`EKLAIM_ADAPTER_MODE=live|mock`):** Adapter `mock` menghasilkan grup INA-CBG realistis dan simulasi iDRG deterministik (aktif jika `ENABLE_IDRG=true`).

---

### 1.3 Worker C — `VKlaimProvider` (V-Klaim BPJS AES-256 + LZ-String)

```go
type VKlaimProvider interface {
    FetchClaimMonitoring(ctx context.Context, tglPulang time.Time, jenisRawat string, statusKlaim string) ([]VKlaimRecord, error)
    HealthCheck(ctx context.Context) error
}
```
- **Autentikasi & Kriptografi Asli:**
  - Header wajib: `X-cons-id`, `X-timestamp` (Unix seconds UTC), `X-signature = Base64(HMAC-SHA256(consID + "&" + timestamp, secretKey))`, `user_key`.
  - **Dekripsi Response:** `key = SHA256(consID + secretKey + timestamp)` (32 byte), `iv = key[0:16]`. Dekripsi `AES-256-CBC` pada string `response`, dilanjutkan dekompresi **LZ-String (`DecompressFromEncodedURIComponent`)**.
- **Pembuangan PII In-Memory:**
  - Struct Go `vklaimRawItem` hanya mendeklarasikan `noSEP`, `status`, `biaya.bySetujui`, `tglPulang`, `tglVerifikasi`. Blok `peserta` (`nama`, `noKartu`, `noMR`) **tidak dideklarasikan** sehingga langsung dibuang saat `json.Unmarshal`.
- **Mode Adapter (`VKLAIM_ADAPTER_MODE=live|mock`):** Adapter `mock` mensimulasikan transisi status (`TERKIRIM` → `LAYAK` / `PENDING` / `DISPUTE`) dan `nilai_disetujui`.

---

## 2. Kontrak REST API Internal (`/api/v1/...`)

### 2.1 Standar Envelope & Filter Global

**Success Envelope:**
```json
{
  "data": {},
  "meta": {
    "generated_at": "2027-01-15T08:00:00Z",
    "enable_idrg": false,
    "smf_scope": "ALL"
  }
}
```
**Error Envelope:**
```json
{
  "error": {
    "code": "RECONCILIATION_REASON_REQUIRED",
    "message": "Penjelasan selisih wajib diisi minimal 10 karakter jika nilai diajukan berbeda dengan nilai disetujui BA.",
    "details": { "selisih": 12500000 }
  }
}
```
**Filter Query Global (berlaku pada seluruh endpoint `/dashboard/*`):**
- `tahun` *(int, wajib atau default tahun berjalan)*
- `bulan` *(int 1–12, opsional; kosong = agregat tahunan/YTD)*
- `jenis_rawat` *(opsional: `RI` | `RJ`)*
- `smf_code` *(opsional; untuk peran `KETUA_SMF`, backend memaksa nilai sesuai `user.smf_code`)*

### 2.2 Daftar Endpoint Lengkap

#### A. Autentikasi, Pengguna & Audit Trail
| Method | Endpoint | Peran Diizinkan | Deskripsi |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/auth/login` | Publik | Verifikasi Argon2id, set HttpOnly cookies (`access_token`, `refresh_token`) + CSRF cookie. |
| `POST` | `/api/v1/auth/refresh` | Cookie Refresh | Rotasi refresh token; deteksi *token reuse* otomatis mencabut keluarga sesi. |
| `POST` | `/api/v1/auth/logout` | Terautentikasi | Cabut refresh token aktif & hapus cookies. |
| `GET` | `/api/v1/auth/me` | Terautentikasi | Profil user, peran, `smf_code`, hak akses UI, dan status `enable_idrg`. |
| `GET/POST/PATCH` | `/api/v1/users` & `/api/v1/users/{id}` | `ADMIN_IT` *(Read: `KEPALA_PENJAMINAN`)* | Manajemen akun (`FRM-024`), penetapan peran/SMF, pencatatan review triwulanan (`REG-024`). |
| `GET` | `/api/v1/audit-logs` | `ADMIN_IT`, `DIREKSI`, `KEPALA_PENJAMINAN` | Filter berdasarkan `entity_type`, `actor_id`, rentang tanggal. |

#### B. Pengaturan, Master List & Monitoring Worker
| Method | Endpoint | Peran Diizinkan | Deskripsi |
| :--- | :--- | :--- | :--- |
| `GET/PUT` | `/api/v1/settings` | Read: Semua / Write: `ADMIN_IT`, `KEPALA_PENJAMINAN` | Kelola `system_settings` (ambang `D04`, target SLA, `payment_due_days_after_ba`, dll.). Setiap `PUT` otomatis memicu `REFRESH MATERIALIZED VIEW CONCURRENTLY` pada MV yang bergantung pada parameter setting. |
| `GET/POST/PATCH` | `/api/v1/master-lists` | Read: Semua / Write: `ADMIN_IT`, `KEPALA_PENJAMINAN` | Kelola `LIST` (SMF, kategori pending, penyebab, unit asal, jenjang koder). |
| `GET/POST/DELETE` | `/api/v1/public-holidays` | Read: Semua / Write: `ADMIN_IT`, `KEPALA_PENJAMINAN` | Kelola hari libur nasional/cuti bersama untuk kalkulator Hari Kerja. |
| `GET/PUT` | `/api/v1/watchlist-rules` | Read: Semua / Write: `ADMIN_IT`, `KEPALA_PENJAMINAN` | Konfigurasi aturan ambang Watchlist. |
| `GET` | `/api/v1/sync/status` | `ADMIN_IT`, `KEPALA_PENJAMINAN`, `DIREKSI` | Status `sync_checkpoints` + 20 log terakhir `sync_logs` untuk 3 worker. |
| `POST` | `/api/v1/sync/trigger/{worker}` | **`ADMIN_IT` saja** | Picu sinkronisasi manual (`WORKER_A_SIMRS` / `WORKER_B_EKLAIM` / `WORKER_C_VKLAIM`) + refresh MV (selaras matriks RBAC `index.md`). |

#### C. Dashboard Analitik `D01`–`D14` & Watchlist
| Method | Endpoint | Tab Web | Keterangan |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/dashboard/watchlist` | Ringkasan | Daftar item merah/peringatan dini (Pending lewat tenggat, Umur > 60 hari, Dispute > 60 hari, Query > 48 jam, Piutang jatuh tempo, Temuan ≤ 14 hari) — *Zero PII*. |
| `GET` | `/api/v1/dashboard/d01` | Ringkasan | KPI Ringkasan Kinerja Klaim JKN + Narasi "Jawaban Singkat" Tab Ringkasan. |
| `GET` | `/api/v1/dashboard/d02` | Ringkasan | Tren Status Klaim Bulanan (Layak, Pending, Dispute, Belum Kirim). |
| `GET` | `/api/v1/dashboard/d03` | Pending & Umur | Pareto Pending per Kategori/Penyebab/Unit + Ringkasan Dispute + Narasi Tab Pending & Umur. |
| `GET` | `/api/v1/dashboard/d04` | Pending & Umur | Umur Klaim Belum Terkirim (5 bucket warna dari `system_settings`) per SMF. |
| `GET` | `/api/v1/dashboard/d05` | Koding & iDRG | Akurasi Koding per Koder vs target 95% + dampak tarif. |
| `GET` | `/api/v1/dashboard/d06` | Koding & iDRG | Simulasi Tarif iDRG vs INA-CBG per SMF (mengembalikan `idrg_status: "INACTIVE_FALLBACK"` saat `ENABLE_IDRG=false` dan data iDRG kosong). |
| `GET` | `/api/v1/dashboard/d07` | Koding & iDRG | Distribusi Severity I/II/III + deteksi *Severity Drop* iDRG + Narasi Tab Koding & iDRG. |
| `GET` | `/api/v1/dashboard/d08` | Dokumentasi | Ketepatan Respons Query DPJP ≤ 48 jam, rata-rata jam, daftar *query* terbuka lewat batas. |
| `GET` | `/api/v1/dashboard/d09` | Biaya & Piutang | Cost Gap per Kelompok Kasus & per SMF (Top merugi vs surplus). |
| `GET` | `/api/v1/dashboard/d10` | Biaya & Piutang | Rekonsiliasi & Piutang Klaim, jatuh tempo pembayaran, umur piutang + Narasi Tab Biaya & Piutang. |
| `GET` | `/api/v1/dashboard/d11` | Biaya & Piutang | ALOS, Proporsi LOS Panjang (> 10 hari), dan Tingkat Readmisi ≤ 30 Hari per SMF. |
| `GET` | `/api/v1/dashboard/d12` | Dokumentasi | Kepatuhan Resume Medis RI ≤ 24 Jam per SMF vs target 90% + Narasi Tab Dokumentasi. |
| `GET` | `/api/v1/dashboard/d13` | Audit & SDM | Daftar Temuan Audit & Sinyal Potensi Kecurangan lintas tahun + status tenggat. |
| `GET` | `/api/v1/dashboard/d14` | Audit & SDM | Produktivitas Koder (berkas RI/RJ per hari kerja) & Jam Lembur + Narasi Tab Audit & SDM. |

#### D. CRUD Operasional Casemix
| Method | Endpoint | Peran Diizinkan | Keterangan |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/claims/{no_sep}` | Semua (terfilter SMF untuk `KETUA_SMF`) | *Auto-fill* form operasional berdasarkan `no_sep` (Zero PII). |
| `GET/POST/PATCH` | `/api/v1/pendings` & `/api/v1/pendings/{id}` | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Hitung otomatis `tenggat_internal` (3/5 hari kerja) & `tenggat_telaah_dpjp` (2 hari kerja untuk Medis). |
| `GET/POST/PATCH` | `/api/v1/disputes` & `/api/v1/disputes/{id}` | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Pengajuan & keputusan klaim dispute (`REG-013`). |
| `GET/POST/PATCH` | `/api/v1/dpjp-queries` & `/api/v1/dpjp-queries/{id}` | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Input *query* & waktu jawab DPJP (`FRM-003` / `REG-003`). |
| `GET/POST/PUT` | `/api/v1/coding-audits` | `KEPALA_PENJAMINAN`, `VERIFIKATOR` | Input hasil audit koding bulanan per koder (`FRM-020` / `REG-019`). |
| `GET/POST/PUT` | `/api/v1/idrg-parallel` | `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KODER` | Input koding paralel `FRM-006`/`REG-004`; transaksional update kolom iDRG di `claims`. |
| `GET/POST/PATCH` | `/api/v1/audit-findings` | `KEPALA_PENJAMINAN`, `VERIFIKATOR` | CRUD temuan audit `DATA_TEMUAN` / `D13` (validasi menolak input mengandung pola NIK 16 digit). |
| `GET/POST/PUT` | `/api/v1/coder-workload` | `KEPALA_PENJAMINAN`, `VERIFIKATOR` | CRUD beban kerja koder bulanan (`DATA_KODER` / `D14`). |

#### E. Rekonsiliasi Keuangan (`D10` — State Machine Ketat)
| Method | Endpoint | Peran Eksklusif | Validasi Bisnis Wajib |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/reconciliations` | `ADMIN_IT` *(Read-Only)*, `DIREKSI`, `KEPALA_PENJAMINAN`, `VERIFIKATOR`, `KEUANGAN` | Daftar periode rekonsiliasi beserta rincian `reconciliation_items`. |
| `POST/PUT` | `/api/v1/reconciliations` | `KEPALA_PENJAMINAN`, `VERIFIKATOR` | Buat/ubah `DRAFT` (`items[]`: `nilai_diajukan`, `nilai_disetujui_ba`; header: `tgl_kirim`, `tgl_ba`, `penjelasan_selisih`). Menolak perubahan jika status ≠ `DRAFT`. Hitung otomatis `tgl_jatuh_tempo = tgl_ba + payment_due_days_after_ba` dan sinkronkan atomik `total_diajukan`/`total_disetujui_ba = SUM(reconciliation_items)`. |
| `PATCH` | `/api/v1/reconciliations/{id}/keuangan-input` | **`KEUANGAN` saja** | Hanya boleh mengisi `items[].nilai_dibayar` dan `tgl_bayar` saat status `DRAFT`; backend menghitung ulang `total_dibayar = SUM(reconciliation_items.nilai_dibayar)` secara atomik dalam satu transaksi DB. Dilarang mengubah `nilai_diajukan` / `nilai_disetujui_ba`. |
| `POST` | `/api/v1/reconciliations/{id}/verify-keuangan` | **`KEUANGAN` saja** | Transisi `DRAFT -> VERIFIED_KEU`. **Gagal (`422`)** jika `total_diajukan != total_disetujui_ba` dan `len(trim(penjelasan_selisih)) < 10`, atau jika `tgl_ba IS NULL`. |
| `POST` | `/api/v1/reconciliations/{id}/approve-casemix` | **`KEPALA_PENJAMINAN` saja** | Transisi `VERIFIED_KEU -> APPROVED_CMX` (Closing). Baris terkunci permanen. |
| `POST` | `/api/v1/reconciliations/{id}/reopen` | **`KEPALA_PENJAMINAN` saja** | Transisi `APPROVED_CMX -> DRAFT`. Wajib body `{"reason": "..."}` (min 15 karakter), dicatat ke `audit_logs`. |

#### F. Ekspor CSV (Zero PII)
| Method | Endpoint | Peran Diizinkan | Keterangan |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/exports/reconciliations.csv` | `DIREKSI`, `KEPALA_PENJAMINAN`, `KEUANGAN` | Ekspor rekonsiliasi piutang bulanan untuk Bagian Keuangan & SPI; mencatat event `EXPORT_CSV` di `audit_logs`. |
| `GET` | `/api/v1/exports/claims-summary.csv` | `DIREKSI`, `KEPALA_PENJAMINAN`, `KEUANGAN` | Ekspor rekap klaim tanpa PII (hanya `no_sep`, SMF, tarif, biaya, status). |
| `GET` | `/api/v1/exports/watchlist.csv` | `DIREKSI`, `KEPALA_PENJAMINAN`, `VERIFIKATOR` | Ekspor item watchlist aktif untuk rapat mingguan. |
