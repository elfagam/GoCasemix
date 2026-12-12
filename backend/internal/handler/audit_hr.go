package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// nikPattern detects 16-digit Indonesian NIK patterns to enforce the Zero-PII invariant on free-text fields.
var nikPattern = regexp.MustCompile(`\b\d{16}\b`)

// AuditHRHandler serves Wave 3 Audit Findings (D13) and Coder Workload (D14) operational endpoints.
type AuditHRHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

func NewAuditHRHandler(repo repository.Repository, enableIDRG bool) *AuditHRHandler {
	return &AuditHRHandler{repo: repo, enableIDRG: enableIDRG}
}

func containsPotentialNIK(fields ...string) bool {
	for _, s := range fields {
		if nikPattern.MatchString(s) {
			return true
		}
	}
	return false
}

var validFindingCategories = map[string]bool{
	"KODING":       true,
	"ADMINISTRASI": true,
	"DOKUMENTASI":  true,
	"SINYAL_FRAUD": true,
	"KEUANGAN":     true,
}

var validFindingStatuses = map[string]bool{
	"TERBUKA":  true,
	"PROSES":   true,
	"SELESAI":  true,
	"ESKALASI": true,
}

// --- 1. Audit Findings (D13) ---

func (h *AuditHRHandler) ListAuditFindings(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListAuditFindings(r.Context(), filter, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar temuan audit.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, "ALL")
}

type createAuditFindingRequest struct {
	KodeTemuan  string `json:"kode_temuan"`
	Tanggal     string `json:"tanggal"` // YYYY-MM-DD
	Sumber      string `json:"sumber"`
	Temuan      string `json:"temuan"`
	Kategori    string `json:"kategori"`
	NilaiDampak int64  `json:"nilai_dampak"`
	PIC         string `json:"pic"`
	Tenggat     string `json:"tenggat"` // YYYY-MM-DD
	Status      string `json:"status"`  // optional, defaults to TERBUKA
}

func (h *AuditHRHandler) CreateAuditFinding(w http.ResponseWriter, r *http.Request) {
	var req createAuditFindingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload temuan audit tidak valid.", nil)
		return
	}

	req.KodeTemuan = strings.TrimSpace(req.KodeTemuan)
	req.Sumber = strings.ToUpper(strings.TrimSpace(req.Sumber))
	req.Temuan = strings.TrimSpace(req.Temuan)
	req.Kategori = strings.ToUpper(strings.TrimSpace(req.Kategori))
	req.PIC = strings.TrimSpace(req.PIC)
	req.Status = strings.ToUpper(strings.TrimSpace(req.Status))
	if req.Status == "" {
		req.Status = "TERBUKA"
	}

	if req.KodeTemuan == "" || req.Sumber == "" || req.Temuan == "" || req.PIC == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kode_temuan, sumber, temuan, dan pic wajib diisi.", nil)
		return
	}
	if !validFindingCategories[req.Kategori] {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kategori harus KODING, ADMINISTRASI, DOKUMENTASI, SINYAL_FRAUD, atau KEUANGAN.", nil)
		return
	}
	if !validFindingStatuses[req.Status] {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status harus TERBUKA, PROSES, SELESAI, atau ESKALASI.", nil)
		return
	}
	if req.NilaiDampak < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "nilai_dampak tidak boleh negatif.", nil)
		return
	}
	if containsPotentialNIK(req.Temuan, req.PIC, req.KodeTemuan) {
		writeError(w, http.StatusUnprocessableEntity, "ZERO_PII_VIOLATION",
			"Input ditolak: terdeteksi pola 16 digit (potensi NIK/PII). Gunakan nomor SEP saja tanpa data identitas pasien.", nil)
		return
	}

	tgl, err := time.Parse("2006-01-02", strings.TrimSpace(req.Tanggal))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tanggal harus berformat YYYY-MM-DD.", nil)
		return
	}
	tenggat, err := time.Parse("2006-01-02", strings.TrimSpace(req.Tenggat))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tenggat harus berformat YYYY-MM-DD.", nil)
		return
	}

	var tglSelesai *string
	if req.Status == "SELESAI" {
		today := time.Now().UTC().Format("2006-01-02")
		tglSelesai = &today
	}

	ctx := r.Context()
	created, err := h.repo.CreateAuditFinding(ctx, repository.AuditFindingRecord{
		KodeTemuan:  req.KodeTemuan,
		Tanggal:     tgl.UTC().Format("2006-01-02"),
		Sumber:      req.Sumber,
		Temuan:      req.Temuan,
		Kategori:    req.Kategori,
		NilaiDampak: req.NilaiDampak,
		PIC:         req.PIC,
		Tenggat:     tenggat.UTC().Format("2006-01-02"),
		Status:      req.Status,
		TglSelesai:  tglSelesai,
		CreatedBy:   actorIDFromReq(r),
	})
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			writeError(w, http.StatusConflict, "DUPLICATE_CODE", "kode_temuan sudah terdaftar.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan temuan audit.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "audit_findings", strconv.FormatInt(created.ID, 10), nil, created, "")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "ALL")
}

type patchAuditFindingRequest struct {
	Sumber      *string `json:"sumber"`
	Temuan      *string `json:"temuan"`
	Kategori    *string `json:"kategori"`
	NilaiDampak *int64  `json:"nilai_dampak"`
	PIC         *string `json:"pic"`
	Tenggat     *string `json:"tenggat"`
	Status      *string `json:"status"`
	TglSelesai  *string `json:"tgl_selesai"`
}

func (h *AuditHRHandler) PatchAuditFinding(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID temuan audit tidak valid.", nil)
		return
	}

	var req patchAuditFindingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload update temuan audit tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetAuditFindingByID(ctx, id, time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Temuan audit tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "GET_ERROR", "Gagal memuat temuan audit.", nil)
		return
	}

	updated := *existing
	if req.Sumber != nil {
		s := strings.ToUpper(strings.TrimSpace(*req.Sumber))
		if s == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "sumber tidak boleh kosong.", nil)
			return
		}
		updated.Sumber = s
	}
	if req.Temuan != nil {
		t := strings.TrimSpace(*req.Temuan)
		if t == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "temuan tidak boleh kosong.", nil)
			return
		}
		if containsPotentialNIK(t) {
			writeError(w, http.StatusUnprocessableEntity, "ZERO_PII_VIOLATION",
				"Input ditolak: terdeteksi pola 16 digit (potensi NIK/PII).", nil)
			return
		}
		updated.Temuan = t
	}
	if req.Kategori != nil {
		k := strings.ToUpper(strings.TrimSpace(*req.Kategori))
		if !validFindingCategories[k] {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kategori tidak valid.", nil)
			return
		}
		updated.Kategori = k
	}
	if req.NilaiDampak != nil {
		if *req.NilaiDampak < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "nilai_dampak tidak boleh negatif.", nil)
			return
		}
		updated.NilaiDampak = *req.NilaiDampak
	}
	if req.PIC != nil {
		p := strings.TrimSpace(*req.PIC)
		if p == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pic tidak boleh kosong.", nil)
			return
		}
		if containsPotentialNIK(p) {
			writeError(w, http.StatusUnprocessableEntity, "ZERO_PII_VIOLATION",
				"Input ditolak: terdeteksi pola 16 digit (potensi NIK/PII).", nil)
			return
		}
		updated.PIC = p
	}
	if req.Tenggat != nil {
		tg, err := time.Parse("2006-01-02", strings.TrimSpace(*req.Tenggat))
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tenggat harus berformat YYYY-MM-DD.", nil)
			return
		}
		updated.Tenggat = tg.UTC().Format("2006-01-02")
	}
	if req.Status != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.Status))
		if !validFindingStatuses[st] {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status tidak valid.", nil)
			return
		}
		updated.Status = st
	}
	if req.TglSelesai != nil {
		ts, _, err := parseOptionalDateField(req.TglSelesai)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_selesai harus berformat YYYY-MM-DD.", nil)
			return
		}
		updated.TglSelesai = ts
	} else if updated.Status == "SELESAI" && updated.TglSelesai == nil {
		today := time.Now().UTC().Format("2006-01-02")
		updated.TglSelesai = &today
	}

	saved, err := h.repo.UpdateAuditFinding(ctx, updated)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui temuan audit.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "audit_findings", strconv.FormatInt(id, 10), existing, saved, "")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, saved, enableIDRG, "ALL")
}

// --- 2. Coder Workload (D14) ---

func (h *AuditHRHandler) ListCoderWorkload(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListCoderWorkloads(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat data beban kerja koder.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, "ALL")
}

type upsertCoderWorkloadRequest struct {
	Tahun          int     `json:"tahun"`
	Bulan          int     `json:"bulan"`
	KodeKoder      string  `json:"kode_koder"`
	Jenjang        string  `json:"jenjang"`
	HariKerja      int     `json:"hari_kerja"`
	BerkasRI       int     `json:"berkas_ri"`
	BerkasRJ       int     `json:"berkas_rj"`
	PendingDijawab int     `json:"pending_dijawab"`
	JamLembur      float64 `json:"jam_lembur"`
}

func (h *AuditHRHandler) UpsertCoderWorkload(w http.ResponseWriter, r *http.Request) {
	var req upsertCoderWorkloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload beban kerja koder tidak valid.", nil)
		return
	}

	req.KodeKoder = strings.TrimSpace(req.KodeKoder)
	req.Jenjang = strings.ToUpper(strings.TrimSpace(req.Jenjang))

	if req.Tahun < 2020 || req.Tahun > 2100 || req.Bulan < 1 || req.Bulan > 12 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tahun (2020-2100) dan bulan (1-12) wajib valid.", nil)
		return
	}
	if req.KodeKoder == "" || req.Jenjang == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kode_koder dan jenjang wajib diisi.", nil)
		return
	}
	if req.HariKerja <= 0 || req.HariKerja > 31 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "hari_kerja harus antara 1 dan 31.", nil)
		return
	}
	if req.BerkasRI < 0 || req.BerkasRJ < 0 || req.PendingDijawab < 0 || req.JamLembur < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "berkas_ri, berkas_rj, pending_dijawab, dan jam_lembur tidak boleh negatif.", nil)
		return
	}

	ctx := r.Context()
	saved, err := h.repo.UpsertCoderWorkload(ctx, repository.CoderWorkloadRecord{
		Tahun:          req.Tahun,
		Bulan:          req.Bulan,
		KodeKoder:      req.KodeKoder,
		Jenjang:        req.Jenjang,
		HariKerja:      req.HariKerja,
		BerkasRI:       req.BerkasRI,
		BerkasRJ:       req.BerkasRJ,
		PendingDijawab: req.PendingDijawab,
		JamLembur:      req.JamLembur,
		CreatedBy:      actorIDFromReq(r),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPSERT_ERROR", "Gagal menyimpan beban kerja koder.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPSERT", "coder_workload", strconv.FormatInt(saved.ID, 10), nil, saved, "")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, saved, enableIDRG, "ALL")
}
