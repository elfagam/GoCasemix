package simrs

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// MySQLROAdapter queries SIMRS Khanza directly over a read-only MySQL connection
// and computes 30-day readmission in SQL without returning patient identity columns.
type MySQLROAdapter struct {
	db    *sql.DB
	ownDB bool
}

// NewMySQLROAdapter opens a pooled read-only MySQL handle using the provided DSN.
func NewMySQLROAdapter(dsn string) (*MySQLROAdapter, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("simrs mysql_ro dsn is required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open simrs mysql_ro connection: %w", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(15 * time.Minute)
	return &MySQLROAdapter{db: db, ownDB: true}, nil
}

// NewMySQLROAdapterWithDB wraps an existing *sql.DB (useful for tests).
func NewMySQLROAdapterWithDB(db *sql.DB) *MySQLROAdapter {
	return &MySQLROAdapter{db: db, ownDB: false}
}

// Close releases the underlying MySQL connection pool if owned by the adapter.
func (a *MySQLROAdapter) Close() error {
	if a.db != nil && a.ownDB {
		return a.db.Close()
	}
	return nil
}

// Page episodes before calculating billing and readmission to avoid scanning the
// whole billing table on MySQL 5.7. The patient match stays inside the query.
const zeroPIIEpisodesBaseQuery = `
SELECT
    episodes.no_sep,
    episodes.tgl_pulang,
    episodes.jenis_rawat,
    episodes.smf_code,
    episodes.kelas_rawat,
    episodes.kode_dpjp,
    episodes.biaya_riil_rs,
    episodes.los_hari,
    CASE WHEN episodes.hari_sejak_pulang_terakhir IS NOT NULL THEN 1 ELSE 0 END AS is_readmisi_30_hari,
    episodes.hari_sejak_pulang_terakhir,
    episodes.simrs_updated_at
FROM (
    SELECT
        page.no_sep,
        page.tgl_pulang,
        page.jenis_rawat,
        page.smf_code,
        page.kelas_rawat,
        page.kode_dpjp,
        CASE
            WHEN page.jenis_rawat = 'RJ' AND EXISTS (
                SELECT 1
                FROM bridging_sep bs_ri
                WHERE bs_ri.no_rawat = page.no_rawat
                  AND bs_ri.jnspelayanan = '1'
                  AND bs_ri.no_sep IS NOT NULL
                  AND bs_ri.no_sep <> ''
            ) THEN 0
            ELSE (
                SELECT CAST(COALESCE(SUM(billing.totalbiaya), 0) AS SIGNED)
                FROM billing
                WHERE billing.no_rawat = page.no_rawat
            )
        END AS biaya_riil_rs,
        page.los_hari,
        CASE
            WHEN page.jenis_rawat = 'RI' THEN (
                SELECT MIN(DATEDIFF(
                    page.tgl_masuk,
                    COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi)
                ))
                FROM reg_periksa rp
                INNER JOIN reg_periksa prev_rp ON prev_rp.no_rkm_medis = rp.no_rkm_medis
                INNER JOIN bridging_sep prev_bs ON prev_bs.no_rawat = prev_rp.no_rawat
                LEFT JOIN (
                    SELECT no_rawat,
                           MAX(CASE WHEN CAST(tgl_keluar AS CHAR) <> '0000-00-00' THEN tgl_keluar END) AS tgl_keluar
                    FROM kamar_inap
                    GROUP BY no_rawat
                ) AS prev_ki ON prev_ki.no_rawat = prev_bs.no_rawat
                WHERE rp.no_rawat = page.no_rawat
                  AND prev_bs.jnspelayanan = '1'
                  AND prev_bs.no_sep <> page.no_sep
                  AND DATEDIFF(
                      page.tgl_masuk,
                      COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi)
                  ) BETWEEN 1 AND 30
            )
            ELSE NULL
        END AS hari_sejak_pulang_terakhir,
        page.simrs_updated_at
    FROM (
        SELECT base_episodes.*
        FROM (
            SELECT
                bs.no_rawat,
                bs.no_sep AS no_sep,
                CASE
                    WHEN bs.jnspelayanan = '1' THEN COALESCE(ki_agg.tgl_keluar, bs.tglpulang, rp.tgl_registrasi)
                    ELSE COALESCE(rp.tgl_registrasi, bs.tglsep)
                END AS tgl_pulang,
                CASE
                    WHEN bs.jnspelayanan = '1' THEN 'RI'
                    ELSE 'RJ'
                END AS jenis_rawat,
                CASE
                    WHEN bs.jnspelayanan = '1' THEN COALESCE(
                        NULLIF(TRIM(s_bpjs.nm_sps), ''),
                        NULLIF(TRIM(s_ri.nm_sps), ''),
                        NULLIF(TRIM(s_reg.nm_sps), ''),
                        NULLIF(TRIM(rp.kd_poli), ''),
                        'UMUM'
                    )
                    ELSE COALESCE(
                        NULLIF(TRIM(bs.nmpolitujuan), ''),
                        NULLIF(TRIM(rp.kd_poli), ''),
                        'UMUM'
                    )
                END AS smf_code,
                CASE bs.klsrawat
                    WHEN '1' THEN 'KELAS_1'
                    WHEN '2' THEN 'KELAS_2'
                    WHEN '3' THEN 'KELAS_3'
                    ELSE 'NON_KELAS'
                END AS kelas_rawat,
                COALESCE(NULLIF(TRIM(bs.kddpjp), ''), NULLIF(TRIM(rp.kd_dokter), ''), 'UNKNOWN') AS kode_dpjp,
                COALESCE(ki_agg.tgl_masuk, rp.tgl_registrasi) AS tgl_masuk,
                CASE
                    WHEN bs.jnspelayanan = '1' THEN COALESCE(ki_agg.los_hari, 0)
                    ELSE 0
                END AS los_hari,
                COALESCE(
                    CASE WHEN bs.jnspelayanan = '1' THEN COALESCE(ki_agg.tgl_keluar, bs.tglpulang, rp.tgl_registrasi) ELSE rp.tgl_registrasi END,
                    NOW()
                ) AS simrs_updated_at
            FROM bridging_sep bs
            INNER JOIN reg_periksa rp ON rp.no_rawat = bs.no_rawat
            LEFT JOIN (
                SELECT kd_dokter_bpjs, MIN(kd_dokter) AS kd_dokter
                FROM maping_dokter_dpjpvclaim
                GROUP BY kd_dokter_bpjs
            ) AS md_dpjp ON md_dpjp.kd_dokter_bpjs = bs.kddpjp
            LEFT JOIN dokter d_bpjs ON d_bpjs.kd_dokter = md_dpjp.kd_dokter
            LEFT JOIN spesialis s_bpjs ON s_bpjs.kd_sps = d_bpjs.kd_sps AND s_bpjs.kd_sps <> '-'
            LEFT JOIN (
                SELECT no_rawat, MIN(kd_dokter) AS kd_dokter
                FROM dpjp_ranap
                GROUP BY no_rawat
            ) AS dr_ri ON dr_ri.no_rawat = bs.no_rawat
            LEFT JOIN dokter d_ri ON d_ri.kd_dokter = dr_ri.kd_dokter
            LEFT JOIN spesialis s_ri ON s_ri.kd_sps = d_ri.kd_sps AND s_ri.kd_sps <> '-'
            LEFT JOIN dokter d_reg ON d_reg.kd_dokter = rp.kd_dokter
            LEFT JOIN spesialis s_reg ON s_reg.kd_sps = d_reg.kd_sps AND s_reg.kd_sps <> '-'
            LEFT JOIN (
                SELECT
                    no_rawat,
                    MIN(tgl_masuk) AS tgl_masuk,
                    MAX(CASE WHEN CAST(tgl_keluar AS CHAR) <> '0000-00-00' THEN tgl_keluar END) AS tgl_keluar,
                    GREATEST(COALESCE(SUM(lama), 0), 0) AS los_hari
                FROM kamar_inap
                GROUP BY no_rawat
            ) AS ki_agg ON ki_agg.no_rawat = bs.no_rawat
            WHERE bs.no_sep IS NOT NULL
              AND bs.no_sep <> ''
              AND bs.jnspelayanan IN ('1', '2')
        ) AS base_episodes
        WHERE 1=1`

const zeroPIIEpisodesQueryEnd = `
    ) AS page
) AS episodes
ORDER BY episodes.no_sep ASC`

func (a *MySQLROAdapter) FetchEpisodes(ctx context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error) {
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	var qb strings.Builder
	qb.WriteString(zeroPIIEpisodesBaseQuery)
	args := make([]any, 0, 6)

	if req.UpdatedSince != nil && !req.UpdatedSince.IsZero() {
		qb.WriteString(" AND base_episodes.simrs_updated_at >= ?")
		args = append(args, req.UpdatedSince.UTC())
	}
	if req.TglPulangFrom != nil && !req.TglPulangFrom.IsZero() {
		qb.WriteString(" AND base_episodes.tgl_pulang >= ?")
		args = append(args, req.TglPulangFrom.UTC().Format("2006-01-02"))
	}
	if req.TglPulangTo != nil && !req.TglPulangTo.IsZero() {
		qb.WriteString(" AND base_episodes.tgl_pulang <= ?")
		args = append(args, req.TglPulangTo.UTC().Format("2006-01-02"))
	}
	if jr := strings.ToUpper(strings.TrimSpace(req.JenisRawat)); jr == "RI" || jr == "RJ" {
		qb.WriteString(" AND base_episodes.jenis_rawat = ?")
		args = append(args, jr)
	}
	if cursor := strings.TrimSpace(req.Cursor); cursor != "" {
		qb.WriteString(" AND base_episodes.no_sep > ?")
		args = append(args, cursor)
	}

	qb.WriteString(" ORDER BY base_episodes.no_sep ASC LIMIT ?")
	qb.WriteString(zeroPIIEpisodesQueryEnd)
	args = append(args, limit+1)

	rows, err := a.db.QueryContext(ctx, qb.String(), args...)
	if err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("query simrs mysql_ro episodes: %w", err)
	}
	defer rows.Close()

	episodes := make([]SIMRSEpisode, 0, limit)
	for rows.Next() {
		ep, err := scanSIMRSEpisode(rows)
		if err != nil {
			return FetchEpisodesResponse{}, err
		}
		episodes = append(episodes, ep)
	}
	if err := rows.Err(); err != nil {
		return FetchEpisodesResponse{}, fmt.Errorf("iterate simrs mysql_ro rows: %w", err)
	}

	hasMore := false
	nextCursor := ""
	if len(episodes) > limit {
		hasMore = true
		episodes = episodes[:limit]
		nextCursor = episodes[len(episodes)-1].NoSEP
	}

	return FetchEpisodesResponse{
		Data: episodes,
		Pagination: Pagination{
			NextCursor: nextCursor,
			HasMore:    hasMore,
			Limit:      limit,
		},
	}, nil
}

func (a *MySQLROAdapter) FetchEpisodeBySEP(ctx context.Context, noSEP string) (*SIMRSEpisode, error) {
	query := zeroPIIEpisodesBaseQuery + " AND base_episodes.no_sep = ? LIMIT 1" + zeroPIIEpisodesQueryEnd
	rows, err := a.db.QueryContext(ctx, query, strings.TrimSpace(noSEP))
	if err != nil {
		return nil, fmt.Errorf("query simrs mysql_ro episode by sep: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("read simrs mysql_ro episode row: %w", err)
		}
		return nil, fmt.Errorf("simrs mysql_ro episode not found for no_sep=%s", noSEP)
	}
	ep, err := scanSIMRSEpisode(rows)
	if err != nil {
		return nil, err
	}
	return &ep, nil
}

func (a *MySQLROAdapter) HealthCheck(ctx context.Context) error {
	if err := a.db.PingContext(ctx); err != nil {
		return fmt.Errorf("simrs mysql_ro ping failed: %w", err)
	}
	var one int
	if err := a.db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("simrs mysql_ro health query failed: %w", err)
	}
	return nil
}

func scanSIMRSEpisode(rows *sql.Rows) (SIMRSEpisode, error) {
	var (
		ep          SIMRSEpisode
		los         int64
		readmisiInt int
		daysSince   sql.NullInt16
	)
	if err := rows.Scan(
		&ep.NoSEP,
		&ep.TglPulang,
		&ep.JenisRawat,
		&ep.SMFCode,
		&ep.KelasRawat,
		&ep.KodeDPJP,
		&ep.BiayaRiilRS,
		&los,
		&readmisiInt,
		&daysSince,
		&ep.SIMRSUpdatedAt,
	); err != nil {
		return SIMRSEpisode{}, fmt.Errorf("scan simrs episode: %w", err)
	}
	ep.SMFCode = NormalizeSMFCode(ep.SMFCode)
	if los < 0 {
		los = 0
	}
	ep.LOSHari = int16(los)
	ep.IsReadmisi30Hari = readmisiInt == 1
	if daysSince.Valid {
		v := daysSince.Int16
		ep.HariSejakPulangTerakhir = &v
	}
	// A SQL discharge date is a calendar day, even when the driver attaches WITA.
	year, month, day := ep.TglPulang.Date()
	ep.TglPulang = time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	ep.SIMRSUpdatedAt = ep.SIMRSUpdatedAt.UTC()
	return ep, nil
}
