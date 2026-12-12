-- ==============================================================================
-- Migration 000005 Down: Restore 000003 Materialized Views & Remove Expanded SMFs
-- ==============================================================================

BEGIN;

-- 1. Restore mv_d01_d02_claim_monthly
DROP MATERIALIZED VIEW IF EXISTS mv_d01_d02_claim_monthly;

CREATE MATERIALIZED VIEW mv_d01_d02_claim_monthly AS
SELECT
    c.tahun_pulang,
    c.bulan_pulang,
    c.jenis_rawat,
    c.smf_code,
    c.status_klaim,
    COUNT(*)::BIGINT                              AS total_sep,
    COALESCE(SUM(c.tarif_inacbg), 0)::BIGINT      AS sum_tarif_inacbg,
    COALESCE(SUM(c.nilai_disetujui), 0)::BIGINT   AS sum_nilai_disetujui,
    COALESCE(SUM(c.biaya_riil_rs), 0)::BIGINT     AS sum_biaya_riil
FROM claims c
GROUP BY
    c.tahun_pulang,
    c.bulan_pulang,
    c.jenis_rawat,
    c.smf_code,
    c.status_klaim;

CREATE UNIQUE INDEX uq_mv_d01_d02_claim_monthly
    ON mv_d01_d02_claim_monthly (tahun_pulang, bulan_pulang, jenis_rawat, smf_code, status_klaim);

-- 2. Restore mv_d04_claim_aging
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
GROUP BY
    c.smf_code,
    c.jenis_rawat,
    c.tgl_pulang;

CREATE UNIQUE INDEX uq_mv_d04_claim_aging
    ON mv_d04_claim_aging (smf_code, jenis_rawat, tgl_pulang);

-- 3. Restore mv_d09_d11_cost_los_readmisi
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
    COUNT(*)::BIGINT                                                                          AS total_sep,
    COALESCE(SUM(c.tarif_inacbg), 0)::BIGINT                                                  AS sum_tarif_inacbg,
    COALESCE(SUM(c.biaya_riil_rs), 0)::BIGINT                                                 AS sum_biaya_riil,
    COALESCE(SUM(c.tarif_inacbg - c.biaya_riil_rs), 0)::BIGINT                                AS sum_cost_gap,
    COALESCE(SUM(c.los_hari), 0)::BIGINT                                                      AS sum_los_hari,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.los_hari > cfg.long_los_days)::BIGINT   AS count_los_panjang,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_readmisi_30_hari IS TRUE)::BIGINT    AS count_readmisi_30d,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_resume_24_jam IS TRUE)::BIGINT       AS count_resume_24h,
    COUNT(*) FILTER (WHERE c.jenis_rawat = 'RI' AND c.is_resume_24_jam IS NOT NULL)::BIGINT   AS count_resume_eligible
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

-- 4. Remove newly added SMF master_lists rows
DELETE FROM master_lists
WHERE list_type = 'SMF'
  AND code IN (
      'BEDAH_ONKOLOGI',
      'BEDAH_SARAF',
      'BEDAH_VASKULER',
      'BTKV',
      'GIGI_BEDAH_MULUT',
      'HEMODIALISA',
      'IGD',
      'JIWA',
      'KULIT_KELAMIN',
      'ONKOLOGI_GINEKOLOGI',
      'REHAB_MEDIK',
      'UROLOGI',
      'UMUM'
  );

COMMIT;
