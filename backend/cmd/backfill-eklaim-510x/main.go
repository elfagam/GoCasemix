// Command backfill-eklaim-510x performs controlled, rate-limited E-Klaim 5.10.x
// resync or instant local JSONB extraction for existing claims (Zero-PII).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/crypto"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

type options struct {
	Year      int
	Month     int
	Limit     int
	RateMS    int
	LocalOnly bool
	DryRun    bool
}

type runStats struct {
	Candidates   int
	Processed    int
	Updated      int
	NotFound     int
	NonRetryable int
	Errors       int
	Elapsed      time.Duration
}

type eklaimUpdater interface {
	UpdateClaimFromEKlaim(ctx context.Context, res eklaim.EKlaimGroupingResult, enableIDRG bool) error
}

func validateOptions(opts options) error {
	if opts.Year < 2020 || opts.Year > 2100 {
		return fmt.Errorf("invalid -year %d (must be 2020..2100)", opts.Year)
	}
	if opts.Month < 0 || opts.Month > 12 {
		return fmt.Errorf("invalid -month %d (must be 0..12)", opts.Month)
	}
	if opts.Limit < 0 {
		return fmt.Errorf("invalid -limit %d (must be >= 0)", opts.Limit)
	}
	if opts.RateMS < 0 {
		return fmt.Errorf("invalid -rate-ms %d (must be >= 0)", opts.RateMS)
	}
	return nil
}

func main() {
	var opts options
	flag.IntVar(&opts.Year, "year", 2026, "claim discharge year (2020..2100)")
	flag.IntVar(&opts.Month, "month", 0, "claim discharge month (1..12, 0 = all months)")
	flag.IntVar(&opts.Limit, "limit", 500, "maximum claims to process (0 = all candidates)")
	flag.IntVar(&opts.RateMS, "rate-ms", 200, "delay in milliseconds between live E-Klaim WS requests")
	flag.BoolVar(&opts.LocalOnly, "local-only", false, "extract 5.10.x columns locally from existing eklaim_coding JSONB without calling E-Klaim WS")
	flag.BoolVar(&opts.DryRun, "dry-run", false, "count candidate claims without updating database or calling E-Klaim WS")
	flag.Parse()

	if err := validateOptions(opts); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stats, err := run(ctx, opts)
	if err != nil {
		log.Fatalf("backfill-eklaim-510x failed: %v", err)
	}
	mode := "live"
	if opts.LocalOnly {
		mode = "local-only"
	}
	if opts.DryRun {
		mode += "+dry-run"
	}
	fmt.Printf(
		"backfill-eklaim-510x mode=%s period=%04d-%02d candidates=%d processed=%d updated=%d not_found=%d non_retryable=%d errors=%d elapsed=%s\n",
		mode, opts.Year, opts.Month, stats.Candidates, stats.Processed, stats.Updated,
		stats.NotFound, stats.NonRetryable, stats.Errors, stats.Elapsed.Round(time.Millisecond),
	)
}

func run(ctx context.Context, opts options) (runStats, error) {
	started := time.Now()
	config.LoadDotEnvIfPresent(".env", "../.env")
	cfg, err := config.Load()
	if err != nil {
		return runStats{}, fmt.Errorf("load configuration: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return runStats{}, errors.New("DATABASE_URL is required for backfill-eklaim-510x")
	}

	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		return runStats{}, fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	repo := repository.NewPostgresRepository(pool)

	var stats runStats
	if opts.LocalOnly {
		stats, err = runLocalBackfill(ctx, pool, repo, opts)
	} else {
		stats, err = runLiveBackfill(ctx, pool, repo, cfg, opts)
	}
	stats.Elapsed = time.Since(started)
	if err != nil {
		return stats, err
	}

	if !opts.DryRun && stats.Updated > 0 {
		if mvErr := repo.RefreshMaterializedViews(ctx, worker.DefaultMaterializedViews); mvErr != nil {
			log.Printf("warning: materialized view refresh failed: %v", mvErr)
		}
	}
	return stats, nil
}

func buildLocalBackfillResult(noSEP, inaCBGCode string, coding eklaim.ClaimCoding) eklaim.EKlaimGroupingResult {
	res := eklaim.EKlaimGroupingResult{
		NoSEP:      strings.TrimSpace(noSEP),
		INACBGCode: strings.TrimSpace(inaCBGCode),
		Coding:     coding,
	}
	if coding.IDRG != nil && coding.IDRG.State == eklaim.GroupingAvailable && !eklaim.InvalidIDRGCode(coding.IDRG.Code) {
		code := strings.TrimSpace(coding.IDRG.Code)
		if code != "" {
			res.IDRGFromEKlaim = true
			res.IDRGCode = &code
			if sev := strings.TrimSpace(coding.IDRG.Severity); sev != "" {
				res.SeverityIDRG = &sev
			}
			if coding.IDRG.Tariff != nil && *coding.IDRG.Tariff > 0 {
				t := *coding.IDRG.Tariff
				res.TarifIDRGSimulasi = &t
			}
		}
	}
	res.Coding.AuditFlags = eklaim.EvaluateClinicalAuditFlags(res)
	return res
}

func runLocalBackfill(ctx context.Context, pool *db.Pool, repo *repository.PostgresRepository, opts options) (runStats, error) {
	var stats runStats
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM claims
		WHERE tahun_pulang = $1 AND ($2 = 0 OR bulan_pulang = $2)
		  AND eklaim_coding IS NOT NULL AND eklaim_coding <> '{}'::jsonb
	`, opts.Year, opts.Month).Scan(&stats.Candidates); err != nil {
		return stats, fmt.Errorf("count local backfill candidates: %w", err)
	}
	if opts.DryRun || stats.Candidates == 0 {
		return stats, nil
	}

	lastSEP := ""
	const pageSize = 500
	for {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		batchLimit := pageSize
		if opts.Limit > 0 {
			remaining := opts.Limit - stats.Processed
			if remaining <= 0 {
				break
			}
			if remaining < batchLimit {
				batchLimit = remaining
			}
		}

		rows, err := pool.Query(ctx, `
			SELECT no_sep, COALESCE(ina_cbg_code, ''), eklaim_coding
			FROM claims
			WHERE tahun_pulang = $1 AND ($2 = 0 OR bulan_pulang = $2)
			  AND eklaim_coding IS NOT NULL AND eklaim_coding <> '{}'::jsonb
			  AND no_sep > $3
			ORDER BY no_sep ASC
			LIMIT $4
		`, opts.Year, opts.Month, lastSEP, batchLimit)
		if err != nil {
			return stats, fmt.Errorf("query local backfill batch: %w", err)
		}

		type localRow struct {
			noSEP      string
			inaCBGCode string
			rawCoding  []byte
		}
		var batch []localRow
		for rows.Next() {
			var r localRow
			if scanErr := rows.Scan(&r.noSEP, &r.inaCBGCode, &r.rawCoding); scanErr != nil {
				rows.Close()
				return stats, scanErr
			}
			batch = append(batch, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return stats, err
		}
		if len(batch) == 0 {
			break
		}

		for _, item := range batch {
			lastSEP = item.noSEP
			stats.Processed++
			var coding eklaim.ClaimCoding
			if err := json.Unmarshal(item.rawCoding, &coding); err != nil {
				stats.Errors++
				continue
			}
			if coding.Empty() {
				continue
			}
			res := buildLocalBackfillResult(item.noSEP, item.inaCBGCode, coding)
			if err := repo.SaveClaimIDRGFromEKlaim(ctx, res, ""); err != nil {
				stats.Errors++
				continue
			}
			stats.Updated++
		}
	}
	return stats, nil
}

func runLiveBackfill(ctx context.Context, pool *db.Pool, repo *repository.PostgresRepository, cfg config.Config, opts options) (runStats, error) {
	var stats runStats
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM claims
		WHERE tahun_pulang = $1 AND ($2 = 0 OR bulan_pulang = $2)
		  AND (eklaim_coding IS NULL OR NOT (eklaim_coding ? 'clinical'))
	`, opts.Year, opts.Month).Scan(&stats.Candidates); err != nil {
		return stats, fmt.Errorf("count live backfill candidates: %w", err)
	}
	if opts.DryRun || stats.Candidates == 0 {
		return stats, nil
	}

	provider, err := eklaim.NewProvider(cfg)
	if err != nil {
		return stats, fmt.Errorf("initialize E-Klaim provider: %w", err)
	}
	if provider == nil {
		return stats, errors.New("E-Klaim provider is disabled (EKLAIM_ADAPTER_MODE=disabled)")
	}

	queryLimit := opts.Limit
	if queryLimit == 0 {
		queryLimit = stats.Candidates
	}

	rows, err := pool.Query(ctx, `
		SELECT no_sep FROM claims
		WHERE tahun_pulang = $1 AND ($2 = 0 OR bulan_pulang = $2)
		  AND (eklaim_coding IS NULL OR NOT (eklaim_coding ? 'clinical'))
		ORDER BY bulan_pulang DESC, no_sep ASC
		LIMIT $3
	`, opts.Year, opts.Month, queryLimit)
	if err != nil {
		return stats, fmt.Errorf("select live backfill candidates: %w", err)
	}
	seps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return stats, fmt.Errorf("read live backfill candidates: %w", err)
	}

	batchStats, err := processLiveSEPs(ctx, seps, provider, repo, cfg.EnableIDRG, time.Duration(opts.RateMS)*time.Millisecond)
	batchStats.Candidates = stats.Candidates
	return batchStats, err
}

func processLiveSEPs(
	ctx context.Context,
	seps []string,
	provider eklaim.EKlaimProvider,
	store eklaimUpdater,
	enableIDRG bool,
	rateDelay time.Duration,
) (runStats, error) {
	var stats runStats
	for i, noSEP := range seps {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		stats.Processed++

		callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		res, err := provider.GetClaimData(callCtx, noSEP)
		cancel()

		if err != nil {
			if errors.Is(err, crypto.ErrCryptoAuth) {
				stats.Errors++
				return stats, err
			}
			if errors.Is(err, eklaim.ErrClaimNotFound) {
				stats.NotFound++
			} else if errors.Is(err, eklaim.ErrNonRetryableWS) {
				stats.NonRetryable++
			} else {
				stats.Errors++
			}
		} else if res != nil {
			if err := store.UpdateClaimFromEKlaim(ctx, *res, enableIDRG); err != nil {
				stats.Errors++
			} else {
				stats.Updated++
			}
		}

		if rateDelay > 0 && i < len(seps)-1 {
			select {
			case <-ctx.Done():
				return stats, ctx.Err()
			case <-time.After(rateDelay):
			}
		}
	}
	return stats, nil
}
