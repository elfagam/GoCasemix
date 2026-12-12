# Master PRD Blueprint — P0 May 2026 Data Accuracy Fixes (`p0-may2026-accuracy`)

**Author:** Daan Soedirman (Architect, Divisi 1)  
**Target Workspace:** `/Users/elfagam/gocasemix`  
**Scope:** Fix all 4 P0 data accuracy blockers verified on live May 2026 RSAS data (6,504 SEPs: 1,735 RI + 4,769 RJ) plus V-Klaim status `"1"` vs `"2"` classification.  
**Invariants:** Zero-PII preserved across SIMRS/V-Klaim/API/Exports; all monetary values strictly `BIGINT` / `int64` whole IDR; all Materialized Views retain plain-column non-null `UNIQUE INDEX` for `REFRESH MATERIALIZED VIEW CONCURRENTLY` and zero `CURRENT_DATE`/`NOW()` inside MVs.

---

## Verified Baseline (May 2026 Live DB — Before Fixes)

| Metric / Issue | Observed Baseline (May 2026) | Root Cause |
|---|---|---|
| **P0-1: D04 False Aging** | 6,504 SEPs flagged unsent/aging (all `tgl_kirim_klaim IS NULL`), including 5,859 already verified by BPJS (`1,632 RI LAYAK`, `4,225 RJ LAYAK`, `2 RJ TIDAK_LAYAK`) | `mv_d04_claim_aging` & `QueryD04ClaimDetails` filter only `tgl_kirim_klaim IS NULL` without `status_klaim = 'BELUM_KIRIM'` |
| **P0-2: `tarif_inacbg = 0` & Status `"1"`** | `sum_tarif_inacbg = Rp 0` vs `sum_nilai_disetujui = Rp 15,019,353,307`; D01 `RasioPersetujuanPct = null`; D02 nominals = `Rp 0`; D09 `CostCoverageRatioPct = 0%`, `CostGap = -Rp 25.99B` | E-Klaim worker inactive; V-Klaim parser ignores `byTarifGruper`, `byPengajuan`, `Inacbg.kode`; MVs don't fallback to `nilai_disetujui`; `parser.go` maps status `"1"` (Proses Verifikasi) to `"PENDING"` |
| **P0-3: Unnormalized `smf_code`** | 1,557/1,735 RI SEPs = `IGDK` + 15 raw Khanza poli codes (`LY131`, `U0044`, …); RJ has mixed-case/typos/truncations (`Bedah Onkologi` vs `BEDAH ONKOLOGI`, `U0037`); `FilterBar.vue` hardcoded to 10 codes (with `ORTOPEDI` typo) | `mysql_ro_adapter.go` reads `nmpolitujuan`/`kd_poli` for RI instead of DPJP `spesialis.nm_sps`; no canonical SMF normalizer; no `GET /api/v1/master-lists` endpoint; frontend never fetches `master_lists` |
| **P0-4: `biaya_riil_rs` Double-Count** | 36 May 2026 RJ SEPs share `no_rawat` with RI SEPs, double-counting **Rp 659,438,671** of inpatient `billing` onto RJ (`30 BELUM_KIRIM` = Rp 639.9M, `6 LAYAK` = Rp 19.5M) | `billing.status` is an itemized enum (`Operasi`, `Obat`, `Ranap Dokter Paramedis`, …), not `Ralan`/`Ranap`; RJ SEP sums full `billing` even when an RI SEP exists on the same `no_rawat` |

---

## Phase 1: DB Migration & Materialized Views (`000005_fix_p0_accuracy_mvs`)

**Target Files:**
- `backend/migrations/000005_fix_p0_accuracy_mvs.up.sql` (new)
- `backend/migrations/000005_fix_p0_accuracy_mvs.down.sql` (new)

### Technical Design
1. **`mv_d04_claim_aging` (P0-1):** Drop and recreate with `WHERE c.tgl_kirim_klaim IS NULL AND c.status_klaim = 'BELUM_KIRIM'`, keeping `CREATE UNIQUE INDEX uq_mv_d04_claim_aging ON mv_d04_claim_aging (smf_code, jenis_rawat, tgl_pulang)`.
2. **`mv_d01_d02_claim_monthly` & `mv_d09_d11_cost_los_readmisi` (P0-2):** Drop and recreate with defensive tariff fallback expression `COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0)` for `sum_tarif_inacbg` and `sum_cost_gap`:
   ```sql
   -- In mv_d01_d02_claim_monthly:
   COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0)), 0)::BIGINT AS sum_tarif_inacbg

   -- In mv_d09_d11_cost_los_readmisi:
   COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0)), 0)::BIGINT AS sum_tarif_inacbg,
   COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0) - c.biaya_riil_rs), 0)::BIGINT AS sum_cost_gap
   ```
   Preserve exact existing column names and plain-column `UNIQUE INDEX` definitions (`uq_mv_d01_d02_claim_monthly`, `uq_mv_d09_d11_cost_los_readmisi`).
3. **`master_lists` SMF Expansion (P0-3):** Upsert all canonical RSAS SMF codes observed across live SIMRS `spesialis` and `poliklinik` tables:
   `PENYAKIT_DALAM`, `BEDAH`, `OBGYN`, `ANAK`, `SARAF`, `JANTUNG`, `PARU`, `MATA`, `THT`, `ORTHOPEDI`, `BEDAH_ONKOLOGI`, `BEDAH_SARAF`, `BEDAH_VASKULER`, `BTKV`, `GIGI_BEDAH_MULUT`, `HEMODIALISA`, `IGD`, `JIWA`, `KULIT_KELAMIN`, `ONKOLOGI_GINEKOLOGI`, `REHAB_MEDIK`, `UROLOGI`, `UMUM`.
4. **Down Migration:** Restore the original `000003` definitions of `mv_d04_claim_aging`, `mv_d01_d02_claim_monthly`, and `mv_d09_d11_cost_los_readmisi` and delete the newly added `master_lists` SMF rows.

### Checklist
- [x] Create `backend/migrations/000005_fix_p0_accuracy_mvs.up.sql` recreating `mv_d04_claim_aging`, `mv_d01_d02_claim_monthly`, `mv_d09_d11_cost_los_readmisi` with plain-column `UNIQUE INDEX`es and seeding canonical `master_lists(list_type='SMF')`.
- [x] Create `backend/migrations/000005_fix_p0_accuracy_mvs.down.sql` for clean rollback.

---

## Phase 2: Backend SIMRS, V-Klaim, Repository, API & Unit Tests

**Target Files:**
- `backend/internal/worker/vklaim/provider.go`
- `backend/internal/worker/vklaim/parser.go`
- `backend/internal/worker/vklaim/live_adapter_test.go`
- `backend/internal/worker/simrs/smf_normalize.go` (new)
- `backend/internal/worker/simrs/smf_normalize_test.go` (new)
- `backend/internal/worker/simrs/mysql_ro_adapter.go`
- `backend/internal/repository/repository.go`
- `backend/internal/repository/postgres.go`
- `backend/internal/repository/d04_details.go`
- `backend/internal/repository/historical_import.go`
- `backend/internal/repository/memory.go`
- `backend/internal/repository/memory_w2.go`
- `backend/internal/handler/settings.go` (or new `master_lists.go`)
- `backend/internal/handler/router.go`
- `backend/internal/handler/d04_details_test.go`

### Technical Design

#### 2A. V-Klaim Parser & Upsert (P0-2 + Status `"1"` vs `"2"`)
1. `vklaim.VKlaimRecord`: add `TarifINACBG int64` and `INACBGCode string` (Zero-PII: `peserta` remains omitted).
2. `vklaim/parser.go`:
   - Add `Inacbg struct { Kode string `json:"kode"` } `json:"Inacbg"`` to `vklaimRawItem`.
   - Add `ByTarifGruper json.RawMessage `json:"byTarifGruper"`` and `ByPengajuan json.RawMessage `json:"byPengajuan"`` to `vklaimRawBiaya`.
   - Resolve `TarifINACBG`: `byTarifGruper` if `> 0`, else `byPengajuan`.
   - Fix `normalizeVKlaimStatus`:
     - `"1"` -> `"TERKIRIM"` (Proses Verifikasi — in flight, NOT pending!)
     - `"2"` -> `"PENDING"` (Pending Verifikasi)
     - `"3"` -> `"LAYAK"`
     - `"4"` -> `"TIDAK_LAYAK"`
3. `repository/postgres.go` (`updateClaimFromVKlaimQuery`) & `repository/historical_import.go`:
   ```sql
   UPDATE claims SET
       status_klaim = $2,
       nilai_disetujui = $3,
       tgl_verifikasi_bpjs = $4,
       tarif_inacbg = CASE
           WHEN eklaim_synced_at IS NULL AND COALESCE(tarif_inacbg, 0) = 0 AND $5 > 0 THEN $5
           ELSE tarif_inacbg
       END,
       ina_cbg_code = CASE
           WHEN (ina_cbg_code IS NULL OR ina_cbg_code = '') AND NULLIF($6, '') IS NOT NULL THEN $6
           ELSE ina_cbg_code
       END,
       vklaim_synced_at = NOW(),
       updated_at = NOW()
   WHERE no_sep = $1
   ```
   Update `CompleteHistoricalImport` batch args to pass `record.TarifINACBG, record.INACBGCode` as `$5, $6` and shift `first, end, startedAt` to `$7, $8, $9`.
   Update `MemoryRepository.UpdateClaimFromVKlaim`, `QueryD01Input`, `QueryD02Rows`, `QueryD09Rows` to mirror the same fallback behavior.

#### 2B. D04 Aging Repository Fix (P0-1)
- `repository/d04_details.go`:
  - `PostgresRepository.QueryD04ClaimDetails`: enforce `tgl_kirim_klaim IS NULL AND status_klaim = 'BELUM_KIRIM'`.
  - `MemoryRepository.QueryD04ClaimDetails`: require `c.TglKirimKlaim == nil && c.StatusKlaim == "BELUM_KIRIM"`.
- `repository/memory_w2.go`:
  - `MemoryRepository.QueryD04Claims`: require `c.TglKirimKlaim == nil && c.StatusKlaim == "BELUM_KIRIM"`.

#### 2C. SIMRS MySQL Adapter: RI SMF Resolution & Billing Dedup (P0-3 & P0-4)
1. **RI SMF Resolution (P0-3):** Verified 100% (1,735/1,735) coverage on live May 2026 RI SEPs via 3-tier DPJP -> `spesialis` lookup:
   ```sql
   LEFT JOIN (
       SELECT kd_dokter_bpjs, MIN(kd_dokter) AS kd_dokter
       FROM maping_dokter_dpjpvclaim
       GROUP BY kd_dokter_bpjs
   ) AS md_dpjp ON md_dpjp.kd_dokter_bpjs = bs.kddpjp
   LEFT JOIN dokter d_bpjs ON d_bpjs.kd_dokter = md_dpjp.kd_dokter
   LEFT JOIN spesialis s_bpjs ON s_bpjs.kd_sps = d_bpjs.kd_sps AND s_bpjs.kd_sps <> '-'
   LEFT JOIN (
       SELECT no_rawat, MIN(kd_dokter) AS kd_dokter
       FROM dpjp_ranap
       GROUP BY no_rawat
   ) AS dr_ri ON dr_ri.no_rawat = bs.no_rawat
   LEFT JOIN dokter d_ri ON d_ri.kd_dokter = dr_ri.kd_dokter
   LEFT JOIN spesialis s_ri ON s_ri.kd_sps = d_ri.kd_sps AND s_ri.kd_sps <> '-'
   LEFT JOIN dokter d_reg ON d_reg.kd_dokter = rp.kd_dokter
   LEFT JOIN spesialis s_reg ON s_reg.kd_sps = d_reg.kd_sps AND s_reg.kd_sps <> '-'
   ```
   Select `smf_code`:
   ```sql
   CASE
       WHEN bs.jnspelayanan = '1' THEN COALESCE(
           NULLIF(TRIM(s_bpjs.nm_sps), ''),
           NULLIF(TRIM(s_ri.nm_sps), ''),
           NULLIF(TRIM(s_reg.nm_sps), ''),
           NULLIF(TRIM(rp.kd_poli), ''),
           'UMUM'
       )
       ELSE COALESCE(
           NULLIF(TRIM(bs.nmpolitujuan), ''),
           NULLIF(TRIM(rp.kd_poli), ''),
           'UMUM'
       )
   END AS smf_code
   ```
2. **Canonical Go Normalizer (`backend/internal/worker/simrs/smf_normalize.go`):**
   - Called on `ep.SMFCode` inside `scanSIMRSEpisode` (and `NormalizeSMFCode` exported for reuse/testing).
   - Maps all verified RSAS Khanza `spesialis.nm_sps`, `bridging_sep.nmpolitujuan`, and `kd_poli` codes to canonical `master_lists(list_type='SMF')` codes (e.g., `Syaraf` -> `SARAF`, `Obsgyn` -> `OBGYN`, `Jantung dan Pembulu Darah` / `JANTUNG DAN PEMBULUH DARAH` / `Pelayanan jantung anak dan PJB` -> `JANTUNG`, `THT-KL` -> `THT`, `Bedah Syaraf` -> `BEDAH_SARAF`, `Subspesialis Onkologi` / `Bedah Onkologi` -> `BEDAH_ONKOLOGI`, `onkologi ginekologi` -> `ONKOLOGI_GINEKOLOGI`, `Installasi Rehabilitasi Medik` / `REHABILITASI MEDIK` -> `REHAB_MEDIK`, `INSTALASI GAWAT DARURAT` / `IGDK` -> `IGD`, `BTKV (BEDAH THORAX KARDIOVASKU` / `U0037` -> `BTKV`, `GIGI BEDAH MULUT` -> `GIGI_BEDAH_MULUT`, `KULIT KELAMIN` -> `KULIT_KELAMIN`, `PENYAKIT DALAM` -> `PENYAKIT_DALAM`, `Bedah Vaskuler` -> `BEDAH_VASKULER`, `ORTOPEDI` -> `ORTHOPEDI`, etc.).
3. **Billing Double-Count Prevention (P0-4):**
   ```sql
   CASE
       WHEN page.jenis_rawat = 'RJ' AND EXISTS (
           SELECT 1
           FROM bridging_sep bs_ri
           WHERE bs_ri.no_rawat = page.no_rawat
             AND bs_ri.jnspelayanan = '1'
             AND bs_ri.no_sep IS NOT NULL
             AND bs_ri.no_sep <> ''
       ) THEN 0
       ELSE (
           SELECT CAST(COALESCE(SUM(billing.totalbiaya), 0) AS SIGNED)
           FROM billing
           WHERE billing.no_rawat = page.no_rawat
       )
   END AS biaya_riil_rs
   ```

#### 2D. Master Lists API Endpoint (P0-3)
- Add `MasterListRecord` struct and `ListMasterLists(ctx context.Context, listType string) ([]MasterListRecord, error)` to `Repository` (`PostgresRepository` queries `master_lists WHERE is_active = TRUE` ordered by `sort_order, code`; `MemoryRepository` returns canonical defaults).
- Register `GET /api/v1/master-lists` (authenticated via `authMW`) accepting `?category=` or `?list_type=` query parameter and returning `{ "data": [...] }`.

### Checklist
- [x] Update `vklaim/provider.go` and `vklaim/parser.go` (`byTarifGruper`/`byPengajuan`/`Inacbg.kode` + status `"1"` -> `TERKIRIM`, `"2"` -> `PENDING`).
- [x] Update `repository/postgres.go`, `repository/historical_import.go`, and `repository/memory.go` for V-Klaim tariff/code fallback and D01/D02/D09 fallback.
- [x] Update `repository/d04_details.go` and `repository/memory_w2.go` to filter `status_klaim = 'BELUM_KIRIM'` on D04 aging.
- [x] Create `worker/simrs/smf_normalize.go` + `smf_normalize_test.go` and update `worker/simrs/mysql_ro_adapter.go` (RI DPJP `spesialis` join + `NormalizeSMFCode` + P0-4 RJ/RI `no_rawat` billing dedup).
- [x] Add `ListMasterLists` repository method and `GET /api/v1/master-lists` route in `handler/settings.go` & `handler/router.go`.
- [x] Update and run full Go unit test suite (`cd backend && go test -race ./...`).

---

## Phase 3: Frontend SMF Filter Sync

**Target Files:**
- `frontend/src/lib/format.ts`
- `frontend/src/lib/api.ts`
- `frontend/src/stores/app.ts`
- `frontend/src/components/FilterBar.vue` (verify dynamic rendering & locked SMF behavior)

### Technical Design
1. `frontend/src/lib/format.ts`:
   - Fix `ORTOPEDI` -> `ORTHOPEDI` in `DEFAULT_SMF_OPTIONS`.
   - Expand `DEFAULT_SMF_OPTIONS` with all canonical RSAS SMF codes matching `master_lists(list_type='SMF')` so fallback labels and `formatSmfLabel()` are 100% aligned.
2. `frontend/src/stores/app.ts`:
   - In `loadReferenceData(force = false)`, fetch `fetchMasterLists('SMF')` in parallel with `fetchSettings()`.
   - When non-empty, map `{ value: item.code, label: item.label }` into `smfOptions.value`.
   - Keep `DEFAULT_SMF_OPTIONS` as safe fallback when offline or unauthenticated.
3. `frontend/src/components/FilterBar.vue`:
   - Ensure `appStore.loadReferenceData()` is triggered if not yet loaded, and `activeSmfLabel` resolves labels from `appStore.smfOptions` first before falling back to `formatSmfLabel()`.

### Checklist
- [x] Align `DEFAULT_SMF_OPTIONS` (fix `ORTHOPEDI`, add canonical RSAS SMFs) in `frontend/src/lib/format.ts`.
- [x] Wire `fetchMasterLists('SMF')` into `useAppStore.loadReferenceData()` in `frontend/src/stores/app.ts`.
- [x] Verify `FilterBar.vue` resolves labels from dynamic `appStore.smfOptions` and passes `npm run type-check` / `npm run build`.

---

## Phase 4: Build, Apply Migration, Re-Import May 2026 & End-to-End Verification

### Execution Steps
1. Apply `backend/migrations/000005_fix_p0_accuracy_mvs.up.sql` to `casemix-postgres` (Docker Postgres only runs `/docker-entrypoint-initdb.d` on fresh volume, so apply explicitly via `docker exec -i casemix-postgres psql -U casemix -d casemix_hub -v ON_ERROR_STOP=1 < backend/migrations/000005_fix_p0_accuracy_mvs.up.sql`).
2. Rebuild & restart Docker stack (`docker compose -f deploy/docker-compose.yml --env-file .env up -d --build`).
3. Trigger a fresh Historical Import for **May 2026** (`POST /api/v1/sync/imports` with `{"tahun": 2026, "bulan": 5}`) — note: ensure `simrs_updated_at` / `vklaim_synced_at` timestamps allow overwriting existing May 2026 rows (or reset `vklaim_synced_at = NULL, tarif_inacbg = 0` for May 2026 before re-import so `CompleteHistoricalImport` updates every row cleanly).
4. Refresh all Materialized Views and verify every P0 acceptance criterion via SQL + HTTP API responses.

### Acceptance Criteria (Before vs After — May 2026)
- [x] **P0-1 (D04 Aging):** `mv_d04_claim_aging` for May 2026 contains **645** SEPs (`103 RI + 542 RJ`, strictly `BELUM_KIRIM`), down from 6,504. Zero `LAYAK` or `TIDAK_LAYAK` claims appear in `/api/v1/dashboard/pending-aging/claims`.
- [x] **P0-2 (Tarif & Status):** `sum_tarif_inacbg` > Rp 15B (not Rp 0); D01 `rasio_persetujuan_pct` is non-null (~95–100%); D02 status buckets have accurate non-zero nominals; D09 `cost_coverage_ratio_pct` is realistic (~55–70%, not 0%) and `total_cost_gap` is no longer `-Rp 25.99B`. Status `"1"` claims map to `TERKIRIM`, not `PENDING`.
- [x] **P0-3 (SMF Normalization):** Zero `IGDK` and zero raw `LY*`/`U00*` codes in May 2026 `claims.smf_code`; all distinct `smf_code` values in `claims` match `master_lists(list_type='SMF')`; `GET /api/v1/master-lists?category=SMF` returns the full canonical list; Frontend `FilterBar` displays and filters by canonical SMFs without zero-result mismatches.
- [x] **P0-4 (Billing Dedup):** All 36 May 2026 RJ SEPs sharing `no_rawat` with an RI SEP have `biaya_riil_rs = 0`, reducing total RJ `biaya_riil_rs` by **Rp 659,438,671** while preserving full RI episode `biaya_riil_rs`.
- [x] **Regression Guard:** `cd backend && go test -race ./...` passes 100%; `cd frontend && npm run build` passes with zero TS errors; Zero-PII verified on all API payloads.
