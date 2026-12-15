package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rsas/gocasemix/backend/internal/calendar"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

// allowedMVWhitelist prevents SQL injection when executing REFRESH MATERIALIZED VIEW CONCURRENTLY.
var allowedMVWhitelist = map[string]bool{
	"mv_d01_d02_claim_monthly":     true,
	"mv_d03_pending_summary":       true,
	"mv_d04_claim_aging":           true,
	"mv_d05_coding_accuracy":       true,
	"mv_d06_d07_idrg_severity":     true,
	"mv_d08_dpjp_query_summary":    true,
	"mv_d09_d11_cost_los_readmisi": true,
	"mv_d14_coder_productivity":    true,
}

// PostgresRepository implements Repository backed by PostgreSQL 16+ (pgx/v5).
type PostgresRepository struct {
	pool *db.Pool
}

// NewPostgresRepository wraps an initialized PostgreSQL connection pool.
func NewPostgresRepository(pool *db.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const userSelectColumns = `
	id, username, full_name, employee_code, password_hash, role_code,
	smf_code, kode_koder, is_active, frm024_ref, kode_dokter_khanza,
	last_login_at, last_access_review_at, created_at, updated_at, whatsapp_number, whatsapp_verified_at
`

func scanUserRow(row pgx.Row) (*UserRecord, error) {
	var u UserRecord
	err := row.Scan(
		&u.ID, &u.Username, &u.FullName, &u.EmployeeCode, &u.PasswordHash, &u.RoleCode,
		&u.SMFCode, &u.KodeKoder, &u.IsActive, &u.FRM024Ref, &u.KodeDokterKhanza,
		&u.LastLoginAt, &u.LastAccessReviewAt, &u.CreatedAt, &u.UpdatedAt, &u.WhatsAppNumber, &u.WhatsAppVerifiedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *PostgresRepository) GetUserByUsername(ctx context.Context, username string) (*UserRecord, error) {
	const q = `SELECT` + userSelectColumns + `FROM users WHERE username = $1`
	return scanUserRow(r.pool.QueryRow(ctx, q, username))
}

func (r *PostgresRepository) GetUserByID(ctx context.Context, id int64) (*UserRecord, error) {
	const q = `SELECT` + userSelectColumns + `FROM users WHERE id = $1`
	return scanUserRow(r.pool.QueryRow(ctx, q, id))
}

func (r *PostgresRepository) UpdateUserLastLogin(ctx context.Context, userID int64, ts time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET last_login_at = $1, updated_at = NOW() WHERE id = $2`, ts, userID)
	return err
}

func (r *PostgresRepository) ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, error) {
	var where []string
	var args []any
	argIdx := 1

	if s := strings.TrimSpace(filter.Search); s != "" {
		like := "%" + s + "%"
		where = append(where, fmt.Sprintf(
			"(username ILIKE $%d OR full_name ILIKE $%d OR COALESCE(employee_code, '') ILIKE $%d OR COALESCE(frm024_ref, '') ILIKE $%d)",
			argIdx, argIdx, argIdx, argIdx,
		))
		args = append(args, like)
		argIdx++
	}
	if rc := strings.TrimSpace(filter.RoleCode); rc != "" {
		where = append(where, fmt.Sprintf("role_code = $%d", argIdx))
		args = append(args, rc)
		argIdx++
	}
	if filter.IsActive != nil {
		where = append(where, fmt.Sprintf("is_active = $%d", argIdx))
		args = append(args, *filter.IsActive)
		argIdx++
	}

	q := `SELECT` + userSelectColumns + `FROM users`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY id ASC"

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]UserRecord, 0)
	for rows.Next() {
		var u UserRecord
		if err := rows.Scan(
			&u.ID, &u.Username, &u.FullName, &u.EmployeeCode, &u.PasswordHash, &u.RoleCode,
			&u.SMFCode, &u.KodeKoder, &u.IsActive, &u.FRM024Ref, &u.KodeDokterKhanza,
			&u.LastLoginAt, &u.LastAccessReviewAt, &u.CreatedAt, &u.UpdatedAt, &u.WhatsAppNumber, &u.WhatsAppVerifiedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateUser(ctx context.Context, input CreateUserInput) (*UserRecord, error) {
	const q = `
		INSERT INTO users (
			username, full_name, employee_code, password_hash, role_code,
			smf_code, kode_koder, is_active, frm024_ref, kode_dokter_khanza, whatsapp_number, whatsapp_verified_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING` + userSelectColumns

	u, err := scanUserRow(r.pool.QueryRow(ctx, q,
		input.Username, input.FullName, input.EmployeeCode, input.PasswordHash, input.RoleCode,
		input.SMFCode, input.KodeKoder, input.IsActive, input.FRM024Ref, input.KodeDokterKhanza, input.WhatsAppNumber, input.WhatsAppVerifiedAt,
	))
	if err != nil {
		if isPgUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return u, nil
}

func (r *PostgresRepository) UpdateUser(ctx context.Context, id int64, input UpdateUserInput) (*UserRecord, error) {
	const q = `
		UPDATE users
		SET full_name = $1,
			employee_code = $2,
			role_code = $3,
			smf_code = $4,
			kode_koder = $5,
			is_active = $6,
			frm024_ref = $7,
			last_access_review_at = $8,
			kode_dokter_khanza = $9,
			whatsapp_number = $10, whatsapp_verified_at = $11,
			updated_at = NOW()
		WHERE id = $12
		RETURNING` + userSelectColumns

	user, err := scanUserRow(r.pool.QueryRow(ctx, q,
		input.FullName, input.EmployeeCode, input.RoleCode, input.SMFCode,
		input.KodeKoder, input.IsActive, input.FRM024Ref, input.LastAccessReviewAt, input.KodeDokterKhanza, input.WhatsAppNumber, input.WhatsAppVerifiedAt, id,
	))
	if isPgUniqueViolation(err) {
		return nil, ErrConflict
	}
	return user, err
}

func (r *PostgresRepository) UpdateUserPassword(ctx context.Context, id int64, newHash string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, newHash, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) CountActiveUsersByRole(ctx context.Context, roleCode string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role_code = $1 AND is_active = TRUE`, roleCode).Scan(&count)
	return count, err
}

func (r *PostgresRepository) CreateRefreshToken(ctx context.Context, tok RefreshTokenRecord) (int64, error) {
	const q = `
		INSERT INTO user_refresh_tokens (user_id, token_family_id, token_hash, expires_at, user_agent, ip_address)
		VALUES ($1, $2::uuid, $3, $4, $5, $6::inet)
		RETURNING id
	`
	var id int64
	err := r.pool.QueryRow(ctx, q, tok.UserID, tok.TokenFamilyID, tok.TokenHash, tok.ExpiresAt, tok.UserAgent, tok.IPAddress).Scan(&id)
	return id, err
}

func (r *PostgresRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*RefreshTokenRecord, error) {
	const q = `
		SELECT id, user_id, token_family_id::text, token_hash, expires_at, revoked_at, replaced_by_id
		FROM user_refresh_tokens
		WHERE token_hash = $1
	`
	var rec RefreshTokenRecord
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&rec.ID, &rec.UserID, &rec.TokenFamilyID, &rec.TokenHash,
		&rec.ExpiresAt, &rec.RevokedAt, &rec.ReplacedByID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PostgresRepository) RotateRefreshToken(ctx context.Context, oldID int64, newTok RefreshTokenRecord) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var newID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO user_refresh_tokens (user_id, token_family_id, token_hash, expires_at, user_agent, ip_address)
		VALUES ($1, $2::uuid, $3, $4, $5, $6::inet)
		RETURNING id
	`, newTok.UserID, newTok.TokenFamilyID, newTok.TokenHash, newTok.ExpiresAt, newTok.UserAgent, newTok.IPAddress).Scan(&newID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(ctx, `
		UPDATE user_refresh_tokens SET revoked_at = NOW(), replaced_by_id = $1 WHERE id = $2
	`, newID, oldID)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return newID, nil
}

func (r *PostgresRepository) RevokeRefreshTokenByHash(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `UPDATE user_refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	return err
}

func (r *PostgresRepository) RevokeRefreshTokenFamily(ctx context.Context, familyID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE user_refresh_tokens SET revoked_at = NOW() WHERE token_family_id = $1::uuid AND revoked_at IS NULL`, familyID)
	return err
}

func (r *PostgresRepository) RevokeAllUserRefreshTokens(ctx context.Context, userID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE user_refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

func (r *PostgresRepository) InsertAuditLog(ctx context.Context, entry middleware.AuditEntry) error {
	const q = `
		INSERT INTO audit_logs (actor_id, actor_role, action, entity_type, entity_id, before_state, after_state, reason, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::inet)
	`
	var beforeArg, afterArg any
	if len(entry.BeforeState) > 0 {
		beforeArg = string(entry.BeforeState)
	}
	if len(entry.AfterState) > 0 {
		afterArg = string(entry.AfterState)
	}
	_, err := r.pool.Exec(ctx, q,
		entry.ActorID, entry.ActorRole, entry.Action, entry.EntityType, entry.EntityID,
		beforeArg, afterArg, entry.Reason, entry.IPAddress,
	)
	return err
}

const upsertClaimFromSIMRSQuery = `
		INSERT INTO claims (
			no_sep, tgl_pulang, jenis_rawat, smf_code, kelas_rawat, kode_dpjp,
			biaya_riil_rs, los_hari, is_resume_24_jam, resume_signed_at,
			is_readmisi_30_hari, hari_sejak_pulang_terakhir, simrs_updated_at,
			kode_dpjp_bpjs, kode_dokter_khanza, sumber_kode_dpjp
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''),NULLIF($15,''),NULLIF($16,''))
		ON CONFLICT (no_sep) DO UPDATE SET
			tgl_pulang = EXCLUDED.tgl_pulang,
			jenis_rawat = EXCLUDED.jenis_rawat,
			smf_code = EXCLUDED.smf_code,
			kelas_rawat = EXCLUDED.kelas_rawat,
			kode_dpjp = EXCLUDED.kode_dpjp,
			kode_dpjp_bpjs = CASE
				WHEN EXCLUDED.sumber_kode_dpjp IS NULL AND claims.kode_dpjp = EXCLUDED.kode_dpjp THEN claims.kode_dpjp_bpjs
				ELSE EXCLUDED.kode_dpjp_bpjs
			END,
			kode_dokter_khanza = CASE
				WHEN EXCLUDED.sumber_kode_dpjp IS NULL AND claims.kode_dpjp = EXCLUDED.kode_dpjp THEN claims.kode_dokter_khanza
				ELSE EXCLUDED.kode_dokter_khanza
			END,
			sumber_kode_dpjp = CASE
				WHEN EXCLUDED.sumber_kode_dpjp IS NULL AND claims.kode_dpjp = EXCLUDED.kode_dpjp THEN claims.sumber_kode_dpjp
				ELSE EXCLUDED.sumber_kode_dpjp
			END,
			biaya_riil_rs = EXCLUDED.biaya_riil_rs,
			los_hari = EXCLUDED.los_hari,
			is_resume_24_jam = EXCLUDED.is_resume_24_jam,
			resume_signed_at = EXCLUDED.resume_signed_at,
			is_readmisi_30_hari = EXCLUDED.is_readmisi_30_hari,
			hari_sejak_pulang_terakhir = EXCLUDED.hari_sejak_pulang_terakhir,
			simrs_updated_at = EXCLUDED.simrs_updated_at,
			updated_at = NOW()
	`

func simrsClaimArgs(ep simrs.SIMRSEpisode) []any {
	return []any{
		ep.NoSEP, ep.TglPulang, ep.JenisRawat, ep.SMFCode, ep.KelasRawat, ep.KodeDPJP,
		ep.BiayaRiilRS, ep.LOSHari, ep.IsResume24Jam, ep.ResumeSignedAt,
		ep.IsReadmisi30Hari, ep.HariSejakPulangTerakhir, ep.SIMRSUpdatedAt,
		ep.KodeDPJPBPJS, ep.KodeDokterKhanza, ep.SumberKodeDPJP,
	}
}

// Worker A: Upsert strictly SIMRS-owned columns by no_sep.
func (r *PostgresRepository) UpsertClaimFromSIMRS(ctx context.Context, ep simrs.SIMRSEpisode) error {
	_, err := r.pool.Exec(ctx, upsertClaimFromSIMRSQuery, simrsClaimArgs(ep)...)
	return err
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

const (
	eklaimDispatchRecheckLimit = 50
	eklaimDispatchRecheckAge   = 24 * time.Hour
	eklaimDispatchRecheckDays  = 180

	bpjsMonitoringRecordedSQL = "(vklaim_synced_at IS NOT NULL AND status_klaim <> 'BELUM_KIRIM')"
	eklaimSentToBPJSSQL       = "(tgl_kirim_klaim IS NOT NULL AND COALESCE(sumber_tgl_kirim_klaim, '') = '" + eklaim.SendSourceBPJS + "')"
)

func (r *PostgresRepository) ListPendingEKlaimSEPs(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 500
	}
	const q = `
		WITH pending AS (
			SELECT no_sep, tgl_pulang, simrs_updated_at
			FROM claims
			WHERE eklaim_synced_at IS NULL OR simrs_updated_at > eklaim_synced_at
			ORDER BY tgl_pulang DESC NULLS LAST, simrs_updated_at DESC NULLS LAST, no_sep
			LIMIT $1
		), rechecks AS (
			SELECT no_sep, tgl_pulang, simrs_updated_at, eklaim_synced_at
			FROM claims
			WHERE eklaim_synced_at <= $2
			  AND (simrs_updated_at IS NULL OR simrs_updated_at <= eklaim_synced_at)
			  AND tgl_pulang >= $3::date
			  AND NOT ` + eklaimSentToBPJSSQL + `
			  AND NOT ` + bpjsMonitoringRecordedSQL + `
			ORDER BY eklaim_synced_at, tgl_pulang DESC, simrs_updated_at DESC NULLS LAST, no_sep
			LIMIT LEAST($4, $1 - (SELECT COUNT(*) FROM pending))
		)
		SELECT no_sep FROM (
			SELECT 0 AS priority, NULL::timestamptz AS recheck_at, no_sep, tgl_pulang, simrs_updated_at FROM pending
			UNION ALL
			SELECT 1, eklaim_synced_at, no_sep, tgl_pulang, simrs_updated_at FROM rechecks
		) candidates
		ORDER BY priority, recheck_at, tgl_pulang DESC NULLS LAST, simrs_updated_at DESC NULLS LAST, no_sep
	`
	now := time.Now()
	rows, err := r.pool.Query(ctx, q, limit, now.Add(-eklaimDispatchRecheckAge),
		calendar.DateKey(now.AddDate(0, 0, -eklaimDispatchRecheckDays)), eklaimDispatchRecheckLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var seps []string
	for rows.Next() {
		var sep string
		if err := rows.Scan(&sep); err != nil {
			return nil, err
		}
		seps = append(seps, sep)
	}
	return seps, rows.Err()
}

// Only replace a known BPJS send date with a new date from the same source.
const replaceEKlaimSendDateSQL = `$7::date IS NOT NULL AND (
	sumber_tgl_kirim_klaim IS NULL OR $11::text = '` + eklaim.SendSourceBPJS + `'
	OR ($11::text <> '' AND sumber_tgl_kirim_klaim <> '` + eklaim.SendSourceBPJS + `')
)`

// Worker B updates grouping and send dates. D01 classifies submissions using their evidence.
func (r *PostgresRepository) UpdateClaimFromEKlaim(ctx context.Context, res eklaim.EKlaimGroupingResult, enableIDRG bool) error {
	return updateClaimFromEKlaim(ctx, r.pool, res, enableIDRG)
}

func updateClaimFromEKlaim(ctx context.Context, executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, res eklaim.EKlaimGroupingResult, enableIDRG bool) error {
	idrg := verifiedEKlaimIDRG(res, enableIDRG)
	coding, err := marshalEKlaimCoding(res.Coding)
	if err != nil {
		return err
	}
	cols, err := extractEKlaim510xColumns(res, enableIDRG)
	if err != nil {
		return err
	}
	kodeKoder := truncateRunes(res.KodeKoder, 32)
	kelompokKasus := truncateRunes(res.KelompokKasus, 120)
	inaCBGCode := truncateRunes(res.INACBGCode, 32)
	severityINACBG := strings.TrimSpace(res.SeverityINACBG)

	const q = `
		UPDATE claims SET
			kode_koder = COALESCE(NULLIF($2, ''), kode_koder),
			kelompok_kasus = COALESCE(NULLIF($3, ''), kelompok_kasus),
			ina_cbg_code = COALESCE(NULLIF($4, ''), ina_cbg_code),
			severity_inacbg = COALESCE(NULLIF($5, ''), severity_inacbg),
			tarif_inacbg = CASE WHEN $6::bigint > 0 THEN $6::bigint ELSE tarif_inacbg END,
			tgl_kirim_klaim = CASE WHEN ` + replaceEKlaimSendDateSQL + ` THEN $7 ELSE tgl_kirim_klaim END,
			sumber_tgl_kirim_klaim = CASE
				WHEN ` + replaceEKlaimSendDateSQL + ` THEN NULLIF($11::text, '')
				ELSE sumber_tgl_kirim_klaim
			END,
			idrg_code = COALESCE(NULLIF($8::varchar, ''), idrg_code),
			severity_idrg = CASE WHEN $8 <> '' THEN NULLIF($9::varchar, '') ELSE severity_idrg END,
			tarif_idrg_simulasi = CASE WHEN $8 <> '' THEN $10::bigint ELSE tarif_idrg_simulasi END,
			idrg_eklaim_synced_at = CASE WHEN $8 <> '' THEN NOW() ELSE idrg_eklaim_synced_at END,
			eklaim_coding = eklaim_coding || COALESCE($12::jsonb, '{}'::jsonb),
			eklaim_coding_read_at = CASE WHEN $12::jsonb IS NOT NULL THEN NOW() ELSE eklaim_coding_read_at END,
			idrg_cost_weight = COALESCE($13::numeric, idrg_cost_weight),
			idrg_kris_cost_weight = COALESCE($14::numeric, idrg_kris_cost_weight),
			idrg_total_cost_weight = COALESCE($15::numeric, idrg_total_cost_weight),
			idrg_topup_total_tarif = COALESCE($16::bigint, idrg_topup_total_tarif),
			idrg_ungroupable_code = CASE
				WHEN $17::varchar IS NOT NULL THEN $17::varchar
				WHEN $18::boolean THEN NULL
				ELSE idrg_ungroupable_code
			END,
			eklaim_audit_flags = COALESCE($19::jsonb, eklaim_audit_flags),
			status_klaim = CASE
				WHEN $7 IS NOT NULL AND status_klaim = 'BELUM_KIRIM' THEN 'TERKIRIM'
				ELSE status_klaim
			END,
			eklaim_synced_at = NOW(),
			updated_at = NOW()
		WHERE no_sep = $1
	`
	_, err = executor.Exec(ctx, q,
		res.NoSEP, kodeKoder, kelompokKasus, inaCBGCode,
		severityINACBG, res.TarifINACBG, res.TglKirimKlaim,
		idrg.IDRGCode, idrg.SeverityIDRG, idrg.TarifIDRGSimulasi, res.SendDateSource, coding,
		cols.CostWeight, cols.KRISCostWeight, cols.TotalCostWeight, cols.TopupTotalTarif,
		cols.UngroupableCode, cols.ClearUngroupable, cols.AuditFlagsJSON,
	)
	return err
}

const updateClaimFromVKlaimQuery = `
		UPDATE claims SET
			status_klaim = $2::varchar,
			nilai_disetujui = $3,
			nilai_diajukan = COALESCE($7, nilai_diajukan),
			pernah_pending_bpjs = pernah_pending_bpjs OR status_klaim = 'PENDING' OR $2::varchar = 'PENDING' OR $8,
			tgl_verifikasi_bpjs = $4,
			tarif_inacbg = CASE
				WHEN eklaim_synced_at IS NULL AND COALESCE(tarif_inacbg, 0) = 0 AND $5 > 0 THEN $5
				ELSE tarif_inacbg
			END,
			ina_cbg_code = CASE
				WHEN (ina_cbg_code IS NULL OR ina_cbg_code = '') AND NULLIF($6, '') IS NOT NULL THEN $6
				ELSE ina_cbg_code
			END,
			vklaim_synced_at = NOW(),
			updated_at = NOW()
		WHERE no_sep = $1
	`

// Worker C: Update V-Klaim columns and backfill tarif_inacbg/ina_cbg_code when E-Klaim has not synced.
func (r *PostgresRepository) UpdateClaimFromVKlaim(ctx context.Context, rec vklaim.VKlaimRecord) error {
	_, err := r.pool.Exec(ctx, updateClaimFromVKlaimQuery,
		rec.NoSEP, rec.StatusKlaim, rec.NilaiDisetujui, rec.TglVerifikasiBPJS,
		rec.TarifINACBG, rec.INACBGCode, rec.NilaiDiajukan, rec.PernahPending,
	)
	return err
}

func (r *PostgresRepository) GetCheckpoint(ctx context.Context, workerName string) (worker.Checkpoint, error) {
	const q = `
		SELECT worker_name, last_watermark_ts, last_watermark_date, COALESCE(last_cursor, ''),
		       last_status, consecutive_fails, circuit_open_until, last_run_at, last_success_at
		FROM sync_checkpoints
		WHERE worker_name = $1
	`
	var cp worker.Checkpoint
	err := r.pool.QueryRow(ctx, q, workerName).Scan(
		&cp.WorkerName, &cp.LastWatermarkTS, &cp.LastWatermarkDay, &cp.LastCursor,
		&cp.LastStatus, &cp.ConsecutiveFails, &cp.CircuitOpenUntil, &cp.LastRunAt, &cp.LastSuccessAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return worker.Checkpoint{WorkerName: workerName, LastStatus: "IDLE"}, nil
	}
	return cp, err
}

func (r *PostgresRepository) SaveCheckpoint(ctx context.Context, cp worker.Checkpoint) error {
	const q = `
		INSERT INTO sync_checkpoints (
			worker_name, last_watermark_ts, last_watermark_date, last_cursor,
			last_status, consecutive_fails, circuit_open_until, last_run_at, last_success_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
		ON CONFLICT (worker_name) DO UPDATE SET
			last_watermark_ts = EXCLUDED.last_watermark_ts,
			last_watermark_date = EXCLUDED.last_watermark_date,
			last_cursor = EXCLUDED.last_cursor,
			last_status = EXCLUDED.last_status,
			consecutive_fails = EXCLUDED.consecutive_fails,
			circuit_open_until = EXCLUDED.circuit_open_until,
			last_run_at = EXCLUDED.last_run_at,
			last_success_at = EXCLUDED.last_success_at,
			updated_at = NOW()
	`
	_, err := r.pool.Exec(ctx, q,
		cp.WorkerName, cp.LastWatermarkTS, cp.LastWatermarkDay, cp.LastCursor,
		cp.LastStatus, cp.ConsecutiveFails, cp.CircuitOpenUntil, cp.LastRunAt, cp.LastSuccessAt,
	)
	return err
}

func (r *PostgresRepository) CreateSyncLog(ctx context.Context, l worker.SyncLog) (int64, error) {
	const q = `
		INSERT INTO sync_logs (worker_name, started_at, status)
		VALUES ($1, $2, $3)
		RETURNING id
	`
	var id int64
	err := r.pool.QueryRow(ctx, q, l.WorkerName, l.StartedAt, l.Status).Scan(&id)
	return id, err
}

func (r *PostgresRepository) FinishSyncLog(ctx context.Context, l worker.SyncLog) error {
	const q = `
		UPDATE sync_logs SET
			finished_at = $2,
			status = $3,
			records_fetched = $4,
			records_upserted = $5,
			records_failed = $6,
			error_summary = NULLIF($7, ''),
			duration_ms = $8
		WHERE id = $1
	`
	_, err := r.pool.Exec(ctx, q,
		l.ID, l.FinishedAt, l.Status, l.RecordsFetched, l.RecordsUpserted,
		l.RecordsFailed, l.ErrorSummary, l.DurationMS,
	)
	return err
}

func (r *PostgresRepository) ListSyncCheckpoints(ctx context.Context) ([]worker.Checkpoint, error) {
	const q = `
		SELECT worker_name, last_watermark_ts, last_watermark_date, COALESCE(last_cursor, ''),
		       last_status, consecutive_fails, circuit_open_until, last_run_at, last_success_at
		FROM sync_checkpoints
		ORDER BY worker_name ASC
	`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []worker.Checkpoint
	for rows.Next() {
		var cp worker.Checkpoint
		if err := rows.Scan(
			&cp.WorkerName, &cp.LastWatermarkTS, &cp.LastWatermarkDay, &cp.LastCursor,
			&cp.LastStatus, &cp.ConsecutiveFails, &cp.CircuitOpenUntil, &cp.LastRunAt, &cp.LastSuccessAt,
		); err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ListRecentSyncLogs(ctx context.Context, limit int) ([]worker.SyncLog, error) {
	if limit <= 0 {
		limit = 20
	}
	const q = `
		SELECT id, worker_name, started_at, finished_at, status,
		       records_fetched, records_upserted, records_failed,
		       COALESCE(error_summary, ''), COALESCE(duration_ms, 0)
		FROM sync_logs
		ORDER BY started_at DESC
		LIMIT $1
	`
	rows, err := r.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []worker.SyncLog
	for rows.Next() {
		var l worker.SyncLog
		if err := rows.Scan(
			&l.ID, &l.WorkerName, &l.StartedAt, &l.FinishedAt, &l.Status,
			&l.RecordsFetched, &l.RecordsUpserted, &l.RecordsFailed,
			&l.ErrorSummary, &l.DurationMS,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) RefreshMaterializedViews(ctx context.Context, views []string) error {
	for _, v := range views {
		if !allowedMVWhitelist[v] {
			return fmt.Errorf("disallowed materialized view name: %s", v)
		}
		if _, err := r.pool.Exec(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY "+v); err != nil {
			return fmt.Errorf("refresh %s: %w", v, err)
		}
	}
	return nil
}

func (r *PostgresRepository) ListSettings(ctx context.Context) ([]SystemSetting, error) {
	const q = `
		SELECT key, value, value_type, category, description, updated_at
		FROM system_settings
		ORDER BY category, key
	`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SystemSetting
	for rows.Next() {
		var s SystemSetting
		if err := rows.Scan(&s.Key, &s.Value, &s.ValueType, &s.Category, &s.Description, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpsertSettings(ctx context.Context, updates map[string]string, updatedBy *int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for k, v := range updates {
		_, err := tx.Exec(ctx, `
			UPDATE system_settings SET value = $2, updated_by = $3, updated_at = NOW()
			WHERE key = $1
		`, k, v, updatedBy)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListMasterLists(ctx context.Context, listType string) ([]MasterListRecord, error) {
	lt := strings.ToUpper(strings.TrimSpace(listType))
	var (
		rows pgx.Rows
		err  error
	)
	if lt != "" {
		rows, err = r.pool.Query(ctx, `
			SELECT list_type, code, label, sort_order, is_active
			FROM master_lists
			WHERE is_active = TRUE AND list_type = $1
			ORDER BY sort_order ASC, code ASC
		`, lt)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT list_type, code, label, sort_order, is_active
			FROM master_lists
			WHERE is_active = TRUE
			ORDER BY list_type ASC, sort_order ASC, code ASC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MasterListRecord, 0)
	for rows.Next() {
		var item MasterListRecord
		if err := rows.Scan(&item.ListType, &item.Code, &item.Label, &item.SortOrder, &item.IsActive); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func buildClaimFilterClause(filter DashboardFilter, tahunCol, bulanCol string) (string, []any) {
	var conds []string
	var args []any
	idx := 1

	if filter.Tahun > 0 {
		conds = append(conds, fmt.Sprintf("%s = $%d", tahunCol, idx))
		args = append(args, filter.Tahun)
		idx++
	}
	if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 {
		conds = append(conds, fmt.Sprintf("%s = $%d", bulanCol, idx))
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
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (r *PostgresRepository) QueryDashboardSummary(ctx context.Context, filter DashboardFilter) (metrics.D01Input, []metrics.D02RawRow, error) {
	where, args := buildClaimFilterClause(filter, "tahun_pulang", "bulan_pulang")
	q := `
		WITH cohort AS (
			SELECT c.*, ` + bpjsMonitoringRecordedSQL + ` AS bpjs_recorded,
			       CASE
			           WHEN ` + bpjsMonitoringRecordedSQL + ` THEN status_klaim
			           WHEN ` + eklaimSentToBPJSSQL + ` THEN 'TERKIRIM'
			           WHEN tgl_kirim_klaim IS NOT NULL OR status_klaim <> 'BELUM_KIRIM'
			               THEN '` + metrics.StatusUnconfirmedSubmission + `'
			           ELSE 'BELUM_KIRIM'
			       END AS summary_status
			FROM claims c
		` + where + `
		)
		SELECT tahun_pulang, bulan_pulang, summary_status,
		       COUNT(*)::BIGINT,
		       COALESCE(SUM(COALESCE(NULLIF(tarif_inacbg, 0), nilai_disetujui)), 0)::BIGINT,
		       COALESCE(SUM(nilai_diajukan), 0)::BIGINT,
		       COUNT(nilai_diajukan)::BIGINT,
		       COALESCE(SUM(nilai_disetujui) FILTER (WHERE bpjs_recorded), 0)::BIGINT,
		       COUNT(*) FILTER (WHERE summary_status = 'TIDAK_LAYAK'
		           OR (summary_status = 'LAYAK' AND nilai_disetujui > 0))::BIGINT,
		       COUNT(*) FILTER (WHERE tgl_kirim_klaim IS NOT NULL AND sumber_tgl_kirim_klaim IS NULL)::BIGINT,
		       COUNT(*) FILTER (WHERE summary_status = 'PENDING' AND NOT EXISTS (
		           SELECT 1 FROM claim_pendings p WHERE p.no_sep = c.no_sep
		       ))::BIGINT,
		       COUNT(*) FILTER (WHERE status_klaim = 'PENDING' OR pernah_pending_bpjs OR EXISTS (
		           SELECT 1 FROM claim_pendings p WHERE p.no_sep = c.no_sep AND p.tgl_umpan_balik <= CURRENT_DATE
		       ))::BIGINT,
		       COUNT(*) FILTER (WHERE jenis_rawat = 'RI')::BIGINT,
		       COUNT(*) FILTER (WHERE jenis_rawat = 'RI' AND is_resume_24_jam IS NOT NULL)::BIGINT,
		       COUNT(*) FILTER (WHERE jenis_rawat = 'RI' AND is_resume_24_jam IS TRUE)::BIGINT
		FROM cohort c
		GROUP BY tahun_pulang, bulan_pulang, summary_status
		ORDER BY tahun_pulang, bulan_pulang, summary_status
	`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return metrics.D01Input{}, nil, err
	}
	defer rows.Close()

	var out []metrics.D02RawRow
	for rows.Next() {
		var row metrics.D02RawRow
		if err := rows.Scan(&row.Tahun, &row.Bulan, &row.StatusKlaim, &row.Count, &row.Nominal,
			&row.SubmittedNominal, &row.SubmittedAmountCount, &row.ApprovedNominal,
			&row.FinalVerificationCount, &row.UnknownSendDateSourceCount, &row.PendingWithoutRegister, &row.EverPendingCount,
			&row.InpatientCount, &row.ResumeEligible, &row.ResumeOnTime); err != nil {
			return metrics.D01Input{}, nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return metrics.D01Input{}, nil, err
	}
	in := metrics.AggregateD01Claims(out)

	// Audit samples have no rawat field. Match only the period and SMF.
	auditFilter := DashboardFilter{Tahun: filter.Tahun, Bulan: filter.Bulan, SMFCode: filter.SMFCode}
	auditWhere, auditArgs := buildClaimFilterClause(auditFilter, "tahun", "bulan")
	auditQ := `
		SELECT COALESCE(SUM(sampel), 0)::BIGINT, COALESCE(SUM(benar), 0)::BIGINT
		FROM coding_audits
	` + auditWhere
	if err := r.pool.QueryRow(ctx, auditQ, auditArgs...).Scan(&in.AuditSampel, &in.AuditBenar); err != nil {
		return metrics.D01Input{}, nil, err
	}
	return in, out, nil
}

func (r *PostgresRepository) QueryD12Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D12SMFInput, error) {
	riFilter := filter
	riFilter.JenisRawat = "RI"
	where, args := buildClaimFilterClause(riFilter, "tahun_pulang", "bulan_pulang")
	q := `
		SELECT smf_code,
		       COALESCE(SUM(count_resume_24h), 0)::BIGINT,
		       COALESCE(SUM(count_resume_eligible), 0)::BIGINT
		FROM mv_d09_d11_cost_los_readmisi
	` + where + `
		GROUP BY smf_code
	`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.D12SMFInput
	for rows.Next() {
		var row metrics.D12SMFInput
		if err := rows.Scan(&row.SMFCode, &row.Resume24hCount, &row.EligibleCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
