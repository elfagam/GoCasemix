package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
)

// SettingsHandler manages system_settings and triggers MV refresh on update.
type SettingsHandler struct {
	repo       repository.Repository
	engine     *worker.Engine
	enableIDRG bool
}

func NewSettingsHandler(repo repository.Repository, engine *worker.Engine, enableIDRG bool) *SettingsHandler {
	return &SettingsHandler{repo: repo, engine: engine, enableIDRG: enableIDRG}
}

func (h *SettingsHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SETTINGS_READ_ERROR", "Gagal memuat pengaturan sistem.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": items,
	}, h.enableIDRG, "")
}

type updateSettingsRequest struct {
	Settings map[string]string `json:"settings"`
}

func (h *SettingsHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req updateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Settings) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload pengaturan tidak valid.", nil)
		return
	}

	before, _ := h.repo.ListSettings(r.Context())
	var actorID *int64
	if user, ok := middleware.AuthUserFromContext(r.Context()); ok {
		id := user.UserID
		actorID = &id
	}

	if err := h.repo.UpsertSettings(r.Context(), req.Settings, actorID); err != nil {
		writeError(w, http.StatusInternalServerError, "SETTINGS_UPDATE_ERROR", "Gagal memperbarui pengaturan.", nil)
		return
	}

	mvRefreshed := false
	if h.engine != nil {
		if err := h.engine.ForceRefreshMVs(r.Context()); err == nil {
			mvRefreshed = true
		}
	} else {
		if err := h.repo.RefreshMaterializedViews(r.Context(), worker.DefaultMaterializedViews); err == nil {
			mvRefreshed = true
		}
	}

	middleware.RecordAudit(r.Context(), h.repo, r, "UPDATE", "system_settings", "bulk", before, req.Settings, "Update system settings & refresh MV")

	updated, _ := h.repo.ListSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":     updated,
		"mv_refreshed": mvRefreshed,
	}, h.enableIDRG, "")
}

func (h *SettingsHandler) GetMasterLists(w http.ResponseWriter, r *http.Request) {
	listType := strings.TrimSpace(r.URL.Query().Get("list_type"))
	if listType == "" {
		listType = strings.TrimSpace(r.URL.Query().Get("category"))
	}
	items, err := h.repo.ListMasterLists(r.Context(), listType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MASTER_LISTS_READ_ERROR", "Gagal memuat daftar referensi master.", nil)
		return
	}
	writeJSON(w, http.StatusOK, items, h.enableIDRG, "")
}
