package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

var ErrHistoricalImportBusy = errors.New("a historical import is already active")

const historicalImportColumns = `id, tahun, bulan, status, progress, error_message, created_at, started_at, finished_at, attempt`

func readHistoricalImport(row pgx.Row) (*worker.HistoricalImport, error) {
	var job worker.HistoricalImport
	err := row.Scan(&job.ID, &job.Year, &job.Month, &job.Status, &job.Progress, &job.ErrorMessage,
		&job.CreatedAt, &job.StartedAt, &job.FinishedAt, &job.Attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job.Progress.DaysTotal = time.Date(job.Year, time.Month(job.Month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return &job, nil
}

func (r *PostgresRepository) QueueHistoricalImport(ctx context.Context, year, month int, userID int64) (*worker.HistoricalImport, bool, error) {
	// A job can finish between the insert and the following lookup, so retry once in that case.
	for range 2 {
		job, err := readHistoricalImport(r.pool.QueryRow(ctx, `
			INSERT INTO historical_imports (tahun, bulan, requested_by) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING RETURNING `+historicalImportColumns, year, month, userID))
		if err != nil || job != nil {
			return job, job != nil, err
		}
		active, err := readHistoricalImport(r.pool.QueryRow(ctx, `SELECT `+historicalImportColumns+`
			FROM historical_imports WHERE status IN ('QUEUED', 'RUNNING')`))
		if err != nil {
			return nil, false, err
		}
		if active != nil {
			if active.Year == year && active.Month == month {
				return active, false, nil
			}
			return active, false, ErrHistoricalImportBusy
		}
	}
	return nil, false, ErrHistoricalImportBusy
}

func (r *PostgresRepository) LatestHistoricalImport(ctx context.Context, year, month int) (*worker.HistoricalImport, error) {
	return readHistoricalImport(r.pool.QueryRow(ctx, `SELECT `+historicalImportColumns+`
		FROM historical_imports WHERE tahun = $1 AND bulan = $2 ORDER BY id DESC LIMIT 1`, year, month))
}

func (r *PostgresRepository) ClaimHistoricalImport(ctx context.Context) (*worker.HistoricalImport, error) {
	return readHistoricalImport(r.pool.QueryRow(ctx, `
		UPDATE historical_imports SET status = 'RUNNING', progress = '{"stage":"SIMRS"}',
			started_at = NOW(), attempt = attempt + 1, lease_until = NOW() + INTERVAL '5 minutes'
		WHERE id = (SELECT id FROM historical_imports WHERE status = 'QUEUED'
			OR (status = 'RUNNING' AND lease_until <= NOW()) ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+historicalImportColumns))
}

func (r *PostgresRepository) SaveHistoricalProgress(ctx context.Context, job worker.HistoricalImport) error {
	result, err := r.pool.Exec(ctx, `UPDATE historical_imports
		SET progress = $3, lease_until = NOW() + INTERVAL '5 minutes'
		WHERE id = $1 AND attempt = $2 AND status = 'RUNNING' AND lease_until > NOW()`, job.ID, job.Attempt, job.Progress)
	if err == nil && result.RowsAffected() == 0 {
		return worker.ErrHistoricalImportLeaseLost
	}
	return err
}

func (r *PostgresRepository) EndHistoricalImport(ctx context.Context, job worker.HistoricalImport, reason string, requeue bool) error {
	_, err := r.pool.Exec(ctx, `UPDATE historical_imports
		SET status = CASE WHEN $4 THEN 'QUEUED' ELSE 'FAILED' END,
			error_message = CASE WHEN $4 THEN '' ELSE $3 END,
			finished_at = CASE WHEN $4 THEN NULL ELSE NOW() END, lease_until = NULL
		WHERE id = $1 AND attempt = $2 AND status = 'RUNNING'`, job.ID, job.Attempt, reason, requeue)
	return err
}

func (r *PostgresRepository) CompleteHistoricalImport(ctx context.Context, job worker.HistoricalImport, episodes []simrs.SIMRSEpisode, records []vklaim.VKlaimRecord) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var startedAt time.Time
		err := tx.QueryRow(ctx, `SELECT started_at FROM historical_imports
			WHERE id = $1 AND attempt = $2 AND status = 'RUNNING' AND lease_until > NOW() FOR UPDATE`, job.ID, job.Attempt).Scan(&startedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return worker.ErrHistoricalImportLeaseLost
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '15s'`); err != nil {
			return err
		}

		first := time.Date(job.Year, time.Month(job.Month), 1, 0, 0, 0, 0, time.UTC)
		end := first.AddDate(0, 1, 0)
		batch := &pgx.Batch{}
		for _, episode := range episodes {
			batch.Queue(upsertClaimFromSIMRSQuery+` WHERE claims.simrs_updated_at IS NULL
				OR claims.simrs_updated_at <= EXCLUDED.simrs_updated_at`, simrsClaimArgs(episode)...)
		}
		for _, record := range records {
			batch.Queue(updateClaimFromVKlaimQuery+` AND tgl_pulang >= $7 AND tgl_pulang < $8
				AND (vklaim_synced_at IS NULL OR vklaim_synced_at <= $9)`,
				record.NoSEP, record.StatusKlaim, record.NilaiDisetujui, record.TglVerifikasiBPJS,
				record.TarifINACBG, record.INACBGCode, first, end, startedAt)
		}
		if batch.Len() > 0 {
			results := tx.SendBatch(ctx, batch)
			defer results.Close()
			for i := range batch.Len() {
				result, err := results.Exec()
				if err != nil {
					return err
				}
				if i < len(episodes) {
					job.Progress.SIMRSSaved += result.RowsAffected()
				} else {
					job.Progress.VKlaimSaved += result.RowsAffected()
				}
			}
			if err := results.Close(); err != nil {
				return err
			}
		}
		for _, view := range worker.DefaultMaterializedViews {
			if _, err := tx.Exec(ctx, `REFRESH MATERIALIZED VIEW `+pgx.Identifier{view}.Sanitize()); err != nil {
				return err
			}
		}
		job.Progress.Stage = "DONE"
		_, err = tx.Exec(ctx, `UPDATE historical_imports SET status = 'SUCCESS', progress = $2,
			finished_at = NOW(), lease_until = NULL WHERE id = $1`, job.ID, job.Progress)
		return err
	})
}
