-- ==============================================================================
-- Migration 000001: Initial Schema (20 Core & Operational Tables)
-- Engine: PostgreSQL 16+ | Zero PII | All monetary columns BIGINT (whole IDR)
-- ==============================================================================

BEGIN;

-- ------------------------------------------------------------------------------
-- 1. Governance, Configuration & Authentication (Tables 1-8)
-- ------------------------------------------------------------------------------

-- 1. roles: 7 standard RSAS roles
CREATE TABLE roles (
    code        VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

-- 2. users: Personal account per user (FRM-024 / REG-024)
CREATE TABLE users (
    id                      BIGSERIAL PRIMARY KEY,
    username                VARCHAR(64) NOT NULL UNIQUE,
    full_name               VARCHAR(150) NOT NULL,
    employee_code           VARCHAR(50),
    password_hash           TEXT NOT NULL,
    role_code               VARCHAR(32) NOT NULL REFERENCES roles(code),
    smf_code                VARCHAR(32),
    kode_koder              VARCHAR(32),
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    frm024_ref              VARCHAR(64),
    last_login_at           TIMESTAMPTZ,
    last_access_review_at   TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_ketua_smf_requires_smf CHECK (role_code <> 'KETUA_SMF' OR smf_code IS NOT NULL)
);
CREATE INDEX idx_users_role_active ON users(role_code, is_active);

-- 3. user_refresh_tokens: Rotating refresh token (SHA-256 hash)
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

-- 4. system_settings: Configurable SETTING parameters (D04 aging, SLA, feature flags)
CREATE TABLE system_settings (
    key          VARCHAR(80) PRIMARY KEY,
    value        TEXT NOT NULL,
    value_type   VARCHAR(16) NOT NULL CHECK (value_type IN ('INT', 'NUMERIC', 'BOOL', 'STRING', 'JSON')),
    category     VARCHAR(32) NOT NULL,
    description  TEXT NOT NULL,
    updated_by   BIGINT REFERENCES users(id),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. master_lists: Reference LIST (SMF, Pending Category, Unit Asal, Causes, Coder Levels)
CREATE TABLE master_lists (
    id          BIGSERIAL PRIMARY KEY,
    list_type   VARCHAR(40) NOT NULL,
    code        VARCHAR(50) NOT NULL,
    label       VARCHAR(150) NOT NULL,
    sort_order  SMALLINT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (list_type, code)
);
CREATE INDEX idx_master_lists_type_active ON master_lists(list_type, is_active);

-- 6. public_holidays: National holidays & collective leave for business day calculation
CREATE TABLE public_holidays (
    holiday_date DATE PRIMARY KEY,
    description  VARCHAR(150) NOT NULL,
    is_national  BOOLEAN NOT NULL DEFAULT TRUE,
    created_by   BIGINT REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. audit_logs: Immutable audit trail for mutations & sensitive actions (Zero PII)
CREATE TABLE audit_logs (
    id           BIGSERIAL PRIMARY KEY,
    occurred_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor_id     BIGINT REFERENCES users(id),
    actor_role   VARCHAR(32),
    action       VARCHAR(64) NOT NULL,
    entity_type  VARCHAR(64) NOT NULL,
    entity_id    VARCHAR(100) NOT NULL,
    before_state JSONB,
    after_state  JSONB,
    reason       TEXT,
    ip_address   INET
);
CREATE INDEX idx_audit_logs_entity ON audit_logs(entity_type, entity_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, occurred_at DESC);

-- 8. watchlist_rules: Early warning thresholds (Ringkasan Tab)
CREATE TABLE watchlist_rules (
    code          VARCHAR(48) PRIMARY KEY,
    name          VARCHAR(120) NOT NULL,
    severity      VARCHAR(16) NOT NULL CHECK (severity IN ('CRITICAL', 'WARNING', 'INFO')),
    threshold_val INT NOT NULL,
    unit          VARCHAR(16) NOT NULL CHECK (unit IN ('CALENDAR_DAYS', 'BUSINESS_DAYS', 'HOURS', 'PERCENT')),
    is_enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- 2. Three-Worker Sync State & Logs (Tables 9-10)
-- ------------------------------------------------------------------------------

-- 9. sync_checkpoints: Incremental watermark per independent worker
CREATE TABLE sync_checkpoints (
    worker_name         VARCHAR(32) PRIMARY KEY
                        CHECK (worker_name IN ('WORKER_A_SIMRS', 'WORKER_B_EKLAIM', 'WORKER_C_VKLAIM')),
    last_watermark_ts   TIMESTAMPTZ,
    last_watermark_date DATE,
    last_cursor         TEXT,
    last_status         VARCHAR(16) NOT NULL DEFAULT 'IDLE'
                        CHECK (last_status IN ('IDLE', 'RUNNING', 'SUCCESS', 'PARTIAL', 'FAILED')),
    consecutive_fails   INT NOT NULL DEFAULT 0,
    circuit_open_until  TIMESTAMPTZ,
    last_run_at         TIMESTAMPTZ,
    last_success_at     TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. sync_logs: Sync execution history (Zero raw PII payloads)
CREATE TABLE sync_logs (
    id               BIGSERIAL PRIMARY KEY,
    worker_name      VARCHAR(32) NOT NULL REFERENCES sync_checkpoints(worker_name),
    started_at       TIMESTAMPTZ NOT NULL,
    finished_at      TIMESTAMPTZ,
    status           VARCHAR(16) NOT NULL CHECK (status IN ('RUNNING', 'SUCCESS', 'PARTIAL', 'FAILED')),
    records_fetched  INT NOT NULL DEFAULT 0,
    records_upserted INT NOT NULL DEFAULT 0,
    records_failed   INT NOT NULL DEFAULT 0,
    error_summary    TEXT,
    duration_ms      INT
);
CREATE INDEX idx_sync_logs_worker_started ON sync_logs(worker_name, started_at DESC);

-- ------------------------------------------------------------------------------
-- 3. Core Claims Table (Table 11)
-- ------------------------------------------------------------------------------

-- 11. claims: 1 row = 1 SEP (Zero PII, all monetary values BIGINT whole IDR)
CREATE TABLE claims (
    id                          BIGSERIAL PRIMARY KEY,
    no_sep                      VARCHAR(40) NOT NULL UNIQUE,

    -- Domain Worker A (SIMRS Read-Only Khanza)
    tgl_pulang                  DATE NOT NULL,
    tahun_pulang                SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_pulang)::SMALLINT) STORED,
    bulan_pulang                SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_pulang)::SMALLINT) STORED,
    jenis_rawat                 VARCHAR(4) NOT NULL CHECK (jenis_rawat IN ('RI', 'RJ')),
    smf_code                    VARCHAR(32) NOT NULL,
    kelas_rawat                 VARCHAR(16) NOT NULL,
    kode_dpjp                   VARCHAR(32) NOT NULL,
    biaya_riil_rs               BIGINT NOT NULL DEFAULT 0 CHECK (biaya_riil_rs >= 0),
    los_hari                    SMALLINT NOT NULL DEFAULT 0 CHECK (los_hari >= 0),
    is_resume_24_jam            BOOLEAN,
    resume_signed_at            TIMESTAMPTZ,
    is_readmisi_30_hari         BOOLEAN NOT NULL DEFAULT FALSE,
    hari_sejak_pulang_terakhir  SMALLINT CHECK (hari_sejak_pulang_terakhir IS NULL OR hari_sejak_pulang_terakhir >= 0),
    simrs_updated_at            TIMESTAMPTZ,

    -- Domain Worker B (E-Klaim AES-256 & Coding)
    kode_koder                  VARCHAR(32),
    kelompok_kasus              VARCHAR(120),
    ina_cbg_code                VARCHAR(32),
    severity_inacbg             VARCHAR(8) CHECK (severity_inacbg IS NULL OR severity_inacbg IN ('0', 'I', 'II', 'III')),
    tarif_inacbg                BIGINT NOT NULL DEFAULT 0 CHECK (tarif_inacbg >= 0),
    tgl_kirim_klaim             DATE,
    eklaim_synced_at            TIMESTAMPTZ,

    -- Domain iDRG (Nullable until ENABLE_IDRG=true or filled via parallel coding)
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

CREATE INDEX idx_claims_period_smf ON claims(tahun_pulang, bulan_pulang, smf_code, jenis_rawat);
CREATE INDEX idx_claims_status_period ON claims(status_klaim, tahun_pulang, bulan_pulang);
CREATE INDEX idx_claims_unsubmitted_aging ON claims(tgl_pulang, smf_code) WHERE tgl_kirim_klaim IS NULL;
CREATE INDEX idx_claims_eklaim_pending_sync ON claims(simrs_updated_at) WHERE eklaim_synced_at IS NULL OR simrs_updated_at > eklaim_synced_at;
CREATE INDEX idx_claims_kelompok_kasus ON claims(kelompok_kasus, smf_code) WHERE kelompok_kasus IS NOT NULL;

-- ------------------------------------------------------------------------------
-- 4. Operational Casemix Tables (Tables 12-16)
-- ------------------------------------------------------------------------------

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
    tenggat_internal    DATE NOT NULL,
    tenggat_telaah_dpjp DATE,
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
    no_sep              VARCHAR(40) REFERENCES claims(no_sep),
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
    smf_code                VARCHAR(32) NOT NULL,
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

-- 16. idrg_parallel_cases (REG-004 / FRM-006)
CREATE TABLE idrg_parallel_cases (
    id                  BIGSERIAL PRIMARY KEY,
    no_sep              VARCHAR(40) NOT NULL UNIQUE REFERENCES claims(no_sep),
    idrg_code           VARCHAR(32) NOT NULL,
    severity_idrg       VARCHAR(8) NOT NULL CHECK (severity_idrg IN ('0', 'I', 'II', 'III')),
    tarif_idrg_simulasi BIGINT NOT NULL CHECK (tarif_idrg_simulasi >= 0),
    penyebab_beda       CHAR(1) CHECK (penyebab_beda IS NULL OR penyebab_beda IN ('D', 'S', 'A')),
    catatan             TEXT,
    coded_by            BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- 5. Financial Reconciliation, Audit Findings & Coder Workload (Tables 17-20)
-- ------------------------------------------------------------------------------

-- 17. reconciliations (REG-015 / DATA_BAYAR — Monthly Header)
CREATE TABLE reconciliations (
    id                  BIGSERIAL PRIMARY KEY,
    tahun               SMALLINT NOT NULL,
    bulan_pelayanan     SMALLINT NOT NULL CHECK (bulan_pelayanan BETWEEN 1 AND 12),
    status              VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
                        CHECK (status IN ('DRAFT', 'VERIFIED_KEU', 'APPROVED_CMX')),

    total_diajukan      BIGINT NOT NULL DEFAULT 0 CHECK (total_diajukan >= 0),
    total_disetujui_ba  BIGINT NOT NULL DEFAULT 0 CHECK (total_disetujui_ba >= 0),
    tgl_kirim           DATE,
    tgl_ba              DATE,
    penjelasan_selisih  TEXT,

    total_dibayar       BIGINT NOT NULL DEFAULT 0 CHECK (total_dibayar >= 0),
    tgl_bayar           DATE,
    tgl_jatuh_tempo     DATE,

    verified_keu_by     BIGINT REFERENCES users(id),
    verified_keu_at     TIMESTAMPTZ,
    approved_cmx_by     BIGINT REFERENCES users(id),
    approved_cmx_at     TIMESTAMPTZ,

    created_by          BIGINT REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tahun, bulan_pelayanan)
);

-- 18. reconciliation_items: Line items per care type (RI/RJ) or BA batch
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

-- 19. audit_findings (DATA_TEMUAN / D13 — Zero PII)
CREATE TABLE audit_findings (
    id              BIGSERIAL PRIMARY KEY,
    kode_temuan     VARCHAR(40) NOT NULL UNIQUE,
    tanggal         DATE NOT NULL,
    sumber          VARCHAR(48) NOT NULL,
    temuan          TEXT NOT NULL,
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

-- 20. coder_workload (DATA_KODER / D14 — Coder Productivity & Overtime)
CREATE TABLE coder_workload (
    id              BIGSERIAL PRIMARY KEY,
    tahun           SMALLINT NOT NULL,
    bulan           SMALLINT NOT NULL CHECK (bulan BETWEEN 1 AND 12),
    kode_koder      VARCHAR(32) NOT NULL,
    jenjang         VARCHAR(32) NOT NULL,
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

COMMIT;
