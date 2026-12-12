package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/rsas/gocasemix/backend/internal/metrics"
)

func (r *PostgresRepository) ListCodingSelfAudits(ctx context.Context, filter SelfAuditFilter) ([]CodingSelfAuditRecord, error) {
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
	if filter.Bulan != nil {
		conds = append(conds, fmt.Sprintf("bulan = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	if filter.KodeKoder != "" {
		conds = append(conds, fmt.Sprintf("UPPER(kode_koder) = UPPER($%d)", idx))
		args = append(args, filter.KodeKoder)
		idx++
	}
	if filter.StatusPreSubmit != "" {
		conds = append(conds, fmt.Sprintf("status_pre_submit = $%d", idx))
		args = append(args, strings.ToUpper(filter.StatusPreSubmit))
		idx++
	}
	if filter.NoSEP != "" {
		conds = append(conds, fmt.Sprintf("no_sep = $%d", idx))
		args = append(args, filter.NoSEP)
		idx++
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, no_sep, TO_CHAR(tgl_audit, 'YYYY-MM-DD'), tahun::int, bulan::int, smf_code, kode_koder,
		       cek_du_konsisten, cek_ds_berbukti, cek_ds_tidak_terlewat, cek_spesifik_query,
		       cek_kamus_im_benar, cek_prosedur_sesuai, cek_berkas_lengkap, cek_grouper_wajar,
		       jumlah_temuan::int, COALESCE(catatan_pembelajaran, ''), status_pre_submit,
		       audited_by, created_at, updated_at
		FROM coding_self_audits
	` + where + ` ORDER BY tgl_audit DESC, id DESC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CodingSelfAuditRecord, 0)
	for rows.Next() {
		var rec CodingSelfAuditRecord
		if err := rows.Scan(
			&rec.ID, &rec.NoSEP, &rec.TglAudit, &rec.Tahun, &rec.Bulan, &rec.SMFCode, &rec.KodeKoder,
			&rec.CekDUKonsisten, &rec.CekDSBerbukti, &rec.CekDSTidakTerlewat, &rec.CekSpesifikQuery,
			&rec.CekKamusIMBenar, &rec.CekProsedurSesuai, &rec.CekBerkasLengkap, &rec.CekGrouperWajar,
			&rec.JumlahTemuan, &rec.CatatanPembelajaran, &rec.StatusPreSubmit,
			&rec.AuditedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetCodingSelfAuditByID(ctx context.Context, id int64) (*CodingSelfAuditRecord, error) {
	const q = `
		SELECT id, no_sep, TO_CHAR(tgl_audit, 'YYYY-MM-DD'), tahun::int, bulan::int, smf_code, kode_koder,
		       cek_du_konsisten, cek_ds_berbukti, cek_ds_tidak_terlewat, cek_spesifik_query,
		       cek_kamus_im_benar, cek_prosedur_sesuai, cek_berkas_lengkap, cek_grouper_wajar,
		       jumlah_temuan::int, COALESCE(catatan_pembelajaran, ''), status_pre_submit,
		       audited_by, created_at, updated_at
		FROM coding_self_audits
		WHERE id = $1
	`
	var rec CodingSelfAuditRecord
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&rec.ID, &rec.NoSEP, &rec.TglAudit, &rec.Tahun, &rec.Bulan, &rec.SMFCode, &rec.KodeKoder,
		&rec.CekDUKonsisten, &rec.CekDSBerbukti, &rec.CekDSTidakTerlewat, &rec.CekSpesifikQuery,
		&rec.CekKamusIMBenar, &rec.CekProsedurSesuai, &rec.CekBerkasLengkap, &rec.CekGrouperWajar,
		&rec.JumlahTemuan, &rec.CatatanPembelajaran, &rec.StatusPreSubmit,
		&rec.AuditedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PostgresRepository) UpsertCodingSelfAudit(ctx context.Context, rec CodingSelfAuditRecord) (CodingSelfAuditRecord, error) {
	rec = enrichSelfAuditRecord(rec)
	const q = `
		INSERT INTO coding_self_audits (
			no_sep, tgl_audit, smf_code, kode_koder,
			cek_du_konsisten, cek_ds_berbukti, cek_ds_tidak_terlewat, cek_spesifik_query,
			cek_kamus_im_benar, cek_prosedur_sesuai, cek_berkas_lengkap, cek_grouper_wajar,
			catatan_pembelajaran, status_pre_submit, audited_by
		) VALUES (
			$1, $2::date, $3, $4,
			$5, $6, $7, $8,
			$9, $10, $11, $12,
			NULLIF($13, ''), $14, $15
		)
		ON CONFLICT (no_sep) DO UPDATE SET
			tgl_audit             = EXCLUDED.tgl_audit,
			smf_code              = EXCLUDED.smf_code,
			kode_koder            = EXCLUDED.kode_koder,
			cek_du_konsisten      = EXCLUDED.cek_du_konsisten,
			cek_ds_berbukti       = EXCLUDED.cek_ds_berbukti,
			cek_ds_tidak_terlewat = EXCLUDED.cek_ds_tidak_terlewat,
			cek_spesifik_query    = EXCLUDED.cek_spesifik_query,
			cek_kamus_im_benar    = EXCLUDED.cek_kamus_im_benar,
			cek_prosedur_sesuai   = EXCLUDED.cek_prosedur_sesuai,
			cek_berkas_lengkap    = EXCLUDED.cek_berkas_lengkap,
			cek_grouper_wajar     = EXCLUDED.cek_grouper_wajar,
			catatan_pembelajaran  = EXCLUDED.catatan_pembelajaran,
			status_pre_submit     = EXCLUDED.status_pre_submit,
			audited_by            = EXCLUDED.audited_by,
			updated_at            = NOW()
		RETURNING id, TO_CHAR(tgl_audit, 'YYYY-MM-DD'), tahun::int, bulan::int,
		          jumlah_temuan::int, COALESCE(catatan_pembelajaran, ''), created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.NoSEP, rec.TglAudit, rec.SMFCode, rec.KodeKoder,
		rec.CekDUKonsisten, rec.CekDSBerbukti, rec.CekDSTidakTerlewat, rec.CekSpesifikQuery,
		rec.CekKamusIMBenar, rec.CekProsedurSesuai, rec.CekBerkasLengkap, rec.CekGrouperWajar,
		rec.CatatanPembelajaran, rec.StatusPreSubmit, rec.AuditedBy,
	).Scan(
		&rec.ID, &rec.TglAudit, &rec.Tahun, &rec.Bulan,
		&rec.JumlahTemuan, &rec.CatatanPembelajaran, &rec.CreatedAt, &rec.UpdatedAt,
	)
	return rec, err
}

func (r *PostgresRepository) UpdateCodingSelfAudit(ctx context.Context, rec CodingSelfAuditRecord) (CodingSelfAuditRecord, error) {
	rec = enrichSelfAuditRecord(rec)
	const q = `
		UPDATE coding_self_audits SET
			tgl_audit             = $2::date,
			kode_koder            = $3,
			cek_du_konsisten      = $4,
			cek_ds_berbukti       = $5,
			cek_ds_tidak_terlewat = $6,
			cek_spesifik_query    = $7,
			cek_kamus_im_benar    = $8,
			cek_prosedur_sesuai   = $9,
			cek_berkas_lengkap    = $10,
			cek_grouper_wajar     = $11,
			catatan_pembelajaran  = NULLIF($12, ''),
			status_pre_submit     = $13,
			audited_by            = $14,
			updated_at            = NOW()
		WHERE id = $1
		RETURNING no_sep, TO_CHAR(tgl_audit, 'YYYY-MM-DD'), tahun::int, bulan::int, smf_code,
		          jumlah_temuan::int, COALESCE(catatan_pembelajaran, ''), created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, q,
		rec.ID, rec.TglAudit, rec.KodeKoder,
		rec.CekDUKonsisten, rec.CekDSBerbukti, rec.CekDSTidakTerlewat, rec.CekSpesifikQuery,
		rec.CekKamusIMBenar, rec.CekProsedurSesuai, rec.CekBerkasLengkap, rec.CekGrouperWajar,
		rec.CatatanPembelajaran, rec.StatusPreSubmit, rec.AuditedBy,
	).Scan(
		&rec.NoSEP, &rec.TglAudit, &rec.Tahun, &rec.Bulan, &rec.SMFCode,
		&rec.JumlahTemuan, &rec.CatatanPembelajaran, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CodingSelfAuditRecord{}, ErrNotFound
	}
	return rec, err
}

func (r *PostgresRepository) DeleteCodingSelfAudit(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM coding_self_audits WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) QueryCodingSelfAuditSummary(ctx context.Context, filter SelfAuditFilter) (metrics.SelfAuditSummary, error) {
	items, err := r.ListCodingSelfAudits(ctx, filter)
	if err != nil {
		return metrics.SelfAuditSummary{}, err
	}
	return metrics.ComputeSelfAuditSummary(selfAuditRecordsToMetricInputs(items)), nil
}

// -----------------------------------------------------------------------------
// Modul D: RI Pre-Coding Document Checklists (Zero-PII)
// -----------------------------------------------------------------------------

func unmarshalChecklistMap(raw []byte) map[string]string {
	out := make(map[string]string)
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (r *PostgresRepository) ListRIDocumentChecklists(ctx context.Context, filter RIChecklistFilter) ([]RIDocumentChecklistRecord, error) {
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
	if filter.Bulan != nil {
		conds = append(conds, fmt.Sprintf("bulan = $%d", idx))
		args = append(args, *filter.Bulan)
		idx++
	}
	if filter.StatusBerkas != "" {
		conds = append(conds, fmt.Sprintf("status_berkas = $%d", idx))
		args = append(args, strings.ToUpper(filter.StatusBerkas))
		idx++
	}
	if filter.NoSEP != "" {
		conds = append(conds, fmt.Sprintf("no_sep = $%d", idx))
		args = append(args, filter.NoSEP)
		idx++
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	q := `
		SELECT id, no_sep, smf_code, TO_CHAR(tgl_periksa, 'YYYY-MM-DD'), tahun::int, bulan::int,
		       bagian_a_items, kategori_khusus, bagian_b_items,
		       jumlah_kurang::int, status_berkas,
		       unit_tujuan_kembali,
		       TO_CHAR(tgl_dikembalikan, 'YYYY-MM-DD'),
		       TO_CHAR(tgl_kembali_lengkap, 'YYYY-MM-DD'),
		       lama_kembali_hari::int,
		       COALESCE(catatan, ''), checked_by, created_at, updated_at
		FROM ri_document_checklists
	` + where + ` ORDER BY tgl_periksa DESC, id DESC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RIDocumentChecklistRecord, 0)
	for rows.Next() {
		var rec RIDocumentChecklistRecord
		var rawA, rawB []byte
		if err := rows.Scan(
			&rec.ID, &rec.NoSEP, &rec.SMFCode, &rec.TglPeriksa, &rec.Tahun, &rec.Bulan,
			&rawA, &rec.KategoriKhusus, &rawB,
			&rec.JumlahKurang, &rec.StatusBerkas,
			&rec.UnitTujuanKembali, &rec.TglDikembalikan, &rec.TglKembaliLengkap, &rec.LamaKembaliHari,
			&rec.Catatan, &rec.CheckedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		rec.BagianAItems = unmarshalChecklistMap(rawA)
		rec.BagianBItems = unmarshalChecklistMap(rawB)
		if rec.KategoriKhusus == nil {
			rec.KategoriKhusus = []string{}
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetRIDocumentChecklistByID(ctx context.Context, id int64) (*RIDocumentChecklistRecord, error) {
	const q = `
		SELECT id, no_sep, smf_code, TO_CHAR(tgl_periksa, 'YYYY-MM-DD'), tahun::int, bulan::int,
		       bagian_a_items, kategori_khusus, bagian_b_items,
		       jumlah_kurang::int, status_berkas,
		       unit_tujuan_kembali,
		       TO_CHAR(tgl_dikembalikan, 'YYYY-MM-DD'),
		       TO_CHAR(tgl_kembali_lengkap, 'YYYY-MM-DD'),
		       lama_kembali_hari::int,
		       COALESCE(catatan, ''), checked_by, created_at, updated_at
		FROM ri_document_checklists
		WHERE id = $1
	`
	var rec RIDocumentChecklistRecord
	var rawA, rawB []byte
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&rec.ID, &rec.NoSEP, &rec.SMFCode, &rec.TglPeriksa, &rec.Tahun, &rec.Bulan,
		&rawA, &rec.KategoriKhusus, &rawB,
		&rec.JumlahKurang, &rec.StatusBerkas,
		&rec.UnitTujuanKembali, &rec.TglDikembalikan, &rec.TglKembaliLengkap, &rec.LamaKembaliHari,
		&rec.Catatan, &rec.CheckedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rec.BagianAItems = unmarshalChecklistMap(rawA)
	rec.BagianBItems = unmarshalChecklistMap(rawB)
	if rec.KategoriKhusus == nil {
		rec.KategoriKhusus = []string{}
	}
	return &rec, nil
}

func (r *PostgresRepository) UpsertRIDocumentChecklist(ctx context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error) {
	rec = enrichRIChecklistRecord(rec)
	rawA, err := json.Marshal(rec.BagianAItems)
	if err != nil {
		return RIDocumentChecklistRecord{}, err
	}
	rawB, err := json.Marshal(rec.BagianBItems)
	if err != nil {
		return RIDocumentChecklistRecord{}, err
	}

	const q = `
		INSERT INTO ri_document_checklists (
			no_sep, smf_code, tgl_periksa,
			bagian_a_items, kategori_khusus, bagian_b_items,
			jumlah_kurang, status_berkas,
			unit_tujuan_kembali, tgl_dikembalikan, tgl_kembali_lengkap,
			catatan, checked_by
		) VALUES (
			$1, $2, $3::date,
			$4::jsonb, $5, $6::jsonb,
			$7, $8,
			$9, $10::date, $11::date,
			NULLIF($12, ''), $13
		)
		ON CONFLICT (no_sep) DO UPDATE SET
			smf_code            = EXCLUDED.smf_code,
			tgl_periksa         = EXCLUDED.tgl_periksa,
			bagian_a_items      = EXCLUDED.bagian_a_items,
			kategori_khusus     = EXCLUDED.kategori_khusus,
			bagian_b_items      = EXCLUDED.bagian_b_items,
			jumlah_kurang       = EXCLUDED.jumlah_kurang,
			status_berkas       = EXCLUDED.status_berkas,
			unit_tujuan_kembali = EXCLUDED.unit_tujuan_kembali,
			tgl_dikembalikan    = EXCLUDED.tgl_dikembalikan,
			tgl_kembali_lengkap = EXCLUDED.tgl_kembali_lengkap,
			catatan             = EXCLUDED.catatan,
			checked_by          = EXCLUDED.checked_by,
			updated_at          = NOW()
		RETURNING id, TO_CHAR(tgl_periksa, 'YYYY-MM-DD'), tahun::int, bulan::int,
		          jumlah_kurang::int, status_berkas,
		          unit_tujuan_kembali,
		          TO_CHAR(tgl_dikembalikan, 'YYYY-MM-DD'),
		          TO_CHAR(tgl_kembali_lengkap, 'YYYY-MM-DD'),
		          lama_kembali_hari::int,
		          COALESCE(catatan, ''), created_at, updated_at
	`
	err = r.pool.QueryRow(ctx, q,
		rec.NoSEP, rec.SMFCode, rec.TglPeriksa,
		rawA, rec.KategoriKhusus, rawB,
		rec.JumlahKurang, rec.StatusBerkas,
		rec.UnitTujuanKembali, rec.TglDikembalikan, rec.TglKembaliLengkap,
		rec.Catatan, rec.CheckedBy,
	).Scan(
		&rec.ID, &rec.TglPeriksa, &rec.Tahun, &rec.Bulan,
		&rec.JumlahKurang, &rec.StatusBerkas,
		&rec.UnitTujuanKembali, &rec.TglDikembalikan, &rec.TglKembaliLengkap, &rec.LamaKembaliHari,
		&rec.Catatan, &rec.CreatedAt, &rec.UpdatedAt,
	)
	return rec, err
}

func (r *PostgresRepository) UpdateRIDocumentChecklist(ctx context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error) {
	rec = enrichRIChecklistRecord(rec)
	rawA, err := json.Marshal(rec.BagianAItems)
	if err != nil {
		return RIDocumentChecklistRecord{}, err
	}
	rawB, err := json.Marshal(rec.BagianBItems)
	if err != nil {
		return RIDocumentChecklistRecord{}, err
	}

	const q = `
		UPDATE ri_document_checklists SET
			tgl_periksa         = $2::date,
			bagian_a_items      = $3::jsonb,
			kategori_khusus     = $4,
			bagian_b_items      = $5::jsonb,
			jumlah_kurang       = $6,
			status_berkas       = $7,
			unit_tujuan_kembali = $8,
			tgl_dikembalikan    = $9::date,
			tgl_kembali_lengkap = $10::date,
			catatan             = NULLIF($11, ''),
			checked_by          = $12,
			updated_at          = NOW()
		WHERE id = $1
		RETURNING no_sep, smf_code, TO_CHAR(tgl_periksa, 'YYYY-MM-DD'), tahun::int, bulan::int,
		          jumlah_kurang::int, status_berkas,
		          unit_tujuan_kembali,
		          TO_CHAR(tgl_dikembalikan, 'YYYY-MM-DD'),
		          TO_CHAR(tgl_kembali_lengkap, 'YYYY-MM-DD'),
		          lama_kembali_hari::int,
		          COALESCE(catatan, ''), created_at, updated_at
	`
	err = r.pool.QueryRow(ctx, q,
		rec.ID, rec.TglPeriksa,
		rawA, rec.KategoriKhusus, rawB,
		rec.JumlahKurang, rec.StatusBerkas,
		rec.UnitTujuanKembali, rec.TglDikembalikan, rec.TglKembaliLengkap,
		rec.Catatan, rec.CheckedBy,
	).Scan(
		&rec.NoSEP, &rec.SMFCode, &rec.TglPeriksa, &rec.Tahun, &rec.Bulan,
		&rec.JumlahKurang, &rec.StatusBerkas,
		&rec.UnitTujuanKembali, &rec.TglDikembalikan, &rec.TglKembaliLengkap, &rec.LamaKembaliHari,
		&rec.Catatan, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return RIDocumentChecklistRecord{}, ErrNotFound
	}
	return rec, err
}

func (r *PostgresRepository) QueryRIDocumentChecklistSummary(ctx context.Context, filter RIChecklistFilter) (metrics.RIChecklistSummary, error) {
	items, err := r.ListRIDocumentChecklists(ctx, filter)
	if err != nil {
		return metrics.RIChecklistSummary{}, err
	}
	return metrics.ComputeRIChecklistSummary(riChecklistRecordsToMetricInputs(items)), nil
}
