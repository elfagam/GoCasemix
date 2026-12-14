# Master PRD Blueprint — MODE A: Safe UI Refresh / Minimal Frontend Change

- **Suite**: `mode-a-ui-refresh`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Target Scope**: `/Users/elfagam/gocasemix/frontend` ONLY
- **Status**: `approved-ready`
- **Decision Order**: `RESTYLE > MODIFY > REFACTOR > REWRITE`

---

## 1. Non-Negotiable MODE A Invariants

1. **Zero Architecture Rewrites**: No component rewrites, no layout restructures, no script logic refactors.
2. **Zero New Dependencies**: No additions or upgrades to `package.json` / `package-lock.json`.
3. **Zero External CDN Loads**: Hospital intranet is air-gapped/isolated — preserve fast local `system-ui` font stack in `tailwind.config.js` (no Google Fonts or external CDN `<link>`).
4. **Zero Backend / Contract Changes**: No Go backend, API endpoint, Pinia store, Vue Router, auth, CSRF, or RBAC logic modifications.
5. **Print & Layering Preservation**:
   - **DO NOT** alter `frontend/src/styles/print.css` or print-specific rules in `frontend/src/components/DpjpQueryPrintModal.vue`.
   - **STRICTLY PRESERVE** `AppShell.vue` RBAC `v-if` guards, `appStore.sidebarOpen` state bindings, and z-index layering (`header z-20 < backdrop z-30 < sidebar z-40 < modal z-50`).
6. **Clean Git Hygiene**: Touch and commit ONLY files listed in this blueprint (+ this blueprint). Never stage or modify unrelated dirty files; local commit only (no `git push`).

---

## 2. Execution Phases & Checklists

### Phase 1 — Tier 1: Style Tokens & Shared CSS Primitives (Owner: Maya)

- [x] **`frontend/tailwind.config.js`** — Complete missing custom color shades to fix 16+ silently dropped utility classes:
  - `clinical`: add `300: '#7dd3fc'`, `400: '#38bdf8'`, `950: '#041e30'` (preserving existing `50, 100, 200, 500, 600, 700, 800, 900`).
  - `tealcare`: add `200: '#99f6e4'`, `300: '#5eead4'`, `400: '#2dd4bf'`, `800: '#115e59'`, `900: '#134e4a'` (preserving existing `50, 100, 500, 600, 700`).
  - Keep `fontFamily.sans` local `system-ui` stack intact.
- [x] **`frontend/src/styles/main.css`** — Add clean `@layer components` primitives and refine base styling:
  - Add `.btn-primary` (`bg-clinical-600 hover:bg-clinical-700 text-white rounded-lg` + focus-visible ring & disabled state).
  - Add `.btn-secondary` (clean slate border/surface + hover + focus-visible ring).
  - Add `.input-field` (consistent border, radius, padding, focus-visible ring on `clinical-500`).
  - Add `.table-th` (`text-[11px] font-semibold uppercase tracking-wide text-slate-500`).
  - Add `.modal-backdrop` (`fixed inset-0 z-50 bg-slate-900/50 backdrop-blur-sm`) and `.modal-panel` (`rounded-2xl bg-white shadow-xl border border-slate-200/80`).
  - Refine `.card-surface` elevation/border polish, global `focus-visible` accessibility rings, and `tabular-nums` utility consistency.

---

### Phase 2 — Tier 2 & Tier 3: Shared Primitives & Small Markup Polish (Owner: Maya)

#### 2A. Shared Dashboard Primitives (Single-Point Propagation)
- [x] **`frontend/src/components/KpiCard.vue`** — Polish padding, label/value/delta typography hierarchy, tabular numerals, and subtle hover/transition polish (propagates to 50+ KPI cards).
- [x] **`frontend/src/components/NarrativeCard.vue`** — Harmonize header/body spacing, border/surface polish, and typography hierarchy.
- [x] **`frontend/src/components/FilterBar.vue`** — Polish filter container spacing, input/select alignment, and focus-visible states without altering props/emits or filter bindings.

#### 2B. Application Shell Chrome
- [x] **`frontend/src/layouts/AppShell.vue`** — Refine sidebar active nav indicator, user profile card spacing, and mobile header badge compaction.
  - **Guardrail**: Preserve all RBAC `v-if` checks, `appStore.sidebarOpen` reactivity, and z-index hierarchy (`header z-20 < backdrop z-30 < sidebar z-40 < modal z-50`).

#### 2C. Modal Chrome Harmonization (`no-print` + Backdrop + Radius)
Standardize backdrop (`bg-slate-900/50 backdrop-blur-sm`), panel radius (`rounded-2xl`), and ensure `no-print` class on modal roots:
- [x] **`frontend/src/components/AssignDpjpDialog.vue`**
- [x] **`frontend/src/components/ChangePasswordModal.vue`**
- [x] **`frontend/src/components/DpjpWhatsAppDialog.vue`**
- [x] **`frontend/src/views/ManajemenUserView.vue`** (inline modals)
- [x] **Guardrail Check**: Confirm `frontend/src/components/DpjpQueryPrintModal.vue` and `frontend/src/styles/print.css` remain untouched.

#### 2D. Newer Panel Table Alignment
Align `<thead>` (`text-[11px] font-semibold uppercase tracking-wide text-slate-500` / `.table-th`), cell padding, and subtle row hover (`hover:bg-slate-50/70`):
- [x] **`frontend/src/views/AnalisaFraudView.vue`**
- [x] **`frontend/src/components/FraudReviewPanel.vue`**
- [x] **`frontend/src/components/SeverityPilotPanel.vue`**
- [x] **`frontend/src/components/D04ClaimDetails.vue`**
- [x] **`frontend/src/components/CostClaimDetails.vue`**
- [x] **`frontend/src/components/D10VKlaimSync.vue`**

#### 2E. Card, Button & Copy Polish
- [x] **`frontend/src/views/ManajemenUserView.vue`** — Swap manual card wrappers to `.card-surface` and standardize primary CTAs (`bg-clinical-600 hover:bg-clinical-700 rounded-lg`).
- [x] **`frontend/src/views/BiayaRekonsiliasiView.vue`** — Swap manual card wrappers to `.card-surface` and standardize primary CTAs (`bg-clinical-600 hover:bg-clinical-700 rounded-lg`).
- [x] **`frontend/src/views/LoginView.vue`** — Update copy `"RBAC 7 peran"` -> `"RBAC 9 peran"` and align primary CTA styling if needed.

---

### Phase 3 — Verification & Frontend-Only Deployment (Owner: Astrid)

- [x] Run type-check and production build with 0 errors:
  ```bash
  cd /Users/elfagam/gocasemix/frontend && npm run type-check && npm run build
  ```
- [x] Rebuild and redeploy ONLY the `frontend` container:
  ```bash
  cd /Users/elfagam/gocasemix && docker compose -f deploy/docker-compose.yml --env-file .env up -d --build --no-deps frontend
  ```
- [x] Verify live `HTTP 200` on `http://localhost/`.
- [x] Verify `frontend/src/styles/print.css` and `frontend/src/components/DpjpQueryPrintModal.vue` have zero diffs (`git diff`).
- [x] Verify zero backend, API, auth, RBAC, or CSRF regressions (container health + unaffected backend/auth endpoints).

---

### Phase 4 — Clean Local Semantic Commit (Owner: Koen)

- [x] Inspect `git status` and stage ONLY the touched frontend files from Phases 1–2 plus `.claude/plans/mode-a-ui-refresh/index.md` (exclude all unrelated dirty files).
- [x] Create clean local semantic commit(s) (e.g., `style(frontend): mode-a safe UI refresh — tokens, primitives, modals & tables [phase-01..03]`).
- [x] Confirm no `git push` was executed and working tree only retains pre-existing unrelated files (if any).

---

## 3. Acceptance Criteria (Definition of Done)

1. All 16+ previously dropped `clinical-*` and `tealcare-*` classes resolve in the compiled CSS bundle.
2. `npm run type-check` and `npm run build` exit with code `0`.
3. `frontend` container is rebuilt and serving `HTTP 200` at `http://localhost/`.
4. Zero changes outside `frontend/` and `.claude/plans/mode-a-ui-refresh/index.md`; `print.css` and `DpjpQueryPrintModal.vue` untouched.
5. All checklist items above are marked `- [x]` and committed locally.
