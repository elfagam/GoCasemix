-- ==============================================================================
-- Migration 000003: 8 Materialized Views + Plain-Column Non-Null UNIQUE INDEXes
-- Invariants (C1-C3):
--   1. Every UNIQUE INDEX references ONLY plain non-null projected columns
--      (no expressions/COALESCE/EXTRACT inside CREATE UNIQUE INDEX) so
--      REFRESH MATERIALIZED VIEW CONCURRENTLY always succeeds.
--   2. ZERO CURRENT_DATE / NOW() inside any MV; time-sensitive metrics (D04
--      aging buckets, overdue pendings, open queries >48h) are computed at query time.
--   3. All monetary aggregations remain BIGINT (whole IDR).
-- ==============================================================================

BEGIN;

-- 1. mv_d01_d02_claim_monthly (D01, D02)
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

-- 2. mv_d03_pending_summary (D03)
CREATE MATERIALIZED VIEW mv_d03_pending_summary AS
SELECT
    EXTRACT(YEAR FROM p.tgl_umpan_balik)::SMALLINT  AS tahun_umpan_balik,
    EXTRACT(MONTH FROM p.tgl_umpan_balik)::SMALLINT AS bulan_umpan_balik,
    c.smf_code,
    p.kategori,
    p.unit_asal,
    p.penyebab,
    p.hasil,
    COUNT(*)::BIGINT                                              AS jumlah_pending,
    COALESCE(SUM(p.nilai_klaim), 0)::BIGINT                       AS sum_nilai_klaim,
    COUNT(*) FILTER (WHERE p.tgl_selesai IS NULL)::BIGINT         AS jumlah_terbuka
FROM claim_pendings p
JOIN claims c ON c.no_sep = p.no_sep
GROUP BY
    EXTRACT(YEAR FROM p.tgl_umpan_balik)::SMALLINT,
    EXTRACT(MONTH FROM p.tgl_umpan_balik)::SMALLINT,
    c.smf_code,
    p.kategori,
    p.unit_asal,
    p.penyebab,
    p.hasil;

CREATE UNIQUE INDEX uq_mv_d03_pending_summary
    ON mv_d03_pending_summary (tahun_umpan_balik, bulan_umpan_balik, smf_code, kategori, unit_asal, penyebab, hasil);

-- 3. mv_d04_claim_aging (D04 — aging buckets computed dynamically vs CURRENT_DATE & system_settings)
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

-- 4. mv_d05_coding_accuracy (D05, D01)
CREATE MATERIALIZED VIEW mv_d05_coding_accuracy AS
SELECT
    ca.tahun,
    ca.bulan,
    ca.kode_koder,
    ca.smf_code,
    COALESCE(SUM(ca.sampel), 0)::BIGINT                 AS sampel,
    COALESCE(SUM(ca.benar), 0)::BIGINT                  AS benar,
    COALESCE(SUM(ca.salah_berdampak_tarif), 0)::BIGINT  AS salah_berdampak_tarif
FROM coding_audits ca
GROUP BY
    ca.tahun,
    ca.bulan,
    ca.kode_koder,
    ca.smf_code;

CREATE UNIQUE INDEX uq_mv_d05_coding_accuracy
    ON mv_d05_coding_accuracy (tahun, bulan, kode_koder, smf_code);

-- 5. mv_d06_d07_idrg_severity (D06, D07)
CREATE MATERIALIZED VIEW mv_d06_d07_idrg_severity AS
SELECT
    c.tahun_pulang,
    c.bulan_pulang,
    c.smf_code,
    c.jenis_rawat,
    COALESCE(c.severity_inacbg, 'NONE') AS severity_inacbg_key,
    COALESCE(c.severity_idrg, 'NONE')   AS severity_idrg_key,
    COUNT(*)::BIGINT                                                                          AS jumlah_sep,
    COUNT(*) FILTER (WHERE c.tarif_idrg_simulasi IS NOT NULL)::BIGINT                         AS jumlah_idrg_terisi,
    COALESCE(SUM(c.tarif_inacbg), 0)::BIGINT                                                  AS sum_tarif_inacbg,
    COALESCE(SUM(c.tarif_inacbg) FILTER (WHERE c.tarif_idrg_simulasi IS NOT NULL), 0)::BIGINT AS sum_tarif_inacbg_paralel,
    COALESCE(SUM(c.tarif_idrg_simulasi), 0)::BIGINT                                           AS sum_tarif_idrg,
    COUNT(*) FILTER (
        WHERE c.severity_inacbg IS NOT NULL
          AND c.severity_idrg IS NOT NULL
          AND (CASE c.severity_idrg WHEN 'III' THEN 3 WHEN 'II' THEN 2 WHEN 'I' THEN 1 ELSE 0 END)
            < (CASE c.severity_inacbg WHEN 'III' THEN 3 WHEN 'II' THEN 2 WHEN 'I' THEN 1 ELSE 0 END)
    )::BIGINT AS jumlah_severity_drop
FROM claims c
GROUP BY
    c.tahun_pulang,
    c.bulan_pulang,
    c.smf_code,
    c.jenis_rawat,
    COALESCE(c.severity_inacbg, 'NONE'),
    COALESCE(c.severity_idrg, 'NONE');

CREATE UNIQUE INDEX uq_mv_d06_d07_idrg_severity
    ON mv_d06_d07_idrg_severity (tahun_pulang, bulan_pulang, smf_code, jenis_rawat, severity_inacbg_key, severity_idrg_key);

-- 6. mv_d08_dpjp_query_summary (D08, D12)
CREATE MATERIALIZED VIEW mv_d08_dpjp_query_summary AS
WITH sla_cfg AS (
    SELECT COALESCE(
        (SELECT value::NUMERIC FROM system_settings WHERE key = 'sla_dpjp_query_hours'),
        48
    ) AS max_hours
)
SELECT
    EXTRACT(YEAR FROM q.waktu_query AT TIME ZONE 'Asia/Makassar')::SMALLINT  AS tahun_query,
    EXTRACT(MONTH FROM q.waktu_query AT TIME ZONE 'Asia/Makassar')::SMALLINT AS bulan_query,
    q.smf_code,
    q.kode_dpjp,
    COUNT(*)::BIGINT                                                                           AS total_query,
    COUNT(*) FILTER (WHERE q.waktu_jawab IS NOT NULL)::BIGINT                                  AS terjawab,
    COUNT(*) FILTER (WHERE q.durasi_jam IS NOT NULL AND q.durasi_jam <= sla.max_hours)::BIGINT AS tepat_waktu_sla,
    COALESCE(SUM(q.durasi_jam), 0)::NUMERIC(14,2)                                              AS sum_durasi_jam,
    COUNT(*) FILTER (WHERE q.kode_berubah IS TRUE)::BIGINT                                     AS kode_berubah_count
FROM dpjp_queries q
CROSS JOIN sla_cfg sla
GROUP BY
    EXTRACT(YEAR FROM q.waktu_query AT TIME ZONE 'Asia/Makassar')::SMALLINT,
    EXTRACT(MONTH FROM q.waktu_query AT TIME ZONE 'Asia/Makassar')::SMALLINT,
    q.smf_code,
    q.kode_dpjp;

CREATE UNIQUE INDEX uq_mv_d08_dpjp_query_summary
    ON mv_d08_dpjp_query_summary (tahun_query, bulan_query, smf_code, kode_dpjp);

-- 7. mv_d09_d11_cost_los_readmisi (D09, D11, D12)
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

-- 8. mv_d14_coder_productivity (D14)
CREATE MATERIALIZED VIEW mv_d14_coder_productivity AS
SELECT
    cw.tahun,
    cw.bulan,
    cw.kode_koder,
    cw.jenjang,
    COALESCE(SUM(cw.hari_kerja), 0)::BIGINT        AS hari_kerja,
    COALESCE(SUM(cw.berkas_ri), 0)::BIGINT         AS berkas_ri,
    COALESCE(SUM(cw.berkas_rj), 0)::BIGINT         AS berkas_rj,
    COALESCE(SUM(cw.pending_dijawab), 0)::BIGINT   AS pending_dijawab,
    COALESCE(SUM(cw.jam_lembur), 0)::NUMERIC(10,2) AS jam_lembur
FROM coder_workload cw
GROUP BY
    cw.tahun,
    cw.bulan,
    cw.kode_koder,
    cw.jenjang;

CREATE UNIQUE INDEX uq_mv_d14_coder_productivity
    ON mv_d14_coder_productivity (tahun, bulan, kode_koder, jenjang);

COMMIT;
