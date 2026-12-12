package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load worker configuration", "error", err)
		os.Exit(1)
	}

	var pgPool *db.Pool
	if cfg.DatabaseURL != "" {
		pool, err := db.NewPostgresPool(context.Background(), cfg)
		if err != nil {
			logger.Warn("database connection unavailable at worker startup", "error", err)
		} else {
			pgPool = pool
			defer pgPool.Close()
			logger.Info("worker connected to PostgreSQL pool")
		}
	}

	// Phase 0: Wire pluggable provider adapters (Mock default; Live/HTTP/MySQL-RO implemented in Phase 1).
	var simrsProvider simrs.SIMRSProvider = simrs.NewMockAdapter()
	var eklaimProvider eklaim.EKlaimProvider = eklaim.NewMockAdapter(cfg.EnableIDRG)
	var vklaimProvider vklaim.VKlaimProvider = vklaim.NewMockAdapter()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting 3 independent Casemix sync workers",
		"simrs_mode", cfg.SIMRSAdapterMode,
		"simrs_interval", cfg.SIMRSPollInterval.String(),
		"eklaim_mode", cfg.EKlaimAdapterMode,
		"eklaim_interval", cfg.EKlaimPollInterval.String(),
		"vklaim_mode", cfg.VKlaimAdapterMode,
		"vklaim_interval", cfg.VKlaimPollInterval.String(),
		"enable_idrg", cfg.EnableIDRG,
		"db_connected", pgPool != nil,
	)

	var wg sync.WaitGroup
	wg.Add(3)

	// Worker A: SIMRS Khanza Read-Only
	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, "WORKER_A_SIMRS", cfg.SIMRSPollInterval, func(runCtx context.Context) error {
			if err := simrsProvider.HealthCheck(runCtx); err != nil {
				return err
			}
			resp, err := simrsProvider.FetchEpisodes(runCtx, simrs.FetchEpisodesRequest{Limit: 200})
			if err != nil {
				return err
			}
			logger.Info("worker tick completed", "worker", "WORKER_A_SIMRS", "records_fetched", len(resp.Data))
			return nil
		})
	}()

	// Worker B: E-Klaim Kemenkes
	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, "WORKER_B_EKLAIM", cfg.EKlaimPollInterval, func(runCtx context.Context) error {
			if err := eklaimProvider.HealthCheck(runCtx); err != nil {
				return err
			}
			logger.Info("worker tick completed", "worker", "WORKER_B_EKLAIM", "enable_idrg", cfg.EnableIDRG)
			return nil
		})
	}()

	// Worker C: V-Klaim BPJS Kesehatan
	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, "WORKER_C_VKLAIM", cfg.VKlaimPollInterval, func(runCtx context.Context) error {
			if err := vklaimProvider.HealthCheck(runCtx); err != nil {
				return err
			}
			records, err := vklaimProvider.FetchClaimMonitoring(runCtx, time.Now().UTC(), "RI", "TERKIRIM")
			if err != nil {
				return err
			}
			logger.Info("worker tick completed", "worker", "WORKER_C_VKLAIM", "records_fetched", len(records))
			return nil
		})
	}()

	<-ctx.Done()
	logger.Info("shutdown signal received; waiting for workers to exit")
	wg.Wait()
	logger.Info("all Casemix sync workers stopped cleanly")
}

func runWorkerLoop(ctx context.Context, logger *slog.Logger, name string, interval time.Duration, tickFn func(context.Context) error) {
	if err := tickFn(ctx); err != nil {
		logger.Error("initial worker tick failed", "worker", name, "error", err)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := tickFn(ctx); err != nil {
				logger.Error("scheduled worker tick failed", "worker", name, "error", err)
			}
		}
	}
}
