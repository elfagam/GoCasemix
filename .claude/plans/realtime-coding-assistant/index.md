# Master PRD Blueprint: Real-Time Coding Assistant (Co-Pilot Koder iDRG/INA-CBG 5.10.x)

- **Suite ID**: `realtime-coding-assistant`
- **Author**: Daan Soedirman (Architect, Divisi 1)
- **Status**: `APPROVED_FOR_EXECUTION`
- **Scope**: 3 Phases — Backend Deterministic Real-Time Rules Engine (perluasan aditif `POST /api/v1/coding-catalog/check`), Frontend Live Co-Pilot di `CodingCheckPanel.vue` (debounced 350ms + aksi 1-klik), dan Jembatan 1-Klik Query DPJP (`QueryDpjpView.vue`), Auto-Hint `SelfAuditPreSubmitPanel.vue`, serta Inline Check `idrg_code` di `KodingIdrgView.vue`.
- **Database Schema Impact**: **Zero DB Migration** (pure stateless deterministic rules engine di atas `coding_master_entries`, katalog 17 kode `36xxxxx`, dan aturan E-Klaim 5.10.x).
- **API Contract Impact**: **100% Backward-Compatible** (perluasan aditif request/response pada `POST /api/v1/coding-catalog/check`; client lama yang hanya mengirim `{ master, codes }` tetap bekerja identik tanpa perubahan).

---

## 1. Executive Summary & Architectural Invariants

Saat ini koder harus mengetik seluruh diagnosis & tindakan lalu menekan tombol *"Periksa Koding"* secara manual di `CodingCheckPanel.vue`, dan hasil yang muncul hanya validasi eksistensi per-kode (`valid`, `asterisk`, `im`) tanpa mengevaluasi **kombinasi antar-kode** penyebab ungroupable `36xxxxx`, drift iDRG → INA-CBG (`E2101`), maupun pengingat parameter kondisional E-Klaim 5.10.x.

**Real-Time Coding Assistant (Co-Pilot Koder)** mengubah `CodingCheckPanel.vue` menjadi asisten deterministik waktu nyata (sub-15ms, tanpa LLM, nol halusinasi) yang langsung memberi umpan balik terstruktur saat koder mengetik dan menyediakan aksi 1-klik (tambahkan kode pendamping, konversi `#` ke `+N`, buka referensi cepat, atau buat Query DPJP netral FRM-003).

### Non-Negotiable Architectural Invariants
1. **Zero-PII (CKL-026)**: Request & response evaluasi **dilarang** menerima, menyimpan, atau mengembalikan `nama_pasien`, `nik`, `no_rkm_medis`, `no_kartu`, `alamat`, `tgl_lahir`, atau `no_telp`. Konteks klinis opsional terbatas pada `{ jenis_rawat?: "RI"|"RJ", umur_hari?: int, gender?: "L"|"P" }`.
2. **Zero DB Migration**: Tidak ada tabel, kolom, atau migrasi PostgreSQL baru. Seluruh evaluasi dijalankan stateless di RAM menggunakan 1 round-trip existing ke `coding_master_entries`.
3. **Anti-Fraud & Neutrality Guard**:
   - Co-Pilot **DILARANG KERAS** menyarankan *upcoding*, memilih kode berdasarkan tarif lebih tinggi, atau menyinggung nominal tarif/severity pada pesan saran.
   - Setiap draf Query DPJP yang diprefill ke `/query-dpjp` **WAJIB** berbahasa klinis netral dan melewati `lintQueryNeutrality` di `QueryDpjpView.vue` sebelum dapat disimpan.
4. **Sub-15ms Deterministic Rules**: 100% *table-driven* Go rules (nol LLM, nol external HTTP call, deterministik & dapat diuji unit 100%).
5. **100% Backward Compatibility**: Memperluas `POST /api/v1/coding-catalog/check` secara aditif (alih-alih memecah ke endpoint kedua yang menggandakan query DB ke `coding_master_entries`).

---

## 2. System Data Flow

```mermaid
flowchart LR
    UI["CodingCheckPanel.vue<br/>(Standalone / Parallel Modal /<br/>CodingAuditCasesPanel)<br/>Debounce 350ms + AbortController"]
    API["POST /api/v1/coding-catalog/check<br/>(CodingCatalogHandler.Check)"]
    CAT["Catalog.Check +<br/>EvaluateAssistRules()<br/>(backend/internal/coding/assist_rules.go)"]
    DB["PostgreSQL<br/>coding_master_entries<br/>(1 existing read query)"]
    ACT["1-Click Actions:<br/>• Tambahkan Kode<br/>• Ubah # → +N<br/>• Buka Referensi Cepat<br/>• Buat Query DPJP (FRM-003)"]

    UI -->|"master, codes[], context?"| API
    API --> CAT
    CAT <--> DB
    CAT -->|"versions, findings[], suggestions[]"| UI
    UI --> ACT
```

---

## 3. Phase Checklist

### Phase 1 — Backend Deterministic Real-Time Rules Engine (Perluasan Aditif `POST /api/v1/coding-catalog/check`)

**Objective**: Menambahkan stateless deterministic rules engine (`backend/internal/coding/assist_rules.go`) yang terintegrasi ke `Catalog.Check` sehingga setiap pemeriksaan koding mengembalikan `suggestions[]` secara sub-15ms tanpa memecah kontrak existing.

- [x] **1.1 Additive Request/Response Contract (`backend/internal/coding/catalog.go`, `backend/internal/handler/coding_catalog.go`)**:
  - Tambahkan struct opsional `CheckContext` pada request `CodingCatalogHandler.Check`:
    ```go
    type CheckContext struct {
        JenisRawat string `json:"jenis_rawat,omitempty"` // "RI" | "RJ"
        UmurHari   *int   `json:"umur_hari,omitempty"`   // >= 0, Zero-PII
        Gender     string `json:"gender,omitempty"`      // "L" | "P"
    }
    ```
    Validasi ringan: `jenis_rawat` ∈ `{"", "RI", "RJ"}`, `gender` ∈ `{"", "L", "P"}`, `umur_hari == nil || *umur_hari >= 0`.
  - Tambahkan struct `AssistSuggestion` & field aditif `Suggestions []AssistSuggestion` (`json:"suggestions"`) pada `CheckResult`:
    ```go
    type AssistSuggestion struct {
        ID            string         `json:"id"`
        Severity      string         `json:"severity"`                 // "BLOCKER" | "REVIEW" | "INFO"
        RuleCode      string         `json:"rule_code"`
        Title         string         `json:"title"`
        Message       string         `json:"message"`
        ActionType    string         `json:"action_type,omitempty"`    // "ADD_CODE" | "CONVERT_MULTIPLICITY" | "OPEN_QUICK_REF" | "CREATE_DPJP_QUERY" | "NONE"
        ActionPayload map[string]any `json:"action_payload,omitempty"` // mis. { "kind": "PROCEDURE", "codes": ["00.45", "00.46", "00.47", "00.48"] }
    }
    ```
  - Tambahkan method `Catalog.CheckWithContext(ctx context.Context, master string, inputs []CodeInput, checkCtx *CheckContext) (CheckResult, error)` dengan `Catalog.Check` lama tetap mendelegasikan ke `CheckWithContext(..., nil)` (100% backward-compatible).

- [x] **1.2 Deterministic Rules Engine (`backend/internal/coding/assist_rules.go`)**:
  Implementasikan pure function `EvaluateAssistRules(master string, findings []Finding, checkCtx *CheckContext) []AssistSuggestion` yang mencakup 4 kelompok aturan resmi E-Klaim 5.10.x:
  1. **Pre-Grouping Ungroupable Shield (Pencegahan 17 Kode `36xxxxx` sebelum grouping)**:
     - **Stent Insertion (`00.55`, `39.90`) ↔ Jumlah Stent (`00.45`–`00.48`)**: cegah `3615229` & `3615329` (`BLOCKER`, `ADD_CODE`).
     - **Angioplasty (`00.66`, `36.06`, `36.07`, `39.50`) ↔ Jumlah Pembuluh (`00.40`–`00.43`)**: cegah `3615429` (`BLOCKER`, `ADD_CODE`).
     - **Radioterapi (`92.20`–`92.27`) ↔ Diagnosis `Z51.0`**: cegah `36001x9` & `36002x9` (`BLOCKER`, `ADD_CODE`).
     - **Kemoterapi (`99.25`) ↔ Diagnosis `Z51.1`**: cegah `36003x9` (`BLOCKER`, `ADD_CODE`).
     - **Rehabilitasi Medik (`Z50.*`) ↔ Konsultasi (`89.01`–`89.09`) & Tindakan Rehab (`93.01`–`93.89`)**: cegah `3635929` & `3635129` (`BLOCKER`, `ADD_CODE`).
     - **TB Resisten Obat (`A15.*`–`A16.*` + indikasi MDR/RR) ↔ Jenis Resistensi (`U82.20`–`U85.0`) & Tipe Episode (`U84.31`–`U84.35`)**: cegah `3614129` & `3614229` (`REVIEW`, `ADD_CODE`).
     - **Ekstraksi Katarak (`13.11`–`13.69`) ↔ Insersi Lensa (`13.70`–`13.72`)**: cegah `3612011`/`3612031` (`REVIEW`, `ADD_CODE`).
     - **Prosedur Kardiovaskular Mayor ↔ Angiokardiografi (`88.51`–`88.58`), Kateterisasi (`37.21`–`37.23`), & Defibrilator (`00.56`–`00.57`)**: cegah `3615029`, `3615129`, `3615529` (`REVIEW`, `OPEN_QUICK_REF`).
  2. **Validasi Diagnosis Utama (DU)**:
     - Jika diagnosis posisi `primary == true` memiliki `asterisk == true` atau `primary_allowed == false` (`accpdx = N`): `BLOCKER` — pindahkan ke diagnosis sekunder dan tetapkan etiologi sebagai diagnosis utama (`OPEN_QUICK_REF`).
     - Jika diagnosis utama berakhir `.9` (unspecified): `INFO` — pertimbangkan klarifikasi dokumentasi klinis bila spesifikasi tersedia (`CREATE_DPJP_QUERY`, bahasa netral).
  3. **Drift iDRG → INA-CBG (`im = 1`) & Multiplicity (`+N`) vs Setting (`#`)**:
     - Jika `master == IDRG` dan entry iDRG memiliki `im == true` sementara tidak valid/tidak ada di `INA_CBG`: `REVIEW` — peringatan potensi `E2101` saat `idrg_to_inacbg_import`, siapkan padanan kode INA-CBG (`OPEN_QUICK_REF`).
     - Jika kode prosedur identik muncul berulang lewat `#` (`setting_count > 1` tanpa `+N`): `REVIEW` — tawarkan konversi `CONVERT_MULTIPLICITY` ke `<code>+<N>` bila tindakan dilakukan dalam satu sesi yang sama.
  4. **Pengingat Parameter Kondisional 5.10.x**:
     - **TB (`A15.*`–`A19.*`)**: `REVIEW` — pastikan validasi nomor register SITB di E-Klaim (cegah `E2066`).
     - **Hemodialisis (`39.95`)**: `INFO` — pastikan field `dializer_single_use` dan `kantong_darah` (bila ada transfusi `99.04`) terisi di E-Klaim.
     - **Stroke Infark (`I63.*`)**: `INFO` — bila diberikan trombolisis (`99.10`), pastikan `alteplase_ind` sesuai dokumentasi klinis.
     - **Persalinan (`O80`–`O84` / `Z37.*`)**: `INFO` — pastikan objek `persalinan`, `delivery`, dan skrining `shk_*` lengkap.
     - **Perinatal (`P00`–`P96`) / `umur_hari <= 1`**: `INFO` — pastikan `birth_weight` (gram) dan skor `apgar` menit 1 & 5 lengkap.

- [x] **1.3 Unit Tests & Benchmark (`backend/internal/coding/assist_rules_test.go`, `backend/internal/handler/coding_catalog_test.go`)**:
  - Table-driven test untuk seluruh 4 kelompok aturan (positif & negatif), verifikasi **Anti-Fraud Guard** (tidak ada kata `tarif`, `upcoding`, `naik kelas`, `severity lebih tinggi` dalam semua output saran), dan benchmark `BenchmarkEvaluateAssistRules` memastikan latensi `< 1ms` in-memory (`< 15ms` end-to-end dengan DB).

---

### Phase 2 — Frontend `CodingCheckPanel.vue` Live Co-Pilot (Debounced 350ms + Aksi 1-Klik)

**Objective**: Meningkatkan `CodingCheckPanel.vue` menjadi Live Co-Pilot debounced 350ms dengan kartu saran 3 warna dan aksi 1-klik yang otomatis bekerja di seluruh 3 workspace (`KodingIdrgView.vue` standalone, Modal Koding Paralel iDRG, dan `CodingAuditCasesPanel.vue`).

- [x] **2.1 TypeScript Types & API Client (`frontend/src/types/casemix.ts`, `frontend/src/lib/api.ts`)**:
  - Tambahkan `CodingCheckContext`, `CodingAssistSeverity` (`'BLOCKER' | 'REVIEW' | 'INFO'`), `CodingAssistActionType`, `CodingAssistSuggestion`, dan field opsional `suggestions?: CodingAssistSuggestion[]` pada `CodingCheckResult`.
  - Perluas `checkCodingMaster(master, codes, signal?, context?)` secara backward-compatible untuk mengirim `context` bila tersedia.
- [x] **2.2 Debounced Auto-Evaluation (350ms) di `CodingCheckPanel.vue`**:
  - Tambahkan props opsional `noSep?: string`, `context?: CodingCheckContext | null`, serta event `openQuickRef` (opsional) tanpa memecah caller lama.
  - Saat `primary`, `secondary`, `procedures`, atau `master` berubah: jalankan debounce **350ms** dengan `AbortController` (batal otomatis jika user masih mengetik) — **pertahankan** hasil sebelumnya secara halus (`stale` indicator ringan) agar UI tidak berkedip/hilang kasar saat mengetik. Tombol manual *"Periksa Koding"* tetap tersedia untuk trigger instan.
  - Lacak `dismissedIds = ref<Set<string>>` (reset saat SEP berubah) agar tombol *"Abaikan"* menyembunyikan saran tanpa mengganggu saran lain.
- [x] **2.3 Kartu Saran 3 Warna & Aksi 1-Klik**:
  - Render panel **Asisten Koding 5.10.x (Co-Pilot)** tepat di atas daftar temuan per-kode dengan warna WCAG AA:
    - `BLOCKER`: border/bg rose (`bg-rose-50 border-rose-200 text-rose-900`)
    - `REVIEW`: border/bg amber (`bg-amber-50 border-amber-200 text-amber-900`)
    - `INFO`: border/bg slate (`bg-slate-50 border-slate-200 text-slate-800`)
  - Tombol aksi 1-klik pada tiap kartu sesuai `action_type`:
    - `ADD_CODE`: **Tambahkan Kode** (jika 1 kode langsung sisipkan ke `secondary`/`procedures`; jika pilihan rentang mis. `00.45–00.48`, tampilkan chip cepat kode-kode kandidat untuk dipilih 1-klik).
    - `CONVERT_MULTIPLICITY`: **Ubah ke `+N`** (menggabungkan token duplikat `#` menjadi `<code>+<N>` pada textarea `procedures`).
    - `OPEN_QUICK_REF`: **Buka Referensi Cepat** (emit `openQuickRef` atau buka `IdrgQuickRefDrawer`).
    - `CREATE_DPJP_QUERY`: **Buat Query DPJP** (navigasi ke `/query-dpjp` dengan prefill netral — terhubung di Phase 3).
    - Selalu sediakan tombol sekunder **Abaikan** (kecuali `BLOCKER` tetap bisa diminimize dengan label *"Tandai Sudah Dicek"*).
- [x] **2.4 Propagasi Otomatis di 3 Workspace**:
  - Pastikan `KodingIdrgView.vue` (standalone & Modal Koding Paralel) dan `CodingAuditCasesPanel.vue` meneruskan `:no-sep`, `:context="{ jenis_rawat }"`, dan handler `@open-quick-ref` ke `CodingCheckPanel.vue`.

---

### Phase 3 — Jembatan 1-Klik Query DPJP, Auto-Hint `SelfAuditPreSubmitPanel.vue`, & Inline Check `idrg_code`

**Objective**: Menutup alur kerja koder end-to-end dengan (a) prefill 1-klik Query DPJP netral FRM-003, (b) auto-hint ringan pada butir 1, 5, 6, 8 di `SelfAuditPreSubmitPanel.vue`, dan (c) validasi inline `idrg_code` berpola `36xxxxx` di Modal Koding Paralel.

- [ ] **3.1 Jembatan 1-Klik ke Modal FRM-003 (`QueryDpjpView.vue`, `CodingCheckPanel.vue`, `CodingResumeAnalysisPanel.vue`)**:
  - Dari `CodingCheckPanel.vue` (aksi `CREATE_DPJP_QUERY`) dan `CodingResumeAnalysisPanel.vue` (tombol *"Buat Query DPJP"* saat ada ketidaksesuaian resume vs E-Klaim): navigasi ke `/query-dpjp?new_query=1&no_sep=<SEP>&format=<B|C>&fakta=<ringkasan_klinis_netral>`.
  - Di `QueryDpjpView.vue`: baca `route.query` saat mount/watch (`new_query === '1'`), buka modal FRM-003, prefill `no_sep`, format, dan fakta klinis (Zero-PII), jalankan **`lintQueryNeutrality`** secara otomatis, dan bersihkan query URL (`router.replace`) setelah modal terbuka.
- [ ] **3.2 Auto-Hint Ringan pada `SelfAuditPreSubmitPanel.vue` (Butir 1, 5, 6, 8)**:
  - Ikuti pola auto-hint non-destruktif yang sudah ada pada butir 4 (`cek_spesifik_query`) & butir 7 (`cek_berkas_lengkap`):
    - **Butir 1 (`cek_du_konsisten`)**: tampilkan badge hint jika diagnosis utama dari E-Klaim kosong/ungroupable/berakhir `.9`.
    - **Butir 5 (`cek_kamus_im_benar`)**: tampilkan badge hint jika ada sinyal audit klinis 5.10.x (`AUDIT_TB_SITB`, `im = 1` drift) pada SEP terpilih.
    - **Butir 6 (`cek_prosedur_sesuai`)**: tampilkan badge hint jika ada prosedur iDRG dengan `+N`/`#` atau saran pendamping prosedur 5.10.x.
    - **Butir 8 (`cek_grouper_wajar`)**: tampilkan badge hint jika hasil iDRG `UNGROUPABLE` (`36xxxxx`) atau INA-CBG `X*`.
  - Auto-hint **tidak** mengunci jawaban koder (tetap non-punitif dan dapat dipilih `YA`/`TIDAK`/`NA`).
- [ ] **3.3 Inline Check `idrg_code` (`36xxxxx`) pada Modal Koding Paralel (`KodingIdrgView.vue`)**:
  - Saat koder mengetik atau mem-paste kode `36[0-9]{5}` ke input `parallelForm.idrg_code` di Modal Koding Paralel: tampilkan peringatan inline langsung di bawah input menggunakan katalog 17 kode resmi (`fetchIDRGUngroupables()`), menampilkan judul resmi + rekomendasi kode pendamping sehingga koder tidak salah menyimpan kode ungroupable sebagai hasil `READY`.

---

## 4. Target Files & Ownership Matrix

| Phase | Target Files | Owner |
|---|---|---|
| **Phase 1** | `backend/internal/coding/catalog.go`, `backend/internal/coding/assist_rules.go` (new), `backend/internal/coding/assist_rules_test.go` (new), `backend/internal/handler/coding_catalog.go`, `backend/internal/handler/coding_catalog_test.go` (new/update) | Zaki (Executor, Divisi 2) |
| **Phase 2** | `frontend/src/types/casemix.ts`, `frontend/src/lib/api.ts`, `frontend/src/components/CodingCheckPanel.vue`, `frontend/src/components/CodingAuditCasesPanel.vue`, `frontend/src/views/KodingIdrgView.vue` | Maya / Zaki (Divisi 2) |
| **Phase 3** | `frontend/src/components/CodingResumeAnalysisPanel.vue`, `frontend/src/views/QueryDpjpView.vue`, `frontend/src/components/SelfAuditPreSubmitPanel.vue`, `frontend/src/views/KodingIdrgView.vue` | Maya / Zaki (Divisi 2) |
| **Verification** | Full backend/frontend test suites, latency benchmark, Zero-PII & Anti-Fraud neutrality audit | Astrid (Verifier) + Dirk (Security) |

---

## 5. Verification Gates, Test Strategy & Rollback Plan

### Verification Gates
- **Phase 1 Gate**:
  - `go test -v -race ./internal/coding/... ./internal/handler/...` passes 100%.
  - `go test -bench=BenchmarkEvaluateAssistRules -benchmem ./internal/coding/...` membuktikan eksekusi rules `< 1ms` in-memory.
  - Anti-Fraud unit test memastikan 0 pesan saran menyinggung tarif/severity/upcoding; Zero-PII test memastikan 0 field PII diterima/dikembalikan.
- **Phase 2 Gate**:
  - `npx --prefix frontend vue-tsc --noEmit` & `npm --prefix frontend run build` pass dengan 0 error.
  - Verifikasi debounce 350ms + `AbortController` (tidak ada race condition response lama menimpa ketikan baru) dan aksi 1-klik (`ADD_CODE`, `CONVERT_MULTIPLICITY`, `Abaikan`) di ketiga workspace.
- **Phase 3 Gate**:
  - `npx --prefix frontend vue-tsc --noEmit` & `npm --prefix frontend run build` pass dengan 0 error.
  - Verifikasi prefill URL `/query-dpjp?new_query=1...` membuka modal FRM-003 dan otomatis melewati `lintQueryNeutrality`, auto-hint butir 1/5/6/8 tampil non-destruktif, serta inline check `36xxxxx` muncul di Modal Koding Paralel.
- **Final Release Gate**:
  - `go test ./...` passes 100%, Zero-PII & Anti-Fraud grep audit bersih.

### Rollback Plan
- **Zero DB Migration**: Setiap phase di-commit atomik (`[phase-01]`..`[phase-03]`). Rollback cukup `git revert` per commit tanpa menyentuh skema PostgreSQL.
- Karena field `context` & `suggestions` pada `POST /api/v1/coding-catalog/check` bersifat aditif opsional, rollback frontend atau backend secara terpisah tetap 100% aman dan tidak mematahkan integrasi existing.
