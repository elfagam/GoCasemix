package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	config.LoadDotEnvIfPresent(".env", "../.env")

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load worker configuration", "error", err)
		os.Exit(1)
	}

	var pgPool *db.Pool
	var store worker.Store
	if cfg.DatabaseURL != "" {
		pool, err := db.NewPostgresPool(context.Background(), cfg)
		if err != nil {
			if cfg.AppEnv == "production" {
				logger.Error("PostgreSQL connection failed at worker startup in production; refusing in-memory fallback", "error", err)
				os.Exit(1)
			}
			logger.Warn("database connection unavailable at worker startup; using in-memory store", "error", err)
			store = repository.NewMemoryRepository()
		} else {
			pgPool = pool
			defer pgPool.Close()
			store = repository.NewPostgresRepository(pgPool)
			logger.Info("worker connected to PostgreSQL pool")
		}
	} else {
		if cfg.AppEnv == "production" {
			logger.Error("DATABASE_URL is empty at worker startup in production; refusing in-memory fallback")
			os.Exit(1)
		}
		store = repository.NewMemoryRepository()
	}

	simrsProvider, err := simrs.NewProvider(cfg)
	if err != nil {
		logger.Error("failed to initialize SIMRS provider", "mode", cfg.SIMRSAdapterMode, "error", err)
		os.Exit(1)
	}
	if closer, ok := simrsProvider.(io.Closer); ok {
		defer closer.Close()
	}

	eklaimProvider, err := eklaim.NewProvider(cfg)
	if err != nil {
		logger.Error("failed to initialize E-Klaim provider", "mode", cfg.EKlaimAdapterMode, "error", err)
		os.Exit(1)
	}

	vklaimProvider, err := vklaim.NewProvider(cfg)
	if err != nil {
		logger.Error("failed to initialize V-Klaim provider", "mode", cfg.VKlaimAdapterMode, "error", err)
		os.Exit(1)
	}

	engine := worker.NewEngine(store, simrsProvider, eklaimProvider, vklaimProvider, worker.EngineOptions{
		EnableIDRG: cfg.EnableIDRG,
		Logger:     logger,
	})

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

	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, worker.WorkerASIMRS, cfg.SIMRSPollInterval, func(runCtx context.Context) error {
			res, err := engine.RunWorkerA(runCtx)
			if err != nil {
				return err
			}
			logger.Info("worker sync completed", "worker", res.WorkerName, "fetched", res.RecordsFetched, "upserted", res.RecordsUpserted, "mv_refreshed", res.MVRefreshed)
			return nil
		})
	}()

	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, worker.WorkerBEKlaim, cfg.EKlaimPollInterval, func(runCtx context.Context) error {
			res, err := engine.RunWorkerB(runCtx)
			if err != nil {
				return err
			}
			logger.Info("worker sync completed", "worker", res.WorkerName, "fetched", res.RecordsFetched, "upserted", res.RecordsUpserted, "mv_refreshed", res.MVRefreshed)
			return nil
		})
	}()

	go func() {
		defer wg.Done()
		runWorkerLoop(ctx, logger, worker.WorkerCVKlaim, cfg.VKlaimPollInterval, func(runCtx context.Context) error {
			res, err := engine.RunWorkerC(runCtx)
			if err != nil {
				return err
			}
			logger.Info("worker sync completed", "worker", res.WorkerName, "fetched", res.RecordsFetched, "upserted", res.RecordsUpserted, "mv_refreshed", res.MVRefreshed)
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
