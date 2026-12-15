package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/rsas/gocasemix/backend/internal/crypto"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

const (
	WorkerASIMRS  = "WORKER_A_SIMRS"
	WorkerBEKlaim = "WORKER_B_EKLAIM"
	WorkerCVKlaim = "WORKER_C_VKLAIM"
)

var (
	ErrUnknownWorker  = errors.New("unknown worker name")
	ErrWorkerDisabled = errors.New("worker is disabled")
	ErrCircuitOpen    = errors.New("worker circuit breaker is open")
)

// DefaultMaterializedViews lists the Wave 1 MVs refreshed CONCURRENTLY after sync.
var DefaultMaterializedViews = []string{
	"mv_d01_d02_claim_monthly",
	"mv_d04_claim_aging",
	"mv_d06_d07_idrg_severity",
	"mv_d09_d11_cost_los_readmisi",
}

// Checkpoint mirrors sync_checkpoints in PostgreSQL.
type Checkpoint struct {
	WorkerName       string     `json:"worker_name"`
	LastWatermarkTS  *time.Time `json:"last_watermark_ts,omitempty"`
	LastWatermarkDay *time.Time `json:"last_watermark_date,omitempty"`
	LastCursor       string     `json:"last_cursor,omitempty"`
	LastStatus       string     `json:"last_status"`
	ConsecutiveFails int        `json:"consecutive_fails"`
	CircuitOpenUntil *time.Time `json:"circuit_open_until,omitempty"`
	LastRunAt        *time.Time `json:"last_run_at,omitempty"`
	LastSuccessAt    *time.Time `json:"last_success_at,omitempty"`
}

// SyncLog mirrors sync_logs in PostgreSQL (strictly Zero PII; never stores raw payloads).
type SyncLog struct {
	ID              int64      `json:"id"`
	WorkerName      string     `json:"worker_name"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	Status          string     `json:"status"`
	RecordsFetched  int        `json:"records_fetched"`
	RecordsUpserted int        `json:"records_upserted"`
	RecordsFailed   int        `json:"records_failed"`
	ErrorSummary    string     `json:"error_summary,omitempty"`
	DurationMS      int        `json:"duration_ms"`
}

// SyncResult summarizes a single worker execution.
type SyncResult struct {
	WorkerName      string `json:"worker_name"`
	Status          string `json:"status"`
	RecordsFetched  int    `json:"records_fetched"`
	RecordsUpserted int    `json:"records_upserted"`
	RecordsFailed   int    `json:"records_failed"`
	MVRefreshed     bool   `json:"mv_refreshed"`
	DurationMS      int    `json:"duration_ms"`
}

// Store abstracts persistence for the 3 independent sync workers.
type Store interface {
	UpsertClaimFromSIMRS(ctx context.Context, ep simrs.SIMRSEpisode) error
	ListPendingEKlaimSEPs(ctx context.Context, limit int) ([]string, error)
	UpdateClaimFromEKlaim(ctx context.Context, res eklaim.EKlaimGroupingResult, enableIDRG bool) error
	UpdateClaimFromVKlaim(ctx context.Context, rec vklaim.VKlaimRecord) error

	GetCheckpoint(ctx context.Context, workerName string) (Checkpoint, error)
	SaveCheckpoint(ctx context.Context, cp Checkpoint) error
	CreateSyncLog(ctx context.Context, log SyncLog) (int64, error)
	FinishSyncLog(ctx context.Context, log SyncLog) error
	ListSyncCheckpoints(ctx context.Context) ([]Checkpoint, error)
	ListRecentSyncLogs(ctx context.Context, limit int) ([]SyncLog, error)

	RefreshMaterializedViews(ctx context.Context, views []string) error
}

// EngineOptions tunes retry, debounce, and feature flags for the sync engine.
type EngineOptions struct {
	EnableIDRG       bool
	MaxRetries       int
	BaseBackoff      time.Duration
	MVDebounceWindow time.Duration
	EKlaimBatchSize  int
	Logger           *slog.Logger
}

// Engine coordinates Worker A (SIMRS), Worker B (E-Klaim), and Worker C (V-Klaim)
// with incremental watermarks, column ownership, backoff retry, and debounced MV refresh.
type Engine struct {
	store  Store
	simrs  simrs.SIMRSProvider
	eklaim eklaim.EKlaimProvider
	vklaim vklaim.VKlaimProvider
	opts   EngineOptions

	mvMu          sync.Mutex
	lastMVRefresh time.Time
	nowFn         func() time.Time
}

// NewEngine constructs a Sync Engine with safe production defaults.
func NewEngine(
	store Store,
	simrsProv simrs.SIMRSProvider,
	eklaimProv eklaim.EKlaimProvider,
	vklaimProv vklaim.VKlaimProvider,
	opts EngineOptions,
) *Engine {
	if opts.MaxRetries <= 0 {
		opts.MaxRetries = 5
	}
	if opts.BaseBackoff <= 0 {
		opts.BaseBackoff = 2 * time.Second
	}
	if opts.MVDebounceWindow <= 0 {
		opts.MVDebounceWindow = 60 * time.Second
	}
	if opts.EKlaimBatchSize <= 0 {
		opts.EKlaimBatchSize = 500
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Engine{
		store:  store,
		simrs:  simrsProv,
		eklaim: eklaimProv,
		vklaim: vklaimProv,
		opts:   opts,
		nowFn:  func() time.Time { return time.Now().UTC() },
	}
}

// TriggerWorker executes a single sync cycle for the named worker.
func (e *Engine) TriggerWorker(ctx context.Context, workerName string) (SyncResult, error) {
	switch workerName {
	case WorkerASIMRS:
		return e.RunWorkerA(ctx)
	case WorkerBEKlaim:
		return e.RunWorkerB(ctx)
	case WorkerCVKlaim:
		return e.RunWorkerC(ctx)
	default:
		return SyncResult{}, fmt.Errorf("%w: %s", ErrUnknownWorker, workerName)
	}
}

// RunWorkerA pulls incremental Zero-PII episodes from SIMRSProvider and upserts by no_sep.
func (e *Engine) RunWorkerA(ctx context.Context) (SyncResult, error) {
	return e.executeTracked(ctx, WorkerASIMRS, func(runCtx context.Context, cp *Checkpoint) (fetched, upserted, failed int, err error) {
		now := e.nowFn()
		var cursor string
		var updatedSince *time.Time
		var maxUpdated *time.Time
		if cp.LastWatermarkTS != nil {
			t := cp.LastWatermarkTS.UTC()
			if t.After(now) {
				t = now
			}
			u := t
			updatedSince = &u
			m := t
			maxUpdated = &m
		}

		for {
			var resp simrs.FetchEpisodesResponse
			err = e.withRetry(runCtx, func() error {
				var fetchErr error
				resp, fetchErr = e.simrs.FetchEpisodes(runCtx, simrs.FetchEpisodesRequest{
					UpdatedSince: updatedSince,
					Cursor:       cursor,
					Limit:        200,
				})
				return fetchErr
			})
			if err != nil {
				return fetched, upserted, failed, err
			}

			fetched += len(resp.Data)
			for _, ep := range resp.Data {
				if err := e.store.UpsertClaimFromSIMRS(runCtx, ep); err != nil {
					failed++
					continue
				}
				upserted++
				if maxUpdated == nil || ep.SIMRSUpdatedAt.After(*maxUpdated) {
					t := ep.SIMRSUpdatedAt.UTC()
					maxUpdated = &t
				}
			}

			if !resp.Pagination.HasMore || resp.Pagination.NextCursor == "" {
				break
			}
			cursor = resp.Pagination.NextCursor
		}

		if maxUpdated != nil {
			capNow := e.nowFn()
			if maxUpdated.After(capNow) {
				t := capNow
				maxUpdated = &t
			}
			cp.LastWatermarkTS = maxUpdated
		}
		cp.LastCursor = cursor
		return fetched, upserted, failed, nil
	})
}

// RunWorkerB refreshes grouping and rechecks claims awaiting evidence of BPJS dispatch.
func (e *Engine) RunWorkerB(ctx context.Context) (SyncResult, error) {
	if e.eklaim == nil {
		return SyncResult{WorkerName: WorkerBEKlaim, Status: "DISABLED"}, ErrWorkerDisabled
	}
	if locker, ok := e.store.(EKlaimSyncLocker); ok {
		unlock, locked, err := locker.TryLockEKlaimSync(ctx)
		if err != nil {
			return SyncResult{WorkerName: WorkerBEKlaim, Status: "FAILED"}, err
		}
		if !locked {
			return SyncResult{WorkerName: WorkerBEKlaim, Status: "DEFERRED"}, nil
		}
		defer unlock()
	}
	return e.executeTracked(ctx, WorkerBEKlaim, func(runCtx context.Context, cp *Checkpoint) (fetched, upserted, failed int, err error) {
		seps, err := e.store.ListPendingEKlaimSEPs(runCtx, e.opts.EKlaimBatchSize)
		if err != nil {
			return 0, 0, 0, err
		}
		fetched = len(seps)
		for _, noSEP := range seps {
			var grouping *eklaim.EKlaimGroupingResult
			err = e.withRetry(runCtx, func() error {
				var callErr error
				grouping, callErr = e.eklaim.GetClaimData(runCtx, noSEP)
				return callErr
			})
			if err != nil && !errors.Is(err, eklaim.ErrClaimNotFound) {
				if errors.Is(err, crypto.ErrCryptoAuth) {
					// Fail-fast on invalid E-Klaim key/HMAC signature
					return fetched, upserted, failed + 1, err
				}
				var wsErr *eklaim.EKlaimWSError
				if errors.As(err, &wsErr) && errors.Is(err, eklaim.ErrNonRetryableWS) {
					e.opts.Logger.Warn("eklaim non-retryable ws error",
						"no_sep", noSEP,
						"meta_code", wsErr.MetaCode,
						"error_no", wsErr.ErrorNo,
						"category", string(wsErr.Category),
					)
				}
				failed++
				continue
			}
			if grouping == nil || errors.Is(err, eklaim.ErrClaimNotFound) {
				// Defer missing claims until the next eligible recheck.
				if stampErr := e.store.UpdateClaimFromEKlaim(runCtx, eklaim.EKlaimGroupingResult{NoSEP: noSEP}, false); stampErr != nil {
					failed++
				}
				continue
			}
			if !e.opts.EnableIDRG {
				grouping.IDRGCode = nil
				grouping.SeverityIDRG = nil
				grouping.TarifIDRGSimulasi = nil
			}
			if err := e.store.UpdateClaimFromEKlaim(runCtx, *grouping, e.opts.EnableIDRG); err != nil {
				failed++
				continue
			}
			upserted++
		}
		now := e.nowFn()
		cp.LastWatermarkTS = &now
		return fetched, upserted, failed, nil
	})
}

// RunWorkerC pulls BPJS V-Klaim claim monitoring records (PII stripped in-memory) and updates status/approved amount.
func (e *Engine) RunWorkerC(ctx context.Context) (SyncResult, error) {
	return e.executeTracked(ctx, WorkerCVKlaim, func(runCtx context.Context, cp *Checkpoint) (fetched, upserted, failed int, err error) {
		today := e.nowFn().Truncate(24 * time.Hour)
		targetDate := today
		if cp.LastWatermarkDay != nil && !cp.LastWatermarkDay.After(today) {
			targetDate = *cp.LastWatermarkDay
		}

		for _, jenisRawat := range []string{"RI", "RJ"} {
			var recs []vklaim.VKlaimRecord
			err = e.withRetry(runCtx, func() error {
				var callErr error
				recs, callErr = e.vklaim.FetchClaimMonitoring(runCtx, targetDate, jenisRawat, "")
				return callErr
			})
			if err != nil {
				if errors.Is(err, crypto.ErrCryptoAuth) {
					return fetched, upserted, failed + 1, err
				}
				return fetched, upserted, failed, err
			}

			fetched += len(recs)
			for _, rec := range recs {
				if err := e.store.UpdateClaimFromVKlaim(runCtx, rec); err != nil {
					failed++
					continue
				}
				upserted++
			}
		}

		today = e.nowFn().Truncate(24 * time.Hour)
		cp.LastWatermarkDay = &today
		return fetched, upserted, failed, nil
	})
}

func (e *Engine) executeTracked(
	ctx context.Context,
	workerName string,
	fn func(ctx context.Context, cp *Checkpoint) (fetched, upserted, failed int, err error),
) (SyncResult, error) {
	started := e.nowFn()
	cp, err := e.store.GetCheckpoint(ctx, workerName)
	if err != nil {
		cp = Checkpoint{WorkerName: workerName, LastStatus: "IDLE"}
	}

	if cp.CircuitOpenUntil != nil && started.Before(*cp.CircuitOpenUntil) {
		return SyncResult{WorkerName: workerName, Status: "FAILED"}, ErrCircuitOpen
	}

	cp.LastStatus = "RUNNING"
	cp.LastRunAt = &started
	_ = e.store.SaveCheckpoint(ctx, cp)

	logID, _ := e.store.CreateSyncLog(ctx, SyncLog{
		WorkerName: workerName,
		StartedAt:  started,
		Status:     "RUNNING",
	})

	fetched, upserted, failed, runErr := fn(ctx, &cp)
	finished := e.nowFn()
	durationMS := int(finished.Sub(started).Milliseconds())

	status := "SUCCESS"
	errSummary := ""
	if runErr != nil {
		status = "FAILED"
		errSummary = runErr.Error()
		cp.ConsecutiveFails++
		if cp.ConsecutiveFails >= 5 {
			openUntil := finished.Add(10 * time.Minute)
			cp.CircuitOpenUntil = &openUntil
		}
	} else if failed > 0 {
		status = "PARTIAL"
		cp.ConsecutiveFails = 0
		cp.CircuitOpenUntil = nil
		cp.LastSuccessAt = &finished
	} else {
		cp.ConsecutiveFails = 0
		cp.CircuitOpenUntil = nil
		cp.LastSuccessAt = &finished
	}
	cp.LastStatus = status
	_ = e.store.SaveCheckpoint(ctx, cp)

	_ = e.store.FinishSyncLog(ctx, SyncLog{
		ID:              logID,
		WorkerName:      workerName,
		StartedAt:       started,
		FinishedAt:      &finished,
		Status:          status,
		RecordsFetched:  fetched,
		RecordsUpserted: upserted,
		RecordsFailed:   failed,
		ErrorSummary:    errSummary,
		DurationMS:      durationMS,
	})

	mvRefreshed := false
	if upserted > 0 {
		mvRefreshed = e.debouncedRefreshMV(ctx)
	}

	return SyncResult{
		WorkerName:      workerName,
		Status:          status,
		RecordsFetched:  fetched,
		RecordsUpserted: upserted,
		RecordsFailed:   failed,
		MVRefreshed:     mvRefreshed,
		DurationMS:      durationMS,
	}, runErr
}

func (e *Engine) withRetry(ctx context.Context, op func() error) error {
	var lastErr error
	delay := e.opts.BaseBackoff
	for attempt := 0; attempt < e.opts.MaxRetries; attempt++ {
		lastErr = op()
		if lastErr == nil {
			return nil
		}
		// Never retry cryptographic auth/key errors, missing E-Klaim claims (E2004),
		// or deterministic non-retryable E-Klaim WS errors (E2001-E2066 except E2029, E2101).
		if errors.Is(lastErr, crypto.ErrCryptoAuth) || errors.Is(lastErr, eklaim.ErrClaimNotFound) || errors.Is(lastErr, eklaim.ErrNonRetryableWS) {
			return lastErr
		}
		if attempt == e.opts.MaxRetries-1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return lastErr
}

// debouncedRefreshMV triggers REFRESH MATERIALIZED VIEW CONCURRENTLY at most once per debounce window.
func (e *Engine) debouncedRefreshMV(ctx context.Context) bool {
	e.mvMu.Lock()
	now := e.nowFn()
	if !e.lastMVRefresh.IsZero() && now.Sub(e.lastMVRefresh) < e.opts.MVDebounceWindow {
		e.mvMu.Unlock()
		return false
	}
	e.lastMVRefresh = now
	e.mvMu.Unlock()

	if err := e.store.RefreshMaterializedViews(ctx, DefaultMaterializedViews); err != nil {
		e.opts.Logger.Error("debounced MV refresh failed", "error", err)
		return false
	}
	return true
}

// ForceRefreshMVs refreshes Materialized Views immediately (used after PUT /api/v1/settings).
func (e *Engine) ForceRefreshMVs(ctx context.Context) error {
	e.mvMu.Lock()
	e.lastMVRefresh = e.nowFn()
	e.mvMu.Unlock()
	return e.store.RefreshMaterializedViews(ctx, DefaultMaterializedViews)
}
