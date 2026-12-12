-- ==============================================================================
-- Migration 000005: Fix P0 Data Accuracy Materialized Views & Canonical SMF List
-- Scope:
--   P0-1: mv_d04_claim_aging filters tgl_kirim_klaim IS NULL AND status_klaim = 'BELUM_KIRIM'
--   P0-2: mv_d01_d02_claim_monthly & mv_d09_d11_cost_los_readmisi fallback
--         tarif_inacbg -> nilai_disetujui when tarif_inacbg = 0
--   P0-3: Upsert all 23 canonical RSAS SMF codes into master_lists(list_type='SMF')
-- Invariants preserved:
--   - Plain-column non-null UNIQUE INDEXes for REFRESH MATERIALIZED VIEW CONCURRENTLY
--   - Zero CURRENT_DATE / NOW() inside Materialized Views
--   - All monetary aggregations strictly BIGINT (whole IDR)
-- ==============================================================================

BEGIN;

-- 1. Recreate mv_d01_d02_claim_monthly (P0-2 tariff fallback)
DROP MATERIALIZED VIEW IF EXISTS mv_d01_d02_claim_monthly;

CREATE MATERIALIZED VIEW mv_d01_d02_claim_monthly AS
SELECT
    c.tahun_pulang,
    c.bulan_pulang,
    c.jenis_rawat,
    c.smf_code,
    c.status_klaim,
    COUNT(*)::BIGINT                                                                AS total_sep,
    COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0)), 0)::BIGINT AS sum_tarif_inacbg,
    COALESCE(SUM(c.nilai_disetujui), 0)::BIGINT                                     AS sum_nilai_disetujui,
    COALESCE(SUM(c.biaya_riil_rs), 0)::BIGINT                                       AS sum_biaya_riil
FROM claims c
GROUP BY
    c.tahun_pulang,
    c.bulan_pulang,
    c.jenis_rawat,
    c.smf_code,
    c.status_klaim;

CREATE UNIQUE INDEX uq_mv_d01_d02_claim_monthly
    ON mv_d01_d02_claim_monthly (tahun_pulang, bulan_pulang, jenis_rawat, smf_code, status_klaim);

-- 2. Recreate mv_d04_claim_aging (P0-1 strict BELUM_KIRIM filter)
DROP MATERIALIZED VIEW IF EXISTS mv_d04_claim_aging;

CREATE MATERIALIZED VIEW mv_d04_claim_aging AS
SELECT
    c.smf_code,
    c.jenis_rawat,
    c.tgl_pulang,
    COUNT(*)::BIGINT                            AS jumlah_berkas,
    COALESCE(SUM(c.tarif_inacbg), 0)::BIGINT    AS sum_tarif_inacbg,
    COALESCE(SUM(c.biaya_riil_rs), 0)::BIGINT   AS sum_biaya_riil
FROM claims c
WHERE c.tgl_kirim_klaim IS NULL
  AND c.status_klaim = 'BELUM_KIRIM'
GROUP BY
    c.smf_code,
    c.jenis_rawat,
    c.tgl_pulang;

CREATE UNIQUE INDEX uq_mv_d04_claim_aging
    ON mv_d04_claim_aging (smf_code, jenis_rawat, tgl_pulang);

-- 3. Recreate mv_d09_d11_cost_los_readmisi (P0-2 tariff & cost gap fallback)
DROP MATERIALIZED VIEW IF EXISTS mv_d09_d11_cost_los_readmisi;

CREATE MATERIALIZED VIEW mv_d09_d11_cost_los_readmisi AS
WITH los_cfg AS (
    SELECT COALESCE(
        (SELECT value::INT FROM system_settings WHERE key = 'long_los_threshold_days'),
        10
    ) AS long_los_days
)
SELECT
    c.tahun_pulang,
    c.bulan_pulang,
    c.smf_code,
    c.jenis_rawat,
    COALESCE(c.kelompok_kasus, 'LAINNYA') AS kelompok_kasus_key,
    COUNT(*)::BIGINT                                                                                    AS total_sep,
    COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0)), 0)::BIGINT                 AS sum_tarif_inacbg,
    COALESCE(SUM(c.biaya_riil_rs), 0)::BIGINT                                                           AS sum_biaya_riil,
    COALESCE(SUM(COALESCE(NULLIF(c.tarif_inacbg, 0), c.nilai_disetujui, 0) - c.biaya_riil_rs), 0)::BIGINT AS sum_cost_gap,
    COALESCE(SUM(c.los_hari), 0)::BIGINT                                                                AS sum_los_hari,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.los_hari > cfg.long_los_days)::BIGINT             AS count_los_panjang,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_readmisi_30_hari IS TRUE)::BIGINT              AS count_readmisi_30d,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_resume_24_jam IS TRUE)::BIGINT                 AS count_resume_24h,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_resume_24_jam IS NOT NULL)::BIGINT             AS count_resume_eligible
FROM claims c
CROSS JOIN los_cfg cfg
GROUP BY
    c.tahun_pulang,
    c.bulan_pulang,
    c.smf_code,
    c.jenis_rawat,
    COALESCE(c.kelompok_kasus, 'LAINNYA');

CREATE UNIQUE INDEX uq_mv_d09_d11_cost_los_readmisi
    ON mv_d09_d11_cost_los_readmisi (tahun_pulang, bulan_pulang, smf_code, jenis_rawat, kelompok_kasus_key);

-- 4. Upsert all 23 canonical RSAS SMF codes into master_lists (P0-3)
INSERT INTO master_lists (list_type, code, label, sort_order, is_active) VALUES
    ('SMF', 'PENYAKIT_DALAM',      'SMF Penyakit Dalam',               10,  TRUE),
    ('SMF', 'BEDAH',               'SMF Bedah',                        20,  TRUE),
    ('SMF', 'OBGYN',               'SMF Obstetri & Ginekologi',        30,  TRUE),
    ('SMF', 'ANAK',                'SMF Ilmu Kesehatan Anak',          40,  TRUE),
    ('SMF', 'SARAF',               'SMF Neurologi / Saraf',            50,  TRUE),
    ('SMF', 'JANTUNG',             'SMF Jantung & Pembuluh Darah',     60,  TRUE),
    ('SMF', 'PARU',                'SMF Pulmonologi / Paru',           70,  TRUE),
    ('SMF', 'MATA',                'SMF Mata',                         80,  TRUE),
    ('SMF', 'THT',                 'SMF THT-KL',                       90,  TRUE),
    ('SMF', 'ORTHOPEDI',           'SMF Orthopedi & Traumatologi',     100, TRUE),
    ('SMF', 'BEDAH_ONKOLOGI',      'SMF Bedah Onkologi',               110, TRUE),
    ('SMF', 'BEDAH_SARAF',         'SMF Bedah Saraf',                  120, TRUE),
    ('SMF', 'BEDAH_VASKULER',      'SMF Bedah Vaskuler',               130, TRUE),
    ('SMF', 'BTKV',                'SMF Bedah Thoraks Kardiovaskular', 140, TRUE),
    ('SMF', 'GIGI_BEDAH_MULUT',    'SMF Gigi & Bedah Mulut',           150, TRUE),
    ('SMF', 'HEMODIALISA',         'Unit Hemodialisa',                 160, TRUE),
    ('SMF', 'IGD',                 'Instalasi Gawat Darurat',          170, TRUE),
    ('SMF', 'JIWA',                'SMF Kesehatan Jiwa / Psikiatri',   180, TRUE),
    ('SMF', 'KULIT_KELAMIN',       'SMF Kulit & Kelamin',              190, TRUE),
    ('SMF', 'ONKOLOGI_GINEKOLOGI', 'SMF Onkologi Ginekologi',          200, TRUE),
    ('SMF', 'REHAB_MEDIK',         'SMF Rehabilitasi Medik',           210, TRUE),
    ('SMF', 'UROLOGI',             'SMF Urologi',                      220, TRUE),
    ('SMF', 'UMUM',                'SMF Umum / Lainnya',               230, TRUE)
ON CONFLICT (list_type, code) DO UPDATE
    SET label      = EXCLUDED.label,
        sort_order = EXCLUDED.sort_order,
        is_active  = TRUE;

COMMIT;
