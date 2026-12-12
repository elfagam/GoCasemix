package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
)

type healthResponse struct {
	Status     string    `json:"status"`
	Service    string    `json:"service"`
	Env        string    `json:"env"`
	EnableIDRG bool      `json:"enable_idrg"`
	DBStatus   string    `json:"db_status"`
	Timestamp  time.Time `json:"timestamp"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	var pgPool *db.Pool
	if cfg.DatabaseURL != "" {
		pool, err := db.NewPostgresPool(context.Background(), cfg)
		if err != nil {
			logger.Warn("database connection unavailable at startup; running in degraded health mode", "error", err)
		} else {
			pgPool = pool
			defer pgPool.Close()
			logger.Info("connected to PostgreSQL pool")
		}
	} else {
		logger.Info("DATABASE_URL not configured; starting API without database pool")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		dbStatus := "not_configured"
		httpStatus := http.StatusOK

		if pgPool != nil {
			if err := pgPool.HealthCheck(r.Context()); err != nil {
				dbStatus = "unreachable"
				httpStatus = http.StatusServiceUnavailable
			} else {
				dbStatus = "ok"
			}
		}

		resp := healthResponse{
			Status:     "ok",
			Service:    "casemix-api",
			Env:        cfg.AppEnv,
			EnableIDRG: cfg.EnableIDRG,
			DBStatus:   dbStatus,
			Timestamp:  time.Now().UTC(),
		}
		if httpStatus != http.StatusOK {
			resp.Status = "degraded"
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(httpStatus)
		_ = json.NewEncoder(w).Encode(resp)
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.APIPort),
		Handler:           mux,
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
