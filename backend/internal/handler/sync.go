package handler

import (
	"errors"
	"net/http"

	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
)

// SyncHandler exposes worker checkpoints, recent logs, and manual ADMIN_IT trigger.
type SyncHandler struct {
	repo       repository.Repository
	engine     *worker.Engine
	enableIDRG bool
}

func NewSyncHandler(repo repository.Repository, engine *worker.Engine, enableIDRG bool) *SyncHandler {
	return &SyncHandler{repo: repo, engine: engine, enableIDRG: enableIDRG}
}

func (h *SyncHandler) Status(w http.ResponseWriter, r *http.Request) {
	checkpoints, err := h.repo.ListSyncCheckpoints(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_ERROR", "Gagal memuat status checkpoint worker.", nil)
		return
	}
	logs, err := h.repo.ListRecentSyncLogs(r.Context(), 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_LOGS_ERROR", "Gagal memuat riwayat sinkronisasi.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"checkpoints": checkpoints,
		"recent_logs": logs,
	}, h.enableIDRG, "")
}

func (h *SyncHandler) Trigger(w http.ResponseWriter, r *http.Request) {
	workerName := r.PathValue("worker")
	if workerName == "" {
		writeError(w, http.StatusBadRequest, "MISSING_WORKER", "Nama worker wajib diisi.", nil)
		return
	}
	if h.engine == nil {
		writeError(w, http.StatusServiceUnavailable, "ENGINE_UNAVAILABLE", "Sync engine belum terinisialisasi.", nil)
		return
	}

	res, err := h.engine.TriggerWorker(r.Context(), workerName)
	if errors.Is(err, worker.ErrUnknownWorker) {
		writeError(w, http.StatusBadRequest, "UNKNOWN_WORKER", "Worker tidak dikenal. Gunakan WORKER_A_SIMRS, WORKER_B_EKLAIM, atau WORKER_C_VKLAIM.", nil)
		return
	}
	if errors.Is(err, worker.ErrCircuitOpen) {
		writeError(w, http.StatusServiceUnavailable, "CIRCUIT_OPEN", "Circuit breaker worker sedang terbuka.", nil)
		return
	}

	middleware.RecordAudit(r.Context(), h.repo, r, "TRIGGER_SYNC", "sync_checkpoints", workerName, nil, res, "Manual sync trigger by ADMIN_IT")

	if err != nil {
		writeError(w, http.StatusBadGateway, "SYNC_FAILED", "Sinkronisasi worker gagal dijalankan.", map[string]any{
			"worker": workerName,
			"result": res,
		})
		return
	}

	writeJSON(w, http.StatusOK, res, h.enableIDRG, "")
}
