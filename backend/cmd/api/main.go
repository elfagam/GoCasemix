package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/handler"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	var pgPool *db.Pool
	var repo repository.Repository
	if cfg.DatabaseURL != "" {
		pool, err := db.NewPostgresPool(context.Background(), cfg)
		if err != nil {
			logger.Warn("database connection unavailable at startup; falling back to in-memory repository", "error", err)
			repo = repository.NewMemoryRepository()
		} else {
			pgPool = pool
			defer pgPool.Close()
			repo = repository.NewPostgresRepository(pgPool)
			logger.Info("connected to PostgreSQL pool")
		}
	} else {
		logger.Info("DATABASE_URL not configured; using in-memory repository fallback for local development")
		repo = repository.NewMemoryRepository()
	}

	tokenMgr, err := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL, cfg.CookieSecure)
	if err != nil {
		logger.Error("failed to initialize token manager", "error", err)
		os.Exit(1)
	}

	syncEngine := worker.NewEngine(
		repo,
		simrs.NewMockAdapter(),
		eklaim.NewMockAdapter(cfg.EnableIDRG),
		vklaim.NewMockAdapter(),
		worker.EngineOptions{
			EnableIDRG: cfg.EnableIDRG,
			Logger:     logger,
		},
	)

	router := handler.NewRouter(handler.RouterDeps{
		Config: cfg,
		Pool:   pgPool,
		Repo:   repo,
		Tokens: tokenMgr,
		Engine: syncEngine,
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.APIPort),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting Casemix Data Hub API",
			"port", cfg.APIPort,
			"env", cfg.AppEnv,
			"enable_idrg", cfg.EnableIDRG,
			"db_connected", pgPool != nil,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	case <-sigCtx.Done():
		logger.Info("shutdown signal received; draining HTTP connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("Casemix Data Hub API stopped cleanly")
}
