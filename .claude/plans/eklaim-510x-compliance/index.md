# Master PRD Blueprint: E-Klaim Build 5.10.x (2026) Web Service Compliance & Audit Hub Upgrade

- **Suite ID**: `eklaim-510x-compliance`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Status**: `APPROVED_FOR_EXECUTION`
- **Target Baseline**: Kemenkes E-Klaim Web Service Build `5.10.x` (Patch `20260112` / `5.10.7+` iDRG & KRIS)
- **Scope**:
  - **Jalur A (In-Scope, Phase 1–5)**: Read-Only E-Klaim 5.10.x Compliance, KRIS & Top-Up Parsing, Fail-Fast Error/Transport Hardening, 17-Code iDRG Ungroupable Catalog, Multiplicity Preservation, Conditional Clinical Audit Rules, PostgreSQL Migration `000023`, Vue 3 Koding/Audit UI, dan Dashboard P1 (`/audit-sdm`) & P2 (`/ringkasan`, `/biaya-rekonsiliasi`) Analytics & Watchlist.
  - **Jalur B (Deferred / Gated ADR)**: Active Coding / Write-Flow Workspace (30+ mutating E-Klaim WS methods), gated by Founder Hard Gate on `coder_nik` & Zero-PII policy.
- **Database Schema Impact**: Additive Migration `000023_eklaim_510x_compliance.{up,down}.sql` (follows `000022_coding_audit_suggestions`). Zero destructive DDL; preserves `claims.eklaim_coding` JSONB merge & `preserve_eklaim_grouping_history` trigger.
- **API Contract Impact**: **100% Backward-Compatible** (additive JSON fields only on `EKlaimCodingDetail`, `EKlaimGroupingSummary`, `IDRGParallelDetail`, `CodingCheckResult`; existing fields & `worker.Store` interface signatures preserved).

---

## 1. Executive Summary & Architectural Invariants

GoCasemix currently integrates with the hospital's E-Klaim 5.10.7 Web Service (`get_claim_data`) via `LiveAdapter` (`backend/internal/worker/eklaim/live_adapter.go`) and persists structured grouping data into `claims.eklaim_coding` (introduced in `000020_coding_reference_and_eklaim_results.up.sql`). While basic `response_inacbg` and `response_idrg` (`drg_code`, `total_tarif`, `cost_weight`, `total_cost_weight`, `mdc_number`) are parsed, full compliance with **E-Klaim Build 5.10.x (Patch 20260112)** requires closing four architectural gaps:

1. **Incomplete 5.10.x Payload & Transport Fidelity**: `LiveAdapter` currently sends `Content-Type: text/plain; charset=utf-8` instead of the official `application/x-www-form-urlencoded`, ignores KRIS/top-up breakdown fields (`kris_cost_weight`, `sub_acute_weight`, `chronic_weight`, `nbr`, `topup[]`), ignores 20260112 clinical indicators (`alteplase_ind`, `kantong_darah`, `dializer_single_use`, `apgar`, `persalinan`/`delivery`/`shk_*`, `ventilator`, `upgrade_class_payor`, `tarif_rs` 18 components), and only fail-fasts on `E2004` (causing retry storms on other deterministic `E2001`–`E2066` & `E2101` errors).
2. **Coarse Ungroupable Diagnostics & Multiplicity Loss**: `InvalidIDRGCode` (`coding_result.go`) treats all `36xxxxx` codes identically without surfacing the 17 specific root causes & corrective hints, while `codingProcedureCode` (`frontend/src/lib/codingResume.ts`) strips `+N` multiplicity suffixes during comparison/checking.
3. **Missing Conditional Clinical Audit Rules**: No automated non-PII pre-audit flagging for SITB TB (`A15.*`–`A19.*`), Hemodialysis `N-3-15-0` (`dializer_single_use`/`kantong_darah`), Stroke `G-4-14-*` (`alteplase_ind`), Neonate ≤1 day (`apgar`), Obstetrics (`persalinan`/`shk_*`), or `vvip`/Kelas 3 upgrade-class anomalies.
4. **Incomplete UI Observability**: `KodingIdrgView.vue` and `CodingCheckPanel.vue` do not yet display `cost_weight`, `kris_cost_weight`, `topup[]` itemized breakdown, `total_cost_weight`, 17-code `36xxxxx` corrective hints, `+N` multiplicity badges, or clinical/SITB audit flags.

### Non-Negotiable Architectural Invariants

1. **Zero-PII Invariant (CKL-026)**:
   - NEVER persist, log, or return patient-identifying fields (`nama_pasien`, `nik`, `no_rkm_medis`, `no_kartu`, `alamat`, `tgl_lahir`, `no_telp`) or raw 16-digit `coder_nik`.
   - Any 16-digit `coder_nik` MUST continue to be deterministically hashed via `sanitizeCoderID` (`KDR-<8-char SHA-256 hex>`).
   - Clinical indicators parsed from `get_claim_data` (`apgar`, `persalinan`, `ventilator`, `tarif_rs`, etc.) MUST store **only** de-identified clinical booleans, counts, scores, and whole-IDR integers — NEVER timestamps containing birth dates (`tgl_lahir`) or patient/baby names/NIKs.
   - `?mode=debug` MUST be strictly blocked when `APP_ENV=production` (or non-dev/non-staging) and MUST NEVER write raw decrypted payloads to `sync_logs` or stdout.
2. **Whole-IDR Monetary Precision (`BIGINT` / `int64`)**:
   - All monetary values (`tarif_inacbg`, `tarif_idrg_simulasi`, `topup[].tariff`, `topup_total_tarif`, `tarif_rs` 18 components) MUST use `int64` in Go and `BIGINT` in PostgreSQL. Float arithmetic on IDR is strictly forbidden.
   - Decimal weights (`cost_weight`, `kris_cost_weight`, `sub_acute_weight`, `chronic_weight`, `nbr`, `total_cost_weight`, `topup[].cost_weight`) are preserved as normalized numeric strings (`NUMERIC(10,4)` in PostgreSQL where indexed/aggregated) to avoid IEEE-754 rounding drift.
3. **Read-Only E-Klaim Boundary (Jalur A)**:
   - Jalur A (Phases 1–5) is **100% Read-Only** against E-Klaim WS (`get_claim_data`, and optional P2 `get_claim_status`). Zero write/mutating E-Klaim methods (`set_claim_data`, `grouper`, `claim_final`, `send_claim*`, etc.) may be invoked in Jalur A.
4. **Non-Destructive Persistence & Backward Compatibility**:
   - Partial or ungrouped E-Klaim responses MUST NEVER overwrite valid existing `tarif_inacbg`, `ina_cbg_code`, `severity_inacbg`, or `tarif_idrg_simulasi`.
   - `claims.eklaim_coding` JSONB merge (`||`) and `preserve_eklaim_grouping_history` trigger remain intact.
   - All existing REST endpoints (`/api/v1/idrg-parallel/*`, `/api/v1/coding-master/*`, `/api/v1/dashboard/*`) and `worker.Store` interface methods remain backward-compatible.

---

## 2. System Topology (Jalur A Data Flow)

```mermaid
flowchart LR
    EK["E-Klaim WS 5.10.x<br/>(application/x-www-form-urlencoded)<br/>AES-256-CBC + HMAC-SHA256"]
    LA["LiveAdapter<br/>(live_adapter.go)<br/>+ Error Taxonomy<br/>+ 5.10.x Parser"]
    ENG["Sync Engine / Worker B<br/>(engine.go & idrg_claim_sync.go)<br/>Fail-Fast vs Retryable"]
    AUD["Clinical Audit & Ungroupable Engine<br/>(backend/internal/worker/eklaim/<br/>ungroupable.go + clinical_audit.go)"]
    PG["PostgreSQL (Migration 000023)<br/>claims (eklaim_coding JSONB +<br/>KRIS/Top-Up/Audit columns)"]
    API["Go REST API<br/>(idrg_claim_sync.go,<br/>coding_catalog.go)"]
    UI["Vue 3 Audit Hub<br/>(KodingIdrgView.vue,<br/>CodingCheckPanel.vue)"]

    EK <-->|"get_claim_data (read-only)"| LA
    LA --> ENG
    ENG --> AUD
    AUD --> PG
    PG --> API
    API --> UI
```

---

## 3. Scope Utama — Jalur A (Phase 1–5: E-Klaim Build 5.10.x Read-Only Compliance & Audit Hub Upgrade)

### Phase 1: Backend E-Klaim 5.10.x Protocol, Payload Parsing & Error/Transport Hardening

**Objective**: Upgrade `LiveAdapter`, `ClaimCoding`, and `Engine` to parse the complete E-Klaim 5.10.x `get_claim_data` payload (KRIS, Top-Up, 20260112 clinical indicators, 18-component `tarif_rs`), conform to official HTTP transport headers, and classify all E-Klaim WS error codes into Fail-Fast vs Retryable.

#### 1.1 Transport & Debug Guard (`backend/internal/worker/eklaim/live_adapter.go`, `backend/internal/config/config.go`, `factory.go`)
- [x] **HTTP Content-Type**: Change `httpReq.Header.Set("Content-Type", ...)` in `LiveAdapter.GetClaimData` from `text/plain; charset=utf-8` to **`application/x-www-form-urlencoded`** per official Kemenkes E-Klaim 5.10.x WS specification.
- [x] **Dev-Only `?mode=debug` Guard**:
  - Add optional config flag `EKLAIM_DEBUG_MODE` (bool, default `false`) in `backend/internal/config/config.go`.
  - **Hard Security Guard**: In `config.Validate()` and `NewLiveAdapter`, reject/force-disable `debugMode` if `APP_ENV` is `production` or `prod` (return startup validation error if `EKLAIM_DEBUG_MODE=true` in production).
  - When `debugMode == true` (dev/local only): append `?mode=debug` to `baseURL` and send/receive plaintext JSON bypassing `EncryptEKlaim`/`DecryptEKlaim`, while still prohibiting logging of PII fields.

#### 1.2 Complete 5.10.x `get_claim_data` Structs & Parsing (`live_adapter.go`, `coding_result.go`, `provider.go`)
- [x] **Upgrade `eklaimIDRG` & `GroupingSummary`**:
  - Parse additional `response_idrg` fields:
    - `kris_cost_weight` (`json.RawMessage` -> `string`, normalized via `numericText`)
    - `sub_acute_weight` (`json.RawMessage` -> `string`)
    - `chronic_weight` (`json.RawMessage` -> `string`)
    - `nbr` (`json.RawMessage` -> `string`, National Base Rate)
    - `mdc_number` (`string`) & `mdc_description` (`string`)
    - `topup` (`[]eklaimIDRGTopup`): each item contains `code` (`string`), `description` (`string`), `type` (`string`, e.g. `special_procedure`, `special_prosthesis`, `special_drug`, `special_investigation`, `sub_acute`, `chronic`), `qty` (`int`), `cost_weight` (`string`), `tariff` (`int64` via `parseWholeIDR`), and `topup_options` (`[]IDRGTopupOption` with `code`, `description`, `type`, `cost_weight`, `tariff`).
  - Extend `GroupingSummary` in `coding_result.go` (all new fields `omitempty` for backward compatibility):
    ```go
    type IDRGTopupItem struct {
        Code         string            `json:"code"`
        Description  string            `json:"description,omitempty"`
        Type         string            `json:"type,omitempty"`
        Qty          int               `json:"qty,omitempty"`
        CostWeight   string            `json:"cost_weight,omitempty"`
        Tariff       *int64            `json:"tariff,omitempty"`
        TopupOptions []IDRGTopupOption `json:"topup_options,omitempty"`
    }

    type IDRGTopupOption struct {
        Code        string `json:"code"`
        Description string `json:"description,omitempty"`
        Type        string `json:"type,omitempty"`
        CostWeight  string `json:"cost_weight,omitempty"`
        Tariff      *int64 `json:"tariff,omitempty"`
    }
    ```
    Add to `GroupingSummary`: `MDCNumber string`, `MDCDescription string`, `KRISCostWeight string`, `SubAcuteWeight string`, `ChronicWeight string`, `NBR string`, `Topups []IDRGTopupItem`, `TopupTotalTariff *int64`, `UngroupableReasonCode string`.
- [x] **Parse 20260112 Non-PII Clinical Indicators (`eklaimClaimData` -> `ClaimCoding.Clinical`)**:
  - Parse from `response.data` into a Zero-PII `ClinicalIndicators` struct attached to `ClaimCoding`:
    - `AlteplaseInd *int` (`alteplase_ind`: `0`/`1`)
    - `KantongDarah *int` (`kantong_darah`: count)
    - `DializerSingleUse *int` (`dializer_single_use`: `0`/`1`)
    - `UpgradeClassInd *int` (`upgrade_class_ind`), `UpgradeClassClass string` (`upgrade_class_class`, e.g. `kelas_1`, `vip`, `vvip`), `UpgradeClassPayor string` (`upgrade_class_payor`), `KelasRawat string` (`kelas_rawat`)
    - `Ventilator *VentilatorSummary` (`ventilator`: `use_ind`, `duration_hours` derived only as integer hours — never raw patient timestamps)
    - `APGAR *APGARSummary` (`apgar`: `menit_1` & `menit_5` component scores only — zero PII)
    - `Persalinan *PersalinanSummary` (`persalinan`: `usia_kehamilan`, `gravida`, `partus`, `abortus`, `onset_kontraksi`, `delivery_count` from `delivery[]`, `shk_spesimen_ambil`, `shk_lokasi`, `shk_alasan` — strictly stripping any birth datetime or baby identity)
    - `TarifRS *TarifRSBreakdown` (18 whole-IDR `int64` components: `prosedur_non_bedah`, `prosedur_bedah`, `konsultasi`, `tenaga_ahli`, `keperawatan`, `penunjang`, `radiologi`, `laboratorium`, `pelayanan_darah`, `rehabilitasi`, `kamar`, `rawat_intensif`, `obat`, `obat_kronis`, `obat_kemoterapi`, `alkes`, `bmhp`, `sewa_alat`, plus computed `total_tarif_rs int64`)
    - `SITBNoRegisterPresent bool` (boolean presence only — NEVER store raw SITB patient register number if considered quasi-identifier, or store presence + `sitb_validated bool` status)
    - `UmurHari *int` (derived integer age-in-days if present from non-PII `usia_hari` / `age_days` field, never storing `tgl_lahir`)
  - Update `ClaimCoding.Empty()` and `ClaimCoding.Merge()` to preserve `Clinical` non-destructively.

#### 1.3 Fail-Fast Error Taxonomy (`backend/internal/worker/eklaim/errors.go`, `live_adapter.go`, `engine.go`, `idrg_claim_sync.go`)
- [x] **Create `backend/internal/worker/eklaim/errors.go`**:
  - Define typed `EKlaimWSError` (`MetaCode int`, `ErrorNo string`, `Message string`, `Category ErrorCategory`, `Retryable bool`) implementing `error` and `Unwrap()`.
  - Keep `ErrClaimNotFound` (`E2004`) compatible with `errors.Is(err, eklaim.ErrClaimNotFound)`.
  - Export sentinel `ErrNonRetryableWS` for deterministic upstream rejection.
  - **Classification Matrix**:
    - **Non-Retryable / Fail-Fast (zero `withRetry` attempts)**:
      - `E2004`: Claim not found (`ErrClaimNotFound` — defer & stamp `eklaim_synced_at`, `RecordsFailed` unchanged).
      - `E2001`–`E2066` (except `E2029`) & `E2101`: Invalid method, invalid/missing parameter, invalid SEP format, invalid date, claim already finalized/locked, invalid diagnosis/procedure code, invalid coder NIK, invalid hospital code, unauthorized method, duplicate claim, etc. (`ErrNonRetryableWS` — do NOT retry, log sanitized error code & summary, increment `failed` without blocking batch).
      - `crypto.ErrCryptoAuth`: Invalid key/HMAC signature (abort worker run immediately as today).
    - **Retryable (exponential backoff via `withRetry`)**:
      - `E2029` (transient lock/busy/rate-limit on E-Klaim server).
      - HTTP `429`, `500`–`599`, network `net.Error` / timeout / EOF.
- [x] **Update `Engine.withRetry` (`backend/internal/worker/engine.go`)**:
  - Short-circuit retry loop immediately when `errors.Is(lastErr, crypto.ErrCryptoAuth) || errors.Is(lastErr, eklaim.ErrClaimNotFound) || errors.Is(lastErr, eklaim.ErrNonRetryableWS)`.
- [x] **Update `Engine.SyncClaimIDRG` (`backend/internal/worker/idrg_claim_sync.go`)**:
  - Preserve `IDRGClaimNotFound` for `E2004` and surface structured error code on `ErrNonRetryableWS` so `SyncClaimIDRG` handler can return clear actionable Indonesian messages without 502 retry delays.

---

### Phase 2: Katalog 17 Kode Ungroupable iDRG (`36xxxxx`), Multiplicity & Clinical Audit Rules

**Objective**: Build deterministic, table-driven backend domain modules for (a) the 17 official iDRG `36xxxxx` ungroupable/unrelated codes with root-cause explanations and corrective guidance, (b) preservation of iDRG procedure multiplicity (`+N`) and setting (`#`/duplication) semantics, and (c) conditional 5.10.x clinical audit rules.

#### 2.1 Katalog 17 Kode Ungroupable / Unrelated iDRG (`backend/internal/worker/eklaim/ungroupable.go`)
- [x] Implement `LookupIDRGUngroupable(code string) (UngroupableInfo, bool)` and `AllIDRGUngroupables() []UngroupableInfo` covering all **17 official E-Klaim 5.10.x `36xxxxx` codes (Dokumen Resmi PDF Kemenkes 5.10.x, hal. 61–62)**:

| # | Kode iDRG | Judul Resmi E-Klaim 5.10.x | Penyebab Utama | Rekomendasi Perbaikan & Kode Pendamping |
|---|---|---|---|---|
| 1 | `3611199` | Primary Diagnosis code is not valid for Female or Male | Ketidaksesuaian jenis kelamin pasien dengan diagnosis utama | Verifikasi jenis kelamin pasien pada resume/SEP dan sesuaikan kode ICD-10 diagnosis utama |
| 2 | `3611299` | Diagnosis code is not valid for patient's age | Ketidaksesuaian usia pasien dengan diagnosis | Verifikasi usia pasien dan batasan umur kode ICD-10 yang digunakan |
| 3 | `36000x9` | Unrelated OR Procedure (`3600009`–`3600099` / pattern `36000.9`) | Ketidaksesuaian antara diagnosis utama dan tindakan operasi (OR) | Tinjau kesesuaian diagnosis utama dengan indikasi tindakan operasi atau periksa kode ICD-9-CM |
| 4 | `3635929` | Ungroupable: Missing Rehab. Consultation Proc | Kasus rehabilitasi medis tanpa kode tindakan konsultasi rehabilitasi | Tambahkan kode konsultasi rehabilitasi medis: `89.01`–`89.09` |
| 5 | `3612011` / `3612031` | Missing code also for lens insertion proc | Tindakan katarak/lensa tanpa kode penyerta insersi lensa intraokular | Tambahkan kode: `13.70`–`13.72` (*Insertion of pseudophakos*) |
| 6 | `3614129` | Respiratory Drug Resistance TB w/o Drug Type | TB saluran napas resisten obat tanpa kode jenis resistensi obat | Tambahkan kode resistensi obat: `U82.20`–`U85.0` |
| 7 | `3614229` | Respiratory Drug Resistance TB w/o Episode Type | TB saluran napas resisten obat tanpa kode tipe episode TB | Tambahkan kode episode TB: `U84.31`–`U84.35` |
| 8 | `3615029` | Missing Code Also: Angiocardiography Proc | Tindakan kardiovaskular memerlukan kode penyerta angiokardiografi | Tambahkan kode angiokardiografi: `88.51`–`88.58` |
| 9 | `3615129` | Missing Code Also: Catheterization Proc | Tindakan kardiovaskular memerlukan kode penyerta kateterisasi jantung | Tambahkan kode kateterisasi: `37.21`–`37.23` |
| 10 | `3615229` | Stent Insertion w/o Number of Stent or Vessels | Insersi stent tanpa kode jumlah stent atau pembuluh darah | Tambahkan kode jumlah stent: `00.45`–`00.48` |
| 11 | `3615329` | Number of Stent w/o Insertion Proc | Kode jumlah stent diinput tanpa kode prosedur insersi stent | Tambahkan kode: `00.55`, `39.90` (*Stent insertion*) |
| 12 | `3615429` | Angioplasty w/o Number of Vessels | Prosedur angioplasti tanpa kode jumlah pembuluh darah yang ditangani | Tambahkan kode jumlah pembuluh darah: `00.40`–`00.43` |
| 13 | `3615529` | Missing code also (`00.56` or `00.57`) | Prosedur implantasi defibrilator tanpa kode penyerta `00.56` / `00.57` | Tambahkan kode: `00.56`–`00.57` (*Defibrillator implantation*) |
| 14 | `36001x9` | Ungroupable: Radiotherapy Session w/o Radiotherapy Proc (`3600109`–`3600199`) | Sesi radioterapi (`Z51.0`) diinput tanpa kode prosedur radioterapi | Tambahkan kode radioterapi: `92.20`–`92.27` |
| 15 | `36002x9` | Ungroupable: Radiotherapy w/o `Z51.0` (`3600209`–`3600299`) | Prosedur radioterapi diinput tanpa diagnosis sesi radioterapi `Z51.0` | Tambahkan diagnosis `Z51.0` (*Radiotherapy session*) |
| 16 | `36003x9` | Ungroupable: Chemotherapy Proc w/o `Z51.1` (`3600309`–`3600399`) | Prosedur kemoterapi diinput tanpa diagnosis sesi kemoterapi `Z51.1` | Tambahkan diagnosis `Z51.1` (*Chemotherapy session*) |
| 17 | `3635129` | Ungroupable: Rehabilitation without Procedures | Diagnosis rehabilitasi medis tanpa kode tindakan rehabilitasi spesifik | Tambahkan kode tindakan rehabilitasi medis yang spesifik sesuai layanan |

  - Note: Keep `InvalidIDRGCode(code)` returning `true` for any 7-digit `36[0-9]{5}` code as a safety net, while `LookupIDRGUngroupable(code)` resolves exact codes first (including both `3612011` and `3612031`) and pattern families (`36000.9`, `36001.9`, `36002.9`, `36003.9`) second, returning a structured `UngroupableInfo{Code, Family, Title, Cause, Recommendation, SuggestedCompanionCodes []string}`.

#### 2.2 Multiplicity (`+N`) & Setting (`#`/Duplication) Preservation (`backend/internal/coding/`, `frontend/src/lib/codingResume.ts`)
- [x] **Backend (`backend/internal/coding/catalog.go`, `backend/internal/handler/coding_catalog.go`)**:
  - Add optional `Multiplicity int` (`json:"multiplicity,omitempty"`, default `1`) and `SettingCount int` (`json:"setting_count,omitempty"`, default `1`) fields on `coding.CodeInput`.
  - Allow `coding.ParseProcedureToken(raw string) (baseCode string, multiplicity int)` to parse `86.22+2` cleanly without rejecting `+N` in `CodingCatalogHandler.Check`, while looking up `baseCode` in `coding_master_entries` and preserving `multiplicity` in `Finding.Input`.
  - Distinguish **multiplicity** (`86.22+2` = same procedure performed 2× in 1 setting) vs **separate setting / duplication** (`86.22#86.22` = 2 distinct settings) in `Finding.Advice` (e.g., flag if `+N` exceeds clinical sanity threshold or if identical procedure appears duplicated with `#` when `+N` is expected in iDRG).
- [x] **Frontend (`frontend/src/lib/codingResume.ts`)**:
  - Add `parseProcedureToken(token: string): { raw: string; base: string; multiplicity: number }` so `CodingCheckPanel.vue` and `CodingResumeAnalysisPanel.vue` preserve and display `+N` multiplicity and `#` separate-setting counts instead of silently discarding them.

#### 2.3 Conditional Clinical Audit Rules 5.10.x (`backend/internal/worker/eklaim/clinical_audit.go`)
- [x] Implement deterministic, pure-function evaluator `EvaluateClinicalAuditFlags(res EKlaimGroupingResult) []ClinicalAuditFlag` producing Zero-PII audit flags (`Code`, `Severity: INFO|WARNING|CRITICAL`, `Category`, `Message`, `ActionHint`):
  1. **TB / SITB Compliance (`AUDIT_TB_SITB`)**: Trigger when any iDRG or INA-CBG diagnosis matches `A15.*`–`A19.*` and `Clinical.SITBNoRegisterPresent == false` (or `sitb_validated == false`). Severity: `WARNING` — *"Diagnosis TB (A15–A19) terdeteksi; pastikan nomor register SITB telah tervalidasi di E-Klaim."*
  2. **Hemodialysis `N-3-15-0` (`AUDIT_HD_DIALIZER_DARAH`)**: Trigger when INA-CBG code is `N-3-15-0` (or iDRG dialysis group) and `dializer_single_use` is missing/unset or `kantong_darah` inconsistent with transfusion procedure `99.04`. Severity: `WARNING`.
  3. **Stroke Alteplase `G-4-14-*` (`AUDIT_STROKE_ALTEPLASE`)**: Trigger when INA-CBG code has prefix `G-4-14-` and thrombolysis procedure (`99.10`) is present while `alteplase_ind != 1` (or vice versa). Severity: `WARNING`.
  4. **Neonate ≤1 Day APGAR (`AUDIT_NEONATE_APGAR`)**: Trigger when `UmurHari != nil && *UmurHari <= 1` (or perinatal diagnosis `P00`–`P96` on newborn) and `Clinical.APGAR == nil` (or incomplete `menit_1`/`menit_5`). Severity: `WARNING`.
  5. **Obstetrics / Delivery & SHK (`AUDIT_PERSALINAN_SHK`)**: Trigger when obstetric delivery diagnosis (`O80`–`O84` or `Z37.*`) is present and `Clinical.Persalinan == nil` or `shk_spesimen_ambil` is empty/unset. Severity: `INFO`/`WARNING`.
  6. **Upgrade Class / `vvip` / Kelas 3 Rule (`AUDIT_UPGRADE_CLASS`)**: Trigger when `upgrade_class_ind == 1` and (`kelas_rawat == "3"` — Kelas 3 BPJS tidak berhak naik kelas — OR `upgrade_class_class == "vvip"` without valid `upgrade_class_payor`). Severity: `CRITICAL`.
  7. **iDRG Ungroupable (`AUDIT_IDRG_UNGROUPABLE`)**: Trigger when `Coding.IDRG.Ungroupable()` with `UngroupableReasonCode` and recommendation from the 17-code catalog. Severity: `CRITICAL`.

---

### Phase 3: PostgreSQL Migration `000023` & Backward-Compatible API Contract

**Objective**: Persist key KRIS, top-up summary (`BIGINT`), ungroupable reason code, and non-PII clinical audit flags in PostgreSQL via migration `000023` while preserving `claims.eklaim_coding` JSONB and existing views/API contracts.

#### 3.1 PostgreSQL Migration (`backend/migrations/000023_eklaim_510x_compliance.{up,down}.sql`)
- [x] **Up Migration (`000023_eklaim_510x_compliance.up.sql`)** — Additive columns on `claims`:
  ```sql
  BEGIN;

  ALTER TABLE claims
      ADD COLUMN IF NOT EXISTS idrg_cost_weight NUMERIC(10,4),
      ADD COLUMN IF NOT EXISTS idrg_kris_cost_weight NUMERIC(10,4),
      ADD COLUMN IF NOT EXISTS idrg_total_cost_weight NUMERIC(10,4),
      ADD COLUMN IF NOT EXISTS idrg_topup_total_tarif BIGINT NOT NULL DEFAULT 0 CHECK (idrg_topup_total_tarif >= 0),
      ADD COLUMN IF NOT EXISTS idrg_ungroupable_code VARCHAR(16),
      ADD COLUMN IF NOT EXISTS eklaim_audit_flags JSONB NOT NULL DEFAULT '[]'::jsonb,
      ADD COLUMN IF NOT EXISTS bpjs_claim_status VARCHAR(32),
      ADD COLUMN IF NOT EXISTS bpjs_claim_status_synced_at TIMESTAMPTZ;

  CREATE INDEX IF NOT EXISTS idx_claims_idrg_ungroupable_code
      ON claims (idrg_ungroupable_code)
      WHERE idrg_ungroupable_code IS NOT NULL;

  CREATE INDEX IF NOT EXISTS idx_claims_eklaim_audit_flags_gin
      ON claims USING GIN (eklaim_audit_flags);

  COMMIT;
  ```
- [x] **Down Migration (`000023_eklaim_510x_compliance.down.sql`)**:
  - Drop both indexes and the 8 additive columns (`DROP COLUMN IF EXISTS ...`) inside a single transaction.
- [x] **Trigger & View Compatibility**:
  - Verify `preserve_eklaim_grouping_history` trigger (from `000020`) automatically archives the enriched `eklaim_coding -> 'idrg'` (including `kris_cost_weight` & `topup[]`) whenever grouping changes, with zero changes needed to `v_idrg_parallel_comparisons`.

#### 3.2 Repository & API Updates (`backend/internal/repository/`, `backend/internal/handler/`)
- [x] **Update `PostgresRepository` & `MemoryRepository`** (`postgres.go`, `memory.go`, `idrg_parallel.go`):
  - Persist `idrg_cost_weight`, `idrg_kris_cost_weight`, `idrg_total_cost_weight`, `idrg_topup_total_tarif`, `idrg_ungroupable_code` (cleared to `NULL` when a previously ungroupable SEP succeeds), and `eklaim_audit_flags` inside both `UpdateClaimFromEKlaim` and `SaveClaimIDRGFromEKlaim` non-destructively.
  - Include `audit_flags` and `ungroupable_info` in `GetIDRGParallelDetail` response (`IDRGParallelDetail`) as additive optional fields.
- [x] **Add Ungroupable Catalog Endpoint (Read-Only)**:
  - `GET /api/v1/coding-master/idrg-ungroupables` (authenticated, cacheable) returning the 17-code catalog for frontend lookup & quick reference drawer.
- [x] **Optional P2 (Read-Only `get_claim_status`)**:
  - Add optional interface `EKlaimStatusProvider` (`GetClaimStatus(ctx, noSEP)`) implemented by `LiveAdapter` calling read-only `get_claim_status` WS method (returns BPJS verification status via E-Klaim), persisting into `claims.bpjs_claim_status` + `bpjs_claim_status_synced_at`. Exposed via existing per-SEP refresh or `POST /api/v1/idrg-parallel/claim-status` (gated behind `ENABLE_EKLAIM_CLAIM_STATUS=false` default so it never increases E-Klaim load unless explicitly enabled).

---

### Phase 4: Frontend Vue 3 UI (KRIS, Top-Up Breakdown, 17 Ungroupable Hints, Multiplicity & Audit Badges)

**Objective**: Surface all E-Klaim 5.10.x KRIS, top-up, ungroupable diagnostic, multiplicity, and clinical audit signals in the GoCasemix Audit Hub UI while maintaining WCAG AA contrast, responsive layout, and Zero-PII compliance.

#### 4.1 TypeScript Contracts (`frontend/src/types/casemix.ts`)
- [x] Extend `EKlaimGroupingSummary` with optional 5.10.x fields:
  - `mdc_number?: string`, `mdc_description?: string`
  - `kris_cost_weight?: string`, `sub_acute_weight?: string`, `chronic_weight?: string`, `nbr?: string`
  - `topup?: EKlaimIDRGTopupItem[]`, `topup_total_tariff?: number`
  - `ungroupable_reason_code?: string`
- [x] Add `EKlaimIDRGTopupItem`, `EKlaimIDRGTopupOption`, `IDRGUngroupableInfo`, `EKlaimClinicalIndicators`, and `EKlaimAuditFlag` interfaces.
- [x] Extend `EKlaimCodingDetail` with optional `clinical?: EKlaimClinicalIndicators` and `audit_flags?: EKlaimAuditFlag[]`.
- [x] Extend `CodingCodeInput` with optional `multiplicity?: number` and `setting_count?: number`.

#### 4.2 `KodingIdrgView.vue` Upgrade (`frontend/src/views/KodingIdrgView.vue`)
- [x] **iDRG KRIS & Cost-Weight Metric Strip**:
  - In the *"Hasil iDRG dari E-Klaim"* card, render a clean `<dl>` grid showing:
    - `Cost Weight` (`cost_weight`)
    - `KRIS Cost Weight` (`kris_cost_weight`, when present)
    - `Total Cost Weight` (`total_cost_weight`)
    - `Tarif Simulasi iDRG` (`formatRupiah(tarif_idrg_simulasi)`) & `NBR` (`nbr`, if present)
- [x] **Top-Up Breakdown Table (`topup[]`)**:
  - Render collapsible/compact table when `coding?.idrg?.topup?.length > 0` showing: `Kode`, `Deskripsi`, `Tipe`, `Qty`, `Cost Weight`, `Tarif` (`formatRupiah`), and total row (`topup_total_tariff`).
- [x] **17 Ungroupable Hints Card**:
  - When `coding?.idrg?.state === 'UNGROUPABLE'`, replace the single-line rose text with an actionable diagnostic callout displaying:
    - Kode `36xxxxx` + Judul Kategori
    - **Penyebab** (`cause`)
    - **Rekomendasi Perbaikan** (`recommendation`) & chip kode pendamping (`suggested_companion_codes`, e.g., `Z37.*`, `P00–P96`)
- [x] **Clinical & SITB Audit Badges**:
  - Render compact severity-coded badges (`CRITICAL` rose, `WARNING` amber, `INFO` slate) for `coding?.audit_flags` (SITB TB, HD Dializer/Darah, Stroke Alteplase, Neonate APGAR, Persalinan/SHK, Upgrade Class `vvip`/Kelas 3) with expandable `action_hint`.

#### 4.3 `CodingCheckPanel.vue` & `codingResume.ts` Upgrade
- [x] Preserve and display procedure multiplicity (`+N`, e.g. `86.22 ×2`) and separate-setting count (`#`, e.g. `2 setting`) in `CodingCheckPanel.vue` findings without stripping `+N` before sending to `/api/v1/coding-master/check`.
- [x] Display backend multiplicity/setting advice and any active clinical audit hints alongside master validation results.

---

### Phase 5: Dashboard P1 (`/audit-sdm`) & P2 (`/ringkasan`, `/biaya-rekonsiliasi`) E-Klaim 5.10.x Analytics & Watchlist

**Objective**: Extend the executive summary, audit/SDM, and cost-reconciliation dashboards with Zero-PII E-Klaim 5.10.x risk signals, ungroupable Pareto analytics, and KRIS/Top-Up financial contribution without breaking existing dashboard contracts or layouts.

#### 5.1 Backend Additive Summary Queries & Endpoint (`backend/internal/repository/`, `backend/internal/handler/`)
- [ ] **New Read-Only Aggregate Endpoint `GET /api/v1/dashboard/eklaim-510x-summary`** (authenticated, respects `tahun`, `bulan`, `jenis_rawat`, `smf_code` & `SMFScopeFromContext`):
  - Queries `claims` (leveraging `idx_claims_idrg_ungroupable_code` & `idx_claims_eklaim_audit_flags_gin` from Migration `000023`) to return a lightweight Zero-PII payload:
    - `total_synced_claims` (`int`)
    - `ungroupable_total` (`int`) & `ungroupable_pareto[]`: `{ code, title, count, recommendation }` (sorted `count DESC`, top 10, joined with 17-code catalog metadata)
    - `audit_flag_summary`: `{ critical_count, warning_count, info_count, by_code: [{ code, severity, category, count }] }` (highlighting `AUDIT_TB_SITB`, `AUDIT_UPGRADE_CLASS`, `AUDIT_IDRG_UNGROUPABLE`, `AUDIT_HD_DIALIZER_DARAH`, `AUDIT_STROKE_ALTEPLASE`, `AUDIT_NEONATE_APGAR`, `AUDIT_PERSALINAN_SHK`)
    - `topup_kris_summary`: `{ claims_with_topup, total_topup_tarif (int64 BIGINT), avg_cost_weight (*float64), avg_kris_cost_weight (*float64), by_smf: [{ smf_code, claims_with_topup, total_topup_tarif (int64), avg_kris_cost_weight (*float64) }] }`
  - Implement identical aggregation in both `PostgresRepository` and `MemoryRepository`.
  - Wire route in `backend/internal/handler/router.go` with existing dashboard RBAC middleware and `Cache-Control: no-store`.

#### 5.2 P1 — `/audit-sdm` (`frontend/src/views/AuditSdmView.vue`)
- [ ] **Panel "Sinyal Risiko E-Klaim 5.10.x (D13)"**:
  - Fetch `GET /api/v1/dashboard/eklaim-510x-summary` alongside `fetchAuditHrDashboard` using active `FilterBar` period/SMF.
  - Render severity summary strip (`CRITICAL` / `WARNING` / `INFO`) + compact breakdown of top clinical audit flags (`TB belum validasi SITB`, `Ungroupable 36xxxxx`, `Anomali Naik Kelas / Kelas 3`).
  - Render **Pareto Penyebab Ungroupable iDRG (`36xxxxx`)** (compact horizontal bar/table with kode, judul resmi, jumlah kasus, dan rekomendasi pembinaan) untuk membantu Kepala Penjaminan & Verifikator melakukan pembinaan koder (D14).

#### 5.3 P2 — `/ringkasan` (`RingkasanEksekutifView.vue`) & `/biaya-rekonsiliasi` (`BiayaRekonsiliasiView.vue`)
- [ ] **Watchlist Dini di `/ringkasan` (`RingkasanEksekutifView.vue`)**:
  - Tambahkan kartu/strip ringkas **Sinyal Dini E-Klaim 5.10.x** di area Watchlist (non-intrusif, hanya muncul atau menampilkan status aman bila `0`) yang menyoroti jumlah klaim **iDRG Ungroupable (`36xxxxx`)** & **TB (`A15`–`A19`) belum validasi SITB** dengan tombol tautan cepat ke `/koding-idrg`.
- [ ] **Kontribusi Top-Up iDRG & KRIS di `/biaya-rekonsiliasi` (`BiayaRekonsiliasiView.vue`)**:
  - Tambahkan strip/kartu analitik aditif **Kontribusi Top-Up iDRG & Bobot KRIS** di bawah/sebelah ringkasan D09 (`total_topup_tarif` dalam `formatRupiah`, jumlah SEP dengan top-up, rata-rata `cost_weight` & `kris_cost_weight`, serta rincian per SMF) tanpa mengubah struktur kartu/tabel D09/D10/D11 yang sudah ada.

---

## 4. Deferred / Gated Future Track — ADR: Jalur B (Active Coding / Write-Flow Workspace)

> **Status**: `DEFERRED — HARD GATE REQUIRED`
> **Trigger**: Must NOT be implemented until Founder Andy Vandaric grants explicit written architectural sign-off on `coder_nik` identity governance and Zero-PII exception boundaries.

### Architectural Decision Record (ADR-EKLAIM-WRITE-001)

E-Klaim Build 5.10.x exposes **30+ mutating Web Service methods** enabling full active coding from an external SIMRS/Casemix workspace:
- **Claim Lifecycle**: `generate_claim_number`, `new_claim`, `set_claim_data`, `update_patient`, `delete_patient`, `delete_claim`, `claim_final`, `reedit_claim`, `claim_print`.
- **iDRG Coding & Grouping (Stage 1 & 2)**: `idrg_diagnosa_set`, `idrg_diagnosa_get`, `idrg_procedure_set`, `idrg_procedure_get`, `grouper` (stage `1` & stage `2` with `special_cmg` / `topup_options` dropdown selection per `type` and `#` reset semantics), `idrg_grouper_final`, `idrg_grouper_reedit`.
- **iDRG → INA-CBG Bridge**: `idrg_to_inacbg_import`, `inacbg_diagnosa_set`, `inacbg_diagnosa_get`, `inacbg_procedure_set`, `inacbg_procedure_get`, `inacbg_grouper_final`, `inacbg_grouper_reedit`.
- **External Compliance & Dispatch**: `sitb_validate`, `sitb_invalidate`, `send_claim`, `send_claim_individual`, `pull_claim`, `get_claim_status`.

### Hard Gates Required Before Unlocking Jalur B
1. **Founder Governance Sign-Off on `coder_nik` & Zero-PII**:
   - Write methods (`set_claim_data`, `claim_final`, `send_claim_individual`) require a valid 16-digit `coder_nik` registered in E-Klaim, and `new_claim` requires patient identity (`nomor_kartu`, `nama_pasien`, `tgl_lahir`, `gender`).
   - **Invariant Conflict**: GoCasemix enforces strict Zero-PII (CKL-026) — patient PII and raw 16-digit NIKs are forbidden in PostgreSQL, logs, and browser storage.
   - **Proposed Resolution (for future ADR approval)**: Ephemeral pass-through proxy architecture where patient identity is fetched on-the-fly from SIMRS Khanza in RAM and `coder_nik` is stored exclusively in an encrypted vault / KMS secret per authenticated `KODER` account (never in plaintext DB columns, never returned to frontend, never logged).
2. **Idempotency, Concurrency & Audit Trail**:
   - Distributed per-SEP write lock (`pg_advisory_xact_lock`), strict RBAC (`KODER` / `KEPALA_PENJAMINAN` only), and immutable `audit_logs` recording every E-Klaim mutation request/response status (Zero-PII).
3. **E-Klaim Staging Sandbox Verification**:
   - Mandatory end-to-end validation against a non-production E-Klaim 5.10.x staging instance before any write method is enabled in production.

---

## 5. Target Files & Ownership Matrix (Jalur A)

| Phase | Target Files | Primary Owner |
|---|---|---|
| **Phase 1** | `backend/internal/config/config.go`, `backend/internal/config/config_test.go`, `backend/internal/worker/eklaim/errors.go` (new), `backend/internal/worker/eklaim/provider.go`, `backend/internal/worker/eklaim/coding_result.go`, `backend/internal/worker/eklaim/live_adapter.go`, `backend/internal/worker/eklaim/live_adapter_test.go`, `backend/internal/worker/eklaim/factory.go`, `backend/internal/worker/engine.go`, `backend/internal/worker/engine_test.go`, `backend/internal/worker/idrg_claim_sync.go` | Zaki (Executor, Divisi 2) |
| **Phase 2** | `backend/internal/worker/eklaim/ungroupable.go` (new), `backend/internal/worker/eklaim/ungroupable_test.go` (new), `backend/internal/worker/eklaim/clinical_audit.go` (new), `backend/internal/worker/eklaim/clinical_audit_test.go` (new), `backend/internal/coding/catalog.go`, `backend/internal/coding/master_test.go`, `backend/internal/handler/coding_catalog.go` | Zaki (Executor, Divisi 2) |
| **Phase 3** | `backend/migrations/000023_eklaim_510x_compliance.up.sql` (new), `backend/migrations/000023_eklaim_510x_compliance.down.sql` (new), `backend/internal/repository/idrg_parallel.go`, `backend/internal/repository/postgres.go`, `backend/internal/repository/memory.go`, `backend/internal/handler/idrg_claim_sync.go`, `backend/internal/handler/router.go` | Zaki (Executor, Divisi 2) |
| **Phase 4** | `frontend/src/types/casemix.ts`, `frontend/src/lib/codingResume.ts`, `frontend/src/lib/api.ts`, `frontend/src/views/KodingIdrgView.vue`, `frontend/src/components/CodingCheckPanel.vue` | Maya (UI Designer, Divisi 2) / Zaki |
| **Phase 5** | `backend/internal/repository/eklaim_510x_summary.go` (new), `backend/internal/repository/memory.go`, `backend/internal/handler/eklaim_510x_summary.go` (new), `backend/internal/handler/router.go`, `frontend/src/types/casemix.ts`, `frontend/src/lib/api.ts`, `frontend/src/views/AuditSdmView.vue`, `frontend/src/views/RingkasanEksekutifView.vue`, `frontend/src/views/BiayaRekonsiliasiView.vue` | Zaki + Maya (Divisi 2) |
| **Verification** | Full backend/frontend test suites, security/Zero-PII audit, migration up/down test | Astrid (Verifier) + Dirk (Security) |

---

## 6. Verification Gates, Test Strategy & Rollback Plan

### Per-Phase Verification Gates
- **Phase 1 Gate**:
  - `go test -v -race ./internal/config/... ./internal/worker/...` passes 100%.
  - Fixture tests verify: `Content-Type: application/x-www-form-urlencoded`, `?mode=debug` blocked when `APP_ENV=production`, full `response_idrg` KRIS + `topup[]` + `tarif_rs` 18-component parsing, Zero-PII stripping (no `tgl_lahir`/NIK/name retained), `E2001`–`E2066`/`E2101` fail-fast (0 retries), `E2029`/5xx retry with backoff.
- **Phase 2 Gate**:
  - `go test -v -race ./internal/worker/eklaim/... ./internal/coding/... ./internal/handler/...` passes 100%.
  - Table-driven unit tests cover all **17 `36xxxxx` ungroupable codes/patterns**, `+N` multiplicity vs `#` separate-setting parsing, and all **7 conditional clinical audit rules** (positive & negative cases).
- **Phase 3 Gate**:
  - Migration up/down idempotency test against PostgreSQL: apply `000023.up.sql` → verify columns/indexes & `preserve_eklaim_grouping_history` trigger → apply `000023.down.sql` → re-apply `000023.up.sql`.
  - `go test -v -race ./internal/repository/... ./internal/handler/...` passes 100%.
  - Backward-compatibility check: existing API consumers ignoring new optional fields continue working with zero breaking changes.
- **Phase 4 Gate**:
  - `npm --prefix frontend run build` and `npm --prefix frontend run type-check` (if configured) pass with zero errors.
  - Component/unit verification for `codingResume.ts` (`+N` multiplicity & `#` setting preservation) and visual/accessibility verification of KRIS metric strip, Top-Up table, 17-code ungroupable callout, and clinical audit badges.
- **Phase 5 Gate**:
  - `go test -v -race ./internal/repository/... ./internal/handler/...` passes 100% (verifying `GET /api/v1/dashboard/eklaim-510x-summary` SMF scoping, `BIGINT` top-up totals, ungroupable Pareto, and Zero-PII payload).
  - `npm --prefix frontend run build` passes with zero errors; P1 (`/audit-sdm`) & P2 (`/ringkasan`, `/biaya-rekonsiliasi`) views degrade gracefully when summary data is empty (`0` claims synced).
- **Final Release Gate (Zero-PII & Security)**:
  - `go test ./...` passes 100%.
  - Static grep & payload audit confirm zero PII fields in SQL migrations, Go JSON tags, `sync_logs`, and `frontend/src/types/casemix.ts`.

### Rollback Plan
1. **Application Rollback (Phases 1, 2, 4, 5)**:
   - Each phase is committed atomically (`[phase-01]`..`[phase-05]`). Reverting any phase commit restores prior behavior cleanly because all API additions are optional and `eklaim_coding` JSONB ignores unknown keys.
   - `EKLAIM_DEBUG_MODE` defaults to `false` and `ENABLE_EKLAIM_CLAIM_STATUS` (optional P2) defaults to `false`.
2. **Database Rollback (Phase 3)**:
   - Run `000023_eklaim_510x_compliance.down.sql` to drop the 2 new indexes and 8 additive columns from `claims`. Existing `claims` data, `eklaim_coding` JSONB, `claim_eklaim_grouping_history`, and `v_idrg_parallel_comparisons` remain completely unaffected.
