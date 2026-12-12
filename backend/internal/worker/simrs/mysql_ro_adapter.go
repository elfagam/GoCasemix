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
// using Zero-PII CTEs (ki_agg + bill_agg) that compute 30-day readmission in SQL
// without ever selecting no_rkm_medis or any patient identity columns.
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

// zeroPIIEpisodesBaseCTE aggregates inpatient stays (ki_agg) and billing (bill_agg)
// for both RI (jnspelayanan='1') and RJ (jnspelayanan='2') while calculating
// 30-day readmission internally without projecting no_rkm_medis in the output.
const zeroPIIEpisodesBaseCTE = `
WITH ki_agg AS (
    SELECT
        no_rawat,
        MIN(tgl_masuk) AS tgl_masuk,
        MAX(CASE WHEN tgl_keluar <> '0000-00-00' THEN tgl_keluar ELSE NULL END) AS tgl_keluar,
        GREATEST(COALESCE(SUM(lama), 0), 0) AS los_hari
    FROM kamar_inap
    GROUP BY no_rawat
),
bill_agg AS (
    SELECT
        no_rawat,
        CAST(COALESCE(SUM(totalbiaya), 0) AS SIGNED) AS biaya_riil_rs
    FROM billing
    GROUP BY no_rawat
),
base_episodes AS (
    SELECT
        bs.no_sep AS no_sep,
        CASE
            WHEN bs.jnspelayanan = '1' THEN COALESCE(ki.tgl_keluar, bs.tglpulang, rp.tgl_registrasi)
            ELSE COALESCE(rp.tgl_registrasi, bs.tglsep)
        END AS tgl_pulang,
        CASE
            WHEN bs.jnspelayanan = '1' THEN 'RI'
            ELSE 'RJ'
        END AS jenis_rawat,
        COALESCE(NULLIF(TRIM(bs.nmpolitujuan), ''), NULLIF(TRIM(rp.kd_poli), ''), 'UMUM') AS smf_code,
        CASE bs.klsrawat
            WHEN '1' THEN 'KELAS_1'
            WHEN '2' THEN 'KELAS_2'
            WHEN '3' THEN 'KELAS_3'
            ELSE 'NON_KELAS'
        END AS kelas_rawat,
        COALESCE(NULLIF(TRIM(bs.kddpjp), ''), NULLIF(TRIM(rp.kd_dokter), ''), 'UNKNOWN') AS kode_dpjp,
        COALESCE(b.biaya_riil_rs, 0) AS biaya_riil_rs,
        CASE
            WHEN bs.jnspelayanan = '1' THEN COALESCE(ki.los_hari, 0)
            ELSE 0
        END AS los_hari,
        CASE
            WHEN bs.jnspelayanan = '1' AND EXISTS (
                SELECT 1
                FROM bridging_sep prev_bs
                INNER JOIN reg_periksa prev_rp ON prev_rp.no_rawat = prev_bs.no_rawat
                LEFT JOIN ki_agg prev_ki ON prev_ki.no_rawat = prev_bs.no_rawat
                WHERE prev_rp.no_rkm_medis = rp.no_rkm_medis
                  AND prev_bs.jnspelayanan = '1'
                  AND prev_bs.no_sep <> bs.no_sep
                  AND COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi) < COALESCE(ki.tgl_masuk, rp.tgl_registrasi)
                  AND DATEDIFF(
                      COALESCE(ki.tgl_masuk, rp.tgl_registrasi),
                      COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi)
                  ) BETWEEN 1 AND 30
            ) THEN 1
            ELSE 0
        END AS is_readmisi_30_hari,
        CASE
            WHEN bs.jnspelayanan = '1' THEN (
                SELECT MIN(DATEDIFF(
                    COALESCE(ki.tgl_masuk, rp.tgl_registrasi),
                    COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi)
                ))
                FROM bridging_sep prev_bs
                INNER JOIN reg_periksa prev_rp ON prev_rp.no_rawat = prev_bs.no_rawat
                LEFT JOIN ki_agg prev_ki ON prev_ki.no_rawat = prev_bs.no_rawat
                WHERE prev_rp.no_rkm_medis = rp.no_rkm_medis
                  AND prev_bs.jnspelayanan = '1'
                  AND prev_bs.no_sep <> bs.no_sep
                  AND COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi) < COALESCE(ki.tgl_masuk, rp.tgl_registrasi)
                  AND DATEDIFF(
                      COALESCE(ki.tgl_masuk, rp.tgl_registrasi),
                      COALESCE(prev_ki.tgl_keluar, prev_bs.tglpulang, prev_rp.tgl_registrasi)
                  ) BETWEEN 1 AND 30
            )
            ELSE NULL
        END AS hari_sejak_pulang_terakhir,
        COALESCE(
            CASE WHEN bs.jnspelayanan = '1' THEN COALESCE(ki.tgl_keluar, bs.tglpulang, rp.tgl_registrasi) ELSE rp.tgl_registrasi END,
            NOW()
        ) AS simrs_updated_at
    FROM bridging_sep bs
    INNER JOIN reg_periksa rp ON rp.no_rawat = bs.no_rawat
    LEFT JOIN ki_agg ki ON ki.no_rawat = bs.no_rawat
    LEFT JOIN bill_agg b ON b.no_rawat = bs.no_rawat
    WHERE bs.no_sep IS NOT NULL
      AND bs.no_sep <> ''
      AND bs.jnspelayanan IN ('1', '2')
)
SELECT
    no_sep,
    tgl_pulang,
    jenis_rawat,
    smf_code,
    kelas_rawat,
    kode_dpjp,
    biaya_riil_rs,
    los_hari,
    is_readmisi_30_hari,
    hari_sejak_pulang_terakhir,
    simrs_updated_at
FROM base_episodes
WHERE 1=1`

func (a *MySQLROAdapter) FetchEpisodes(ctx context.Context, req FetchEpisodesRequest) (FetchEpisodesResponse, error) {
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	var qb strings.Builder
	qb.WriteString(zeroPIIEpisodesBaseCTE)
	args := make([]any, 0, 6)

	if req.UpdatedSince != nil && !req.UpdatedSince.IsZero() {
		qb.WriteString(" AND simrs_updated_at >= ?")
		args = append(args, req.UpdatedSince.UTC())
	}
	if req.TglPulangFrom != nil && !req.TglPulangFrom.IsZero() {
		qb.WriteString(" AND tgl_pulang >= ?")
		args = append(args, req.TglPulangFrom.UTC().Format("2006-01-02"))
	}
	if req.TglPulangTo != nil && !req.TglPulangTo.IsZero() {
		qb.WriteString(" AND tgl_pulang <= ?")
		args = append(args, req.TglPulangTo.UTC().Format("2006-01-02"))
	}
	if jr := strings.ToUpper(strings.TrimSpace(req.JenisRawat)); jr == "RI" || jr == "RJ" {
		qb.WriteString(" AND jenis_rawat = ?")
		args = append(args, jr)
	}
	if cursor := strings.TrimSpace(req.Cursor); cursor != "" {
		qb.WriteString(" AND no_sep > ?")
		args = append(args, cursor)
	}

	qb.WriteString(" ORDER BY no_sep ASC LIMIT ?")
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
	query := zeroPIIEpisodesBaseCTE + " AND no_sep = ? LIMIT 1"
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
	if los < 0 {
		los = 0
	}
	ep.LOSHari = int16(los)
	ep.IsReadmisi30Hari = readmisiInt == 1
	if daysSince.Valid {
		v := daysSince.Int16
		ep.HariSejakPulangTerakhir = &v
	}
	ep.TglPulang = ep.TglPulang.UTC()
	ep.SIMRSUpdatedAt = ep.SIMRSUpdatedAt.UTC()
	return ep, nil
}
