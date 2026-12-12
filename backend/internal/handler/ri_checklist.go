package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/xlsxkit"
)

// RIChecklistHandler serves Modul D (Daftar Periksa Kelengkapan Berkas RI Pre-Koding -> D12).
type RIChecklistHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

// NewRIChecklistHandler constructs a handler for RI pre-coding document checklists.
func NewRIChecklistHandler(repo repository.Repository, enableIDRG bool) *RIChecklistHandler {
	return &RIChecklistHandler{repo: repo, enableIDRG: enableIDRG}
}

func parseRIChecklistFilter(r *http.Request) (repository.RIChecklistFilter, error) {
	q := r.URL.Query()
	var f repository.RIChecklistFilter

	// SMF scope from context strictly overrides query parameter for KETUA_SMF.
	smfScope := middleware.SMFScopeFromContext(r.Context())
	if smfScope != "" {
		f.SMFCode = smfScope
	} else {
		f.SMFCode = strings.ToUpper(strings.TrimSpace(q.Get("smf_code")))
	}

	f.NoSEP = strings.TrimSpace(q.Get("no_sep"))

	rawStatus := strings.ToUpper(strings.TrimSpace(q.Get("status_berkas")))
	if rawStatus == "" {
		rawStatus = strings.ToUpper(strings.TrimSpace(q.Get("status")))
	}
	if rawStatus != "" {
		if rawStatus != "LENGKAP" && rawStatus != "KURANG" {
			return f, errInvalidParam("status_berkas")
		}
		f.StatusBerkas = rawStatus
	}

	if raw := strings.TrimSpace(q.Get("tahun")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2020 || parsed > 2100 {
			return f, errInvalidParam("tahun")
		}
		f.Tahun = parsed
	}
	if raw := strings.TrimSpace(q.Get("bulan")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 12 {
			return f, errInvalidParam("bulan")
		}
		f.Bulan = &parsed
	}
	return f, nil
}

func validateRIChecklistValue(key, raw string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	switch v {
	case "ADA":
		return "ADA", nil
	case "KURANG":
		return "KURANG", nil
	case "NA", "N/A":
		return "NA", nil
	default:
		return "", fmt.Errorf("item %s harus bernilai ADA, KURANG, atau NA", key)
	}
}

func validateRIChecklistMap(section string, raw map[string]string, required bool) (map[string]string, error) {
	if len(raw) == 0 {
		if required {
			return nil, fmt.Errorf("%s wajib diisi minimal 1 butir pemeriksaan", section)
		}
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		norm, err := validateRIChecklistValue(key, v)
		if err != nil {
			return nil, err
		}
		out[key] = norm
	}
	if required && len(out) == 0 {
		return nil, fmt.Errorf("%s wajib diisi minimal 1 butir pemeriksaan", section)
	}
	return out, nil
}

func validateRIKategoriKhusus(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		code := strings.ToUpper(strings.TrimSpace(entry))
		if code == "" {
			continue
		}
		switch code {
		case "BEDAH", "B1", "B1_BEDAH":
			code = "BEDAH"
		case "PERSALINAN", "B2", "B2_PERSALINAN":
			code = "PERSALINAN"
		case "ICU_LONG_LOS", "B3", "B3_INTENSIF_LOS_PANJANG", "B3_ICU_LOS_PANJANG":
			code = "ICU_LONG_LOS"
		default:
			return nil, fmt.Errorf("kategori_khusus %q tidak valid (pilih BEDAH, PERSALINAN, atau ICU_LONG_LOS)", entry)
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out, nil
}

func parseOptionalDate(field string, raw *string) (*string, *time.Time, error) {
	if raw == nil {
		return nil, nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil, nil
	}
	t, err := xlsxkit.ParseDateFlexible(trimmed)
	if err != nil {
		return nil, nil, fmt.Errorf("%s tidak valid (gunakan YYYY-MM-DD)", field)
	}
	formatted := t.Format("2006-01-02")
	return &formatted, &t, nil
}

func validateReturnDatesOrder(tglDikembalikan, tglKembaliLengkap *string) error {
	if tglDikembalikan == nil || tglKembaliLengkap == nil {
		return nil
	}
	tSend, err1 := xlsxkit.ParseDateFlexible(*tglDikembalikan)
	tRet, err2 := xlsxkit.ParseDateFlexible(*tglKembaliLengkap)
	if err1 != nil || err2 != nil {
		return errors.New("format tanggal pengembalian berkas tidak valid")
	}
	if tRet.Before(tSend) {
		return errors.New("tgl_kembali_lengkap tidak boleh lebih awal dari tgl_dikembalikan (chk_ri_return_after_send)")
	}
	return nil
}

// List handles GET /api/v1/ri-checklists.
func (h *RIChecklistHandler) List(w http.ResponseWriter, r *http.Request) {
	filter, err := parseRIChecklistFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	items, err := h.repo.ListRIDocumentChecklists(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar checklist berkas RI.", nil)
		return
	}
	summary, err := h.repo.QueryRIDocumentChecklistSummary(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SUMMARY_ERROR", "Gagal menghitung ringkasan kelengkapan berkas RI.", nil)
		return
	}

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":   items,
		"summary": summary,
	}, enableIDRG, filter.SMFCode)
}

// Summary handles GET /api/v1/ri-checklists/summary.
func (h *RIChecklistHandler) Summary(w http.ResponseWriter, r *http.Request) {
	filter, err := parseRIChecklistFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	summary, err := h.repo.QueryRIDocumentChecklistSummary(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SUMMARY_ERROR", "Gagal menghitung ringkasan kelengkapan berkas RI.", nil)
		return
	}

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, summary, enableIDRG, filter.SMFCode)
}

type upsertRIChecklistReq struct {
	NoSEP              string            `json:"no_sep"`
	TglPeriksa         string            `json:"tgl_periksa"`
	BagianAItems       map[string]string `json:"bagian_a_items"`
	KategoriKhusus     []string          `json:"kategori_khusus"`
	BagianBItems       map[string]string `json:"bagian_b_items"`
	UnitTujuanKembali  *string           `json:"unit_tujuan_kembali"`
	TglDikembalikan    *string           `json:"tgl_dikembalikan"`
	TglKembaliLengkap  *string           `json:"tgl_kembali_lengkap"`
	TglLengkap         *string           `json:"tgl_lengkap"` // alias fallback
	Catatan            string            `json:"catatan"`
	CatatanKekurangan  string            `json:"catatan_kekurangan"` // alias fallback
}

// Upsert handles POST /api/v1/ri-checklists.
func (h *RIChecklistHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	var req upsertRIChecklistReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid.", nil)
		return
	}

	req.NoSEP = strings.TrimSpace(req.NoSEP)
	if req.NoSEP == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "no_sep wajib diisi.", nil)
		return
	}

	ctx := r.Context()
	claim, err := h.repo.LookupClaimBySEP(ctx, req.NoSEP)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "CLAIM_NOT_FOUND", "No. SEP tidak ditemukan pada tabel klaim.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal memeriksa No. SEP.", nil)
		return
	}

	if !strings.EqualFold(claim.JenisRawat, "RI") {
		writeError(w, http.StatusBadRequest, "INVALID_JENIS_RAWAT", "Checklist kelengkapan berkas RI hanya berlaku untuk klaim Rawat Inap (RI).", nil)
		return
	}

	smfScope := middleware.SMFScopeFromContext(ctx)
	if smfScope != "" && claim.SMFCode != smfScope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "No. SEP berada di luar cakupan SMF akun Anda.", nil)
		return
	}

	tglPeriksaStr := strings.TrimSpace(req.TglPeriksa)
	if tglPeriksaStr == "" {
		tglPeriksaStr = time.Now().UTC().Format("2006-01-02")
	} else {
		parsedDate, dateErr := xlsxkit.ParseDateFlexible(tglPeriksaStr)
		if dateErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_periksa tidak valid (gunakan YYYY-MM-DD).", nil)
			return
		}
		tglPeriksaStr = parsedDate.Format("2006-01-02")
	}

	bagianA, err := validateRIChecklistMap("bagian_a_items", req.BagianAItems, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	kategoriKhusus, err := validateRIKategoriKhusus(req.KategoriKhusus)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	bagianB, err := validateRIChecklistMap("bagian_b_items", req.BagianBItems, false)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	tglDikembalikan, _, err := parseOptionalDate("tgl_dikembalikan", req.TglDikembalikan)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	rawTglKembali := req.TglKembaliLengkap
	if rawTglKembali == nil {
		rawTglKembali = req.TglLengkap
	}
	tglKembaliLengkap, _, err := parseOptionalDate("tgl_kembali_lengkap", rawTglKembali)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	if err := validateReturnDatesOrder(tglDikembalikan, tglKembaliLengkap); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	jumlahKurang := metrics.CountRIChecklistMissing(bagianA, bagianB)
	statusBerkas := "LENGKAP"
	if jumlahKurang > 0 {
		statusBerkas = "KURANG"
	}

	var unitTujuan *string
	if req.UnitTujuanKembali != nil {
		if trimmed := strings.TrimSpace(*req.UnitTujuanKembali); trimmed != "" {
			unitTujuan = &trimmed
		}
	}

	catatan := strings.TrimSpace(req.Catatan)
	if catatan == "" {
		catatan = strings.TrimSpace(req.CatatanKekurangan)
	}

	rec := repository.RIDocumentChecklistRecord{
		NoSEP:             req.NoSEP,
		SMFCode:           claim.SMFCode,
		TglPeriksa:        tglPeriksaStr,
		BagianAItems:      bagianA,
		KategoriKhusus:    kategoriKhusus,
		BagianBItems:      bagianB,
		JumlahKurang:      jumlahKurang,
		StatusBerkas:      statusBerkas,
		UnitTujuanKembali: unitTujuan,
		TglDikembalikan:   tglDikembalikan,
		TglKembaliLengkap: tglKembaliLengkap,
		Catatan:           catatan,
		CheckedBy:         actorIDFromReq(r),
	}

	saved, err := h.repo.UpsertRIDocumentChecklist(ctx, rec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPSERT_ERROR", "Gagal menyimpan checklist kelengkapan berkas RI.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPSERT", "ri_document_checklists", strconv.FormatInt(saved.ID, 10), nil, map[string]any{
		"no_sep":            saved.NoSEP,
		"jumlah_kurang":     saved.JumlahKurang,
		"status_berkas":     saved.StatusBerkas,
		"lama_kembali_hari": saved.LamaKembaliHari,
	}, "Simpan checklist kelengkapan berkas RI pre-koding")

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, saved, enableIDRG, claim.SMFCode)
}

type patchRIChecklistReq struct {
	TglPeriksa        *string            `json:"tgl_periksa"`
	BagianAItems      map[string]string  `json:"bagian_a_items"`
	KategoriKhusus    *[]string          `json:"kategori_khusus"`
	BagianBItems      map[string]string  `json:"bagian_b_items"`
	UnitTujuanKembali *string            `json:"unit_tujuan_kembali"`
	TglDikembalikan   *string            `json:"tgl_dikembalikan"`
	TglKembaliLengkap *string            `json:"tgl_kembali_lengkap"`
	TglLengkap        *string            `json:"tgl_lengkap"` // alias fallback
	MarkAllAda        bool               `json:"mark_all_ada"`
	Catatan           *string            `json:"catatan"`
	CatatanKekurangan *string            `json:"catatan_kekurangan"` // alias fallback
}

// Patch handles PATCH /api/v1/ri-checklists/{id}.
func (h *RIChecklistHandler) Patch(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID checklist RI tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetRIDocumentChecklistByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data checklist RI tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca data checklist RI.", nil)
		return
	}

	smfScope := middleware.SMFScopeFromContext(ctx)
	if smfScope != "" && existing.SMFCode != smfScope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "Data checklist RI berada di luar cakupan SMF akun Anda.", nil)
		return
	}

	var req patchRIChecklistReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid.", nil)
		return
	}

	updated := *existing

	if req.TglPeriksa != nil && strings.TrimSpace(*req.TglPeriksa) != "" {
		parsedDate, dateErr := xlsxkit.ParseDateFlexible(*req.TglPeriksa)
		if dateErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_periksa tidak valid (gunakan YYYY-MM-DD).", nil)
			return
		}
		updated.TglPeriksa = parsedDate.Format("2006-01-02")
	}

	if req.BagianAItems != nil {
		bagianA, vErr := validateRIChecklistMap("bagian_a_items", req.BagianAItems, true)
		if vErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", vErr.Error(), nil)
			return
		}
		updated.BagianAItems = bagianA
	}
	if req.KategoriKhusus != nil {
		kat, vErr := validateRIKategoriKhusus(*req.KategoriKhusus)
		if vErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", vErr.Error(), nil)
			return
		}
		updated.KategoriKhusus = kat
	}
	if req.BagianBItems != nil {
		bagianB, vErr := validateRIChecklistMap("bagian_b_items", req.BagianBItems, false)
		if vErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", vErr.Error(), nil)
			return
		}
		updated.BagianBItems = bagianB
	}

	if req.MarkAllAda {
		for k, v := range updated.BagianAItems {
			if strings.EqualFold(v, "KURANG") {
				updated.BagianAItems[k] = "ADA"
			}
		}
		for k, v := range updated.BagianBItems {
			if strings.EqualFold(v, "KURANG") {
				updated.BagianBItems[k] = "ADA"
			}
		}
	}

	if req.UnitTujuanKembali != nil {
		trimmed := strings.TrimSpace(*req.UnitTujuanKembali)
		if trimmed == "" {
			updated.UnitTujuanKembali = nil
		} else {
			updated.UnitTujuanKembali = &trimmed
		}
	}

	if req.TglDikembalikan != nil {
		d, _, dErr := parseOptionalDate("tgl_dikembalikan", req.TglDikembalikan)
		if dErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", dErr.Error(), nil)
			return
		}
		updated.TglDikembalikan = d
	}

	rawTglKembali := req.TglKembaliLengkap
	if rawTglKembali == nil {
		rawTglKembali = req.TglLengkap
	}
	if rawTglKembali != nil {
		d, _, dErr := parseOptionalDate("tgl_kembali_lengkap", rawTglKembali)
		if dErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", dErr.Error(), nil)
			return
		}
		updated.TglKembaliLengkap = d
	}

	if err := validateReturnDatesOrder(updated.TglDikembalikan, updated.TglKembaliLengkap); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	if req.Catatan != nil {
		updated.Catatan = strings.TrimSpace(*req.Catatan)
	} else if req.CatatanKekurangan != nil {
		updated.Catatan = strings.TrimSpace(*req.CatatanKekurangan)
	}

	updated.CheckedBy = actorIDFromReq(r)

	saved, err := h.repo.UpdateRIDocumentChecklist(ctx, updated)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui checklist kelengkapan berkas RI.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "ri_document_checklists", strconv.FormatInt(saved.ID, 10),
		map[string]any{
			"jumlah_kurang": existing.JumlahKurang,
			"status_berkas": existing.StatusBerkas,
		},
		map[string]any{
			"jumlah_kurang":     saved.JumlahKurang,
			"status_berkas":     saved.StatusBerkas,
			"lama_kembali_hari": saved.LamaKembaliHari,
		},
		"Perbarui checklist kelengkapan berkas RI",
	)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, saved, enableIDRG, saved.SMFCode)
}
