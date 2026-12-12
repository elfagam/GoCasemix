# Skema Database PostgreSQL & Materialized Views (`casemix_hub`)

- **Engine:** PostgreSQL 16+ (Timezone penyimpanan: `UTC`, tampilan/kalkulasi tanggal RSAS: `Asia/Makassar` / WITA)
- **Aturan Moneter:** Seluruh nilai rupiah WAJIB bertipe **`BIGINT`** (rupiah utuh, `1 = Rp 1`). **DILARANG** `FLOAT`, `DOUBLE PRECISION`, atau `REAL`.
- **Aturan Privasi (Zero PII):** **NOL** kolom `nama_pasien`, `nik`, `no_rkm_medis`, `no_kartu`, `alamat`, `tgl_lahir` di seluruh database.

---

## 1. Entity-Relationship Diagram (ERD)

```mermaid
erDiagram
    roles ||--o{ users : "has"
    users ||--o{ user_refresh_tokens : "owns"
    users ||--o{ audit_logs : "performs"

    claims ||--o{ claim_pendings : "has_pendings"
    claims ||--o{ dpjp_queries : "has_queries"
    claims ||--o| idrg_parallel_cases : "has_parallel_coding"

    reconciliations ||--o{ reconciliation_items : "contains"
    users ||--o{ reconciliations : "verifies_or_approves"

    system_settings {
        varchar key PK
        text value
        varchar value_type
    }
    public_holidays {
        date holiday_date PK
        varchar description
    }
    claims {
        bigserial id PK
        varchar no_sep UK
        date tgl_pulang
        varchar jenis_rawat
        varchar smf_code
        bigint tarif_inacbg
        bigint tarif_idrg_simulasi
        bigint biaya_riil_rs
        bigint nilai_disetujui
        boolean is_readmisi_30_hari
        boolean is_resume_24_jam
    }
    claim_pendings {
        bigserial id PK
        varchar no_sep FK
        date tgl_umpan_balik
        varchar kategori
        date tenggat_internal
        bigint nilai_klaim
        varchar hasil
    }
    claim_disputes {
        bigserial id PK
        date tgl_ajukan
        varchar smf_code
        int jumlah_kasus
        bigint nilai_diajukan
        bigint nilai_disetujui
        varchar status
    }
    dpjp_queries {
        bigserial id PK
        varchar no_sep FK
        timestamptz waktu_query
        timestamptz waktu_jawab
        varchar smf_code
        varchar kode_dpjp
        boolean kode_berubah
    }
    coding_audits {
        bigserial id PK
        smallint tahun
        smallint bulan
        varchar kode_koder
        varchar smf_code
        int sampel
        int benar
        int salah_berdampak_tarif
    }
    idrg_parallel_cases {
        bigserial id PK
        varchar no_sep FK
        varchar idrg_code
        varchar severity_idrg
        bigint tarif_idrg_simulasi
        char penyebab_beda
    }
    reconciliations {
        bigserial id PK
        smallint tahun
        smallint bulan_pelayanan
        varchar status
        bigint total_diajukan
        bigint total_disetujui_ba
        bigint total_dibayar
        date tgl_ba
        date tgl_jatuh_tempo
    }
    reconciliation_items {
        bigserial id PK
        bigint reconciliation_id FK
        varchar jenis_rawat
        bigint nilai_diajukan
        bigint nilai_disetujui_ba
        bigint nilai_dibayar
    }
    audit_findings {
        bigserial id PK
        varchar kode_temuan UK
        date tanggal
        varchar sumber
        varchar kategori
        bigint nilai_dampak
        date tenggat
        varchar status
    }
    coder_workload {
        bigserial id PK
        smallint tahun
        smallint bulan
        varchar kode_koder
        smallint hari_kerja
        int berkas_ri
        int berkas_rj
        int pending_dijawab
        numeric jam_lembur
    }
```

---

## 2. Definisi Tabel Lengkap (DDL PostgreSQL)

### 2.1 Governance, Konfigurasi & Autentikasi

```sql
-- 1. roles: 7 peran baku RSAS
CREATE TABLE roles (
    code        VARCHAR(32) PRIMARY KEY, -- ADMIN_IT, DIREKSI, KEPALA_PENJAMINAN, KETUA_SMF, KODER, VERIFIKATOR, KEUANGAN
    name        VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

-- 2. users: Akun pribadi per pengguna (FRM-024 / REG-024)
CREATE TABLE users (
    id                      BIGSERIAL PRIMARY KEY,
    username                VARCHAR(64) NOT NULL UNIQUE,
    full_name               VARCHAR(150) NOT NULL,
    employee_code           VARCHAR(50),                     -- NIP/Kode pegawai internal (opsional)
    password_hash           TEXT NOT NULL,                   -- Argon2id PHC string
    role_code               VARCHAR(32) NOT NULL REFERENCES roles(code),
    smf_code                VARCHAR(32),                     -- WAJIB non-null jika role_code = 'KETUA_SMF'
    kode_koder              VARCHAR(32),                     -- Opsional untuk filter D14 pribadi peran KODER
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    frm024_ref              VARCHAR(64),                     -- Nomor formulir permintaan akses FRM-024
    last_login_at           TIMESTAMPTZ,
    last_access_review_at   TIMESTAMPTZ,                     -- Review triwulanan REG-024
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_ketua_smf_requires_smf CHECK (role_code <> 'KETUA_SMF' OR smf_code IS NOT NULL)
);
CREATE INDEX idx_users_role_active ON users(role_code, is_active);

-- 3. user_refresh_tokens: Rotating refresh token (hash SHA-256)
CREATE TABLE user_refresh_tokens (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_family_id UUID NOT NULL,
    token_hash      CHAR(64) NOT NULL UNIQUE,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    replaced_by_id  BIGINT REFERENCES user_refresh_tokens(id),
    user_agent      TEXT,
    ip_address      INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_tokens_user_family ON user_refresh_tokens(user_id, token_family_id);

-- 4. system_settings: Parameter SETTING konfigurabel (termasuk ambang D04 & SLA)
CREATE TABLE system_settings (
    key          VARCHAR(80) PRIMARY KEY,
    value        TEXT NOT NULL,
    value_type   VARCHAR(16) NOT NULL CHECK (value_type IN ('INT', 'NUMERIC', 'BOOL', 'STRING', 'JSON')),
    category     VARCHAR(32) NOT NULL, -- TARGET, SLA, D04_AGING, FEATURE_FLAG, SYSTEM
    description  TEXT NOT NULL,
    updated_by   BIGINT REFERENCES users(id),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. master_lists: Referensi LIST (SMF, Kategori Pending, Unit Asal, Penyebab, Jenjang Koder)
CREATE TABLE master_lists (
    id          BIGSERIAL PRIMARY KEY,
    list_type   VARCHAR(40) NOT NULL, -- SMF, PENDING_CATEGORY, UNIT_ASAL, PENDING_CAUSE, JENJANG_KODER, SUMBER_TEMUAN
    code        VARCHAR(50) NOT NULL,
    label       VARCHAR(150) NOT NULL,
    sort_order  SMALLINT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (list_type, code)
);
CREATE INDEX idx_master_lists_type_active ON master_lists(list_type, is_active);

-- 6. public_holidays: Kalender hari libur nasional & cuti bersama untuk perhitungan Hari Kerja
CREATE TABLE public_holidays (
    holiday_date DATE PRIMARY KEY,
    description  VARCHAR(150) NOT NULL,
    is_national  BOOLEAN NOT NULL DEFAULT TRUE,
    created_by   BIGINT REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. audit_logs: Jejak audit immutable setiap mutasi data & aksi sensitif
CREATE TABLE audit_logs (
    id           BIGSERIAL PRIMARY KEY,
    occurred_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor_id     BIGINT REFERENCES users(id),
    actor_role   VARCHAR(32),
    action       VARCHAR(64) NOT NULL, -- CREATE, UPDATE, DELETE, APPROVE, VERIFY, REOPEN, LOGIN, EXPORT_CSV, TRIGGER_SYNC
    entity_type  VARCHAR(64) NOT NULL, -- claim_pendings, reconciliations, system_settings, users, dll.
    entity_id    VARCHAR(100) NOT NULL,
    before_state JSONB,                -- DILARANG mengandung PII
    after_state  JSONB,                -- DILARANG mengandung PII
    reason       TEXT,
    ip_address   INET
);
CREATE INDEX idx_audit_logs_entity ON audit_logs(entity_type, entity_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, occurred_at DESC);

-- 8. watchlist_rules: Aturan ambang sinyal peringatan dini (Tab Ringkasan)
CREATE TABLE watchlist_rules (
    code          VARCHAR(48) PRIMARY KEY, -- PENDING_OVERDUE, AGING_GT_60, DISPUTE_GT_60, QUERY_GT_48H, AR_OVERDUE, FINDING_DUE_SOON
    name          VARCHAR(120) NOT NULL,
    severity      VARCHAR(16) NOT NULL CHECK (severity IN ('CRITICAL', 'WARNING', 'INFO')),
    threshold_val INT NOT NULL,
    unit          VARCHAR(16) NOT NULL CHECK (unit IN ('CALENDAR_DAYS', 'BUSINESS_DAYS', 'HOURS', 'PERCENT')),
    is_enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### 2.2 Sinkronisasi 3 Worker (`sync_checkpoints` & `sync_logs`)

```sql
-- 9. sync_checkpoints: Watermark incremental per worker
CREATE TABLE sync_checkpoints (
    worker_name         VARCHAR(32) PRIMARY KEY CHECK (worker_name IN ('WORKER_A_SIMRS', 'WORKER_B_EKLAIM', 'WORKER_C_VKLAIM')),
    last_watermark_ts   TIMESTAMPTZ,
    last_watermark_date DATE,
    last_cursor         TEXT,
    last_status         VARCHAR(16) NOT NULL DEFAULT 'IDLE' CHECK (last_status IN ('IDLE', 'RUNNING', 'SUCCESS', 'PARTIAL', 'FAILED')),
    consecutive_fails   INT NOT NULL DEFAULT 0,
    circuit_open_until  TIMESTAMPTZ,
    last_run_at         TIMESTAMPTZ,
    last_success_at     TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. sync_logs: Riwayat eksekusi sinkronisasi (tanpa raw payload PII)
CREATE TABLE sync_logs (
    id              BIGSERIAL PRIMARY KEY,
    worker_name     VARCHAR(32) NOT NULL REFERENCES sync_checkpoints(worker_name),
    started_at      TIMESTAMPTZ NOT NULL,
    finished_at     TIMESTAMPTZ,
    status          VARCHAR(16) NOT NULL CHECK (status IN ('RUNNING', 'SUCCESS', 'PARTIAL', 'FAILED')),
    records_fetched INT NOT NULL DEFAULT 0,
    records_upserted INT NOT NULL DEFAULT 0,
    records_failed  INT NOT NULL DEFAULT 0,
    error_summary   TEXT, -- Ringkasan error generik, DILARANG dump payload API
    duration_ms     INT
);
CREATE INDEX idx_sync_logs_worker_started ON sync_logs(worker_name, started_at DESC);
```

### 2.3 Tabel Inti Klaim / Episode (`claims` — `DATA_KLAIM`)

```sql
-- 11. claims: 1 baris = 1 SEP (Zero PII, semua moneter BIGINT rupiah utuh)
CREATE TABLE claims (
    id                          BIGSERIAL PRIMARY KEY,
    no_sep                      VARCHAR(40) NOT NULL UNIQUE,

    -- Domain Worker A (SIMRS Read-Only Khanza)
    tgl_pulang                  DATE NOT NULL,
    tahun_pulang                SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_pulang)::SMALLINT) STORED,
    bulan_pulang                SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_pulang)::SMALLINT) STORED,
    jenis_rawat                 VARCHAR(4) NOT NULL CHECK (jenis_rawat IN ('RI', 'RJ')),
    smf_code                    VARCHAR(32) NOT NULL,
    kelas_rawat                 VARCHAR(16) NOT NULL,        -- KELAS_1, KELAS_2, KELAS_3, VIP, NON_KELAS
    kode_dpjp                   VARCHAR(32) NOT NULL,
    biaya_riil_rs               BIGINT NOT NULL DEFAULT 0 CHECK (biaya_riil_rs >= 0),
    los_hari                    SMALLINT NOT NULL DEFAULT 0 CHECK (los_hari >= 0),
    is_resume_24_jam            BOOLEAN,                     -- Khusus RI (NULL untuk RJ)
    resume_signed_at            TIMESTAMPTZ,                 -- Timestamp finalisasi TTE DPJP
    is_readmisi_30_hari         BOOLEAN NOT NULL DEFAULT FALSE, -- Dihitung di sisi SIMRS/Replica!
    hari_sejak_pulang_terakhir  SMALLINT CHECK (hari_sejak_pulang_terakhir IS NULL OR hari_sejak_pulang_terakhir >= 0),
    simrs_updated_at            TIMESTAMPTZ,

    -- Domain Worker B (E-Klaim AES-256 & Koding)
    kode_koder                  VARCHAR(32),
    kelompok_kasus              VARCHAR(120),                -- Deskripsi grup INA-CBG / CMG
    ina_cbg_code                VARCHAR(32),
    severity_inacbg             VARCHAR(8) CHECK (severity_inacbg IS NULL OR severity_inacbg IN ('0', 'I', 'II', 'III')),
    tarif_inacbg                BIGINT NOT NULL DEFAULT 0 CHECK (tarif_inacbg >= 0),
    tgl_kirim_klaim             DATE,
    eklaim_synced_at            TIMESTAMPTZ,

    -- Domain iDRG (Nullable sampai ENABLE_IDRG=true atau diisi lewat koding paralel)
    idrg_code                   VARCHAR(32),
    severity_idrg               VARCHAR(8) CHECK (severity_idrg IS NULL OR severity_idrg IN ('0', 'I', 'II', 'III')),
    tarif_idrg_simulasi         BIGINT CHECK (tarif_idrg_simulasi IS NULL OR tarif_idrg_simulasi >= 0),

    -- Domain Worker C (V-Klaim BPJS)
    status_klaim                VARCHAR(24) NOT NULL DEFAULT 'BELUM_KIRIM'
                                CHECK (status_klaim IN ('BELUM_KIRIM', 'TERKIRIM', 'LAYAK', 'PENDING', 'DISPUTE', 'TIDAK_LAYAK')),
    nilai_disetujui             BIGINT NOT NULL DEFAULT 0 CHECK (nilai_disetujui >= 0),
    tgl_verifikasi_bpjs         DATE,
    vklaim_synced_at            TIMESTAMPTZ,

    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indeks Kunci untuk Query Analitik D01-D12
CREATE INDEX idx_claims_period_smf ON claims(tahun_pulang, bulan_pulang, smf_code, jenis_rawat);
CREATE INDEX idx_claims_status_period ON claims(status_klaim, tahun_pulang, bulan_pulang);
CREATE INDEX idx_claims_unsubmitted_aging ON claims(tgl_pulang, smf_code) WHERE tgl_kirim_klaim IS NULL;
CREATE INDEX idx_claims_eklaim_pending_sync ON claims(simrs_updated_at) WHERE eklaim_synced_at IS NULL OR simrs_updated_at > eklaim_synced_at;
CREATE INDEX idx_claims_kelompok_kasus ON claims(kelompok_kasus, smf_code) WHERE kelompok_kasus IS NOT NULL;
```

### 2.4 Tabel Operasional Casemix (Pending, Dispute, Query DPJP, Audit Koding, Paralel iDRG)

> **Catatan Pemisahan Pending vs Dispute:** Sesuai `casemix_rsas_guide.md` (`DATA_PENDING` vs `DATA_DISPUTE`) dan `rencana_pengembangan_casemix_idrg_2027.md`, pending dan dispute dipisah menjadi dua tabel (`claim_pendings` berlevel 1 SEP dari `REG-011`/`REG-012`, dan `claim_disputes` berlevel berkas/agregat pokok perbedaan dari `REG-013`). Data pending diagregasi via `mv_d03_pending_summary`, sedangkan `claim_disputes` (bervolume kecil) digabung langsung pada layer query `D03`.

```sql
-- 12. claim_pendings (REG-011 & REG-012 / DATA_PENDING)
CREATE TABLE claim_pendings (
    id                  BIGSERIAL PRIMARY KEY,
    no_sep              VARCHAR(40) NOT NULL REFERENCES claims(no_sep) ON UPDATE CASCADE,
    tgl_umpan_balik     DATE NOT NULL,
    kategori            VARCHAR(24) NOT NULL CHECK (kategori IN ('ADMINISTRASI', 'KODING', 'MEDIS')),
    penyebab            VARCHAR(150) NOT NULL,
    unit_asal           VARCHAR(80) NOT NULL,
    nilai_klaim         BIGINT NOT NULL CHECK (nilai_klaim >= 0),
    pic_user_id         BIGINT REFERENCES users(id),
    pic_name            VARCHAR(100) NOT NULL,
    tenggat_internal    DATE NOT NULL,              -- Auto: +3 hari kerja (Admin/Koding) atau +5 hari kerja (Medis)
    tenggat_telaah_dpjp DATE,                       -- Khusus MEDIS (FRM-016): +2 hari kerja
    tgl_selesai         DATE,
    hasil               VARCHAR(24) NOT NULL DEFAULT 'TERBUKA'
                        CHECK (hasil IN ('TERBUKA', 'LAYAK_PENUH', 'LAYAK_SEBAGIAN', 'DISPUTE', 'TIDAK_LAYAK')),
    catatan             TEXT,
    created_by          BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_pendings_open ON claim_pendings(tenggat_internal, kategori) WHERE tgl_selesai IS NULL;
CREATE INDEX idx_pendings_sep ON claim_pendings(no_sep);
CREATE INDEX idx_pendings_period ON claim_pendings(tgl_umpan_balik, kategori, unit_asal);

-- 13. claim_disputes (REG-013 / DATA_DISPUTE)
CREATE TABLE claim_disputes (
    id                  BIGSERIAL PRIMARY KEY,
    no_sep              VARCHAR(40) REFERENCES claims(no_sep), -- Opsional bila dispute 1 kasus; NULL bila kolektif
    tgl_ajukan          DATE NOT NULL,
    pokok_perbedaan     VARCHAR(255) NOT NULL,
    smf_code            VARCHAR(32) NOT NULL,
    jumlah_kasus        INT NOT NULL DEFAULT 1 CHECK (jumlah_kasus >= 1),
    nilai_diajukan      BIGINT NOT NULL CHECK (nilai_diajukan >= 0),
    tingkat             VARCHAR(24) NOT NULL CHECK (tingkat IN ('TKMKB_CABANG', 'TKMKB_PROVINSI', 'TKMKB_PUSAT', 'KEMENKES')),
    status              VARCHAR(24) NOT NULL DEFAULT 'PROSES'
                        CHECK (status IN ('PROSES', 'DISETUJUI_PENUH', 'DISETUJUI_SEBAGIAN', 'DITOLAK', 'DICABUT')),
    nilai_disetujui     BIGINT NOT NULL DEFAULT 0 CHECK (nilai_disetujui >= 0),
    tgl_keputusan       DATE,
    created_by          BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_disputes_open ON claim_disputes(tgl_ajukan, smf_code) WHERE status = 'PROSES';

-- 14. dpjp_queries (REG-003 / FRM-003 / DATA_QUERY)
CREATE TABLE dpjp_queries (
    id              BIGSERIAL PRIMARY KEY,
    no_sep          VARCHAR(40) NOT NULL REFERENCES claims(no_sep),
    waktu_query     TIMESTAMPTZ NOT NULL,
    smf_code        VARCHAR(32) NOT NULL,
    kode_dpjp       VARCHAR(32) NOT NULL,
    isu             VARCHAR(255) NOT NULL,
    waktu_jawab     TIMESTAMPTZ,
    kode_berubah    BOOLEAN,
    durasi_jam      NUMERIC(10,2) GENERATED ALWAYS AS (
                        CASE WHEN waktu_jawab IS NOT NULL
                             THEN ROUND(EXTRACT(EPOCH FROM (waktu_jawab - waktu_query)) / 3600.0, 2)
                             ELSE NULL END
                    ) STORED,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_query_answer_after_ask CHECK (waktu_jawab IS NULL OR waktu_jawab >= waktu_query)
);
CREATE INDEX idx_dpjp_queries_open ON dpjp_queries(waktu_query, smf_code) WHERE waktu_jawab IS NULL;
CREATE INDEX idx_dpjp_queries_smf_period ON dpjp_queries(smf_code, waktu_query);

-- 15. coding_audits (REG-019 / FRM-020 / DATA_AUDIT)
CREATE TABLE coding_audits (
    id                      BIGSERIAL PRIMARY KEY,
    tahun                   SMALLINT NOT NULL,
    bulan                   SMALLINT NOT NULL CHECK (bulan BETWEEN 1 AND 12),
    kode_koder              VARCHAR(32) NOT NULL,
    smf_code                VARCHAR(32) NOT NULL, -- Mendukung isolasi KETUA_SMF pada D05
    sampel                  INT NOT NULL CHECK (sampel > 0),
    benar                   INT NOT NULL CHECK (benar >= 0 AND benar <= sampel),
    salah_berdampak_tarif   INT NOT NULL DEFAULT 0 CHECK (salah_berdampak_tarif >= 0 AND salah_berdampak_tarif <= (sampel - benar)),
    kesalahan_utama         VARCHAR(255),
    audited_by              BIGINT REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tahun, bulan, kode_koder, smf_code)
);
CREATE INDEX idx_coding_audits_smf_period ON coding_audits(smf_code, tahun, bulan);

-- 16. idrg_parallel_cases (REG-004 / FRM-006: Koding Paralel INA-CBG vs iDRG)
CREATE TABLE idrg_parallel_cases (
    id                  BIGSERIAL PRIMARY KEY,
    no_sep              VARCHAR(40) NOT NULL UNIQUE REFERENCES claims(no_sep),
    idrg_code           VARCHAR(32) NOT NULL,
    severity_idrg       VARCHAR(8) NOT NULL CHECK (severity_idrg IN ('0', 'I', 'II', 'III')),
    tarif_idrg_simulasi BIGINT NOT NULL CHECK (tarif_idrg_simulasi >= 0),
    penyebab_beda       CHAR(1) CHECK (penyebab_beda IS NULL OR penyebab_beda IN ('D', 'S', 'A')), -- D=Dokumentasi, S=Spesifisitas, A=Aturan Grouper
    catatan             TEXT,
    coded_by            BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Catatan: Service layer secara transaksional menyinkronkan idrg_code, severity_idrg, tarif_idrg_simulasi ke tabel claims.
```

### 2.5 Rekonsiliasi Keuangan, Temuan Audit & Produktivitas Koder

```sql
-- 17. reconciliations (REG-015 / DATA_BAYAR — Header Bulanan)
CREATE TABLE reconciliations (
    id                  BIGSERIAL PRIMARY KEY,
    tahun               SMALLINT NOT NULL,
    bulan_pelayanan     SMALLINT NOT NULL CHECK (bulan_pelayanan BETWEEN 1 AND 12),
    status              VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
                        CHECK (status IN ('DRAFT', 'VERIFIED_KEU', 'APPROVED_CMX')),

    -- Diisi oleh Casemix
    total_diajukan      BIGINT NOT NULL DEFAULT 0 CHECK (total_diajukan >= 0),
    total_disetujui_ba  BIGINT NOT NULL DEFAULT 0 CHECK (total_disetujui_ba >= 0),
    tgl_kirim           DATE,
    tgl_ba              DATE,
    penjelasan_selisih  TEXT, -- WAJIB isi jika total_diajukan <> total_disetujui_ba sebelum VERIFIED_KEU/APPROVED_CMX

    -- Diisi oleh Keuangan
    total_dibayar       BIGINT NOT NULL DEFAULT 0 CHECK (total_dibayar >= 0),
    tgl_bayar           DATE,
    tgl_jatuh_tempo     DATE, -- Dihitung otomatis: tgl_ba + setting('payment_due_days_after_ba') hari kalender

    -- Jejak persetujuan berjenjang
    verified_keu_by     BIGINT REFERENCES users(id),
    verified_keu_at     TIMESTAMPTZ,
    approved_cmx_by     BIGINT REFERENCES users(id),
    approved_cmx_at     TIMESTAMPTZ,

    created_by          BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tahun, bulan_pelayanan)
);

-- 18. reconciliation_items: Rincian per jenis rawat (RI/RJ) atau batch BA
CREATE TABLE reconciliation_items (
    id                  BIGSERIAL PRIMARY KEY,
    reconciliation_id   BIGINT NOT NULL REFERENCES reconciliations(id) ON DELETE CASCADE,
    jenis_rawat         VARCHAR(4) NOT NULL CHECK (jenis_rawat IN ('RI', 'RJ')),
    nomor_ba            VARCHAR(80),
    jumlah_berkas       INT NOT NULL DEFAULT 0 CHECK (jumlah_berkas >= 0),
    nilai_diajukan      BIGINT NOT NULL DEFAULT 0 CHECK (nilai_diajukan >= 0),
    nilai_disetujui_ba  BIGINT NOT NULL DEFAULT 0 CHECK (nilai_disetujui_ba >= 0),
    nilai_dibayar       BIGINT NOT NULL DEFAULT 0 CHECK (nilai_dibayar >= 0),
    penjelasan_selisih  TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_recon_items_header ON reconciliation_items(reconciliation_id);
-- INVARIAN ATOMIK HEADER-ITEM: Kolom agregat header reconciliations (total_diajukan, total_disetujui_ba,
-- total_dibayar) WAJIB selalu dihitung ulang dan disinkronkan secara otomatis dari SUM(reconciliation_items)
-- dalam satu transaksi database atomik pada setiap mutasi item (CREATE/UPDATE/DELETE). Dilarang menyimpan
-- nominal header yang menyimpang dari penjumlahan item rinciannya.

-- 19. audit_findings (DATA_TEMUAN / D13 — Ringkasan Temuan Audit & Sinyal Potensi Kecurangan, Zero PII)
CREATE TABLE audit_findings (
    id              BIGSERIAL PRIMARY KEY,
    kode_temuan     VARCHAR(40) NOT NULL UNIQUE,
    tanggal         DATE NOT NULL,
    sumber          VARCHAR(48) NOT NULL, -- AUDIT_INTERNAL, SPI, BPKP, BPJS, TIM_PK_JKN
    temuan          TEXT NOT NULL,        -- DILARANG memuat identitas pasien/pelapor
    kategori        VARCHAR(32) NOT NULL CHECK (kategori IN ('KODING', 'ADMINISTRASI', 'DOKUMENTASI', 'SINYAL_FRAUD', 'KEUANGAN')),
    nilai_dampak    BIGINT NOT NULL DEFAULT 0 CHECK (nilai_dampak >= 0),
    pic             VARCHAR(100) NOT NULL,
    tenggat         DATE NOT NULL,
    status          VARCHAR(24) NOT NULL DEFAULT 'TERBUKA'
                    CHECK (status IN ('TERBUKA', 'PROSES', 'SELESAI', 'ESKALASI')),
    tgl_selesai     DATE,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_findings_status_due ON audit_findings(status, tenggat);

-- 20. coder_workload (DATA_KODER / D14 — Produktivitas & Beban Kerja Koder)
CREATE TABLE coder_workload (
    id              BIGSERIAL PRIMARY KEY,
    tahun           SMALLINT NOT NULL,
    bulan           SMALLINT NOT NULL CHECK (bulan BETWEEN 1 AND 12),
    kode_koder      VARCHAR(32) NOT NULL,
    jenjang         VARCHAR(32) NOT NULL, -- JUNIOR, MADYA, SENIOR, KOORDINATOR
    hari_kerja      SMALLINT NOT NULL CHECK (hari_kerja > 0 AND hari_kerja <= 31),
    berkas_ri       INT NOT NULL DEFAULT 0 CHECK (berkas_ri >= 0),
    berkas_rj       INT NOT NULL DEFAULT 0 CHECK (berkas_rj >= 0),
    pending_dijawab INT NOT NULL DEFAULT 0 CHECK (pending_dijawab >= 0),
    jam_lembur      NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (jam_lembur >= 0),
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tahun, bulan, kode_koder)
);
```

---

## 3. Seed Default `system_settings` (Parameter Terkunci)

| `key` | `value` | `value_type` | `category` | Keterangan |
| :--- | :--- | :--- | :--- | :--- |
| `target_pending_ratio_max_pct` | `5.0` | `NUMERIC` | `TARGET` | Target rasio pending maksimal ≤ 5% |
| `target_coding_accuracy_min_pct` | `95.0` | `NUMERIC` | `TARGET` | Target akurasi koding ≥ 95% (`D05`) |
| `target_resume_24h_min_pct` | `90.0` | `NUMERIC` | `TARGET` | Target resume medis RI ≤ 24 jam ≥ 90% (`D12`) |
| `sla_pending_admin_koding_bdays` | `3` | `INT` | `SLA` | Tenggat internal pending Admin/Koding (**3 hari kerja**) |
| `sla_pending_medis_bdays` | `5` | `INT` | `SLA` | Tenggat internal pending Medis (**5 hari kerja**, selaras telaah DPJP) |
| `sla_dpjp_telaah_pending_bdays` | `2` | `INT` | `SLA` | Sub-SLA telaah medis DPJP `FRM-016` (**2 hari kerja** pertama dari 5 hari kerja) |
| `sla_dpjp_query_hours` | `48` | `INT` | `SLA` | Batas respons *query* DPJP (**48 jam**) (`D08`) |
| `payment_due_days_after_ba` | `15` | `INT` | `SLA` | Jangka waktu pembayaran pasca BA (**15 hari kalender**, sesuai PKS BPJS) |
| `claim_expiry_days` | `180` | `INT` | `D04_AGING` | Batas kedaluwarsa klaim belum terkirim (**180 hari kalender**) |
| `d04_green_max_days` | `30` | `INT` | `D04_AGING` | Hijau: `0–30` hari kalender |
| `d04_yellow_max_days` | `60` | `INT` | `D04_AGING` | Kuning: `31–60` hari kalender |
| `d04_orange_max_days` | `120` | `INT` | `D04_AGING` | Oranye: `61–120` hari kalender |
| `d04_red_max_days` | `180` | `INT` | `D04_AGING` | Merah: `121–180` hari kalender; Kedaluwarsa: `> 180` hari kalender |
| `long_los_threshold_days` | `10` | `INT` | `TARGET` | Ambang LOS panjang rawat inap (`D11`) |
| `early_warning_days` | `14` | `INT` | `SLA` | Hari peringatan dini temuan mendekati tenggat (*watchlist*) |
| `enable_idrg` | `false` | `BOOL` | `FEATURE_FLAG` | Override runtime (sinkron dengan env `ENABLE_IDRG`) |

---

## 4. Rancangan Materialized Views (`REFRESH MATERIALIZED VIEW CONCURRENTLY`)

**Invarian Wajib Materialized Views PostgreSQL:**
1. **Kolom Polos Non-Null untuk `UNIQUE INDEX`:** Syarat `REFRESH MATERIALIZED VIEW CONCURRENTLY` di PostgreSQL adalah `UNIQUE INDEX` hanya merujuk pada **nama kolom polos** (tanpa ekspresi `EXTRACT(...)` atau `COALESCE(...)` di dalam DDL `CREATE UNIQUE INDEX`). Oleh karena itu, seluruh transformasi (`tahun`, `bulan`, `severity_inacbg_key`, `severity_idrg_key`, `kelompok_kasus_key`) **wajib diproyeksikan sebagai kolom polos non-null di dalam definisi `SELECT` Materialized View**.
2. **Nol `CURRENT_DATE` / `NOW()` di dalam MV:** Seluruh metrik yang bergantung pada waktu saat ini (umur klaim `D04`, `pending_lewat_tenggat` `D03`, `query_terbuka_lewat_48j` `D08`) **DILARANG** dibekukan di dalam MV dan wajib dihitung secara dinamis terhadap tanggal/waktu aktual saat query API (menggunakan partial index `idx_claims_unsubmitted_aging`, `idx_pendings_open`, `idx_dpjp_queries_open`).
3. **Sinkronisasi Parameter `system_settings`:** Pembaruan parameter ambang melalui `PUT /api/v1/settings` (mis. `long_los_threshold_days`, `sla_dpjp_query_hours`) secara otomatis memicu `REFRESH MATERIALIZED VIEW CONCURRENTLY` pada MV yang bergantung pada parameter tersebut.

| Nama MV | Dashboard | Kolom Polos `UNIQUE INDEX` (Diproyeksikan Non-Null di `SELECT`) | Metrik Agregat Utama |
| :--- | :--- | :--- | :--- |
| `mv_d01_d02_claim_monthly` | `D01`, `D02` | `(tahun_pulang, bulan_pulang, jenis_rawat, smf_code, status_klaim)` | `total_sep`, `sum_tarif_inacbg`, `sum_nilai_disetujui`, `sum_biaya_riil` |
| `mv_d03_pending_summary` | `D03` | `(tahun_umpan_balik, bulan_umpan_balik, smf_code, kategori, unit_asal, penyebab, hasil)` *(via `JOIN claims` untuk `smf_code`)* | `jumlah_pending`, `sum_nilai_klaim`, `jumlah_terbuka` *(overdue dihitung dinamis dari `claim_pendings`)* |
| `mv_d04_claim_aging` | `D04` | `(smf_code, jenis_rawat, tgl_pulang)` *(filter `tgl_kirim_klaim IS NULL`)* | `jumlah_berkas`, `sum_tarif_inacbg`, `sum_biaya_riil` *(bucket warna dihitung dinamis terhadap `CURRENT_DATE` & `system_settings`)* |
| `mv_d05_coding_accuracy` | `D05`, `D01` | `(tahun, bulan, kode_koder, smf_code)` | `sampel`, `benar`, `salah_berdampak_tarif` |
| `mv_d06_d07_idrg_severity` | `D06`, `D07` | `(tahun_pulang, bulan_pulang, smf_code, jenis_rawat, severity_inacbg_key, severity_idrg_key)` *(diproyeksikan `COALESCE(...,'NONE')` di `SELECT`)* | `jumlah_sep`, `jumlah_idrg_terisi`, `sum_tarif_inacbg`, `sum_tarif_inacbg_paralel` (`FILTER WHERE tarif_idrg_simulasi IS NOT NULL`), `sum_tarif_idrg`, `jumlah_severity_drop` |
| `mv_d08_dpjp_query_summary` | `D08`, `D12` | `(tahun_query, bulan_query, smf_code, kode_dpjp)` | `total_query`, `terjawab`, `tepat_waktu_sla`, `sum_durasi_jam`, `kode_berubah_count` *(query terbuka lewat 48 jam dihitung dinamis dari `dpjp_queries`)* |
| `mv_d09_d11_cost_los_readmisi` | `D09`, `D11`, `D12` | `(tahun_pulang, bulan_pulang, smf_code, jenis_rawat, kelompok_kasus_key)` *(diproyeksikan `COALESCE(kelompok_kasus,'LAINNYA')` di `SELECT`)* | `total_sep`, `sum_tarif_inacbg`, `sum_biaya_riil`, `sum_cost_gap`, `sum_los_hari`, `count_los_panjang`, `count_readmisi_30d`, `count_resume_24h`, `count_resume_eligible` |
| `mv_d14_coder_productivity` | `D14` | `(tahun, bulan, kode_koder, jenjang)` | `hari_kerja`, `berkas_ri`, `berkas_rj`, `pending_dijawab`, `jam_lembur` |

> **Catatan `D10` & `D13`:** Volume baris `reconciliations` (~12 baris/tahun) dan `audit_findings` (< 500 baris/tahun) sangat kecil sehingga di-query langsung secara *real-time* dari tabel inti tanpa perlu Materialized View, menjamin perubahan status `DRAFT -> VERIFIED_KEU -> APPROVED_CMX` langsung terlihat tanpa jeda refresh.
