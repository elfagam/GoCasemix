package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

func (h *OperationalHandler) canSyncClaimIDRG() bool {
	return h.enableIDRG && h.eklaimLive && h.engine != nil
}

func (h *OperationalHandler) SyncClaimIDRG(w http.ResponseWriter, r *http.Request) {
	if !h.canSyncClaimIDRG() {
		writeError(w, http.StatusServiceUnavailable, "IDRG_SYNC_DISABLED", "Sinkronisasi iDRG dari E-Klaim belum aktif.", nil)
		return
	}
	noSEP := strings.TrimSpace(r.Header.Get("X-Claim-SEP"))
	if noSEP == "" || utf8.RuneCountInString(noSEP) > 40 {
		writeError(w, http.StatusBadRequest, "INVALID_SEP", "Pilih nomor SEP yang valid.", nil)
		return
	}

	ctx := r.Context()
	scope := middleware.SMFScopeFromContext(ctx)
	claim, err := h.repo.LookupClaimBySEP(ctx, noSEP)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && scope != "" && claim.SMFCode != scope) {
		writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}

	status, err := h.engine.SyncClaimIDRG(ctx, claim.NoSEP, scope)
	switch {
	case errors.Is(err, worker.ErrEKlaimSyncBusy):
		writeError(w, http.StatusConflict, "EKLAIM_SYNC_BUSY", "E-Klaim sedang menjalankan sinkronisasi lain. Coba lagi setelah proses itu selesai.", nil)
		return
	case errors.Is(err, worker.ErrWorkerDisabled):
		writeError(w, http.StatusServiceUnavailable, "IDRG_SYNC_DISABLED", "Sinkronisasi iDRG dari E-Klaim belum aktif.", nil)
		return
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "EKLAIM_SYNC_TIMEOUT", "Waktu tunggu E-Klaim habis. Coba sinkronkan kembali.", nil)
		return
	case errors.Is(err, worker.ErrIDRGUpstream):
		writeError(w, http.StatusBadGateway, "IDRG_SYNC_FAILED", "Gagal membaca hasil iDRG dari E-Klaim.", nil)
		return
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "IDRG_SYNC_FAILED", "Gagal menyimpan hasil iDRG dari E-Klaim.", nil)
		return
	}

	_ = middleware.RecordAudit(ctx, h.repo, r, "TRIGGER_SYNC", "idrg_parallel", claim.NoSEP, nil,
		map[string]any{"status": status}, "Sinkronisasi hasil iDRG per SEP")

	var grouping *repository.IDRGEKlaimGrouping
	var coding *repository.EKlaimCodingDetail
	if status != worker.IDRGClaimNotFound {
		detail, err := h.repo.GetIDRGParallelDetail(ctx, claim.NoSEP, scope)
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Hasil iDRG tersimpan. Muat ulang rincian SEP untuk melihatnya.", nil)
			return
		}
		grouping, coding = detail.EKlaim, detail.Coding
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		Status worker.IDRGClaimSyncStatus     `json:"status"`
		EKlaim *repository.IDRGEKlaimGrouping `json:"eklaim"`
		Coding *repository.EKlaimCodingDetail `json:"coding"`
	}{status, grouping, coding}, h.enableIDRG, scope)
}

// SyncClaimStatus calls the optional read-only E-Klaim get_claim_status method
// when ENABLE_EKLAIM_CLAIM_STATUS=true. Disabled by default to avoid extra E-Klaim load.
func (h *OperationalHandler) SyncClaimStatus(w http.ResponseWriter, r *http.Request) {
	if !h.enableEKlaimClaimStatus || !h.eklaimLive || h.engine == nil {
		writeError(w, http.StatusServiceUnavailable, "EKLAIM_CLAIM_STATUS_DISABLED", "Sinkronisasi status klaim BPJS dari E-Klaim belum diaktifkan.", nil)
		return
	}
	noSEP := strings.TrimSpace(r.Header.Get("X-Claim-SEP"))
	if noSEP == "" || utf8.RuneCountInString(noSEP) > 40 {
		writeError(w, http.StatusBadRequest, "INVALID_SEP", "Pilih nomor SEP yang valid.", nil)
		return
	}

	ctx := r.Context()
	scope := middleware.SMFScopeFromContext(ctx)
	claim, err := h.repo.LookupClaimBySEP(ctx, noSEP)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && scope != "" && claim.SMFCode != scope) {
		writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}

	st, err := h.engine.SyncClaimStatus(ctx, claim.NoSEP, scope)
	switch {
	case errors.Is(err, eklaim.ErrClaimNotFound):
		writeError(w, http.StatusNotFound, "CLAIM_NOT_FOUND", "Data klaim belum ditemukan di E-Klaim.", nil)
		return
	case errors.Is(err, worker.ErrEKlaimSyncBusy):
		writeError(w, http.StatusConflict, "EKLAIM_SYNC_BUSY", "E-Klaim sedang menjalankan sinkronisasi lain.", nil)
		return
	case errors.Is(err, worker.ErrWorkerDisabled):
		writeError(w, http.StatusServiceUnavailable, "EKLAIM_CLAIM_STATUS_DISABLED", "Sinkronisasi status klaim BPJS dari E-Klaim belum diaktifkan.", nil)
		return
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "EKLAIM_SYNC_TIMEOUT", "Waktu tunggu E-Klaim habis.", nil)
		return
	case errors.Is(err, worker.ErrIDRGUpstream):
		writeError(w, http.StatusBadGateway, "EKLAIM_STATUS_FAILED", "Gagal membaca status klaim dari E-Klaim.", nil)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "EKLAIM_STATUS_FAILED", "Gagal menyimpan status klaim dari E-Klaim.", nil)
		return
	}

	_ = middleware.RecordAudit(ctx, h.repo, r, "TRIGGER_SYNC", "eklaim_claim_status", claim.NoSEP, nil,
		map[string]any{"status": st.Status}, "Sinkronisasi status klaim BPJS (get_claim_status)")

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st, h.enableIDRG, scope)
}
