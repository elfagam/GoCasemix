package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

func (r *PostgresRepository) ListPublicHolidays(ctx context.Context) ([]time.Time, error) {
	rows, err := r.pool.Query(ctx, `SELECT holiday_date FROM public_holidays ORDER BY holiday_date ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpsertPublicHoliday(ctx context.Context, date time.Time, description string, actorID *int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO public_holidays (holiday_date, description, is_national, created_by)
		VALUES ($1::date, $2, FALSE, $3)
		ON CONFLICT (holiday_date) DO UPDATE SET description = EXCLUDED.description
	`, date.Format(time.DateOnly), description, actorID)
	return err
}

func (r *PostgresRepository) LookupClaimBySEP(ctx context.Context, noSEP string) (*ClaimLookup, error) {
	const q = `
		SELECT no_sep, smf_code, jenis_rawat, kode_dpjp,
		       COALESCE(ina_cbg_code, ''), COALESCE(severity_inacbg, ''), tarif_inacbg, nilai_diajukan
		FROM claims
		WHERE no_sep = $1
	`
	var rec ClaimLookup
	err := r.pool.QueryRow(ctx, q, noSEP).Scan(
		&rec.NoSEP, &rec.SMFCode, &rec.JenisRawat, &rec.KodeDPJP,
		&rec.INACBGCode, &rec.SeverityINACBG, &rec.TarifINACBG, &rec.NilaiDiajukan,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PostgresRepository) SearchOperationalClaims(ctx context.Context, noSEP, smfScope string) ([]OperationalClaimOption, error) {
	const q = `
		SELECT c.no_sep, c.smf_code, c.jenis_rawat, to_char(c.tgl_pulang, 'YYYY-MM-DD'), c.kode_dpjp, ri.id
		FROM claims c
		LEFT JOIN ri_document_checklists ri ON ri.no_sep = c.no_sep AND c.jenis_rawat = 'RI'
		WHERE ($2 = '' OR c.smf_code = $2)
		  AND (starts_with(c.no_sep, $1) OR starts_with(c.no_sep, upper($1))
		       OR ($3 AND right(c.no_sep, length($1)) = $1))
		ORDER BY (c.no_sep = $1) DESC, (c.no_sep = upper($1)) DESC, ($3 AND right(c.no_sep, length($1)) = $1) DESC,
		         c.tgl_pulang DESC, c.no_sep
		LIMIT 15
	`
	rows, err := r.pool.Query(ctx, q, noSEP, smfScope, isSEPSuffix(noSEP))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]OperationalClaimOption, 0)
	for rows.Next() {
		var item OperationalClaimOption
		if err := rows.Scan(&item.NoSEP, &item.SMFCode, &item.JenisRawat, &item.TglPulang, &item.KodeDPJP, &item.RIChecklistID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) SearchPendingClaims(ctx context.Context, filter DashboardFilter, noSEP string) ([]PendingClaimOption, error) {
	const q = `
		SELECT c.no_sep, to_char(c.tgl_pulang, 'YYYY-MM-DD'), c.jenis_rawat, c.smf_code, c.status_klaim, c.nilai_diajukan,
		       EXISTS (SELECT 1 FROM claim_pendings p WHERE p.no_sep = c.no_sep)
		FROM claims c
		WHERE ($2 = '' OR c.smf_code = $2) AND (
		    c.no_sep IN (NULLIF($1, ''), NULLIF(upper($1), '')) OR (
		        c.status_klaim = 'PENDING' AND c.tahun_pulang = $3
		        AND ($4::int IS NULL OR c.bulan_pulang = $4) AND ($5 = '' OR c.jenis_rawat = $5)
		        AND (
		            ($1 = '' AND NOT EXISTS (SELECT 1 FROM claim_pendings p WHERE p.no_sep = c.no_sep)) OR
		            ($1 <> '' AND (starts_with(c.no_sep, $1) OR starts_with(c.no_sep, upper($1))
		                OR ($6 AND right(c.no_sep, length($1)) = $1)))
		        )
		    )
		)
		ORDER BY (c.no_sep = $1) DESC, (c.no_sep = upper($1)) DESC, ($6 AND right(c.no_sep, length($1)) = $1) DESC,
		         c.tgl_pulang DESC, c.no_sep
		LIMIT $7
	`
	rows, err := r.pool.Query(ctx, q, noSEP, filter.SMFCode, filter.Tahun, filter.Bulan, filter.JenisRawat,
		isSEPSuffix(noSEP), PendingClaimSearchLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PendingClaimOption, 0, PendingClaimSearchLimit)
	for rows.Next() {
		var item PendingClaimOption
		if err := rows.Scan(&item.NoSEP, &item.TglPulang, &item.JenisRawat, &item.SMFCode, &item.StatusKlaim, &item.NilaiDiajukan, &item.HasRegister); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) QueryD03Inputs(ctx context.Context, filter DashboardFilter) ([]metrics.D03PendingItem, []metrics.D03DisputeItem, error) {
	var pConds []string
	var pArgs []any
	idx := 1
	if filter.Tahun > 0 {
		pConds = append(pConds, fmt.Sprintf("EXTRACT(YEAR FROM p.tgl_umpan_balik) = $%d", idx))
		pArgs = append(pArgs, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		pConds = append(pConds, fmt.Sprintf("EXTRACT(MONTH FROM p.tgl_umpan_balik) = $%d", idx))
		pArgs = append(pArgs, *filter.Bulan)
		idx++
	}
	if filter.SMFCode != "" {
		pConds = append(pConds, fmt.Sprintf("c.smf_code = $%d", idx))
		pArgs = append(pArgs, filter.SMFCode)
		idx++
	}
	if filter.JenisRawat == "RI" || filter.JenisRawat == "RJ" {
		pConds = append(pConds, fmt.Sprintf("c.jenis_rawat = $%d", idx))
		pArgs = append(pArgs, filter.JenisRawat)
		idx++
	}
	pWhere := ""
	if len(pConds) > 0 {
		pWhere = " WHERE " + strings.Join(pConds, " AND ")
	}

	pQuery := `
		SELECT p.kategori, p.penyebab, p.unit_asal, c.smf_code,
		       COALESCE(p.nilai_klaim, 0), p.nilai_klaim IS NULL,
		       p.tgl_umpan_balik, p.tenggat_internal, p.tgl_selesai,
		       COALESCE(p.jenis_pending, ''), COALESCE(p.sumber_penyebab, ''),
		       COALESCE(p.titik_pencegahan, ''), p.lama_penyelesaian_hari
		FROM claim_pendings p
		JOIN claims c ON c.no_sep = p.no_sep
	` + pWhere
	pRows, err := r.pool.Query(ctx, pQuery, pArgs...)
	if err != nil {
		return nil, nil, err
	}
	defer pRows.Close()

	var pendings []metrics.D03PendingItem
	for pRows.Next() {
		var it metrics.D03PendingItem
		if err := pRows.Scan(
			&it.Kategori, &it.Penyebab, &it.UnitAsal, &it.SMFCode,
			&it.NilaiKlaim, &it.NominalMissing,
			&it.TglUmpanBalik, &it.TenggatInternal, &it.TglSelesai,
			&it.JenisPending, &it.SumberPenyebab, &it.TitikPencegahan, &it.LamaPenyelesaianHari,
		); err != nil {
			return nil, nil, err
		}
		pendings = append(pendings, it)
	}
	if err := pRows.Err(); err != nil {
		return nil, nil, err
	}

	var dConds []string
	var dArgs []any
	dIdx := 1
	if filter.SMFCode != "" {
		dConds = append(dConds, fmt.Sprintf("smf_code = $%d", dIdx))
		dArgs = append(dArgs, filter.SMFCode)
		dIdx++
	}
	if filter.Tahun > 0 {
		dConds = append(dConds, fmt.Sprintf("(EXTRACT(YEAR FROM tgl_ajukan) = $%d OR status = 'PROSES')", dIdx))
		dArgs = append(dArgs, filter.Tahun)
		dIdx++
	}
	dWhere := ""
	if len(dConds) > 0 {
		dWhere = " WHERE " + strings.Join(dConds, " AND ")
	}
	dRows, err := r.pool.Query(ctx, `SELECT smf_code, tgl_ajukan, status, jumlah_kasus, nilai_diajukan FROM claim_disputes`+dWhere, dArgs...)
	if err != nil {
		return nil, nil, err
	}
	defer dRows.Close()

	var disputes []metrics.D03DisputeItem
	for dRows.Next() {
		var it metrics.D03DisputeItem
		if err := dRows.Scan(&it.SMFCode, &it.TglAjukan, &it.Status, &it.JumlahKasus, &it.NilaiDiajukan); err != nil {
			return nil, nil, err
		}
		disputes = append(disputes, it)
	}
	return pendings, disputes, dRows.Err()
}

func (r *PostgresRepository) QueryD04Claims(ctx context.Context, filter DashboardFilter) ([]metrics.D04RawClaim, error) {
	where, args := buildClaimFilterClause(filter, "tahun_pulang", "bulan_pulang")
	if where == "" {
		where = " WHERE TRUE"
	}
	q := `
		SELECT smf_code, tgl_pulang,
		       COUNT(*), COALESCE(SUM(COALESCE(NULLIF(tarif_inacbg, 0), biaya_riil_rs, 0)), 0)::BIGINT
		FROM claims
	` + where + `
		AND tgl_kirim_klaim IS NULL AND status_klaim = 'BELUM_KIRIM'
		GROUP BY smf_code, tgl_pulang
	`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D04RawClaim
	for rows.Next() {
		var c metrics.D04RawClaim
		if err := rows.Scan(&c.SMFCode, &c.TglPulang, &c.Count, &c.TarifINACBG); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) QueryD03RegistrationCoverage(ctx context.Context, filter DashboardFilter) (D03RegistrationCoverage, error) {
	where, args := buildClaimFilterClause(filter, "tahun_pulang", "bulan_pulang")
	if where == "" {
		where = " WHERE status_klaim = 'PENDING'"
	} else {
		where += " AND status_klaim = 'PENDING'"
	}
	var coverage D03RegistrationCoverage
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM claim_pendings p WHERE p.no_sep = c.no_sep))
		FROM claims c
	`+where, args...).Scan(&coverage.PendingSEP, &coverage.WithoutRegisterSEP)
	return coverage, err
}

func (r *PostgresRepository) QueryD05Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D05AuditRow, error) {
	auditFilter := DashboardFilter{Tahun: filter.Tahun, Bulan: filter.Bulan, SMFCode: filter.SMFCode}
	where, args := buildClaimFilterClause(auditFilter, "tahun", "bulan")
	q := `
		SELECT kode_koder, smf_code,
		       COALESCE(SUM(sampel), 0)::BIGINT,
		       COALESCE(SUM(benar), 0)::BIGINT,
		       COALESCE(SUM(salah_berdampak_tarif), 0)::BIGINT
		FROM v_coding_audit_register
	` + where + `
		GROUP BY kode_koder, smf_code
	`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D05AuditRow
	for rows.Next() {
		var row metrics.D05AuditRow
		if err := rows.Scan(&row.KodeKoder, &row.SMFCode, &row.Sampel, &row.Benar, &row.SalahBerdampakTarif); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) QueryD06D07Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D06RowInput, []metrics.D07RowInput, error) {
	where, args := buildClaimFilterClause(filter, "tahun_pulang", "bulan_pulang")
	const validTarifPair = "WHERE tarif_inacbg > 0 AND tarif_idrg > 0"
	q := `
		SELECT smf_code, COALESCE(severity_inacbg, ''), COALESCE(severity_idrg, ''),
		       COUNT(*), COUNT(*) FILTER (` + validTarifPair + `),
		       COALESCE(SUM(tarif_inacbg) FILTER (` + validTarifPair + `), 0)::BIGINT,
		       COALESCE(SUM(tarif_idrg) FILTER (` + validTarifPair + `), 0)::BIGINT
		FROM v_idrg_parallel_comparisons
	` + where + ` GROUP BY smf_code, severity_inacbg, severity_idrg`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var d06 []metrics.D06RowInput
	var d07 []metrics.D07RowInput
	for rows.Next() {
		var tarif metrics.D06RowInput
		var severity metrics.D07RowInput
		if err := rows.Scan(&tarif.SMFCode, &severity.SeverityINACBG, &severity.SeverityIDRG,
			&tarif.TotalSEP, &tarif.ParalelCount, &tarif.SumTarifINACBGParalel, &tarif.SumTarifIDRGSimulasi); err != nil {
			return nil, nil, err
		}
		severity.Count = tarif.TotalSEP
		d06 = append(d06, tarif)
		d07 = append(d07, severity)
	}
	return d06, d07, rows.Err()
}

// dpjpPeriodPredicate also feeds the operational register so it marks carry-over cases consistently.
func dpjpPeriodPredicate(tahun int, bulan *int, args []any) (string, []any) {
	terms := []string{"TRUE"}
	if tahun > 0 {
		args = append(args, tahun)
		terms = append(terms, fmt.Sprintf("EXTRACT(YEAR FROM waktu_query AT TIME ZONE 'Asia/Makassar') = $%d", len(args)))
	}
	if bulan != nil {
		args = append(args, *bulan)
		terms = append(terms, fmt.Sprintf("EXTRACT(MONTH FROM waktu_query AT TIME ZONE 'Asia/Makassar') = $%d", len(args)))
	}
	return "(" + strings.Join(terms, " AND ") + ")", args
}

func (r *PostgresRepository) QueryD08Queries(ctx context.Context, filter DashboardFilter) ([]metrics.D08QueryItem, error) {
	period, args := dpjpPeriodPredicate(filter.Tahun, filter.Bulan, nil)
	where := " WHERE (" + period + " OR waktu_jawab IS NULL)"
	if filter.SMFCode != "" {
		args = append(args, filter.SMFCode)
		where += fmt.Sprintf(" AND smf_code = $%d", len(args))
	}
	q := `
		SELECT kode_dpjp, smf_code, waktu_query, waktu_jawab, durasi_jam::float8, kode_berubah,
		       COALESCE(format_query, ''), NOT ` + period + `
		FROM dpjp_queries` + where
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D08QueryItem
	for rows.Next() {
		var it metrics.D08QueryItem
		if err := rows.Scan(&it.KodeDPJP, &it.SMFCode, &it.WaktuQuery, &it.WaktuJawab, &it.DurasiJam, &it.KodeBerubah, &it.FormatQuery, &it.OutsidePeriod); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ListClaimPendings(ctx context.Context, filter OperationalFilter, asOfDate time.Time) ([]ClaimPendingRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.SMFCode != "" {
		conds = append(conds, fmt.Sprintf("c.smf_code = $%d", idx))
		args = append(args, filter.SMFCode)
		idx++
	}
	if filter.Status != "" {
		conds = append(conds, fmt.Sprintf("p.hasil = $%d", idx))
		args = append(args, filter.Status)
		idx++
	}
	if filter.NoSEP != "" {
		conds = append(conds, fmt.Sprintf("p.no_sep = $%d", idx))
		args = append(args, filter.NoSEP)
		idx++
	}
	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("EXTRACT(YEAR FROM p.tgl_umpan_balik) = $%d", idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("EXTRACT(MONTH FROM p.tgl_umpan_balik) = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	q := `
		SELECT p.id, p.no_sep, c.smf_code, to_char(p.tgl_umpan_balik, 'YYYY-MM-DD'),
		       p.kategori, p.penyebab, p.unit_asal, p.nilai_klaim, p.pic_user_id, p.pic_name,
		       to_char(p.tenggat_internal, 'YYYY-MM-DD'),
		       to_char(p.tenggat_telaah_dpjp, 'YYYY-MM-DD'),
		       to_char(p.tgl_selesai, 'YYYY-MM-DD'),
		       p.hasil, COALESCE(p.catatan, ''),
		       p.jenis_pending, p.sumber_penyebab, p.titik_pencegahan,
		       COALESCE(p.pelajaran_untuk_tim, ''), p.lama_penyelesaian_hari,
		       p.created_by, p.created_at, p.updated_at
		FROM claim_pendings p
		JOIN claims c ON c.no_sep = p.no_sep
	` + where + ` ORDER BY p.id DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ClaimPendingRecord
	for rows.Next() {
		var rec ClaimPendingRecord
		if err := rows.Scan(
			&rec.ID, &rec.NoSEP, &rec.SMFCode, &rec.TglUmpanBalik,
			&rec.Kategori, &rec.Penyebab, &rec.UnitAsal, &rec.NilaiKlaim, &rec.PICUserID, &rec.PICName,
			&rec.TenggatInternal, &rec.TenggatTelaahDPJP, &rec.TglSelesai,
			&rec.Hasil, &rec.Catatan,
			&rec.JenisPending, &rec.SumberPenyebab, &rec.TitikPencegahan,
			&rec.PelajaranUntukTim, &rec.LamaPenyelesaianHari,
			&rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, enrichPendingOverdue(rec, asOfDate))
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetClaimPendingByID(ctx context.Context, id int64, asOfDate time.Time) (*ClaimPendingRecord, error) {
	const q = `
		SELECT p.id, p.no_sep, c.smf_code, to_char(p.tgl_umpan_balik, 'YYYY-MM-DD'),
		       p.kategori, p.penyebab, p.unit_asal, p.nilai_klaim, p.pic_user_id, p.pic_name,
		       to_char(p.tenggat_internal, 'YYYY-MM-DD'),
		       to_char(p.tenggat_telaah_dpjp, 'YYYY-MM-DD'),
		       to_char(p.tgl_selesai, 'YYYY-MM-DD'),
		       p.hasil, COALESCE(p.catatan, ''),
		       p.jenis_pending, p.sumber_penyebab, p.titik_pencegahan,
		       COALESCE(p.pelajaran_untuk_tim, ''), p.lama_penyelesaian_hari,
		       p.created_by, p.created_at, p.updated_at
		FROM claim_pendings p
		JOIN claims c ON c.no_sep = p.no_sep
		WHERE p.id = $1
	`
	var rec ClaimPendingRecord
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&rec.ID, &rec.NoSEP, &rec.SMFCode, &rec.TglUmpanBalik,
		&rec.Kategori, &rec.Penyebab, &rec.UnitAsal, &rec.NilaiKlaim, &rec.PICUserID, &rec.PICName,
		&rec.TenggatInternal, &rec.TenggatTelaahDPJP, &rec.TglSelesai,
		&rec.Hasil, &rec.Catatan,
		&rec.JenisPending, &rec.SumberPenyebab, &rec.TitikPencegahan,
		&rec.PelajaranUntukTim, &rec.LamaPenyelesaianHari,
		&rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rec = enrichPendingOverdue(rec, asOfDate)
	return &rec, nil
}

func (r *PostgresRepository) CreateClaimPending(ctx context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error) {
	const q = `
		INSERT INTO claim_pendings (
			no_sep, tgl_umpan_balik, kategori, penyebab, unit_asal, nilai_klaim,
			pic_user_id, pic_name, tenggat_internal, tenggat_telaah_dpjp, tgl_selesai,
			hasil, catatan, jenis_pending, sumber_penyebab, titik_pencegahan,
			pelajaran_untuk_tim, created_by
		) VALUES ($1,$2::date,$3,$4,$5,$6,$7,$8,$9::date,$10::date,$11::date,$12,$13,$14,$15,$16,NULLIF($17, ''),$18)
		RETURNING id, lama_penyelesaian_hari, created_at, updated_at
	`
	if rec.Hasil == "" {
		rec.Hasil = "TERBUKA"
	}
	err := r.pool.QueryRow(ctx, q,
		rec.NoSEP, rec.TglUmpanBalik, rec.Kategori, rec.Penyebab, rec.UnitAsal, rec.NilaiKlaim,
		rec.PICUserID, rec.PICName, rec.TenggatInternal, rec.TenggatTelaahDPJP, rec.TglSelesai,
		rec.Hasil, rec.Catatan, rec.JenisPending, rec.SumberPenyebab, rec.TitikPencegahan,
		rec.PelajaranUntukTim, rec.CreatedBy,
	).Scan(&rec.ID, &rec.LamaPenyelesaianHari, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return ClaimPendingRecord{}, err
	}
	return enrichPendingOverdue(rec, time.Now().UTC()), nil
}

func (r *PostgresRepository) UpdateClaimPending(ctx context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error) {
	const q = `
		UPDATE claim_pendings SET
			tgl_selesai = $2::date,
			hasil = $3,
			catatan = $4,
			pic_name = $5,
			penyebab = $6,
			unit_asal = $7,
			jenis_pending = $8,
			sumber_penyebab = $9,
			titik_pencegahan = $10,
			pelajaran_untuk_tim = NULLIF($11, ''),
			updated_at = NOW()
		WHERE id = $1
		RETURNING lama_penyelesaian_hari, updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.ID, rec.TglSelesai, rec.Hasil, rec.Catatan, rec.PICName,
		rec.Penyebab, rec.UnitAsal, rec.JenisPending, rec.SumberPenyebab,
		rec.TitikPencegahan, rec.PelajaranUntukTim,
	).Scan(&rec.LamaPenyelesaianHari, &rec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClaimPendingRecord{}, ErrNotFound
	}
	if err != nil {
		return ClaimPendingRecord{}, err
	}
	return enrichPendingOverdue(rec, time.Now().UTC()), nil
}

func (r *PostgresRepository) ListClaimDisputes(ctx context.Context, filter OperationalFilter) ([]ClaimDisputeRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.SMFCode != "" {
		conds = append(conds, fmt.Sprintf("smf_code = $%d", idx))
		args = append(args, filter.SMFCode)
		idx++
	}
	if filter.Status != "" {
		conds = append(conds, fmt.Sprintf("status = $%d", idx))
		args = append(args, filter.Status)
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	q := `
		SELECT id, no_sep, to_char(tgl_ajukan, 'YYYY-MM-DD'), pokok_perbedaan, smf_code,
		       jumlah_kasus, nilai_diajukan, tingkat, status, nilai_disetujui,
		       to_char(tgl_keputusan, 'YYYY-MM-DD'), created_by, created_at, updated_at
		FROM claim_disputes
	` + where + ` ORDER BY id DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ClaimDisputeRecord
	for rows.Next() {
		var rec ClaimDisputeRecord
		if err := rows.Scan(
			&rec.ID, &rec.NoSEP, &rec.TglAjukan, &rec.PokokPerbedaan, &rec.SMFCode,
			&rec.JumlahKasus, &rec.NilaiDiajukan, &rec.Tingkat, &rec.Status, &rec.NilaiDisetujui,
			&rec.TglKeputusan, &rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetClaimDisputeByID(ctx context.Context, id int64) (*ClaimDisputeRecord, error) {
	const q = `
		SELECT id, no_sep, to_char(tgl_ajukan, 'YYYY-MM-DD'), pokok_perbedaan, smf_code,
		       jumlah_kasus, nilai_diajukan, tingkat, status, nilai_disetujui,
		       to_char(tgl_keputusan, 'YYYY-MM-DD'), created_by, created_at, updated_at
		FROM claim_disputes
		WHERE id = $1
	`
	var rec ClaimDisputeRecord
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&rec.ID, &rec.NoSEP, &rec.TglAjukan, &rec.PokokPerbedaan, &rec.SMFCode,
		&rec.JumlahKasus, &rec.NilaiDiajukan, &rec.Tingkat, &rec.Status, &rec.NilaiDisetujui,
		&rec.TglKeputusan, &rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PostgresRepository) CreateClaimDispute(ctx context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error) {
	const q = `
		INSERT INTO claim_disputes (
			no_sep, tgl_ajukan, pokok_perbedaan, smf_code, jumlah_kasus,
			nilai_diajukan, tingkat, status, nilai_disetujui, tgl_keputusan, created_by
		) VALUES ($1,$2::date,$3,$4,$5,$6,$7,$8,$9,$10::date,$11)
		RETURNING id, created_at, updated_at
	`
	if rec.Status == "" {
		rec.Status = "PROSES"
	}
	if rec.JumlahKasus <= 0 {
		rec.JumlahKasus = 1
	}
	err := r.pool.QueryRow(ctx, q,
		rec.NoSEP, rec.TglAjukan, rec.PokokPerbedaan, rec.SMFCode, rec.JumlahKasus,
		rec.NilaiDiajukan, rec.Tingkat, rec.Status, rec.NilaiDisetujui, rec.TglKeputusan, rec.CreatedBy,
	).Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt)
	return rec, err
}

func (r *PostgresRepository) UpdateClaimDispute(ctx context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error) {
	const q = `
		UPDATE claim_disputes SET
			status = $2,
			nilai_disetujui = $3,
			tgl_keputusan = $4::date,
			tingkat = $5,
			updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`
	err := r.pool.QueryRow(ctx, q, rec.ID, rec.Status, rec.NilaiDisetujui, rec.TglKeputusan, rec.Tingkat).Scan(&rec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClaimDisputeRecord{}, ErrNotFound
	}
	return rec, err
}

func marshalOpsiJawaban(opsi []string) ([]byte, error) {
	if len(opsi) == 0 {
		return nil, nil
	}
	return json.Marshal(opsi)
}

func unmarshalOpsiJawaban(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

const dpjpVerificationProjection = `parent_query_id,
	(SELECT child.id FROM dpjp_queries child WHERE child.parent_query_id = dpjp_queries.id) AS follow_up_query_id,
	COALESCE((SELECT c.jenis_rawat FROM claims c WHERE c.no_sep = dpjp_queries.no_sep), '') AS jenis_rawat,
	(SELECT jsonb_build_object('id', v.id, 'hasil', v.outcome, 'waktu_verifikasi', v.verified_at)
	 FROM dpjp_query_verifications v WHERE v.id = dpjp_queries.last_verification_id) AS latest_verification`

func (r *PostgresRepository) ListDPJPQueries(ctx context.Context, filter OperationalFilter, slaHours int) ([]DPJPQueryRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.SMFCode != "" {
		conds = append(conds, fmt.Sprintf("smf_code = $%d", idx))
		args = append(args, filter.SMFCode)
		idx++
	}
	if filter.NoSEP != "" {
		conds = append(conds, fmt.Sprintf("no_sep = $%d", idx))
		args = append(args, filter.NoSEP)
		idx++
	}
	period, args := dpjpPeriodPredicate(filter.Tahun, filter.Bulan, args)
	conds = append(conds, "("+period+" OR waktu_jawab IS NULL)")
	where := " WHERE " + strings.Join(conds, " AND ")
	q := `
		SELECT id, no_sep, waktu_query, smf_code, kode_dpjp, isu,
		       format_query, fakta_klinis, opsi_jawaban, jawaban_dpjp, etika_netral_confirmed,
		       waktu_jawab, kode_berubah, durasi_jam::float8, created_by, created_at, updated_at, dpjp_user_id, dpjp_khanza_code, dpjp_assigned_at, dpjp_sent_at, dpjp_opened_at, dpjp_response,
		       ` + dpjpVerificationProjection + `, NOT ` + period + `
		FROM dpjp_queries
	` + where + ` ORDER BY dpjp_queries.id DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DPJPQueryRecord
	for rows.Next() {
		var rec DPJPQueryRecord
		var opsiRaw []byte
		if err := rows.Scan(
			&rec.ID, &rec.NoSEP, &rec.WaktuQuery, &rec.SMFCode, &rec.KodeDPJP, &rec.Isu,
			&rec.FormatQuery, &rec.FaktaKlinis, &opsiRaw, &rec.JawabanDPJP, &rec.EtikaNetralConfirmed,
			&rec.WaktuJawab, &rec.KodeBerubah, &rec.DurasiJam, &rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt, &rec.DPJPUserID, &rec.DPJPKhanzaCode, &rec.DPJPAssignedAt, &rec.DPJPSentAt, &rec.DPJPOpenedAt, &rec.DPJPResponse,
			&rec.ParentQueryID, &rec.FollowUpQueryID, &rec.JenisRawat, &rec.LatestVerification, &rec.OutsidePeriod,
		); err != nil {
			return nil, err
		}
		opsi, err := unmarshalOpsiJawaban(opsiRaw)
		if err != nil {
			return nil, err
		}
		rec.OpsiJawaban = opsi
		out = append(out, enrichDPJPQuery(rec, slaHours))
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetDPJPQueryByID(ctx context.Context, id int64, slaHours int) (*DPJPQueryRecord, error) {
	const q = `
		SELECT id, no_sep, waktu_query, smf_code, kode_dpjp, isu,
		       format_query, fakta_klinis, opsi_jawaban, jawaban_dpjp, etika_netral_confirmed,
		       waktu_jawab, kode_berubah, durasi_jam::float8, created_by, created_at, updated_at,
		       dpjp_user_id, dpjp_khanza_code, dpjp_assigned_at, dpjp_sent_at, dpjp_opened_at, dpjp_response,
		       ` + dpjpVerificationProjection + `
		FROM dpjp_queries
		WHERE id = $1
	`
	var rec DPJPQueryRecord
	var opsiRaw []byte
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&rec.ID, &rec.NoSEP, &rec.WaktuQuery, &rec.SMFCode, &rec.KodeDPJP, &rec.Isu,
		&rec.FormatQuery, &rec.FaktaKlinis, &opsiRaw, &rec.JawabanDPJP, &rec.EtikaNetralConfirmed,
		&rec.WaktuJawab, &rec.KodeBerubah, &rec.DurasiJam, &rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt, &rec.DPJPUserID, &rec.DPJPKhanzaCode, &rec.DPJPAssignedAt, &rec.DPJPSentAt, &rec.DPJPOpenedAt, &rec.DPJPResponse,
		&rec.ParentQueryID, &rec.FollowUpQueryID, &rec.JenisRawat, &rec.LatestVerification,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	opsi, err := unmarshalOpsiJawaban(opsiRaw)
	if err != nil {
		return nil, err
	}
	rec.OpsiJawaban = opsi
	rec = enrichDPJPQuery(rec, slaHours)
	return &rec, nil
}

func (r *PostgresRepository) CreateDPJPQuery(ctx context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error) {
	const q = `
		INSERT INTO dpjp_queries (
			no_sep, waktu_query, smf_code, kode_dpjp, isu,
			format_query, fakta_klinis, opsi_jawaban, jawaban_dpjp, etika_netral_confirmed,
			waktu_jawab, kode_berubah, created_by, parent_query_id
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id, durasi_jam::float8, created_at, updated_at
	`
	if rec.WaktuQuery.IsZero() {
		rec.WaktuQuery = time.Now().UTC()
	}
	opsiRaw, err := marshalOpsiJawaban(rec.OpsiJawaban)
	if err != nil {
		return DPJPQueryRecord{}, err
	}
	insert := func(db interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}) error {
		return db.QueryRow(ctx, q,
			rec.NoSEP, rec.WaktuQuery, rec.SMFCode, rec.KodeDPJP, rec.Isu,
			rec.FormatQuery, rec.FaktaKlinis, opsiRaw, rec.JawabanDPJP, rec.EtikaNetralConfirmed,
			rec.WaktuJawab, rec.KodeBerubah, rec.CreatedBy, rec.ParentQueryID,
		).Scan(&rec.ID, &rec.DurasiJam, &rec.CreatedAt, &rec.UpdatedAt)
	}
	if rec.ParentQueryID == nil {
		err = insert(r.pool)
	} else {
		err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			var outcome *string
			err := tx.QueryRow(ctx, `SELECT v.outcome
				FROM dpjp_queries p LEFT JOIN dpjp_query_verifications v ON v.id = p.last_verification_id
				WHERE p.id = $1 AND p.no_sep = $2 AND p.smf_code = $3 FOR UPDATE OF p`,
				*rec.ParentQueryID, rec.NoSEP, rec.SMFCode).Scan(&outcome)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if outcome == nil || *outcome != DPJPReviewClarification {
				return ErrInvalidState
			}
			var hasChild bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM dpjp_queries WHERE parent_query_id = $1)`,
				*rec.ParentQueryID).Scan(&hasChild); err != nil {
				return err
			}
			if hasChild {
				return ErrConflict
			}
			return insert(tx)
		})
	}
	if err != nil {
		return DPJPQueryRecord{}, err
	}
	return enrichDPJPQuery(rec, slaHours), nil
}

func (r *PostgresRepository) UpdateDPJPQuery(ctx context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error) {
	const q = `
		UPDATE dpjp_queries SET
			waktu_jawab = CASE WHEN dpjp_user_id IS NULL AND last_verification_id IS NULL THEN $2 ELSE waktu_jawab END,
			kode_berubah = $3,
			isu = CASE WHEN dpjp_opened_at IS NULL AND last_verification_id IS NULL THEN $4 ELSE isu END,
			format_query = CASE WHEN dpjp_opened_at IS NULL AND last_verification_id IS NULL THEN $5 ELSE format_query END,
			fakta_klinis = CASE WHEN dpjp_opened_at IS NULL AND last_verification_id IS NULL THEN $6 ELSE fakta_klinis END,
			opsi_jawaban = CASE WHEN dpjp_opened_at IS NULL AND last_verification_id IS NULL THEN $7 ELSE opsi_jawaban END,
			jawaban_dpjp = CASE WHEN dpjp_user_id IS NULL AND last_verification_id IS NULL THEN $8 ELSE jawaban_dpjp END,
			etika_netral_confirmed = CASE WHEN dpjp_opened_at IS NULL AND last_verification_id IS NULL THEN $9 ELSE etika_netral_confirmed END,
			updated_at = NOW()
		WHERE id = $1
		RETURNING durasi_jam::float8, updated_at, waktu_jawab, jawaban_dpjp, dpjp_user_id, dpjp_khanza_code, dpjp_assigned_at, dpjp_sent_at, dpjp_opened_at, dpjp_response
	`
	opsiRaw, err := marshalOpsiJawaban(rec.OpsiJawaban)
	if err != nil {
		return DPJPQueryRecord{}, err
	}
	err = r.pool.QueryRow(ctx, q,
		rec.ID, rec.WaktuJawab, rec.KodeBerubah, rec.Isu,
		rec.FormatQuery, rec.FaktaKlinis, opsiRaw, rec.JawabanDPJP, rec.EtikaNetralConfirmed,
	).Scan(&rec.DurasiJam, &rec.UpdatedAt, &rec.WaktuJawab, &rec.JawabanDPJP, &rec.DPJPUserID, &rec.DPJPKhanzaCode, &rec.DPJPAssignedAt, &rec.DPJPSentAt, &rec.DPJPOpenedAt, &rec.DPJPResponse)
	if errors.Is(err, pgx.ErrNoRows) {
		return DPJPQueryRecord{}, ErrNotFound
	}
	if err != nil {
		return DPJPQueryRecord{}, err
	}
	return enrichDPJPQuery(rec, slaHours), nil
}

func (r *PostgresRepository) ListCodingAudits(ctx context.Context, filter OperationalFilter) ([]CodingAuditRecord, error) {
	var conds []string
	var args []any
	idx := 1
	if filter.SMFCode != "" {
		conds = append(conds, fmt.Sprintf("smf_code = $%d", idx))
		args = append(args, filter.SMFCode)
		idx++
	}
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
		SELECT id, tahun, bulan, kode_koder, smf_code, sampel, benar, salah_berdampak_tarif,
		       COALESCE(kesalahan_utama, ''), audited_by, created_at, updated_at, sumber, dampak_belum_dinilai
		FROM v_coding_audit_register
	` + where + ` ORDER BY updated_at DESC, id DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CodingAuditRecord
	for rows.Next() {
		var rec CodingAuditRecord
		if err := rows.Scan(
			&rec.ID, &rec.Tahun, &rec.Bulan, &rec.KodeKoder, &rec.SMFCode,
			&rec.Sampel, &rec.Benar, &rec.SalahBerdampakTarif,
			&rec.KesalahanUtama, &rec.AuditedBy, &rec.CreatedAt, &rec.UpdatedAt, &rec.Source, &rec.DampakBelumDinilai,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateCodingAudit(ctx context.Context, rec CodingAuditRecord) (CodingAuditRecord, error) {
	const q = `
		INSERT INTO coding_audits (
			tahun, bulan, kode_koder, smf_code, sampel, benar, salah_berdampak_tarif, kesalahan_utama, audited_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (tahun, bulan, kode_koder, smf_code) DO UPDATE SET
			sampel = EXCLUDED.sampel,
			benar = EXCLUDED.benar,
			salah_berdampak_tarif = EXCLUDED.salah_berdampak_tarif,
			kesalahan_utama = EXCLUDED.kesalahan_utama,
			audited_by = EXCLUDED.audited_by,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`
	rec.Source = "MANUAL"
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := lockCodingAuditWrites(ctx, tx); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM coding_audit_cases WHERE (tahun,bulan,kode_koder,smf_code)=($1,$2,upper($3),$4)
				AND hasil<>'DRAFT' AND tujuan='RUTIN_MANUAL'
			UNION ALL
			SELECT 1 FROM v_coding_audit_sample_members WHERE (tahun,bulan,kode_koder,smf_code)=($1,$2,upper($3),$4)
		)`,
			rec.Tahun, rec.Bulan, rec.KodeKoder, rec.SMFCode).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrCodingAuditMixedSource
		}

		var existingKoder string
		err := tx.QueryRow(ctx, `SELECT kode_koder FROM coding_audits
			WHERE tahun=$1 AND bulan=$2 AND upper(kode_koder)=upper($3) AND smf_code=$4
			ORDER BY (kode_koder=$3) DESC,id LIMIT 1`, rec.Tahun, rec.Bulan, rec.KodeKoder, rec.SMFCode).Scan(&existingKoder)
		if err == nil {
			rec.KodeKoder = existingKoder
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		return tx.QueryRow(ctx, q,
			rec.Tahun, rec.Bulan, rec.KodeKoder, rec.SMFCode,
			rec.Sampel, rec.Benar, rec.SalahBerdampakTarif, rec.KesalahanUtama, rec.AuditedBy,
		).Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt)
	})
	return rec, err
}

const idrgParallelBaselineSQL = `c.no_sep, c.smf_code, c.jenis_rawat, to_char(c.tgl_pulang, 'YYYY-MM-DD'),
	COALESCE(c.ina_cbg_code, ''),
	CASE WHEN COALESCE(c.eklaim_coding #>> '{ina_cbg,state}', '') = 'UNGROUPABLE'
		OR COALESCE(c.ina_cbg_code, '') LIKE 'X%' THEN '' ELSE COALESCE(c.severity_inacbg, '') END,
	CASE WHEN COALESCE(c.eklaim_coding #>> '{ina_cbg,state}', '') = 'UNGROUPABLE'
		OR COALESCE(c.ina_cbg_code, '') LIKE 'X%' THEN 0 ELSE c.tarif_inacbg END`

func (b *IDRGParallelBaseline) scanFields() []any {
	return []any{&b.NoSEP, &b.SMFCode, &b.JenisRawat, &b.TglPulang, &b.INACBGCode, &b.SeverityINACBG, &b.TarifINACBG}
}

func (r *PostgresRepository) ListIDRGParallelCases(ctx context.Context, filter DashboardFilter, noSEP string) ([]IDRGParallelRecord, error) {
	where, args := buildClaimFilterClause(filter, "tahun_pulang", "bulan_pulang")
	if noSEP != "" {
		if where == "" {
			where = " WHERE TRUE"
		}
		args = append(args, noSEP)
		where += fmt.Sprintf(" AND c.no_sep = $%d", len(args))
	}
	q := `
		SELECT ` + idrgParallelBaselineSQL + `, ip.id, COALESCE(ip.idrg_code, ''),
		       COALESCE(ip.severity_idrg, ''), ip.tarif_idrg_simulasi, ip.status,
		       ip.penyebab_beda, COALESCE(ip.catatan, ''), ip.coded_by, ip.created_at, ip.updated_at
		FROM idrg_parallel_cases ip
		JOIN claims c ON c.no_sep = ip.no_sep
	` + where + ` ORDER BY ip.id DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]IDRGParallelRecord, 0)
	for rows.Next() {
		var rec IDRGParallelRecord
		fields := append(rec.scanFields(), &rec.ID, &rec.IDRGCode, &rec.SeverityIDRG,
			&rec.TarifIDRGSimulasi, &rec.Status, &rec.PenyebabBeda, &rec.Catatan,
			&rec.CodedBy, &rec.CreatedAt, &rec.UpdatedAt)
		if err := rows.Scan(fields...); err != nil {
			return nil, err
		}
		rec.setComparisons()
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetIDRGParallelDetail(ctx context.Context, noSEP, smfScope string) (IDRGParallelDetail, error) {
	var detail IDRGParallelDetail
	var result IDRGEKlaimGrouping
	var syncedAt, readAt *time.Time
	var coding EKlaimCodingDetail
	q := `SELECT ` + idrgParallelBaselineSQL + `, COALESCE(c.idrg_code, ''),
	             COALESCE(c.severity_idrg, ''), c.tarif_idrg_simulasi, c.idrg_eklaim_synced_at, c.eklaim_coding, c.eklaim_coding_read_at
	      FROM claims c WHERE c.no_sep = $1 AND ($2 = '' OR c.smf_code = $2)`
	err := r.pool.QueryRow(ctx, q, noSEP, smfScope).Scan(append(detail.scanFields(),
		&result.IDRGCode, &result.SeverityIDRG, &result.TarifIDRGSimulasi, &syncedAt, &coding.ClaimCoding, &readAt)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return IDRGParallelDetail{}, ErrNotFound
	}
	if err != nil {
		return IDRGParallelDetail{}, err
	}
	if readAt != nil {
		coding.ReadAt = *readAt
		detail.Coding = &coding
	}
	if syncedAt != nil && !coding.IDRG.Ungroupable() && !eklaim.InvalidIDRGCode(result.IDRGCode) {
		result.SyncedAt = *syncedAt
		detail.EKlaim = &result
	}
	populateIDRGParallel510x(&detail, nil)
	records, err := r.ListIDRGParallelCases(ctx, DashboardFilter{SMFCode: smfScope}, noSEP)
	if err != nil {
		return IDRGParallelDetail{}, err
	}
	if len(records) > 0 {
		detail.Record = &records[0]
	}
	return detail, nil
}

func (r *PostgresRepository) UpsertIDRGParallelCase(ctx context.Context, rec IDRGParallelRecord, smfScope string) (IDRGParallelRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return IDRGParallelRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx, `
		SELECT `+idrgParallelBaselineSQL+`
		FROM claims c WHERE c.no_sep = $1 AND ($2 = '' OR c.smf_code = $2)
		FOR SHARE
	`, rec.NoSEP, smfScope).Scan(rec.scanFields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return IDRGParallelRecord{}, ErrNotFound
	}
	if err != nil {
		return IDRGParallelRecord{}, err
	}
	rec.setComparisons()
	if rec.Status == IDRGParallelReady && !rec.canCompare() {
		return IDRGParallelRecord{}, ErrInvalidState
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO idrg_parallel_cases
		    (no_sep, idrg_code, severity_idrg, tarif_idrg_simulasi, status, penyebab_beda, catatan, coded_by)
		VALUES ($1,NULLIF($2,''),NULLIF($3,''),$4,$5,$6,$7,$8)
		ON CONFLICT (no_sep) DO UPDATE SET
			idrg_code = EXCLUDED.idrg_code,
			severity_idrg = EXCLUDED.severity_idrg,
			tarif_idrg_simulasi = EXCLUDED.tarif_idrg_simulasi,
			status = EXCLUDED.status,
			penyebab_beda = EXCLUDED.penyebab_beda,
			catatan = EXCLUDED.catatan,
			coded_by = EXCLUDED.coded_by,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, rec.NoSEP, rec.IDRGCode, rec.SeverityIDRG, rec.TarifIDRGSimulasi, rec.Status,
		rec.PenyebabBeda, rec.Catatan, rec.CodedBy).Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return IDRGParallelRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return IDRGParallelRecord{}, err
	}
	return rec, nil
}
