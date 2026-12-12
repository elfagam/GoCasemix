package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// ReconciliationHandler serves the strict D10 Reconciliation state machine
// with separation of duties between Casemix (KEPALA_PENJAMINAN / VERIFIKATOR) and Keuangan (KEUANGAN).
type ReconciliationHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

func NewReconciliationHandler(repo repository.Repository, enableIDRG bool) *ReconciliationHandler {
	return &ReconciliationHandler{repo: repo, enableIDRG: enableIDRG}
}

func parseOptionalDateField(raw *string) (*string, *time.Time, error) {
	if raw == nil {
		return nil, nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil, nil
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return nil, nil, err
	}
	u := parsed.UTC()
	formatted := u.Format("2006-01-02")
	return &formatted, &u, nil
}

// List handles GET /api/v1/reconciliations.
func (h *ReconciliationHandler) List(w http.ResponseWriter, r *http.Request) {
	tahun := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("tahun")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2020 || parsed > 2100 {
			writeError(w, http.StatusBadRequest, "INVALID_FILTER", "invalid query parameter: tahun", nil)
			return
		}
		tahun = parsed
	}
	items, err := h.repo.ListReconciliations(r.Context(), tahun)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar rekonsiliasi.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, "ALL")
}

// GetByID handles GET /api/v1/reconciliations/{id}.
func (h *ReconciliationHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}
	rec, err := h.repo.GetReconciliationByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat detail rekonsiliasi.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, rec, enableIDRG, "ALL")
}

type reconciliationItemPayload struct {
	ID                int64  `json:"id,omitempty"`
	JenisRawat        string `json:"jenis_rawat"`
	NomorBA           string `json:"nomor_ba"`
	JumlahBerkas      int    `json:"jumlah_berkas"`
	NilaiDiajukan     int64  `json:"nilai_diajukan"`
	NilaiDisetujuiBA  int64  `json:"nilai_disetujui_ba"`
	PenjelasanSelisih string `json:"penjelasan_selisih"`
}

type upsertReconciliationRequest struct {
	Tahun             int                         `json:"tahun"`
	BulanPelayanan    int                         `json:"bulan_pelayanan"`
	TglKirim          *string                     `json:"tgl_kirim"`
	TglBA             *string                     `json:"tgl_ba"`
	PenjelasanSelisih string                      `json:"penjelasan_selisih"`
	Items             []reconciliationItemPayload `json:"items"`
}

func validateReconciliationItems(items []reconciliationItemPayload) ([]repository.ReconciliationItemRecord, string) {
	if len(items) == 0 {
		return nil, "minimal 1 baris rincian (items) wajib diisi."
	}
	out := make([]repository.ReconciliationItemRecord, 0, len(items))
	for _, it := range items {
		jr := strings.ToUpper(strings.TrimSpace(it.JenisRawat))
		if jr != "RI" && jr != "RJ" {
			return nil, "jenis_rawat pada items harus RI atau RJ."
		}
		if it.JumlahBerkas < 0 || it.NilaiDiajukan < 0 || it.NilaiDisetujuiBA < 0 {
			return nil, "jumlah_berkas, nilai_diajukan, dan nilai_disetujui_ba tidak boleh negatif."
		}
		out = append(out, repository.ReconciliationItemRecord{
			ID:                it.ID,
			JenisRawat:        jr,
			NomorBA:           strings.TrimSpace(it.NomorBA),
			JumlahBerkas:      it.JumlahBerkas,
			NilaiDiajukan:     it.NilaiDiajukan,
			NilaiDisetujuiBA:  it.NilaiDisetujuiBA,
			PenjelasanSelisih: strings.TrimSpace(it.PenjelasanSelisih),
		})
	}
	return out, ""
}

// Create handles POST /api/v1/reconciliations (KEPALA_PENJAMINAN, VERIFIKATOR only).
func (h *ReconciliationHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req upsertReconciliationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload rekonsiliasi tidak valid.", nil)
		return
	}
	if req.Tahun < 2020 || req.Tahun > 2100 || req.BulanPelayanan < 1 || req.BulanPelayanan > 12 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tahun (2020-2100) dan bulan_pelayanan (1-12) wajib valid.", nil)
		return
	}
	items, msg := validateReconciliationItems(req.Items)
	if msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg, nil)
		return
	}

	tglKirim, _, err := parseOptionalDateField(req.TglKirim)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_kirim harus berformat YYYY-MM-DD.", nil)
		return
	}
	tglBA, tglBATime, err := parseOptionalDateField(req.TglBA)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_ba harus berformat YYYY-MM-DD.", nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	var tglJatuhTempo *string
	if tglBATime != nil {
		due := tglBATime.AddDate(0, 0, targets.PaymentDueDaysAfterBA).Format("2006-01-02")
		tglJatuhTempo = &due
	}

	created, err := h.repo.CreateReconciliation(ctx, repository.ReconciliationRecord{
		Tahun:             req.Tahun,
		BulanPelayanan:    req.BulanPelayanan,
		TglKirim:          tglKirim,
		TglBA:             tglBA,
		TglJatuhTempo:     tglJatuhTempo,
		PenjelasanSelisih: strings.TrimSpace(req.PenjelasanSelisih),
		CreatedBy:         actorIDFromReq(r),
		Items:             items,
	})
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			writeError(w, http.StatusConflict, "RECONCILIATION_EXISTS", "Periode rekonsiliasi untuk tahun & bulan tersebut sudah ada.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal membuat rekonsiliasi.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "reconciliations", strconv.FormatInt(created.ID, 10), nil, created, "")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "ALL")
}

// Update handles PUT /api/v1/reconciliations/{id} (KEPALA_PENJAMINAN, VERIFIKATOR only; DRAFT only).
func (h *ReconciliationHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}

	var req upsertReconciliationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload update rekonsiliasi tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetReconciliationByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat data rekonsiliasi.", nil)
		return
	}
	if existing.Status != "DRAFT" {
		writeError(w, http.StatusConflict, "RECONCILIATION_LOCKED", "Rekonsiliasi hanya dapat diubah saat berstatus DRAFT.", map[string]any{"status": existing.Status})
		return
	}

	items, msg := validateReconciliationItems(req.Items)
	if msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg, nil)
		return
	}

	tglKirim, _, err := parseOptionalDateField(req.TglKirim)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_kirim harus berformat YYYY-MM-DD.", nil)
		return
	}
	tglBA, tglBATime, err := parseOptionalDateField(req.TglBA)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_ba harus berformat YYYY-MM-DD.", nil)
		return
	}

	targets := loadTargets(ctx, h.repo)
	var tglJatuhTempo *string
	if tglBATime != nil {
		due := tglBATime.AddDate(0, 0, targets.PaymentDueDaysAfterBA).Format("2006-01-02")
		tglJatuhTempo = &due
	}

	updated, err := h.repo.UpdateReconciliationDraft(ctx, repository.ReconciliationRecord{
		ID:                id,
		TglKirim:          tglKirim,
		TglBA:             tglBA,
		TglJatuhTempo:     tglJatuhTempo,
		PenjelasanSelisih: strings.TrimSpace(req.PenjelasanSelisih),
		Items:             items,
	})
	if err != nil {
		if errors.Is(err, repository.ErrInvalidState) {
			writeError(w, http.StatusConflict, "RECONCILIATION_LOCKED", "Rekonsiliasi hanya dapat diubah saat berstatus DRAFT.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui rekonsiliasi.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "reconciliations", strconv.FormatInt(id, 10), existing, updated, "")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "ALL")
}

type keuanganInputRequest struct {
	TglBayar *string `json:"tgl_bayar"`
	Items    []struct {
		ID           int64 `json:"id"`
		NilaiDibayar int64 `json:"nilai_dibayar"`
	} `json:"items"`
}

// KeuanganInput handles PATCH /api/v1/reconciliations/{id}/keuangan-input (KEUANGAN only; DRAFT only).
func (h *ReconciliationHandler) KeuanganInput(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}

	var req keuanganInputRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload input keuangan tidak valid.", nil)
		return
	}

	tglBayar, _, err := parseOptionalDateField(req.TglBayar)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_bayar harus berformat YYYY-MM-DD.", nil)
		return
	}

	payments := make([]repository.KeuanganItemPayment, 0, len(req.Items))
	for _, it := range req.Items {
		if it.ID <= 0 || it.NilaiDibayar < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "id item harus valid dan nilai_dibayar tidak boleh negatif.", nil)
			return
		}
		payments = append(payments, repository.KeuanganItemPayment{
			ItemID:       it.ID,
			NilaiDibayar: it.NilaiDibayar,
		})
	}
	if len(payments) == 0 && tglBayar == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Minimal tgl_bayar atau items[].nilai_dibayar harus diisi.", nil)
		return
	}

	ctx := r.Context()
	before, err := h.repo.GetReconciliationByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat data rekonsiliasi.", nil)
		return
	}
	if before.Status != "DRAFT" {
		writeError(w, http.StatusConflict, "RECONCILIATION_LOCKED", "Input pembayaran Keuangan hanya diizinkan saat status DRAFT.", map[string]any{"status": before.Status})
		return
	}

	updated, err := h.repo.ApplyReconciliationKeuanganInput(ctx, id, tglBayar, payments)
	if err != nil {
		if errors.Is(err, repository.ErrInvalidState) {
			writeError(w, http.StatusConflict, "RECONCILIATION_LOCKED", "Input pembayaran Keuangan hanya diizinkan saat status DRAFT.", nil)
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "ITEM_NOT_FOUND", "Salah satu ID rincian item tidak ditemukan pada periode rekonsiliasi ini.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal menyimpan input pembayaran Keuangan.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "reconciliations", strconv.FormatInt(id, 10), before, updated, "keuangan-input")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "ALL")
}

// VerifyKeuangan handles POST /api/v1/reconciliations/{id}/verify-keuangan (KEUANGAN only; DRAFT -> VERIFIED_KEU).
func (h *ReconciliationHandler) VerifyKeuangan(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}

	ctx := r.Context()
	before, err := h.repo.GetReconciliationByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat data rekonsiliasi.", nil)
		return
	}
	if before.Status != "DRAFT" {
		writeError(w, http.StatusConflict, "INVALID_STATE", "Verifikasi Keuangan hanya dapat dilakukan dari status DRAFT.", map[string]any{"status": before.Status})
		return
	}

	// Mandatory business rules (422 Unprocessable Entity)
	if before.TglBA == nil || strings.TrimSpace(*before.TglBA) == "" {
		writeError(w, http.StatusUnprocessableEntity, "RECONCILIATION_BA_DATE_REQUIRED",
			"Tanggal Berita Acara (tgl_ba) wajib diisi sebelum verifikasi Keuangan.", nil)
		return
	}
	if before.TotalDiajukan != before.TotalDisetujuiBA && len(strings.TrimSpace(before.PenjelasanSelisih)) < 10 {
		writeError(w, http.StatusUnprocessableEntity, "RECONCILIATION_REASON_REQUIRED",
			"Penjelasan selisih wajib diisi minimal 10 karakter jika nilai diajukan berbeda dengan nilai disetujui BA.",
			map[string]any{"selisih": before.TotalDiajukan - before.TotalDisetujuiBA})
		return
	}

	updated, err := h.repo.TransitionReconciliationStatus(ctx, id, "DRAFT", "VERIFIED_KEU", actorIDFromReq(r), time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrInvalidState) {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Status rekonsiliasi telah berubah.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "VERIFY_ERROR", "Gagal memverifikasi rekonsiliasi.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "VERIFY", "reconciliations", strconv.FormatInt(id, 10), before, updated, "verify-keuangan")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "ALL")
}

// ApproveCasemix handles POST /api/v1/reconciliations/{id}/approve-casemix (KEPALA_PENJAMINAN only; VERIFIED_KEU -> APPROVED_CMX).
func (h *ReconciliationHandler) ApproveCasemix(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}

	ctx := r.Context()
	before, err := h.repo.GetReconciliationByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat data rekonsiliasi.", nil)
		return
	}
	if before.Status != "VERIFIED_KEU" {
		writeError(w, http.StatusConflict, "INVALID_STATE", "Approval Casemix hanya dapat dilakukan setelah status VERIFIED_KEU.", map[string]any{"status": before.Status})
		return
	}

	updated, err := h.repo.TransitionReconciliationStatus(ctx, id, "VERIFIED_KEU", "APPROVED_CMX", actorIDFromReq(r), time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrInvalidState) {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Status rekonsiliasi telah berubah.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "APPROVE_ERROR", "Gagal melakukan closing rekonsiliasi.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "APPROVE", "reconciliations", strconv.FormatInt(id, 10), before, updated, "approve-casemix")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "ALL")
}

type reopenReconciliationRequest struct {
	Reason string `json:"reason"`
}

// Reopen handles POST /api/v1/reconciliations/{id}/reopen (KEPALA_PENJAMINAN only; APPROVED_CMX -> DRAFT; reason >= 15 chars).
func (h *ReconciliationHandler) Reopen(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID rekonsiliasi tidak valid.", nil)
		return
	}

	var req reopenReconciliationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload reopen tidak valid.", nil)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) < 15 {
		writeError(w, http.StatusUnprocessableEntity, "REOPEN_REASON_REQUIRED",
			"Alasan reopen wajib diisi minimal 15 karakter untuk jejak audit.", nil)
		return
	}

	ctx := r.Context()
	before, err := h.repo.GetReconciliationByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data rekonsiliasi tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat data rekonsiliasi.", nil)
		return
	}
	if before.Status != "APPROVED_CMX" {
		writeError(w, http.StatusConflict, "INVALID_STATE", "Reopen hanya diizinkan untuk rekonsiliasi yang sudah berstatus APPROVED_CMX.", map[string]any{"status": before.Status})
		return
	}

	updated, err := h.repo.TransitionReconciliationStatus(ctx, id, "APPROVED_CMX", "DRAFT", actorIDFromReq(r), time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrInvalidState) {
			writeError(w, http.StatusConflict, "INVALID_STATE", "Status rekonsiliasi telah berubah.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "REOPEN_ERROR", "Gagal membuka kembali rekonsiliasi.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "REOPEN", "reconciliations", strconv.FormatInt(id, 10), before, updated, reason)
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "ALL")
}
