package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rsas/gocasemix/backend/internal/metrics"
)

func isPgUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func formatNullableDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02")
	return &s
}

// --- Wave 3 Dashboard Queries (D10, D13, D14) ---

func (r *PostgresRepository) QueryD10Periods(ctx context.Context, filter DashboardFilter) ([]metrics.D10PeriodInput, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("tahun = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("bulan_pelayanan = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, tahun, bulan_pelayanan, status, tgl_kirim, tgl_ba, tgl_jatuh_tempo, tgl_bayar,
		       total_diajukan, total_disetujui_ba, total_dibayar, COALESCE(penjelasan_selisih, '')
		FROM reconciliations
	` + where + ` ORDER BY tahun ASC, bulan_pelayanan ASC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D10PeriodInput
	for rows.Next() {
		var it metrics.D10PeriodInput
		if err := rows.Scan(
			&it.ID, &it.Tahun, &it.Bulan, &it.Status,
			&it.TglKirim, &it.TglBA, &it.TglJatuhTempo, &it.TglBayar,
			&it.TotalDiajukan, &it.TotalDisetujuiBA, &it.TotalDibayar, &it.PenjelasanSelisih,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) QueryD13Findings(ctx context.Context, filter DashboardFilter) ([]metrics.D13FindingInput, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("EXTRACT(YEAR FROM tanggal) = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("EXTRACT(MONTH FROM tanggal) = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, kode_temuan, tanggal, sumber, kategori, nilai_dampak, tenggat, status
		FROM audit_findings
	` + where + ` ORDER BY tenggat ASC, id DESC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D13FindingInput
	for rows.Next() {
		var it metrics.D13FindingInput
		if err := rows.Scan(
			&it.ID, &it.KodeTemuan, &it.Tanggal, &it.Sumber,
			&it.Kategori, &it.NilaiDampak, &it.Tenggat, &it.Status,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) QueryD14Workloads(ctx context.Context, filter DashboardFilter) ([]metrics.D14WorkloadInput, error) {
	var claimConds = []string{"NULLIF(TRIM(kode_koder), '') IS NOT NULL"}
	var manualConds []string
	var args []any
	idx := 1
	if filter.Tahun > 0 {
		claimConds = append(claimConds, fmt.Sprintf("tahun_pulang = $%d", idx))
		manualConds = append(manualConds, fmt.Sprintf("tahun = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		claimConds = append(claimConds, fmt.Sprintf("bulan_pulang = $%d", idx))
		manualConds = append(manualConds, fmt.Sprintf("bulan = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	claimWhere := " WHERE " + strings.Join(claimConds, " AND ")
	manualWhere := ""
	if len(manualConds) > 0 {
		manualWhere = " WHERE " + strings.Join(manualConds, " AND ")
	}

	q := `
		WITH claim_agg AS (
			SELECT
				tahun_pulang AS tahun,
				bulan_pulang AS bulan,
				TRIM(kode_koder) AS kode_koder,
				GREATEST(COUNT(DISTINCT COALESCE(tgl_kirim_klaim::date, tgl_pulang)), 1)::INT AS hari_kerja,
				COUNT(*) FILTER (WHERE jenis_rawat = 'RI')::BIGINT AS berkas_ri,
				COUNT(*) FILTER (WHERE jenis_rawat = 'RJ')::BIGINT AS berkas_rj
			FROM claims
			` + claimWhere + `
			GROUP BY tahun_pulang, bulan_pulang, TRIM(kode_koder)
		),
		manual_agg AS (
			SELECT
				tahun,
				bulan,
				TRIM(kode_koder) AS kode_koder,
				jenjang,
				hari_kerja,
				berkas_ri,
				berkas_rj,
				pending_dijawab,
				jam_lembur
			FROM coder_workload
			` + manualWhere + `
		)
		SELECT
			COALESCE(m.kode_koder, c.kode_koder) AS kode_koder,
			COALESCE(NULLIF(TRIM(m.jenjang), ''), 'Koder E-Klaim') AS jenjang,
			COALESCE(NULLIF(m.hari_kerja, 0), c.hari_kerja, 1) AS hari_kerja,
			CASE
				WHEN m.kode_koder IS NOT NULL AND (m.berkas_ri > 0 OR m.berkas_rj > 0) THEN m.berkas_ri::BIGINT
				ELSE COALESCE(c.berkas_ri, m.berkas_ri, 0)::BIGINT
			END AS berkas_ri,
			CASE
				WHEN m.kode_koder IS NOT NULL AND (m.berkas_ri > 0 OR m.berkas_rj > 0) THEN m.berkas_rj::BIGINT
				ELSE COALESCE(c.berkas_rj, m.berkas_rj, 0)::BIGINT
			END AS berkas_rj,
			COALESCE(m.pending_dijawab, 0)::BIGINT AS pending_dijawab,
			COALESCE(m.jam_lembur::FLOAT8, 0) AS jam_lembur
		FROM manual_agg m
		FULL OUTER JOIN claim_agg c
			ON m.tahun = c.tahun AND m.bulan = c.bulan AND m.kode_koder = c.kode_koder
		ORDER BY COALESCE(m.kode_koder, c.kode_koder) ASC, COALESCE(m.tahun, c.tahun) ASC, COALESCE(m.bulan, c.bulan) ASC
	`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D14WorkloadInput
	for rows.Next() {
		var it metrics.D14WorkloadInput
		if err := rows.Scan(
			&it.KodeKoder, &it.Jenjang, &it.HariKerja,
			&it.BerkasRI, &it.BerkasRJ, &it.PendingDijawab, &it.JamLembur,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// --- Wave 3 Reconciliations CRUD & Atomic Transactions ---

func (r *PostgresRepository) loadReconciliationItemsTx(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, reconID int64) ([]ReconciliationItemRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, reconciliation_id, jenis_rawat, COALESCE(nomor_ba, ''), jumlah_berkas,
		       nilai_diajukan, nilai_disetujui_ba, nilai_dibayar, COALESCE(penjelasan_selisih, ''),
		       created_at, updated_at
		FROM reconciliation_items
		WHERE reconciliation_id = $1
		ORDER BY id ASC
	`, reconID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ReconciliationItemRecord, 0)
	for rows.Next() {
		var it ReconciliationItemRecord
		if err := rows.Scan(
			&it.ID, &it.ReconciliationID, &it.JenisRawat, &it.NomorBA, &it.JumlahBerkas,
			&it.NilaiDiajukan, &it.NilaiDisetujuiBA, &it.NilaiDibayar, &it.PenjelasanSelisih,
			&it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) scanReconciliationRow(row pgx.Row) (ReconciliationRecord, error) {
	var rec ReconciliationRecord
	var tglKirim, tglBA, tglBayar, tglDue *time.Time
	err := row.Scan(
		&rec.ID, &rec.Tahun, &rec.BulanPelayanan, &rec.Status,
		&rec.TotalDiajukan, &rec.TotalDisetujuiBA, &tglKirim, &tglBA, &rec.PenjelasanSelisih,
		&rec.TotalDibayar, &tglBayar, &tglDue,
		&rec.VerifiedKeuBy, &rec.VerifiedKeuAt, &rec.ApprovedCmxBy, &rec.ApprovedCmxAt,
		&rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.TglKirim = formatNullableDate(tglKirim)
	rec.TglBA = formatNullableDate(tglBA)
	rec.TglBayar = formatNullableDate(tglBayar)
	rec.TglJatuhTempo = formatNullableDate(tglDue)
	setReconciliationBalance(&rec)
	return rec, nil
}

func (r *PostgresRepository) ListReconciliations(ctx context.Context, tahun int) ([]ReconciliationRecord, error) {
	var args []any
	where := ""
	if tahun > 0 {
		where = " WHERE tahun = $1"
		args = append(args, tahun)
	}
	q := `
		SELECT id, tahun, bulan_pelayanan, status,
		       total_diajukan, total_disetujui_ba, tgl_kirim, tgl_ba, COALESCE(penjelasan_selisih, ''),
		       total_dibayar, tgl_bayar, tgl_jatuh_tempo,
		       verified_keu_by, verified_keu_at, approved_cmx_by, approved_cmx_at,
		       created_by, created_at, updated_at
		FROM reconciliations
	` + where + ` ORDER BY tahun DESC, bulan_pelayanan ASC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ReconciliationRecord, 0)
	for rows.Next() {
		var rec ReconciliationRecord
		var tglKirim, tglBA, tglBayar, tglDue *time.Time
		if err := rows.Scan(
			&rec.ID, &rec.Tahun, &rec.BulanPelayanan, &rec.Status,
			&rec.TotalDiajukan, &rec.TotalDisetujuiBA, &tglKirim, &tglBA, &rec.PenjelasanSelisih,
			&rec.TotalDibayar, &tglBayar, &tglDue,
			&rec.VerifiedKeuBy, &rec.VerifiedKeuAt, &rec.ApprovedCmxBy, &rec.ApprovedCmxAt,
			&rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		rec.TglKirim = formatNullableDate(tglKirim)
		rec.TglBA = formatNullableDate(tglBA)
		rec.TglBayar = formatNullableDate(tglBayar)
		rec.TglJatuhTempo = formatNullableDate(tglDue)
		setReconciliationBalance(&rec)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		items, err := r.loadReconciliationItemsTx(ctx, r.pool, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
	}
	return out, nil
}

func (r *PostgresRepository) GetReconciliationByID(ctx context.Context, id int64) (*ReconciliationRecord, error) {
	const q = `
		SELECT id, tahun, bulan_pelayanan, status,
		       total_diajukan, total_disetujui_ba, tgl_kirim, tgl_ba, COALESCE(penjelasan_selisih, ''),
		       total_dibayar, tgl_bayar, tgl_jatuh_tempo,
		       verified_keu_by, verified_keu_at, approved_cmx_by, approved_cmx_at,
		       created_by, created_at, updated_at
		FROM reconciliations
		WHERE id = $1
	`
	rec, err := r.scanReconciliationRow(r.pool.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	items, err := r.loadReconciliationItemsTx(ctx, r.pool, rec.ID)
	if err != nil {
		return nil, err
	}
	rec.Items = items
	return &rec, nil
}

func (r *PostgresRepository) syncReconciliationTotalsTx(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE reconciliations
		SET total_diajukan     = COALESCE((SELECT SUM(nilai_diajukan) FROM reconciliation_items WHERE reconciliation_id = $1), 0),
		    total_disetujui_ba = COALESCE((SELECT SUM(nilai_disetujui_ba) FROM reconciliation_items WHERE reconciliation_id = $1), 0),
		    total_dibayar      = COALESCE((SELECT SUM(nilai_dibayar) FROM reconciliation_items WHERE reconciliation_id = $1), 0),
		    updated_at         = NOW()
		WHERE id = $1
	`, id)
	return err
}

func (r *PostgresRepository) CreateReconciliation(ctx context.Context, rec ReconciliationRecord) (ReconciliationRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reconID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO reconciliations (
			tahun, bulan_pelayanan, status, tgl_kirim, tgl_ba, tgl_jatuh_tempo, penjelasan_selisih, created_by
		) VALUES ($1, $2, 'DRAFT', $3, $4, $5, $6, $7)
		RETURNING id
	`, rec.Tahun, rec.BulanPelayanan, rec.TglKirim, rec.TglBA, rec.TglJatuhTempo, rec.PenjelasanSelisih, rec.CreatedBy).Scan(&reconID)
	if err != nil {
		if isPgUniqueViolation(err) {
			return ReconciliationRecord{}, ErrConflict
		}
		return ReconciliationRecord{}, err
	}

	for _, it := range rec.Items {
		_, err = tx.Exec(ctx, `
			INSERT INTO reconciliation_items (
				reconciliation_id, jenis_rawat, nomor_ba, jumlah_berkas,
				nilai_diajukan, nilai_disetujui_ba, nilai_dibayar, penjelasan_selisih
			) VALUES ($1, $2, $3, $4, $5, $6, 0, $7)
		`, reconID, it.JenisRawat, it.NomorBA, it.JumlahBerkas, it.NilaiDiajukan, it.NilaiDisetujuiBA, it.PenjelasanSelisih)
		if err != nil {
			return ReconciliationRecord{}, err
		}
	}

	if err := r.syncReconciliationTotalsTx(ctx, tx, reconID); err != nil {
		return ReconciliationRecord{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ReconciliationRecord{}, err
	}
	created, err := r.GetReconciliationByID(ctx, reconID)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	return *created, nil
}

func (r *PostgresRepository) UpdateReconciliationDraft(ctx context.Context, rec ReconciliationRecord) (ReconciliationRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus string
	var currentBA *time.Time
	err = tx.QueryRow(ctx, `SELECT status, tgl_ba FROM reconciliations WHERE id = $1 FOR UPDATE`, rec.ID).Scan(&curStatus, &currentBA)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReconciliationRecord{}, ErrNotFound
	}
	if err != nil {
		return ReconciliationRecord{}, err
	}
	if curStatus != "DRAFT" {
		return ReconciliationRecord{}, ErrInvalidState
	}

	existingItems, err := r.loadReconciliationItemsTx(ctx, tx, rec.ID)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	removed, err := validateDraftItems(existingItems, rec, formatNullableDate(currentBA))
	if err != nil {
		return ReconciliationRecord{}, err
	}

	_, err = tx.Exec(ctx, `
		UPDATE reconciliations
		SET tgl_kirim = $2, tgl_ba = $3, tgl_jatuh_tempo = $4, penjelasan_selisih = $5, updated_at = NOW()
		WHERE id = $1
	`, rec.ID, rec.TglKirim, rec.TglBA, rec.TglJatuhTempo, rec.PenjelasanSelisih)
	if err != nil {
		return ReconciliationRecord{}, err
	}

	if len(removed) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM reconciliation_items WHERE reconciliation_id = $1 AND id = ANY($2::bigint[])`, rec.ID, removed); err != nil {
			return ReconciliationRecord{}, err
		}
	}
	for _, item := range rec.Items {
		if item.ID == 0 {
			_, err = tx.Exec(ctx, `
				INSERT INTO reconciliation_items (
					reconciliation_id, jenis_rawat, nomor_ba, jumlah_berkas,
					nilai_diajukan, nilai_disetujui_ba, penjelasan_selisih
				) VALUES ($1, $2, $3, $4, $5, $6, $7)
			`, rec.ID, item.JenisRawat, item.NomorBA, item.JumlahBerkas, item.NilaiDiajukan, item.NilaiDisetujuiBA, item.PenjelasanSelisih)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE reconciliation_items
				SET jenis_rawat = $3, nomor_ba = $4, jumlah_berkas = $5, nilai_diajukan = $6,
				    nilai_disetujui_ba = $7, penjelasan_selisih = $8, updated_at = NOW()
				WHERE id = $1 AND reconciliation_id = $2
			`, item.ID, rec.ID, item.JenisRawat, item.NomorBA, item.JumlahBerkas, item.NilaiDiajukan, item.NilaiDisetujuiBA, item.PenjelasanSelisih)
		}
		if err != nil {
			return ReconciliationRecord{}, err
		}
	}

	if err := r.syncReconciliationTotalsTx(ctx, tx, rec.ID); err != nil {
		return ReconciliationRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ReconciliationRecord{}, err
	}
	updated, err := r.GetReconciliationByID(ctx, rec.ID)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	return *updated, nil
}

func (r *PostgresRepository) ApplyReconciliationKeuanganInput(ctx context.Context, id int64, tglBayar *string, payments []KeuanganItemPayment) (ReconciliationRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM reconciliations WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReconciliationRecord{}, ErrNotFound
	}
	if err != nil {
		return ReconciliationRecord{}, err
	}
	if curStatus != "DRAFT" {
		return ReconciliationRecord{}, ErrInvalidState
	}

	if tglBayar != nil {
		if _, err := tx.Exec(ctx, `UPDATE reconciliations SET tgl_bayar = $2, updated_at = NOW() WHERE id = $1`, id, *tglBayar); err != nil {
			return ReconciliationRecord{}, err
		}
	}

	for _, p := range payments {
		tag, err := tx.Exec(ctx, `
			UPDATE reconciliation_items
			SET nilai_dibayar = $3, updated_at = NOW()
			WHERE id = $1 AND reconciliation_id = $2
		`, p.ItemID, id, p.NilaiDibayar)
		if err != nil {
			return ReconciliationRecord{}, err
		}
		if tag.RowsAffected() == 0 {
			return ReconciliationRecord{}, ErrNotFound
		}
	}

	if err := r.syncReconciliationTotalsTx(ctx, tx, id); err != nil {
		return ReconciliationRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ReconciliationRecord{}, err
	}
	updated, err := r.GetReconciliationByID(ctx, id)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	return *updated, nil
}

func (r *PostgresRepository) TransitionReconciliationStatus(ctx context.Context, id int64, expectedStatus, newStatus string, actorID *int64, ts time.Time) (ReconciliationRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM reconciliations WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReconciliationRecord{}, ErrNotFound
	}
	if err != nil {
		return ReconciliationRecord{}, err
	}
	if curStatus != expectedStatus {
		return ReconciliationRecord{}, ErrInvalidState
	}

	switch newStatus {
	case "VERIFIED_KEU":
		_, err = tx.Exec(ctx, `
			UPDATE reconciliations
			SET status = 'VERIFIED_KEU', verified_keu_by = $2, verified_keu_at = $3, updated_at = $3
			WHERE id = $1
		`, id, actorID, ts)
	case "APPROVED_CMX":
		_, err = tx.Exec(ctx, `
			UPDATE reconciliations
			SET status = 'APPROVED_CMX', approved_cmx_by = $2, approved_cmx_at = $3, updated_at = $3
			WHERE id = $1
		`, id, actorID, ts)
	case "DRAFT":
		_, err = tx.Exec(ctx, `
			UPDATE reconciliations
			SET status = 'DRAFT', verified_keu_by = NULL, verified_keu_at = NULL,
			    approved_cmx_by = NULL, approved_cmx_at = NULL, updated_at = $2
			WHERE id = $1
		`, id, ts)
	default:
		return ReconciliationRecord{}, ErrInvalidState
	}
	if err != nil {
		return ReconciliationRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ReconciliationRecord{}, err
	}
	updated, err := r.GetReconciliationByID(ctx, id)
	if err != nil {
		return ReconciliationRecord{}, err
	}
	return *updated, nil
}

// --- Wave 3 Audit Findings (D13) ---

func (r *PostgresRepository) ListAuditFindings(ctx context.Context, filter OperationalFilter, asOfDate time.Time) ([]AuditFindingRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.Status != "" {
		conds = append(conds, fmt.Sprintf("status = $%d", idx))
		args = append(args, filter.Status)
		idx++
	}
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("EXTRACT(YEAR FROM tanggal) = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("EXTRACT(MONTH FROM tanggal) = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, kode_temuan, tanggal, sumber, temuan, kategori, nilai_dampak,
		       pic, tenggat, status, tgl_selesai, created_by, created_at, updated_at
		FROM audit_findings
	` + where + ` ORDER BY id DESC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AuditFindingRecord, 0)
	for rows.Next() {
		var f AuditFindingRecord
		var tanggal, tenggat time.Time
		var tglSelesai *time.Time
		if err := rows.Scan(
			&f.ID, &f.KodeTemuan, &tanggal, &f.Sumber, &f.Temuan, &f.Kategori, &f.NilaiDampak,
			&f.PIC, &tenggat, &f.Status, &tglSelesai, &f.CreatedBy, &f.CreatedAt, &f.UpdatedAt,
		); err != nil {
			return nil, err
		}
		f.Tanggal = tanggal.UTC().Format("2006-01-02")
		f.Tenggat = tenggat.UTC().Format("2006-01-02")
		f.TglSelesai = formatNullableDate(tglSelesai)
		f.IsOverdue = computeFindingOverdue(f, asOfDate)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetAuditFindingByID(ctx context.Context, id int64, asOfDate time.Time) (*AuditFindingRecord, error) {
	const q = `
		SELECT id, kode_temuan, tanggal, sumber, temuan, kategori, nilai_dampak,
		       pic, tenggat, status, tgl_selesai, created_by, created_at, updated_at
		FROM audit_findings
		WHERE id = $1
	`
	var f AuditFindingRecord
	var tanggal, tenggat time.Time
	var tglSelesai *time.Time
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&f.ID, &f.KodeTemuan, &tanggal, &f.Sumber, &f.Temuan, &f.Kategori, &f.NilaiDampak,
		&f.PIC, &tenggat, &f.Status, &tglSelesai, &f.CreatedBy, &f.CreatedAt, &f.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.Tanggal = tanggal.UTC().Format("2006-01-02")
	f.Tenggat = tenggat.UTC().Format("2006-01-02")
	f.TglSelesai = formatNullableDate(tglSelesai)
	f.IsOverdue = computeFindingOverdue(f, asOfDate)
	return &f, nil
}

func (r *PostgresRepository) CreateAuditFinding(ctx context.Context, rec AuditFindingRecord) (AuditFindingRecord, error) {
	const q = `
		INSERT INTO audit_findings (
			kode_temuan, tanggal, sumber, temuan, kategori, nilai_dampak, pic, tenggat, status, tgl_selesai, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.KodeTemuan, rec.Tanggal, rec.Sumber, rec.Temuan, rec.Kategori,
		rec.NilaiDampak, rec.PIC, rec.Tenggat, rec.Status, rec.TglSelesai, rec.CreatedBy,
	).Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if isPgUniqueViolation(err) {
			return AuditFindingRecord{}, ErrConflict
		}
		return AuditFindingRecord{}, err
	}
	rec.IsOverdue = computeFindingOverdue(rec, time.Now().UTC())
	return rec, nil
}

func (r *PostgresRepository) UpdateAuditFinding(ctx context.Context, rec AuditFindingRecord) (AuditFindingRecord, error) {
	const q = `
		UPDATE audit_findings
		SET sumber = $2, temuan = $3, kategori = $4, nilai_dampak = $5,
		    pic = $6, tenggat = $7, status = $8, tgl_selesai = $9, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.ID, rec.Sumber, rec.Temuan, rec.Kategori, rec.NilaiDampak,
		rec.PIC, rec.Tenggat, rec.Status, rec.TglSelesai,
	).Scan(&rec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AuditFindingRecord{}, ErrNotFound
	}
	if err != nil {
		return AuditFindingRecord{}, err
	}
	rec.IsOverdue = computeFindingOverdue(rec, time.Now().UTC())
	return rec, nil
}

// --- Wave 3 Coder Workload (D14) ---

func (r *PostgresRepository) ListCoderWorkloads(ctx context.Context, filter OperationalFilter) ([]CoderWorkloadRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("tahun = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("bulan = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, tahun, bulan, kode_koder, jenjang, hari_kerja, berkas_ri, berkas_rj,
		       pending_dijawab, jam_lembur::FLOAT8, created_by, created_at, updated_at
		FROM coder_workload
	` + where + ` ORDER BY tahun DESC, bulan DESC, kode_koder ASC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CoderWorkloadRecord, 0)
	for rows.Next() {
		var w CoderWorkloadRecord
		if err := rows.Scan(
			&w.ID, &w.Tahun, &w.Bulan, &w.KodeKoder, &w.Jenjang, &w.HariKerja,
			&w.BerkasRI, &w.BerkasRJ, &w.PendingDijawab, &w.JamLembur,
			&w.CreatedBy, &w.CreatedAt, &w.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpsertCoderWorkload(ctx context.Context, rec CoderWorkloadRecord) (CoderWorkloadRecord, error) {
	const q = `
		INSERT INTO coder_workload (
			tahun, bulan, kode_koder, jenjang, hari_kerja, berkas_ri, berkas_rj, pending_dijawab, jam_lembur, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (tahun, bulan, kode_koder) DO UPDATE
		SET jenjang = EXCLUDED.jenjang,
		    hari_kerja = EXCLUDED.hari_kerja,
		    berkas_ri = EXCLUDED.berkas_ri,
		    berkas_rj = EXCLUDED.berkas_rj,
		    pending_dijawab = EXCLUDED.pending_dijawab,
		    jam_lembur = EXCLUDED.jam_lembur,
		    updated_at = NOW()
		RETURNING id, created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.Tahun, rec.Bulan, rec.KodeKoder, rec.Jenjang, rec.HariKerja,
		rec.BerkasRI, rec.BerkasRJ, rec.PendingDijawab, rec.JamLembur, rec.CreatedBy,
	).Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return CoderWorkloadRecord{}, err
	}
	return rec, nil
}

// --- Wave 3 Zero-PII Export Queries ---

func (r *PostgresRepository) ListClaimsForExport(ctx context.Context, filter DashboardFilter) ([]ClaimSummaryExportRow, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("tahun_pulang = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("bulan_pulang = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	if filter.JenisRawat == "RI" || filter.JenisRawat == "RJ" {
		conds = append(conds, fmt.Sprintf("jenis_rawat = $%d", idx))
		args = append(args, filter.JenisRawat)
		idx++
	}
	if filter.SMFCode != "" {
		conds = append(conds, fmt.Sprintf("smf_code = $%d", idx))
		args = append(args, filter.SMFCode)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT no_sep, tgl_pulang, jenis_rawat, smf_code, kelas_rawat, kode_dpjp,
		       COALESCE(ina_cbg_code, ''), COALESCE(severity_inacbg, ''),
		       tarif_inacbg, biaya_riil_rs, nilai_disetujui, status_klaim, los_hari,
			       COALESCE(kode_dpjp_bpjs, ''), COALESCE(kode_dokter_khanza, ''), COALESCE(sumber_kode_dpjp, '')
		FROM claims
	` + where + ` ORDER BY no_sep ASC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ClaimSummaryExportRow, 0)
	for rows.Next() {
		var row ClaimSummaryExportRow
		var tglPulang time.Time
		if err := rows.Scan(
			&row.NoSEP, &tglPulang, &row.JenisRawat, &row.SMFCode, &row.KelasRawat, &row.KodeDPJP,
			&row.INACBGCode, &row.SeverityINACBG,
			&row.TarifINACBG, &row.BiayaRiilRS, &row.NilaiDisetujui, &row.StatusKlaim, &row.LOSHari,
			&row.KodeDPJPBPJS, &row.KodeDokterKhanza, &row.SumberKodeDPJP,
		); err != nil {
			return nil, err
		}
		row.TglPulang = tglPulang.UTC().Format("2006-01-02")
		out = append(out, row)
	}
	return out, rows.Err()
}
