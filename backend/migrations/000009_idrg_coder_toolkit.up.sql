-- ==============================================================================
-- Migration 000009: iDRG Coder Operational Toolkit Foundation
-- Modules:
--   - Modul A: coding_self_audits (8-Point Pre-Submit Self-Audit, Zero-PII)
--   - Modul B: claim_pendings prevention & root-cause extensions
--   - Modul C: dpjp_queries structured A/B/C format & neutral ethics extensions
--   - Modul D: ri_document_checklists (RI Pre-Coding Completeness Gate, Zero-PII)
--   - Modul E: system_settings seed for iDRG Quick Reference metadata
-- Engine: PostgreSQL 16+ | Zero PII | 100% Additive & Backward-Compatible
-- ==============================================================================

BEGIN;

-- ------------------------------------------------------------------------------
-- 1. Additive Extensions on claim_pendings (Modul B — Tracker Pending & Pencegahan)
-- ------------------------------------------------------------------------------
ALTER TABLE claim_pendings
    ADD COLUMN IF NOT EXISTS jenis_pending VARCHAR(32)
        CHECK (jenis_pending IS NULL OR jenis_pending IN (
            'KEKURANGAN_DOKUMEN', 'DIAGNOSIS', 'PROSEDUR', 'ADMINISTRASI', 'BEDA_TAFSIR'
        )),
    ADD COLUMN IF NOT EXISTS sumber_penyebab VARCHAR(16)
        CHECK (sumber_penyebab IS NULL OR sumber_penyebab IN ('INTERNAL', 'EKSTERNAL')),
    ADD COLUMN IF NOT EXISTS titik_pencegahan VARCHAR(32)
        CHECK (titik_pencegahan IS NULL OR titik_pencegahan IN (
            'CEK_KELENGKAPAN_BERKAS', 'PEMILIHAN_DIAGNOSIS', 'QUERY_DPJP',
            'KESEPAKATAN_TIM', 'INPUT_SISTEM', 'LAINNYA'
        )),
    ADD COLUMN IF NOT EXISTS pelajaran_untuk_tim TEXT,
    ADD COLUMN IF NOT EXISTS lama_penyelesaian_hari INT GENERATED ALWAYS AS (
        CASE WHEN tgl_selesai IS NOT NULL
             THEN (tgl_selesai - tgl_umpan_balik)
             ELSE NULL END
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_pendings_prevention
    ON claim_pendings(titik_pencegahan, sumber_penyebab)
    WHERE titik_pencegahan IS NOT NULL;

-- ------------------------------------------------------------------------------
-- 2. Additive Extensions on dpjp_queries (Modul C — Format Query A/B/C & Etika Netral)
-- ------------------------------------------------------------------------------
ALTER TABLE dpjp_queries
    ADD COLUMN IF NOT EXISTS format_query VARCHAR(40)
        CHECK (format_query IS NULL OR format_query IN (
            'FORMAT_A_TIDAK_SPESIFIK', 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS', 'FORMAT_C_BERTENTANGAN'
        )),
    ADD COLUMN IF NOT EXISTS fakta_klinis TEXT,
    ADD COLUMN IF NOT EXISTS opsi_jawaban JSONB,
    ADD COLUMN IF NOT EXISTS jawaban_dpjp TEXT,
    ADD COLUMN IF NOT EXISTS etika_netral_confirmed BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_dpjp_queries_format
    ON dpjp_queries(format_query)
    WHERE format_query IS NOT NULL;

-- ------------------------------------------------------------------------------
-- 3. New Table: coding_self_audits (Modul A — Kit Self-Audit 8 Butir Pre-Submit)
-- Zero-PII: keyed strictly by no_sep referencing claims(no_sep)
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS coding_self_audits (
    id                      BIGSERIAL PRIMARY KEY,
    no_sep                  VARCHAR(40) NOT NULL UNIQUE REFERENCES claims(no_sep) ON UPDATE CASCADE,
    tgl_audit               DATE NOT NULL,
    tahun                   SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_audit)::SMALLINT) STORED,
    bulan                   SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_audit)::SMALLINT) STORED,
    smf_code                VARCHAR(32) NOT NULL,
    kode_koder              VARCHAR(32) NOT NULL,

    -- 8-point pre-submit self-audit checklist (YA | TIDAK | NA)
    cek_du_konsisten        VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_du_konsisten IN ('YA', 'TIDAK', 'NA')),
    cek_ds_berbukti         VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_ds_berbukti IN ('YA', 'TIDAK', 'NA')),
    cek_ds_tidak_terlewat   VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_ds_tidak_terlewat IN ('YA', 'TIDAK', 'NA')),
    cek_spesifik_query      VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_spesifik_query IN ('YA', 'TIDAK', 'NA')),
    cek_kamus_im_benar      VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_kamus_im_benar IN ('YA', 'TIDAK', 'NA')),
    cek_prosedur_sesuai     VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_prosedur_sesuai IN ('YA', 'TIDAK', 'NA')),
    cek_berkas_lengkap      VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_berkas_lengkap IN ('YA', 'TIDAK', 'NA')),
    cek_grouper_wajar       VARCHAR(8) NOT NULL DEFAULT 'YA' CHECK (cek_grouper_wajar IN ('YA', 'TIDAK', 'NA')),

    jumlah_temuan           SMALLINT GENERATED ALWAYS AS ((
        (CASE WHEN cek_du_konsisten      = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_ds_berbukti       = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_ds_tidak_terlewat = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_spesifik_query    = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_kamus_im_benar    = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_prosedur_sesuai   = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_berkas_lengkap    = 'TIDAK' THEN 1 ELSE 0 END) +
        (CASE WHEN cek_grouper_wajar     = 'TIDAK' THEN 1 ELSE 0 END)
    )::SMALLINT) STORED,

    catatan_pembelajaran    TEXT,
    status_pre_submit       VARCHAR(16) NOT NULL DEFAULT 'SIAP_KIRIM'
                            CHECK (status_pre_submit IN ('SIAP_KIRIM', 'PERLU_REVISI', 'SELESAI_REVISI')),
    audited_by              BIGINT REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_coding_self_audits_period_smf
    ON coding_self_audits(tahun, bulan, smf_code);
CREATE INDEX IF NOT EXISTS idx_coding_self_audits_koder_period
    ON coding_self_audits(kode_koder, tahun, bulan);

-- ------------------------------------------------------------------------------
-- 4. New Table: ri_document_checklists (Modul D — Kelengkapan Berkas RI Pre-Koding)
-- Zero-PII: keyed strictly by no_sep referencing claims(no_sep)
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS ri_document_checklists (
    id                      BIGSERIAL PRIMARY KEY,
    no_sep                  VARCHAR(40) NOT NULL UNIQUE REFERENCES claims(no_sep) ON UPDATE CASCADE,
    smf_code                VARCHAR(32) NOT NULL,
    tgl_periksa             DATE NOT NULL,
    tahun                   SMALLINT GENERATED ALWAYS AS (EXTRACT(YEAR FROM tgl_periksa)::SMALLINT) STORED,
    bulan                   SMALLINT GENERATED ALWAYS AS (EXTRACT(MONTH FROM tgl_periksa)::SMALLINT) STORED,
    bagian_a_items          JSONB NOT NULL,
    kategori_khusus         TEXT[] NOT NULL DEFAULT '{}',
    bagian_b_items          JSONB NOT NULL DEFAULT '{}'::jsonb,
    jumlah_kurang           SMALLINT NOT NULL DEFAULT 0 CHECK (jumlah_kurang >= 0),
    status_berkas           VARCHAR(16) NOT NULL CHECK (status_berkas IN ('LENGKAP', 'KURANG')),
    unit_tujuan_kembali     VARCHAR(80),
    tgl_dikembalikan        DATE,
    tgl_kembali_lengkap     DATE,
    lama_kembali_hari       SMALLINT GENERATED ALWAYS AS (
        CASE WHEN tgl_dikembalikan IS NOT NULL AND tgl_kembali_lengkap IS NOT NULL
             THEN (tgl_kembali_lengkap - tgl_dikembalikan)::SMALLINT
             ELSE NULL END
    ) STORED,
    catatan                 TEXT,
    checked_by              BIGINT REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_ri_return_after_send
        CHECK (tgl_kembali_lengkap IS NULL OR tgl_dikembalikan IS NULL OR tgl_kembali_lengkap >= tgl_dikembalikan)
);

CREATE INDEX IF NOT EXISTS idx_ri_checklists_period_smf
    ON ri_document_checklists(tahun, bulan, smf_code);
CREATE INDEX IF NOT EXISTS idx_ri_checklists_kurang_open
    ON ri_document_checklists(status_berkas, tgl_dikembalikan)
    WHERE status_berkas = 'KURANG';

-- ------------------------------------------------------------------------------
-- 5. Seed Reference Master Lists (Modul B — Pending Toolkit)
-- ------------------------------------------------------------------------------
INSERT INTO master_lists (list_type, code, label, sort_order) VALUES
    -- Jenis Pending (Bonus 2)
    ('JENIS_PENDING', 'KEKURANGAN_DOKUMEN', 'Kekurangan Dokumen / Berkas', 10),
    ('JENIS_PENDING', 'DIAGNOSIS',          'Ketidaksesuaian Diagnosis (DU/DS)', 20),
    ('JENIS_PENDING', 'PROSEDUR',           'Ketidaksesuaian Prosedur / Tindakan', 30),
    ('JENIS_PENDING', 'ADMINISTRASI',       'Administrasi / SEP / Eligibilitas', 40),
    ('JENIS_PENDING', 'BEDA_TAFSIR',        'Beda Tafsir Klinis / Aturan Koding', 50),
    -- Sumber Penyebab
    ('SUMBER_PENYEBAB', 'INTERNAL',         'Internal Rumah Sakit', 10),
    ('SUMBER_PENYEBAB', 'EKSTERNAL',        'Eksternal (BPJS / Regulasi / Pasien)', 20),
    -- Titik Pencegahan Hulu (6 Titik)
    ('TITIK_PENCEGAHAN', 'CEK_KELENGKAPAN_BERKAS', 'Cek Kelengkapan Berkas Pre-Koding', 10),
    ('TITIK_PENCEGAHAN', 'PEMILIHAN_DIAGNOSIS',    'Pemilihan Diagnosis Utama & Sekunder', 20),
    ('TITIK_PENCEGAHAN', 'QUERY_DPJP',             'Klarifikasi / Query DPJP Netral', 30),
    ('TITIK_PENCEGAHAN', 'KESEPAKATAN_TIM',        'Kesepakatan Tim Casemix & Komite Medik', 40),
    ('TITIK_PENCEGAHAN', 'INPUT_SISTEM',           'Ketelitian Input Sistem / E-Klaim', 50),
    ('TITIK_PENCEGAHAN', 'LAINNYA',                'Titik Pencegahan Lainnya', 60)
ON CONFLICT (list_type, code) DO NOTHING;

-- ------------------------------------------------------------------------------
-- 6. Seed System Settings (Modul E — Referensi Cepat INA-CBG vs iDRG)
-- ------------------------------------------------------------------------------
INSERT INTO system_settings (key, value, value_type, category, description) VALUES
    ('idrg_guideline_version',    'Pedoman Koding iDRG RS v1.0 (Adaptasi Kemenkes)', 'STRING', 'IDRG_REF', 'Versi pedoman koding iDRG RS yang berlaku saat ini (Modul E)'),
    ('idrg_guideline_updated_at', '2026-01-01',                                       'STRING', 'IDRG_REF', 'Tanggal pembaruan terakhir pedoman koding iDRG RS'),
    ('idrg_guideline_notes',      'Gunakan Kamus IM & kesepakatan komite medik RS sebagai acuan harian.', 'STRING', 'IDRG_REF', 'Catatan singkat kebijakan koding iDRG internal RS')
ON CONFLICT (key) DO NOTHING;

COMMIT;
