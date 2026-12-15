# Master PRD Blueprint: Drill-Down 1-Klik Sinyal Risiko E-Klaim 5.10.x ke Antrean Telaah SEP (`/koding-idrg`)

- **Suite ID**: `eklaim-510x-drilldown`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Status**: `APPROVED_FOR_EXECUTION`
- **Scope**: 2 Phases — Backend Filtered Audit Queue API (`GET /api/v1/dashboard/eklaim-510x-claims`) + Frontend 1-Klik Drill-Down (`/ringkasan`, `/audit-sdm` → `/koding-idrg` Antrean Tindak Lanjut & Telaah SEP)
- **Database Schema Impact**: **Zero DB Migration** (memanfaatkan langsung kolom `idrg_ungroupable_code`, `eklaim_audit_flags` serta index `idx_claims_idrg_ungroupable_code` & `idx_claims_eklaim_audit_flags_gin` dari migrasi `000023_eklaim_510x_compliance`)
- **API Contract Impact**: **100% Additive & Backward-Compatible** (1 endpoint GET read-only baru; seluruh kontrak `GET /api/v1/dashboard/eklaim-510x-summary` dan endpoint existing tetap utuh)

---

## 1. Context & Architectural Invariants

Implementasi `eklaim-510x-compliance` (Phase 1–5) telah menampilkan ringkasan agregat sinyal risiko E-Klaim 5.10.x pada `/ringkasan` (strip *Sinyal Dini E-Klaim 5.10.x*) dan `/audit-sdm` (panel *Sinyal Risiko E-Klaim 5.10.x (D13) & Pareto Ungroupable iDRG*). Namun pengguna (Verifikator, Kepala Penjaminan, Koder) belum dapat mengklik angka/kartu/baris Pareto tersebut untuk langsung melihat daftar SEP bermasalah yang terfilter dan membukanya di panel *Telaah Audit Koding per SEP* (`/koding-idrg`).

### Non-Negotiable Invariants
1. **Zero-PII (CKL-026)**: Daftar SEP pada `GET /api/v1/dashboard/eklaim-510x-claims` dan UI `/koding-idrg` **tidak boleh** memuat `nama_pasien`, `nik`, `no_rkm_medis`, `no_kartu`, `alamat`, `tgl_lahir`, atau `no_telp`. Hanya `no_sep`, metadata klinis/grouping non-PII, tarif whole-IDR (`BIGINT`/`int64`), dan `audit_flags`.
2. **Read-Only**: Tidak ada mutasi ke E-Klaim WS maupun perubahan state klaim saat melakukan drill-down.
3. **SMF Isolation & RBAC**: Endpoint baru wajib berada di bawah `authMW` + `RequirePermission(PermDashboardSummary)` + `EnforceSMFIsolation()`, dan menggunakan `Cache-Control: no-store`.
4. **Whole-IDR Monetary Precision**: `tarif_inacbg` dan `tarif_idrg_simulasi` bertipe `int64` / `*int64` (`BIGINT`).

---

## 2. Phase Checklist

### Phase 1 — Backend Filtered Audit Queue API (`GET /api/v1/dashboard/eklaim-510x-claims`)

**Objective**: Menyediakan endpoint daftar SEP bermasalah E-Klaim 5.10.x terfilter (Zero-PII, paginated, memanfaatkan index migrasi `000023`) pada `PostgresRepository`, `MemoryRepository`, dan `DashboardHandler`.

- [x] **1.1 Domain DTO & Filter Struct (`backend/internal/repository/eklaim_510x_claims.go`)**:
  - Definisikan `EKlaim510xClaimFilter`:
    - `DashboardFilter` (`Tahun`, `Bulan`, `JenisRawat`, `SMFCode`)
    - `AuditCode string` (opsional, mis. `AUDIT_TB_SITB`, `AUDIT_IDRG_UNGROUPABLE`, `AUDIT_UPGRADE_CLASS`, dll., uppercase trimmed)
    - `Severity string` (opsional, validasi ketat: `"" | "CRITICAL" | "WARNING" | "INFO"`)
    - `UngroupableCode string` (opsional, mis. `3610799` / 7-digit `36xxxxx`)
    - `Limit int` (default `50`, clamp `1..200`)
    - `Offset int` (default `0`, `>= 0`)
  - Definisikan Zero-PII item & response envelope:
    ```go
    type EKlaim510xClaimItem struct {
        NoSEP               string                    `json:"no_sep"`
        SMFCode             string                    `json:"smf_code"`
        JenisRawat          string                    `json:"jenis_rawat"`
        TglPulang           string                    `json:"tgl_pulang"`
        INACBGCode          string                    `json:"ina_cbg_code,omitempty"`
        IDRGCode            string                    `json:"idrg_code,omitempty"`
        IDRGUngroupableCode string                    `json:"idrg_ungroupable_code,omitempty"`
        TarifINACBG         int64                     `json:"tarif_inacbg"`
        TarifIDRGSimulasi   *int64                    `json:"tarif_idrg_simulasi,omitempty"`
        AuditFlags          []eklaim.ClinicalAuditFlag `json:"audit_flags"`
        UngroupableInfo     *eklaim.UngroupableInfo   `json:"ungroupable_info,omitempty"`
    }

    type EKlaim510xClaimList struct {
        Items  []EKlaim510xClaimItem `json:"items"`
        Total  int                   `json:"total"`
        Limit  int                   `json:"limit"`
        Offset int                   `json:"offset"`
    }
    ```
  - Tambahkan method `QueryEKlaim510xClaims(ctx context.Context, filter EKlaim510xClaimFilter) (EKlaim510xClaimList, error)` pada interface `Repository` (`backend/internal/repository/repository.go`).
- [x] **1.2 Implementasi `PostgresRepository` & `MemoryRepository` (`eklaim_510x_claims.go`)**:
  - **PostgreSQL**: Filter `claims` pada `tahun_pulang`, optional `bulan_pulang`, `jenis_rawat`, `smf_code` (SMF scope), serta kondisi aktif:
    - Wajib memiliki minimal 1 sinyal (`idrg_ungroupable_code IS NOT NULL OR jsonb_array_length(eklaim_audit_flags) > 0`).
    - Jika `UngroupableCode != ""`: `idrg_ungroupable_code = $N` (memanfaatkan `idx_claims_idrg_ungroupable_code`).
    - Jika `AuditCode != ""`: `eklaim_audit_flags @> jsonb_build_array(jsonb_build_object('code', $N::text))` (memanfaatkan `idx_claims_eklaim_audit_flags_gin`).
    - Jika `Severity != ""`: `eklaim_audit_flags @> jsonb_build_array(jsonb_build_object('severity', $N::text))` (memanfaatkan GIN index).
    - Urutan deterministik: `ORDER BY tgl_pulang DESC NULLS LAST, no_sep DESC LIMIT $L OFFSET $O`, disertai `COUNT(*)` untuk `total` (atau `COUNT(*) OVER()`).
    - Enrich `UngroupableInfo` via `eklaim.LookupIDRGUngroupable(idrg_ungroupable_code)`.
  - **MemoryRepository**: Mirror filter, sort (`TglPulang DESC, NoSEP DESC`), pagination (`Limit`/`Offset`), dan `UngroupableInfo` enrichment secara identik.
- [x] **1.3 HTTP Handler & Router (`backend/internal/handler/eklaim_510x_summary.go`, `router.go`)**:
  - Tambahkan `func (h *DashboardHandler) EKlaim510xClaims(w http.ResponseWriter, r *http.Request)` yang mem-parsing `parseDashboardFilter(r)` + `audit_code`, `severity`, `ungroupable_code`, `limit`, `offset` dengan validasi ketat (400 `INVALID_FILTER` jika `severity` di luar `CRITICAL|WARNING|INFO` atau `limit`/`offset` negatif/non-numerik).
  - Daftarkan route `GET /api/v1/dashboard/eklaim-510x-claims` pada `backend/internal/handler/router.go` menggunakan middleware persis seperti `eklaim-510x-summary`: `authMW` + `RequirePermission(PermDashboardSummary)` + `EnforceSMFIsolation()`, dan header `Cache-Control: no-store`.
- [x] **1.4 Unit Tests (`backend/internal/repository/eklaim_510x_claims_test.go`, `backend/internal/handler/eklaim_510x_summary_test.go`)**:
  - Uji filter kombinasi (`audit_code`, `severity`, `ungroupable_code`, `smf_code`, `jenis_rawat`), pagination (`limit`/`offset`/`total`), validasi 400 untuk `severity` invalid, isolasi SMF, dan verifikasi Zero-PII payload.

---

### Phase 2 — Frontend 1-Klik Drill-Down & Antrean Telaah di `/koding-idrg`

**Objective**: Menghubungkan chip/kartu/tabel sinyal risiko di `/ringkasan` & `/audit-sdm` secara 1-klik ke `/koding-idrg`, menampilkan panel **Antrean Tindak Lanjut Audit E-Klaim 5.10.x**, dan menyediakan tombol 1-klik **"Telaah SEP"** yang langsung memuat SEP pada panel *Telaah Audit Koding per SEP*.

- [x] **2.1 TypeScript Types & API Client (`frontend/src/types/casemix.ts`, `frontend/src/lib/api.ts`)**:
  - Tambahkan `EKlaim510xClaimItem`, `EKlaim510xClaimList`, dan `EKlaim510xClaimQuery` (Zero-PII) di `casemix.ts`.
  - Tambahkan `fetchEKlaim510xClaims(filter, query, signal?)` di `api.ts` memanggil `GET /api/v1/dashboard/eklaim-510x-claims`.
- [x] **2.2 Drill-Down 1-Klik di `RingkasanEksekutifView.vue`**:
  - Ubah 2 chip pada strip *Sinyal Dini E-Klaim 5.10.x* menjadi `<button>` / `<RouterLink>` interaktif (dengan hover/focus ring & `aria-label`):
    - Chip `iDRG Ungroupable` → `{ name: 'koding-idrg', query: { audit: 'AUDIT_IDRG_UNGROUPABLE' } }`
    - Chip `TB Belum SITB` → `{ name: 'koding-idrg', query: { audit: 'AUDIT_TB_SITB' } }`
- [x] **2.3 Drill-Down 1-Klik di `AuditSdmView.vue`**:
  - Jadikan 4 kartu ringkasan pada panel *Sinyal Risiko E-Klaim 5.10.x (D13)* sebagai tautan drill-down 1-klik ke `/koding-idrg`:
    - `CRITICAL` → `?severity=CRITICAL`
    - `WARNING` → `?severity=WARNING`
    - `TB Belum SITB` → `?audit=AUDIT_TB_SITB`
    - `iDRG Ungroupable (36xxxxx)` → `?audit=AUDIT_IDRG_UNGROUPABLE`
  - Jadikan setiap chip `by_code` menjadi tautan → `?audit=<flag.code>`.
  - Jadikan setiap baris tabel *Pareto Ungroupable iDRG* dapat diklik (atau tombol aksi/link pada kode `36xxxxx`) → `?ungroupable=<row.code>`.
- [x] **2.4 Antrean Tindak Lanjut & 1-Klik "Telaah SEP" di `KodingIdrgView.vue` & `CodingAuditCasesPanel.vue`**:
  - Expose `openForReview(noSep: string)` pada `CodingAuditCasesPanel.vue` (via `defineExpose`) yang membuka editor (`show = true`), mengunci `fixedSep = noSep`, memanggil `openSEP(noSep)`, dan melakukan `scrollIntoView({ behavior: 'smooth', block: 'start' })` pada panel telaah.
  - Pada `KodingIdrgView.vue`:
    - Baca & watch `route.query` (`audit`, `severity`, `ungroupable`) bersama `appStore.filters` (`tahun`, `bulan`, `jenis_rawat`, `smf_code`).
    - Ketika minimal 1 query drill-down aktif (atau pengguna membukanya), tampilkan panel **Antrean Tindak Lanjut Audit E-Klaim 5.10.x** berisi:
      - Chip filter aktif (mis. `Audit: TB Belum SITB`, `Severity: CRITICAL`, `Ungroupable: 3610799`) + tombol **Reset Filter** (membersihkan query URL via `router.replace`).
      - Tabel SEP bermasalah (Zero-PII): `No. SEP`, `Tgl Pulang`, `Jenis`, `SMF`, `INA-CBG`, `iDRG / 36xxxxx`, `Sinyal Audit` (badges), `Tarif INA-CBG`, dan tombol aksi 1-klik **"Telaah SEP"**.
      - Klik **"Telaah SEP"**: pastikan `activeOpsTab = 'audit'`, dan jika user memiliki `canInputAudit`, langsung panggil `auditCasesPanelRef.value?.openForReview(item.no_sep)` (untuk role `KODER` yang hanya memiliki akses paralel/tanpa `canInputAudit`, buka/arahkan ke detail paralel SEP terkait secara graceful).
      - Pagination sederhana (`Sebelumnya` / `Berikutnya`) bila `total > limit`.

---

## 3. Target Files & Ownership Matrix

| Phase | Target Files | Owner |
|---|---|---|
| **Phase 1** | `backend/internal/repository/repository.go`, `backend/internal/repository/eklaim_510x_claims.go` (new), `backend/internal/repository/eklaim_510x_claims_test.go` (new), `backend/internal/handler/eklaim_510x_summary.go`, `backend/internal/handler/eklaim_510x_summary_test.go`, `backend/internal/handler/router.go` | Zaki (Executor, Divisi 2) |
| **Phase 2** | `frontend/src/types/casemix.ts`, `frontend/src/lib/api.ts`, `frontend/src/views/RingkasanEksekutifView.vue`, `frontend/src/views/AuditSdmView.vue`, `frontend/src/components/CodingAuditCasesPanel.vue`, `frontend/src/views/KodingIdrgView.vue` | Maya / Zaki (Divisi 2) |
| **Verification** | Full backend & frontend build/test, Zero-PII check | Astrid (Verifier, Divisi 3) |

---

## 4. Verification Gates & Rollback Plan

### Verification Gates
- **Phase 1 Gate**:
  - `go test -v -race ./internal/repository/... ./internal/handler/...` passes 100%.
  - Verifikasi isolasi SMF, pagination (`total`, `limit`, `offset`), filter `audit_code`/`severity`/`ungroupable_code`, dan Zero-PII JSON output.
- **Phase 2 Gate**:
  - `npx --prefix frontend vue-tsc --noEmit` & `npm --prefix frontend run build` pass dengan 0 error.
  - Verifikasi 1-klik navigasi query params dari `/ringkasan` & `/audit-sdm` ke `/koding-idrg`, reset filter, dan tombol **"Telaah SEP"** memicu pembukaan SEP & smooth scroll pada `CodingAuditCasesPanel.vue`.
- **Final Gate**:
  - `go test ./...` passes 100% dan Zero-PII grep check bersih.

### Rollback Plan
- Zero DB migration: rollback cukup dengan `git revert` commit `[phase-02]` dan/atau `[phase-01]`. Endpoint `GET /api/v1/dashboard/eklaim-510x-summary` dan alur existing di `/ringkasan`, `/audit-sdm`, `/koding-idrg` tidak terpengaruh.
