# Master PRD Blueprint: E-Klaim 5.10.7 Live Integration & D14 Audit/SDM Bridge

- **Suite ID**: `eklaim-live-and-d14-bridge`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Status**: `APPROVED_FOR_EXECUTION`
- **Scope**: Backend Worker B (`eklaim`, `worker`), Repository (`postgres`, `memory`), Frontend (`AuditSdmView.vue`), Live Deployment Verification
- **Database Schema Impact**: **Zero DDL / Zero migrations** (reuses existing `claims` and `coder_workload` tables; respects existing `CHECK` and `VARCHAR` constraints)
- **API Contract Impact**: **Zero breaking changes** (`D14WorkloadInput`, `D14Result`, and `Store` interfaces preserved)

---

## Context & Problem Statement

Live read-only intranet probing against the hospital's E-Klaim 5.10.7 server (`http://192.168.10.138/E-Klaim/ws.php`) confirmed network reachability and AES-256-CBC + HMAC-SHA256 decryption from both host and `casemix-worker`. However, enabling `EKLAIM_ADAPTER_MODE=live` currently exposes **6 critical defects** plus the **D14 Audit & SDM data disconnect**:

1. **Wrong grouper JSON path**: E-Klaim 5.10.7 returns `grouper.response_inacbg` (and `grouper.response_idrg` with `drg_code`/`total_tarif`/`cost_weight`/`mdc_number`), whereas `LiveAdapter` only reads legacy `grouper.response.cbg` and legacy `idrg.code`/`tariff`.
2. **RJ severity `'0'` dropped & CHECK violation risk**: `extractSeverityFromCode` only matches `I|II|III`, returning `""` for RJ codes (`-0`), which violates `claims_severity_inacbg_check` (`IS NULL OR IN ('0','I','II','III')`) when written as raw `""`.
3. **Missing DC sent timestamps**: E-Klaim 5.10.7 populates `bpjs_dc_sent_dttm` and `kemenkes_dc_sent_dttm` (or `"-"` when unsent), which `LiveAdapter` ignores.
4. **Zero-PII coder identifier gap**: `coder_nik` in live E-Klaim may contain a 16-digit numeric NIK (PII violation if stored raw), and `coder_nm` is not parsed as fallback.
5. **E2004 retry storm & head-of-line queue blocking**: E-Klaim returns `metadata.code == 400, error_no == "E2004"` for claims not yet registered in E-Klaim; `RunWorkerB` retries 5× with exponential backoff, leaves `eklaim_synced_at IS NULL`, and blocks newer 2026 claims because `ListPendingEKlaimSEPs` sorts `simrs_updated_at ASC`.
6. **Destructive `UPDATE` in `UpdateClaimFromEKlaim`**: Unconditional `tarif_inacbg = $6` overwrites existing V-Klaim backfilled tariffs with `0` on ungrouped/partial responses, and lacks length truncation for `kode_koder` (`VARCHAR(32)`) and `kelompok_kasus` (`VARCHAR(120)`).
7. **D14 Audit & SDM Disconnect**: `QueryD14Workloads` queries only the manual `coder_workload` table and ignores live `claims.kode_koder` synced from E-Klaim.

---

## Phase Checklist

### Phase 1 — E-Klaim 5.10.7 Live Parser & Safe Worker B Persistence
- [x] **1.1 Export sentinel `ErrClaimNotFound`** in `backend/internal/worker/eklaim/provider.go` (`var ErrClaimNotFound = errors.New("eklaim claim not found")`).
- [x] **1.2 Upgrade `LiveAdapter` (`backend/internal/worker/eklaim/live_adapter.go`)**:
  - Parse `grouper.response_inacbg` (`cbg.code`, `cbg.description`, `cbg.tariff` / `tariff` / `base_tariff`) with fallback to legacy `grouper.response.cbg`.
  - Fix `extractSeverityFromCode` to accept `'0'`, `'I'`, `'II'`, `'III'` (returning `""` only when ungrouped/unrecognized).
  - Parse timestamp priority: `bpjs_dc_sent_dttm` → `kemenkes_dc_sent_dttm` → `tgl_kirim` → `sent_at`, ignoring `""`, `"-"`, `"0000-00-00"`, and `"0000-00-00 00:00:00"`.
  - Parse `grouper.response_idrg` (`drg_code`, `drg_description`, `total_tarif`, `cost_weight`, `mdc_number`) with fallback to legacy `idrg` (`code`, `severity`, `tariff`).
  - Extract & sanitize coder identifier (`kode_koder` → `coder_nik` → normalized `coder_nm`, trimmed ≤ 32 chars):
    - **Zero-PII invariant**: Never store a 16-digit numeric NIK (`^\d{16}$`). If `coder_nik` is a 16-digit numeric NIK, deterministically hash it to `KDR-<8-char uppercase SHA-256 hex>` (or reject raw NIK in any field); non-16-digit codes (e.g. `KDR-09`) are preserved as-is.
  - Return wrapped `ErrClaimNotFound` when `metaCode == 400 && strings.EqualFold(error_no, "E2004")`.
- [x] **1.3 Harden Worker B (`backend/internal/worker/engine.go`)**:
  - Exclude `eklaim.ErrClaimNotFound` from `withRetry` (fail-fast alongside `crypto.ErrCryptoAuth`).
  - Make Worker B batch size configurable via `EngineOptions.EKlaimBatchSize` (default `500`).
  - On `errors.Is(err, eklaim.ErrClaimNotFound)`: call `e.store.UpdateClaimFromEKlaim(runCtx, eklaim.EKlaimGroupingResult{NoSEP: noSEP}, false)` to stamp `eklaim_synced_at = NOW()` without overwriting any existing columns and without incrementing `failed` (eliminates retry storms and head-of-line blocking with zero `Store` interface breakage).
- [x] **1.4 Safe Non-Destructive Persistence (`backend/internal/repository/postgres.go` & `memory.go`)**:
  - `UpdateClaimFromEKlaim`:
    - Truncate `kode_koder` ≤ 32 runes and `kelompok_kasus` ≤ 120 runes before query execution.
    - Use `COALESCE(NULLIF($2, ''), kode_koder)`, `COALESCE(NULLIF($3, ''), kelompok_kasus)`, `COALESCE(NULLIF($4, ''), ina_cbg_code)`, `COALESCE(NULLIF($5, ''), severity_inacbg)`, `CASE WHEN $6 > 0 THEN $6 ELSE tarif_inacbg END`, `COALESCE($7, tgl_kirim_klaim)`, and non-destructive iDRG updates so ungrouped/partial/`E2004` responses NEVER wipe out existing V-Klaim `tarif_inacbg` or trigger `CHECK` constraint failures.
    - Mirror identical non-destructive logic in `MemoryRepository.UpdateClaimFromEKlaim`.
  - `ListPendingEKlaimSEPs`:
    - Prioritize newest claims: `ORDER BY tgl_pulang DESC NULLS LAST, simrs_updated_at DESC NULLS LAST LIMIT $1` (and mirror descending `TglPulang` order in `MemoryRepository.ListPendingEKlaimSEPs`) so active 2026 months hydrate first.
- [x] **1.5 Unit Tests (`live_adapter_test.go`, `engine_test.go`)**:
  - Add real E-Klaim 5.10.7 JSON fixtures covering: RI (`response_inacbg`, severity `II`), RJ (`response_inacbg`, severity `'0'`, `bpjs_dc_sent_dttm`), ungrouped (`bpjs_dc_sent_dttm: "-"`), `E2004` (`ErrClaimNotFound`), `response_idrg` (`drg_code`, `total_tarif`, `cost_weight`, `mdc_number`), and 16-digit NIK Zero-PII hashing.
  - Add `engine_test.go` test verifying `ErrClaimNotFound` does NOT retry, marks `eklaim_synced_at`, preserves existing `tarif_inacbg`, and completes with `RecordsFailed == 0`.
  - **Verification Gate**: `go test ./internal/worker/... ./internal/repository/...` passes 100%.

---

### Phase 2 — Bridge E-Klaim `claims.kode_koder` → Audit & SDM (D14)
- [x] **2.1 Upgrade `PostgresRepository.QueryD14Workloads` (`backend/internal/repository/postgres_w3.go`)**:
  - Aggregate live claims per `(tahun_pulang, bulan_pulang, TRIM(kode_koder))` where `NULLIF(TRIM(kode_koder), '') IS NOT NULL` (filtered by `filter.Tahun` / `filter.Bulan`):
    - `berkas_ri = COUNT(*) FILTER (WHERE jenis_rawat = 'RI')`
    - `berkas_rj = COUNT(*) FILTER (WHERE jenis_rawat = 'RJ')`
    - `hari_kerja = GREATEST(COUNT(DISTINCT COALESCE(tgl_kirim_klaim::date, tgl_pulang)), 1)`
  - `FULL OUTER JOIN` with `coder_workload` on `(tahun, bulan, kode_koder)`:
    - `kode_koder = COALESCE(m.kode_koder, c.kode_koder)`
    - `jenjang = COALESCE(NULLIF(TRIM(m.jenjang), ''), 'Koder E-Klaim')`
    - `hari_kerja = COALESCE(m.hari_kerja, c.hari_kerja, 1)`
    - `berkas_ri = CASE WHEN m.kode_koder IS NOT NULL AND (m.berkas_ri > 0 OR m.berkas_rj > 0) THEN m.berkas_ri ELSE COALESCE(c.berkas_ri, m.berkas_ri, 0) END`
    - `berkas_rj = CASE WHEN m.kode_koder IS NOT NULL AND (m.berkas_ri > 0 OR m.berkas_rj > 0) THEN m.berkas_rj ELSE COALESCE(c.berkas_rj, m.berkas_rj, 0) END`
    - `pending_dijawab = COALESCE(m.pending_dijawab, 0)`
    - `jam_lembur = COALESCE(m.jam_lembur::FLOAT8, 0)`
  - Preserve exact `metrics.D14WorkloadInput` and `metrics.D14Result` JSON contracts.
- [x] **2.2 Mirror Merge Logic in `MemoryRepository.QueryD14Workloads` (`backend/internal/repository/memory_w3.go`)**:
  - Combine `r.claims` (non-empty `KodeKoder`, active working days from distinct `TglKirimKlaim` or `TglPulang` dates, min 1) with `r.coderWorkloads` using identical precedence rules.
- [x] **2.3 Verify & Polish `frontend/src/views/AuditSdmView.vue`**:
  - Ensure live E-Klaim rows with `jenjang === 'Koder E-Klaim'` (or empty fallback) render cleanly in the table badge, ECharts tooltip, and fallback narrative without assuming `jenjang` is restricted to `JUNIOR|MADYA|SENIOR|KOORDINATOR`.
- [x] **2.4 Unit Tests**:
  - Verify D14 populates directly from `claims.kode_koder` (RI/RJ split, active working days, default `Koder E-Klaim` jenjang).
  - Verify manual `coder_workload` rows cleanly override `jenjang`, `hari_kerja`, `pending_dijawab`, `jam_lembur` without duplicating coders.
  - **Verification Gate**: `go test ./internal/repository/... ./internal/metrics/... ./internal/handler/...` and `npm --prefix frontend run build` pass cleanly.

---

### Phase 3 — Enable Live E-Klaim, Rebuild Stack & Live E2E Verification
- [x] **3.1 Enable Live Mode Locally**:
  - Set `EKLAIM_ADAPTER_MODE=live` in `/Users/elfagam/gocasemix/.env` (**NEVER commit `.env`**; confirm `git status` excludes `.env`).
- [x] **3.2 Rebuild & Restart Services**:
  - Run `docker compose up -d --build api worker` (plus `frontend` if `AuditSdmView.vue` was modified).
- [x] **3.3 Trigger & Verify Live E-Klaim Sync (`WORKER_B_EKLAIM`)**:
  - Trigger `WORKER_B_EKLAIM` against `http://192.168.10.138/E-Klaim/ws.php`.
  - Verify PostgreSQL `claims`:
    - `eklaim_synced_at IS NOT NULL` populated for recent 2026 claims.
    - `kode_koder` populated and **Zero-PII** (zero 16-digit NIKs stored).
    - `severity_inacbg` populated including `'0'` for RJ and `'I'`/`'II'`/`'III'` for RI.
    - `tarif_inacbg` has **0 regressions** on previously V-Klaim-populated rows.
    - `tgl_kirim_klaim` populated from `bpjs_dc_sent_dttm`/`kemenkes_dc_sent_dttm`.
  - Verify `GET /api/v1/dashboard/audit-hr` returns live D14 coder productivity (`total_koder > 0`, `berkas_ri`, `berkas_rj`, `rata_total_berkas_per_hari`).
  - Verify `docker compose logs worker` has **zero `E2004` retry storms** and **zero PostgreSQL `CHECK` constraint errors**.

---

## Target Files & Ownership Matrix

| Phase | Files | Owner |
|---|---|---|
| Phase 1 | `backend/internal/worker/eklaim/provider.go`, `live_adapter.go`, `live_adapter_test.go`, `backend/internal/worker/engine.go`, `engine_test.go`, `backend/internal/repository/postgres.go`, `memory.go` | Zaki (Executor, Divisi 2) |
| Phase 2 | `backend/internal/repository/postgres_w3.go`, `memory_w3.go`, `memory_w3_test.go`, `frontend/src/views/AuditSdmView.vue` | Zaki (Executor, Divisi 2) |
| Phase 3 | `.env` (local only, gitignored), `docker compose` stack, live E2E verification | Zaki + Astrid (Verifier, Divisi 3) |

## Non-Negotiable Invariants
1. **Zero-PII**: No raw 16-digit NIK or patient identifiers may ever be persisted in `claims.kode_koder`, `sync_logs`, or API responses.
2. **Non-Destructive Sync**: Worker B must never wipe out valid `tarif_inacbg`, `ina_cbg_code`, or `severity_inacbg` when E-Klaim returns ungrouped/partial/`E2004` data.
3. **Zero Breaking Contracts**: `D14WorkloadInput`, `D14Result`, and `worker.Store` interfaces remain backward-compatible.
4. **Secret Hygiene**: `.env` and E-Klaim secret keys are never committed or logged.
