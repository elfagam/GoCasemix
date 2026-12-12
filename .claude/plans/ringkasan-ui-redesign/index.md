# Master PRD Blueprint: Redesign UI Halaman Ringkasan Eksekutif (`/ringkasan`)

- **Suite**: `ringkasan-ui-redesign`
- **Owner**: Daan Soedirman (Architect, Divisi 1) → Implementer: Maya van der Linden (UI Designer, Divisi 2)
- **Scope**: Frontend-only (`frontend/src/**`). **Zero backend API changes, zero DTO/schema mutations, zero PII.**
- **Target Route**: `/ringkasan` (`RingkasanEksekutifView.vue`)
- **Design System**: Tailwind CSS 3 (`card-surface`, `badge-pill`, `clinical-*` palette), Vue 3 `<script setup lang="ts">`, ECharts 5 (`BaseChart.vue`), Lucide icons (`lucide-vue-next`), A4 Landscape print-safe (`styles/print.css`).

---

## 1. Architectural Invariants

1. **Zero API Contract Breaking**: Reuse existing `fetchDashboardSummary` (`D01SummaryData`, `D02MonthlyPoint`, `NarrativePayload`) and `fetchWatchlist` (`WatchlistData`). No new endpoints or DTO fields.
2. **Backward Compatibility for Shared Components**: `KpiCard.vue`, `NarrativeCard.vue`, and `HistoricalImportPanel.vue` MUST keep all existing props optional/compatible so other views (`PendingUmurView`, `KodingIdrgView`, `BiayaRekonsiliasiView`, etc.) remain unaffected.
3. **RBAC & SMF Lock Compliance**: Every drill-down card/button MUST check `authStore.canAccessRoute(tab)` before rendering interactive click/navigation states. `HistoricalImportPanel` remains gated by `authStore.role === 'ADMIN_IT'`.
4. **Zero PII (CKL-026)**: Display only aggregate counts, percentages, and Rupiah totals.
5. **Print Safety (A4 Landscape)**: All new interactive controls (chart mode segmented toggle, watchlist filter pills, jump-to-watchlist button, quick drill-down strip, collapsible import bar) MUST carry `.no-print`. All executive data panels MUST carry `.print-avoid-break`.

---

## 2. Approved 5-Zone Architecture

### Zona 1 — Compact Context & Filter Bar
- Render existing `<FilterBar :loading="loading" all-months-label="Semua Bulan" @refresh="loadData(true)" />` with `#refresh-status` slot preserved.
- Render `<HistoricalImportPanel>` (only for `authStore.role === 'ADMIN_IT'`) enhanced with a **collapsible 1-line compact mode** (`collapsible` prop, default `true` on `/ringkasan`):
  - **Collapsed (default when idle)**: Single slim bar showing title `Impor Historis`, period context (`1–{lastDay} {monthLabel} {year}` or hint), latest status badge (if `SUCCESS`/`FAILED`), and expand chevron button (`no-print`).
  - **Auto-expanded**: Automatically opens whenever `active` is `true` (`job.status === 'QUEUED' || job.status === 'RUNNING'`), when `error` is non-empty, or when clicked by the user.
- Keep the concise period header (`Kinerja Klaim JKN · {servicePeriod}` + `Dihitung {reportTime} WITA · status terkini`) right below Zona 1 or integrated cleanly into the top of Zona 2.

### Zona 2 — Executive Pulse Banner
- Above-the-fold banner (`card-surface print-avoid-break`) combining:
  1. **Watchlist Alert Summary Strip**: Compact counters for `Kritis` (`watchlist.total_critical`), `Peringatan` (`watchlist.total_warning`), or `Aman` (when both are `0`), plus a smooth-scroll anchor button (`no-print`) that scrolls to `#watchlist-prioritas` (`document.getElementById('watchlist-prioritas')?.scrollIntoView({ behavior: 'smooth', block: 'start' })`).
  2. **Compact `NarrativeCard`**: Pass `:compact="true"` to `NarrativeCard.vue` (or integrate its severity left-accent, headline, and bullets cleanly inside the banner) so executive takeaway + alert posture appear immediately above the fold without vertical bloat.

### Zona 3 — Hero KPI Grid (`grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3`)
2 rows × 3 cards on desktop (`lg:grid-cols-3`):

- **Row A — Finansial & Pipeline**:
  1. **Nilai Diajukan (`D01`)** (`KpiCard`):
     - Main figure: `format="rupiah-compact"` (`formatRupiahCompact(d01.total_tarif_diajukan)` when `submitted_amount_count > 0`, else `null`).
     - Sub-line (`subValue`): Full Rupiah via `formatRupiah(d01.total_tarif_diajukan)` (shown when `submitted_amount_count > 0`).
     - Footer (`deltaText`): Coverage (`{submitted_amount_count} / {total_sep_terkirim} SEP terkirim tercatat nominal`, or `Belum ada SEP terkirim`).
  2. **Disetujui BPJS (`D01`)** (`KpiCard`):
     - Main figure: `format="rupiah-compact"` (`formatRupiahCompact(d01.total_nilai_disetujui)`).
     - Sub-line (`subValue`): Full Rupiah via `formatRupiah(d01.total_nilai_disetujui)`.
     - Target & status badge: `approvalRatioLabel` (`Rasio {pct} · target ≥ 92%`) + `approvalStatus` (`ON_TARGET` if `>= 92`, else `BELOW_TARGET`).
     - Footer (`deltaText`): `{total_sep_layak} SEP layak`.
  3. **Pipeline SEP (`D01`)** (New component `SepPipelineCard.vue`):
     - Header: Code `D01` + label `Pipeline SEP` + total figure (`formatInteger(d01.total_sep)` SEP).
     - Stacked horizontal progress bar with 4 non-overlapping segments (with legend counts):
       - `Layak` (`bg-teal-600`): `d01.total_sep_layak`
       - `Terkirim` (`bg-blue-600`): `Math.max(0, d01.total_sep_terkirim - d01.total_sep_layak - d01.total_sep_pending)` (in-flight submitted SEPs excluding layak & pending)
       - `Pending` (`bg-amber-500`): `d01.total_sep_pending`
       - `Belum Kirim` (`bg-slate-400`): `d01.total_sep_belum_kirim`
     - Clickable **Pending Aktif** callout row at the bottom of the card: shows `{total_sep_pending} SEP pending aktif` + compact pending nominal (`formatRupiahCompact(d01.pending_nominal)` when `pending_nominal_count > 0`). Clicking navigates to `'pending-umur'` (gated by `authStore.canAccessRoute('pending-umur')`).

- **Row B — Mutu & Kepatuhan Klinis** (Clickable drill-down `KpiCard` with micro target progress bar & contextual `NO_DATA` dashed state):
  1. **Pernah Pending (`D01`)**:
     - Value: `d01.ever_pending_pct`, `format="percent"`, target `Target ≤ {target_pending_pct}` (default `5,00%`), status `kpiStatus(d01.ever_pending_status)`.
     - Micro progress bar: visualizes `ever_pending_pct` against target (`inverse` threshold: lower is better, green when `<= target`, rose when `> target`).
     - Drill-down: Click navigates to `'pending-umur'` (when `authStore.canAccessRoute('pending-umur')`).
  2. **Akurasi Koding Tim (`D01`)**:
     - Value: `d01.akurasi_koding_tim_pct`, `format="percent"`, target `Target ≥ {target_akurasi_koding_pct}` (default `95,00%`), status `kpiStatus(d01.akurasi_koding_status)`.
     - Contextual `NO_DATA` state: When `!loading && d01 && d01.audit_sampel === 0`, render dashed border container (`border-dashed border-slate-300 bg-slate-50/70`) with label `Belum ada sampel` and concise explanation.
     - Micro progress bar: shown when `audit_sampel > 0`.
     - Drill-down: Click navigates to `'koding-idrg'` (when `authStore.canAccessRoute('koding-idrg')`).
  3. **Resume RI ≤ 24 Jam (`D01`)**:
     - Value: `d01.resume_pct`, `format="percent"`, target `Target ≥ {target_resume_min_pct}` (default `90,00%`), status `kpiStatus(d01.resume_status)`.
     - Contextual `NO_DATA` state: When `!loading && d01 && d01.resume_eligible === 0`, render dashed border container with label `Belum ada sampel` (or `Belum ada episode RI` if `inpatient_count === 0`).
     - Micro progress bar: shown when `resume_eligible > 0`.
     - Drill-down: Click navigates to `'query-dpjp'` (when `authStore.canAccessRoute('query-dpjp')`).

### Zona 4 — Analitik D02 & Watchlist Operasional (`grid-cols-1 gap-6 lg:grid-cols-12`)
- **Left (`lg:col-span-8`) — Grafik D02**:
  - Remove `"Dual-Axis ECharts"` badge and developer jargon from subtitle.
  - Add a **3-mode segmented toggle** (`no-print`):
    - `volume` (**Volume SEP**, default): 4 clean stacked bar series (`Layak`, `Terkirim`, `Pending/Dispute` or `Pending` + `Belum Kirim` — specifically 4 clean series: `Layak`, `Terkirim`, `Pending` (including dispute/tidak layak breakdown in tooltip or grouped as `Pending & Bermasalah`), `Belum Kirim`) on single left Y-axis. Tooltip continues to display full breakdown including `Dispute`, `Tidak Layak`, `submitted_amount_count`, and `total_sep`.
    - `nilai` (**Nilai (Rp)**): 2 smooth line series (`Nilai Diajukan (Rp)` dashed `#0284c7`, `Disetujui BPJS (Rp)` solid `#0f766e`) on single Y-axis formatted with `formatRupiahCompact`.
    - `gabungan` (**Gabungan**): Dual-axis combining the 4 stacked volume bars (left axis) + 2 Rupiah lines (right axis).
  - **Interactive Month Filter**: Bind `@chart-click="handleD02ChartClick"` on `<BaseChart>`. Clicking a month bar/point reads `params.dataIndex`, resolves `d02Points.value[dataIndex]?.bulan`, and sets `appStore.filters.bulan` (toggling back to `null` if the clicked month is already active). Add a subtle hint (`Klik batang bulan untuk memfilter periode`).
- **Right (`lg:col-span-4`) — Watchlist Prioritas (`id="watchlist-prioritas"`)**:
  - Preserve CSV export button (`authStore.canExportWatchlistCsv()`), error alert, loading skeleton, and empty/safe state.
  - Add **Filter Pills** (`no-print`): `Semua` | `Kritis` | `Peringatan` with live counts.
  - Style Watchlist item cards as clean white cards with **left-accent border (`border-l-4`)**:
    - `CRITICAL`: `border-l-4 border-l-rose-500 border-slate-200 bg-white`
    - `WARNING`: `border-l-4 border-l-amber-500 border-slate-200 bg-white`
    - `OK`: `border-l-4 border-l-emerald-500 border-slate-200 bg-white`
  - Preserve `Aktual vs Ambang` metrics and `Buka Tab →` drill-down button (`canNavigateToTab(item.action_tab)`).

### Zona 5 — Quick Drill-Down Strip (`no-print`)
- 3-column responsive strip (`grid-cols-1 gap-4 md:grid-cols-3`) of RBAC-filtered quick-access cards (only render cards where `authStore.canAccessRoute(card.route)` is `true`; hide strip if none accessible):
  1. **Pending & Aging (`D04`)** → route `'pending-umur'`: Aging buckets, penyebab pending, dan tindak lanjut klaim tertunda.
  2. **Biaya & Klinis (`D09/D11`)** → route `'biaya-rekonsiliasi'`: Cost gap INA-CBG vs biaya riil, ALOS, dan rekonsiliasi keuangan.
  3. **Koding & Dokumentasi (`D05/D12`)** → route `'koding-idrg'`: Dynamic subtitle based on `appStore.enableIdrg`:
     - When `appStore.enableIdrg === true`: `"Audit akurasi koding ICD & iDRG serta kelengkapan dokumentasi klinis."`
     - When `appStore.enableIdrg === false`: `"Audit akurasi koding ICD-10/9-CM serta kelengkapan dokumentasi klinis."`

---

## 3. Execution Phases & Checklists

### Phase 1 — Reusable UI Components (`KpiCard`, `SepPipelineCard`, `NarrativeCard`, `HistoricalImportPanel`)
Target files:
- `frontend/src/components/KpiCard.vue` (enhance, backward-compatible)
- `frontend/src/components/SepPipelineCard.vue` (new)
- `frontend/src/components/NarrativeCard.vue` (add `compact?: boolean` prop, backward-compatible)
- `frontend/src/components/HistoricalImportPanel.vue` (add `collapsible?: boolean` prop with auto-expand on `QUEUED`/`RUNNING`/error)
- `frontend/src/lib/format.ts` (verify `formatRupiahCompact` already meets needs — no change unless edge-case tweak required)

Checklist:
- [x] Enhance `KpiCard.vue`: add `'rupiah-compact'` format support using `formatRupiahCompact`, optional `subValue?: string | null`, `clickable?: boolean` (`@click` + keyboard `Enter`/`Space` + hover/focus ring + chevron affordance), micro target progress bar (`progressPct?: number | null`, `progressTone?: 'positive' | 'negative' | 'neutral'`), and contextual `noData?: boolean` / `noDataLabel?: string` dashed-border empty state.
- [x] Create `SepPipelineCard.vue`: displays `D01` badge, total SEP count, 4-segment stacked horizontal progress bar (`Layak`, `Terkirim`, `Pending`, `Belum Kirim`) with proportional widths & legend, loading skeleton, and clickable `Pending Aktif` callout emitting `@open-pending` (gated via `canOpenPending` prop).
- [x] Update `NarrativeCard.vue`: add optional `compact?: boolean` prop (default `false`) for tighter padding and inline headline/bullet presentation inside Zona 2 Executive Pulse Banner without altering default layout on other views.
- [x] Update `HistoricalImportPanel.vue`: add optional `collapsible?: boolean` prop (default `false` for backward compatibility; passed `true` from `RingkasanEksekutifView.vue`) rendering a 1-line summary bar when idle and auto-expanding when `active` (`QUEUED`/`RUNNING`), `error`, or manually toggled.

### Phase 2 — Restructure `RingkasanEksekutifView.vue` & Local Build Verification
Target files:
- `frontend/src/views/RingkasanEksekutifView.vue`

Checklist:
- [x] Implement **Zona 1** (FilterBar + collapsible `HistoricalImportPanel` for `ADMIN_IT`).
- [x] Implement **Zona 2** (Executive Pulse Banner with Watchlist `Kritis`/`Peringatan`/`Aman` counters, smooth anchor jump to `#watchlist-prioritas`, and compact `NarrativeCard`).
- [x] Implement **Zona 3** (2×3 Hero KPI grid `lg:grid-cols-3`: Row A `Nilai Diajukan`, `Disetujui BPJS`, `SepPipelineCard`; Row B clickable `Pernah Pending`, `Akurasi Koding Tim` with `NO_DATA` dashed state, `Resume RI ≤ 24 Jam` with `NO_DATA` dashed state).
- [x] Implement **Zona 4** (`lg:grid-cols-12`: 8 cols D02 Chart with 3-mode segmented toggle `Volume SEP` | `Nilai (Rp)` | `Gabungan`, zero developer jargon, and `@chart-click` month filter; 4 cols Watchlist Prioritas with `Semua | Kritis | Peringatan` filter pills and white `border-l-4` accent cards).
- [x] Implement **Zona 5** (RBAC-aware Quick Drill-Down Strip with `enableIdrg`-aware subtitle for `Koding & Dokumentasi D05/D12`).
- [x] Run `cd /Users/elfagam/gocasemix/frontend && npx vue-tsc --noEmit -p tsconfig.app.json && npm run build` and verify zero TypeScript or Vite build errors.

### Phase 3 — Docker Container Rebuild & Live Verification
Checklist:
- [x] Rebuild and restart `casemix-frontend` via `docker compose -f /Users/elfagam/gocasemix/deploy/docker-compose.yml up -d --build frontend`.
- [x] Verify container health/status (`docker ps --filter name=casemix-frontend`) and HTTP 200 on the frontend endpoint (`curl -I http://localhost/` or configured `WEB_PORT`).
- [x] Verify print-safe CSS coverage (`.no-print` on interactive controls/toggles/filters/quick-strip, `.print-avoid-break` on all executive cards and chart panels) and zero runtime console errors.

---

## 4. Verification Acceptance Criteria

| Gate | Command / Check | Expected |
|---|---|---|
| TypeScript | `cd frontend && npx vue-tsc --noEmit -p tsconfig.app.json` | Exit 0, 0 errors |
| Production Build | `cd frontend && npm run build` | Exit 0, clean `dist/` bundle |
| Container Deploy | `docker compose -f deploy/docker-compose.yml up -d --build frontend` | `casemix-frontend` Up, HTTP 200 |
| Zero Regression | All existing `KpiCard`, `NarrativeCard`, `HistoricalImportPanel` props backward-compatible | Other 5 tabs compile & render cleanly |
| Print Safety | `.no-print` & `.print-avoid-break` verified in `RingkasanEksekutifView.vue` & components | Clean A4 landscape print layout |
