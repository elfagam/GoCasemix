# Spesifikasi Rumus Matematis `D01`–`D14` & Mesin Narasi Otomatis

Dokumen ini menjadi **Single Source of Truth** untuk implementasi `backend/internal/metrics` dan seluruh *unit test* Golang (`go test ./internal/metrics/...`).

---

## 1. Aturan Komputasi Global & Standar Hari

### 1.1 Aritmetika & Pembulatan
1. **Nominal Rupiah:** Seluruh penjumlahan dan selisih rupiah menggunakan **`int64`** (rupiah utuh). Dilarang menggunakan `float64` untuk akumulasi rupiah.
2. **Pembagian Aman (`safeDiv`):**
   - Jika penyebut `den == 0`, fungsi `safeDivPct(num, den)` dan `safeDivAvg(num, den)` mengembalikan **`nil` (`null` di JSON)** — TIDAK PERNAH `NaN`, `+Inf`, atau panic.
   - Di UI, nilai `null` ditampilkan sebagai `—` (belum ada data), bukan `0.00%`.
3. **Pembulatan:** Seluruh persentase dan rata-rata dibulatkan ke **2 angka desimal** menggunakan metode **Half-Up** (`math.Round(val * 100) / 100`).

### 1.2 Konvensi Hari Kalender vs Hari Kerja (`internal/calendar`)
| Konteks SLA / Metrik | Jenis Hari | Aturan Penyelarasan |
| :--- | :--- | :--- |
| Umur Klaim Belum Terkirim (`D04`, batas 180 hari) | **Hari Kalender** | `as_of_date - tgl_pulang` |
| Jatuh Tempo Pembayaran BPJS (`D10`, default 15 hari) | **Hari Kalender** | `tgl_ba + payment_due_days_after_ba` |
| Umur Dispute (`D03`, watchlist > 60 hari) | **Hari Kalender** | `as_of_date - tgl_ajukan` |
| Peringatan Dini Temuan (`D13`, 14 hari) | **Hari Kalender** | `tenggat - as_of_date <= early_warning_days` |
| Tenggat Internal Pending Admin/Koding (`D03`) | **Hari Kerja** | `addBusinessDays(tgl_umpan_balik, 3, holidays)` (Senin–Jumat, mengecualikan Sabtu, Minggu, dan `public_holidays`) |
| Tenggat Internal Pending Medis (`D03`) | **Hari Kerja** | `addBusinessDays(tgl_umpan_balik, 5, holidays)` — terdiri atas **2 hari kerja pertama** untuk Telaah Medis DPJP (`FRM-016`, `tenggat_telaah_dpjp = addBusinessDays(tgl_umpan_balik, 2, holidays)`) + **3 hari kerja** untuk finalisasi berkas & unggah ulang Casemix. |
| Batas Respons Query DPJP (`D08`, 48 jam) | **Jam Kontinu** | `(waktu_jawab - waktu_query) <= 48 jam` (selaras `FRM-003` 2x24 jam). |

---

## 2. Rumus Eksak `D01`–`D14` & Unit Test Vectors

### `D01` — Ringkasan Kinerja Klaim JKN (Tab Ringkasan)
- **Sumber:** `mv_d01_d02_claim_monthly`, `mv_d05_coding_accuracy`, `claims`
- **Rumus:**
  - `TotalSEP = COUNT(claims)`
  - `TotalTarifDiajukan = SUM(tarif_inacbg)` *(untuk `status_klaim <> 'BELUM_KIRIM'`)*
  - `TotalNilaiDisetujui = SUM(nilai_disetujui)`
  - `RasioPersetujuanPct = safeDiv(TotalNilaiDisetujui * 100, TotalTarifDiajukan)`
  - `RasioPendingPct = safeDiv(COUNT(status_klaim = 'PENDING') * 100, COUNT(status_klaim <> 'BELUM_KIRIM'))` — Target: `≤ 5.00%`
  - `AkurasiKodingTimPct = safeDiv(SUM(coding_audits.benar) * 100, SUM(coding_audits.sampel))` — Target: `≥ 95.00%`
- **Unit Test Vector `D01`:**
  - Input: 100 SEP terkirim (`tarif_inacbg` total `500_000_000`, `nilai_disetujui` total `460_000_000`, 4 SEP `PENDING`, 10 SEP `BELUM_KIRIM`); audit tim `sampel=40, benar=39`.
  - Output: `RasioPersetujuanPct = 92.00`, `RasioPendingPct = 4.00` (`status: ON_TARGET`), `AkurasiKodingTimPct = 97.50` (`status: ON_TARGET`).
  - Edge case: 0 SEP terkirim → `RasioPersetujuanPct = null`, `RasioPendingPct = null`.

### `D02` — Status Klaim Bulanan (Tab Ringkasan)
- **Sumber:** `mv_d01_d02_claim_monthly`
- **Rumus per `(tahun, bulan)`:**
  - Jumlah & nominal (`SUM(tarif_inacbg)`) dikelompokkan per `status_klaim` (`LAYAK`, `PENDING`, `DISPUTE`, `TERKIRIM`, `BELUM_KIRIM`, `TIDAK_LAYAK`).
  - `ProporsiStatusPct(s) = safeDiv(Count(s) * 100, TotalSEPBulan)`
- **Unit Test Vector `D02`:**
  - Input Jan 2027: `LAYAK=80`, `PENDING=10`, `DISPUTE=5`, `BELUM_KIRIM=5` (Total=100).
  - Output: `LAYAK=80.00%`, `PENDING=10.00%`, `DISPUTE=5.00%`, `BELUM_KIRIM=5.00%`.

### `D03` — Klaim Pending per Penyebab & Unit + Dispute (Tab Pending & Umur)
- **Sumber:** `claim_pendings`, `claim_disputes`
- **Rumus:**
  - `TotalPendingKasus = COUNT(claim_pendings)`, `TotalNilaiPending = SUM(nilai_klaim)`
  - `PendingTerbuka = COUNT(tgl_selesai IS NULL)`
  - `PendingLewatTenggat = COUNT(tgl_selesai IS NULL AND as_of_date > tenggat_internal)`
  - `ParetoPenyebab`: urut `DESC` berdasarkan `SUM(nilai_klaim)` + `KontribusiKumulatifPct = safeDiv(RunningSumNilai * 100, TotalNilaiPending)`
  - `DisputeTerbuka = COUNT(claim_disputes WHERE status = 'PROSES')`, `DisputeLewat60Hari = COUNT(status = 'PROSES' AND (as_of_date - tgl_ajukan) > 60)`
- **Unit Test Vector `D03`:**
  - Input: `tgl_umpan_balik = 2027-01-08` (Jumat), kategori `MEDIS`, tidak ada libur minggu berikutnya.
  - Output: `tenggat_telaah_dpjp = 2027-01-12` (Selasa, +2 hari kerja), `tenggat_internal = 2027-01-15` (Jumat, +5 hari kerja). Pada `as_of_date = 2027-01-16` dengan `tgl_selesai = NULL` → `is_overdue = true`.

### `D04` — Umur Klaim Belum Terkirim & Risiko Kedaluwarsa (Tab Pending & Umur)
- **Sumber:** `mv_d04_claim_aging` (filter wajib: `tgl_kirim_klaim IS NULL`)
- **Rumus:**
  - `UmurHari = MAX(0, as_of_date - tgl_pulang)` (hari kalender).
  - Klasifikasi Bucket (membaca batas dari `system_settings`, default):
    - `HIJAU`: `0 <= UmurHari <= d04_green_max_days` (default `0–30`)
    - `KUNING`: `31 <= UmurHari <= d04_yellow_max_days` (default `31–60`)
    - `ORANYE`: `61 <= UmurHari <= d04_orange_max_days` (default `61–120`)
    - `MERAH`: `121 <= UmurHari <= d04_red_max_days` (default `121–180`)
    - `KEDALUWARSA`: `UmurHari > d04_red_max_days` (default `> 180`)
  - `NilaiBerisikoTinggi = SUM(tarif_inacbg)` untuk bucket `ORANYE + MERAH + KEDALUWARSA`.
- **Unit Test Vector `D04`:**
  - Input (`as_of_date = 2027-07-10`):
    - SEP-1 `tgl_pulang = 2027-06-10` → `30` hari → `HIJAU`
    - SEP-2 `tgl_pulang = 2027-06-09` → `31` hari → `KUNING`
    - SEP-3 `tgl_pulang = 2027-05-10` → `61` hari → `ORANYE`
    - SEP-4 `tgl_pulang = 2027-01-11` → `180` hari → `MERAH`
    - SEP-5 `tgl_pulang = 2027-01-10` → `181` hari → `KEDALUWARSA`

### `D05` — Akurasi Koding per Koder (Tab Koding & iDRG)
- **Sumber:** `mv_d05_coding_accuracy`
- **Rumus per `kode_koder`:**
  - `AkurasiPct = safeDiv(SUM(benar) * 100, SUM(sampel))` — Target `≥ 95.00%`
  - `RasioSalahBerdampakTarifPct = safeDiv(SUM(salah_berdampak_tarif) * 100, SUM(sampel))`
- **Unit Test Vector `D05`:**
  - Input: `KDR-01` (`sampel=30, benar=28, salah_berdampak_tarif=1`).
  - Output: `AkurasiPct = 93.33` (`status: BELOW_TARGET`), `RasioSalahBerdampakTarifPct = 3.33`.

### `D06` — Simulasi Tarif iDRG vs INA-CBG (Tab Koding & iDRG)
- **Sumber:** `mv_d06_d07_idrg_severity`
- **Aturan Feature Flag & Fallback:**
  - Filter kasus valid simulasi: `tarif_idrg_simulasi IS NOT NULL`.
  - Jika `ENABLE_IDRG == false` DAN `COUNT(tarif_idrg_simulasi IS NOT NULL) == 0`, API mengembalikan `idrg_status = "INACTIVE_FALLBACK"`, `selisih_tarif = null`, `dampak_pct = null` (tanpa error 500).
- **Rumus (untuk kasus dengan `tarif_idrg_simulasi IS NOT NULL`, menggunakan kolom `sum_tarif_inacbg_paralel` pada `mv_d06_d07_idrg_severity`):**
  - `CakupanParalelPct = safeDiv(SUM(jumlah_idrg_terisi) * 100, SUM(jumlah_sep))` — Target kesiapan `CKL-027`: `≥ 95.00%`
  - `SelisihTarifIDRG = SUM(sum_tarif_idrg) - SUM(sum_tarif_inacbg_paralel)` *(positif = iDRG lebih tinggi; negatif = potensi penurunan pendapatan; dijamin tidak tercampur SEP tanpa simulasi iDRG)*
  - `DampakPersentasePct = safeDiv(SelisihTarifIDRG * 100, SUM(sum_tarif_inacbg_paralel))`
- **Unit Test Vector `D06`:**
  - Input: 2 SEP paralel (`tarif_inacbg = 10_000_000`, `tarif_idrg_simulasi = 9_200_000`) + 1 SEP belum paralel (`tarif_idrg_simulasi = NULL`, `tarif_inacbg = 5_000_000`).
  - Output (hanya 2 SEP paralel dihitung pada selisih!): `CakupanParalelPct = 66.67`, `SelisihTarifIDRG = -800_000`, `DampakPersentasePct = -8.00`.

### `D07` — Distribusi Severity Level & Deteksi Severity Drop (Tab Koding & iDRG)
- **Sumber:** `mv_d06_d07_idrg_severity`
- **Pemetaan Ordinal Severity:** `'0' -> 0`, `'I' -> 1`, `'II' -> 2`, `'III' -> 3`.
- **Rumus:**
  - `ProporsiSeverityINACBG(lvl) = safeDiv(COUNT(severity_inacbg = lvl) * 100, COUNT(severity_inacbg IS NOT NULL))`
  - `ProporsiSeverityIDRG(lvl) = safeDiv(COUNT(severity_idrg = lvl) * 100, COUNT(severity_idrg IS NOT NULL))` *(mengembalikan `null` jika iDRG belum ada)*
  - `IsSeverityDrop = (severity_inacbg IS NOT NULL AND severity_idrg IS NOT NULL AND ord(severity_idrg) < ord(severity_inacbg))`
  - `SeverityDropRatePct = safeDiv(COUNT(IsSeverityDrop) * 100, COUNT(severity_inacbg IS NOT NULL AND severity_idrg IS NOT NULL))`
- **Unit Test Vector `D07`:**
  - Input: 10 SEP paralel: 3 turun (`III->II`, `III->I`, `II->I`), 6 tetap, 1 naik (`I->II`).
  - Output: `SeverityDropCount = 3`, `SeverityDropRatePct = 30.00`.

### `D08` — Query Koder & Respons DPJP (Tab Dokumentasi)
- **Sumber:** `dpjp_queries` / `mv_d08_dpjp_query_summary`
- **Rumus:**
  - `KetepatanResponsPct = safeDiv(COUNT(waktu_jawab IS NOT NULL AND durasi_jam <= sla_dpjp_query_hours) * 100, COUNT(waktu_jawab IS NOT NULL))`
  - `RataRataJamRespons = safeDiv(SUM(durasi_jam), COUNT(waktu_jawab IS NOT NULL))`
  - `QueryTerbukaLewatBatas = COUNT(waktu_jawab IS NULL AND (NOW() - waktu_query) > INTERVAL '48 hours')`
  - `RasioKodeBerubahPct = safeDiv(COUNT(kode_berubah = TRUE) * 100, COUNT(waktu_jawab IS NOT NULL))`
- **Unit Test Vector `D08`:**
  - Input: Q1 dijawab 24.0 jam (`kode_berubah=true`), Q2 dijawab 50.5 jam (`kode_berubah=false`), Q3 belum dijawab (usia 60 jam).
  - Output: `KetepatanResponsPct = 50.00`, `RataRataJamRespons = 37.25`, `QueryTerbukaLewatBatas = 1`, `RasioKodeBerubahPct = 50.00`.

### `D09` — Cost Gap per Kasus dan per SMF (Tab Biaya & Piutang)
- **Sumber:** `mv_d09_d11_cost_los_readmisi`
- **Rumus:**
  - `CostGap = SUM(tarif_inacbg) - SUM(biaya_riil_rs)` *(positif = surplus; negatif = defisit/rugi)*
  - `CostCoverageRatioPct = safeDiv(SUM(tarif_inacbg) * 100, SUM(biaya_riil_rs))`
  - `CostGapPerKasus = safeDiv(CostGap, TotalSEP)` *(dibulatkan ke `int64` rupiah terdekat)*
- **Unit Test Vector `D09`:**
  - Input SMF Bedah: 4 kasus, `SUM(tarif_inacbg) = 40_000_000`, `SUM(biaya_riil_rs) = 50_000_000`.
  - Output: `CostGap = -10_000_000`, `CostCoverageRatioPct = 80.00`, `CostGapPerKasus = -2_500_000`.

### `D10` — Rekonsiliasi & Piutang Klaim (Tab Biaya & Piutang)
- **Sumber:** `reconciliations`
- **Rumus per periode `(tahun, bulan_pelayanan)`:**
  - `SelisihPengajuanBA = total_diajukan - total_disetujui_ba`
  - `PiutangBerjalan = total_disetujui_ba - total_dibayar`
  - `TglJatuhTempo = tgl_ba + payment_due_days_after_ba` *(hari kalender; `NULL` jika `tgl_ba IS NULL`)*
  - `StatusJatuhTempo`:
    - `LUNAS` jika `PiutangBerjalan <= 0 AND total_disetujui_ba > 0`
    - `LEWAT_JATUH_TEMPO` jika `PiutangBerjalan > 0 AND tgl_jatuh_tempo IS NOT NULL AND as_of_date > tgl_jatuh_tempo`
    - `BELUM_JATUH_TEMPO` jika `PiutangBerjalan > 0 AND tgl_jatuh_tempo IS NOT NULL AND as_of_date <= tgl_jatuh_tempo`
    - `MENUNGGU_BA` jika `tgl_ba IS NULL`
  - `HariTerlambat = MAX(0, as_of_date - tgl_jatuh_tempo)` *(hanya saat `LEWAT_JATUH_TEMPO`)*
- **Unit Test Vector `D10`:**
  - Input: `total_diajukan=1_000_000_000`, `total_disetujui_ba=950_000_000`, `total_dibayar=500_000_000`, `tgl_ba=2027-02-01`, `payment_due_days_after_ba=15`, `as_of_date=2027-02-20`.
  - Output: `SelisihPengajuanBA=50_000_000`, `PiutangBerjalan=450_000_000`, `TglJatuhTempo=2027-02-16`, `StatusJatuhTempo=LEWAT_JATUH_TEMPO`, `HariTerlambat=4`.

### `D11` — Length of Stay (ALOS) & Readmisi ≤ 30 Hari (Tab Biaya & Piutang)
- **Sumber:** `mv_d09_d11_cost_los_readmisi` (filter wajib: `jenis_rawat = 'RI'`)
- **Rumus:**
  - `ALOS = safeDiv(SUM(los_hari), COUNT(RI))`
  - `ProporsiLOSPanjangPct = safeDiv(COUNT(los_hari > long_los_threshold_days) * 100, COUNT(RI))` *(default ambang `> 10` hari)*
  - `TingkatReadmisi30HariPct = safeDiv(COUNT(is_readmisi_30_hari = TRUE) * 100, COUNT(RI))`
- **Unit Test Vector `D11`:**
  - Input 5 pasien RI: LOS `[3, 5, 10, 12, 15]` (ambang `> 10`), 1 pasien `is_readmisi_30_hari=true`.
  - Output: `ALOS = 9.00`, `ProporsiLOSPanjangPct = 40.00` (hanya 12 dan 15; 10 tidak termasuk karena strict `>`), `TingkatReadmisi30HariPct = 20.00`.

### `D12` — Kelengkapan Resume Medis ≤ 24 Jam per SMF (Tab Dokumentasi)
- **Sumber:** `mv_d09_d11_cost_los_readmisi` (filter wajib: `jenis_rawat = 'RI' AND is_resume_24_jam IS NOT NULL`)
- **Rumus:**
  - `KepatuhanResume24JamPct = safeDiv(COUNT(is_resume_24_jam = TRUE) * 100, COUNT(is_resume_24_jam IS NOT NULL))` — Target `≥ 90.00%`
- **Unit Test Vector `D12`:**
  - Input SMF Anak (RI): 18 `true`, 2 `false`.
  - Output: `KepatuhanResume24JamPct = 90.00` (`status: ON_TARGET`).

### `D13` — Temuan Audit & Sinyal Potensi Kecurangan (Tab Audit & SDM)
- **Sumber:** `audit_findings`
- **Rumus:**
  - `TotalTemuanTerbuka = COUNT(status IN ('TERBUKA', 'PROSES', 'ESKALASI'))`
  - `TemuanLewatTenggat = COUNT(status <> 'SELESAI' AND as_of_date > tenggat)`
  - `TemuanSegeraJatuhTempo = COUNT(status <> 'SELESAI' AND tenggat >= as_of_date AND (tenggat - as_of_date) <= early_warning_days)` *(default 14 hari kalender)*
  - `TotalNilaiDampakTerbuka = SUM(nilai_dampak) WHERE status <> 'SELESAI'`
- **Unit Test Vector `D13`:**
  - Input (`as_of_date=2027-03-01`, `early_warning_days=14`): T1 (`tenggat=2027-02-25`, `TERBUKA`, `10_000_000`), T2 (`tenggat=2027-03-10`, `PROSES`, `5_000_000`), T3 (`tenggat=2027-03-20`, `SELESAI`, `8_000_000`).
  - Output: `TotalTemuanTerbuka=2`, `TemuanLewatTenggat=1`, `TemuanSegeraJatuhTempo=1`, `TotalNilaiDampakTerbuka=15_000_000`.

### `D14` — Produktivitas & Beban Kerja Koder (Tab Audit & SDM)
- **Sumber:** `mv_d14_coder_productivity`
- **Rumus per `kode_koder`:**
  - `TotalBerkas = berkas_ri + berkas_rj`
  - `RataBerkasRIPerHari = safeDiv(berkas_ri, hari_kerja)`
  - `RataBerkasRJPerHari = safeDiv(berkas_rj, hari_kerja)`
  - `RataTotalBerkasPerHari = safeDiv(TotalBerkas, hari_kerja)`
  - `TotalJamLembur = SUM(jam_lembur)`
- **Unit Test Vector `D14`:**
  - Input `KDR-02`: `hari_kerja=20, berkas_ri=120, berkas_rj=380, pending_dijawab=15, jam_lembur=6.50`.
  - Output: `RataBerkasRIPerHari = 6.00`, `RataBerkasRJPerHari = 19.00`, `RataTotalBerkasPerHari = 25.00`, `TotalJamLembur = 6.50`.

---

## 3. Mesin Narasi Otomatis "Jawaban Singkat" (Deterministik per 6 Tab)

Setiap endpoint tab menghasilkan blok `narrative` (`{ "headline": "...", "bullets": [...], "severity": "OK|WARNING|CRITICAL" }`) secara deterministik di Go berdasarkan ambang `system_settings`:

1. **Tab Ringkasan (`D01`, `D02`):** Membandingkan `RasioPendingPct` vs target 5%, `AkurasiKodingTimPct` vs target 95%, serta menyebutkan jumlah item merah di Watchlist.
2. **Tab Pending & Umur (`D03`, `D04`):** Menyebutkan penyebab pending nomor 1 terbesar (rupiah), jumlah pending lewat tenggat, serta total berkas & rupiah pada bucket `ORANYE + MERAH + KEDALUWARSA` (> 60 hari).
3. **Tab Koding & iDRG (`D05`–`D07`):** Menyebutkan jumlah koder di bawah target akurasi 95%; jika `ENABLE_IDRG=false` dan data paralel kosong, menampilkan kalimat eksplisit *"Simulasi iDRG belum aktif — menampilkan distribusi severity INA-CBG sebagai baseline"*; jika data paralel tersedia, menyebutkan total selisih tarif iDRG dan jumlah kasus *severity drop*.
4. **Tab Dokumentasi (`D08`, `D12`):** Menyebutkan capaian kepatuhan Resume ≤ 24 jam vs target 90%, SMF terendah, serta jumlah *query* DPJP terbuka yang melewati 48 jam.
5. **Tab Biaya & Piutang (`D09`–`D11`):** Menyebutkan total *Cost Gap* (surplus/defisit), 1 SMF dengan defisit terdalam, total piutang lewat jatuh tempo, serta tingkat readmisi ≤ 30 hari.
6. **Tab Audit & SDM (`D13`, `D14`):** Menyebutkan jumlah temuan terbuka & lewat tenggat, nilai dampak terbuka, serta koder dengan beban berkas/hari dan jam lembur tertinggi.
