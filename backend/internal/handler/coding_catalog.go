package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/rsas/gocasemix/backend/internal/coding"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

type CodingCatalogHandler struct{ catalog coding.Catalog }

var codingIdentifier = regexp.MustCompile(`^[0-9A-Z][0-9A-Z./-]{0,31}$`)

func (h CodingCatalogHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	master := strings.TrimSpace(q.Get("master"))
	kind := strings.TrimSpace(q.Get("kind"))
	keyword := strings.TrimSpace(q.Get("q"))
	if !coding.ValidMaster(master) || (kind != "" && kind != coding.Diagnosis && kind != coding.Procedure && kind != coding.Morphology) ||
		utf8.RuneCountInString(keyword) < 2 || utf8.RuneCountInString(keyword) > 100 {
		writeError(w, http.StatusBadRequest, "INVALID_CODING_SEARCH", "Pilih master dan masukkan kata kunci 2–100 karakter.", nil)
		return
	}
	version, entries, err := h.catalog.Search(r.Context(), master, kind, keyword)
	if h.writeCatalogError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "items": entries}, false, "")
}

func (h CodingCatalogHandler) Check(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Master  string               `json:"master"`
		Codes   []coding.CodeInput   `json:"codes"`
		Context *coding.CheckContext `json:"context,omitempty"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !coding.ValidMaster(req.Master) ||
		len(req.Codes) == 0 || len(req.Codes) > 250 {
		writeError(w, http.StatusBadRequest, "INVALID_CODING_CHECK", "Pilih master dan masukkan 1–250 kode untuk diperiksa.", nil)
		return
	}
	if req.Context != nil {
		req.Context.JenisRawat = strings.ToUpper(strings.TrimSpace(req.Context.JenisRawat))
		req.Context.Gender = strings.ToUpper(strings.TrimSpace(req.Context.Gender))
		if (req.Context.JenisRawat != "" && req.Context.JenisRawat != "RI" && req.Context.JenisRawat != "RJ") ||
			(req.Context.Gender != "" && req.Context.Gender != "L" && req.Context.Gender != "P") ||
			(req.Context.UmurHari != nil && *req.Context.UmurHari < 0) {
			writeError(w, http.StatusBadRequest, "INVALID_CODING_CHECK", "Konteks klinis tidak valid (jenis_rawat: RI/RJ, gender: L/P, umur_hari >= 0).", nil)
			return
		}
	}
	primaryCount := 0
	for i := range req.Codes {
		input := &req.Codes[i]
		input.Code = coding.NormalizeCode(input.Code)
		if input.Primary {
			primaryCount++
		}
		validateCode := input.Code
		if input.Kind == coding.Procedure {
			baseCode, mult := coding.ParseProcedureToken(input.Code)
			validateCode = baseCode
			if input.Multiplicity < 0 || input.SettingCount < 0 {
				writeError(w, http.StatusBadRequest, "INVALID_CODING_CHECK", "Multiplicity dan jumlah setting prosedur tidak boleh negatif.", nil)
				return
			}
			if mult > 1 && input.Multiplicity <= 1 {
				input.Multiplicity = mult
			}
		}
		if !codingIdentifier.MatchString(validateCode) || (input.Kind != coding.Diagnosis && input.Kind != coding.Procedure && input.Kind != coding.Morphology) ||
			(input.Primary && input.Kind != coding.Diagnosis) || primaryCount > 1 {
			writeError(w, http.StatusBadRequest, "INVALID_CODING_CHECK", "Periksa format kode, jenis kode, dan posisi diagnosis utama.", nil)
			return
		}
	}
	result, err := h.catalog.CheckWithContext(r.Context(), req.Master, req.Codes, req.Context)
	if h.writeCatalogError(w, err) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result, false, "")
}

// IDRGUngroupables returns the 17 official Kemenkes E-Klaim 5.10.x iDRG ungroupable codes
// with causes, recommendations, and suggested companion codes (read-only, cacheable).
func (h CodingCatalogHandler) IDRGUngroupables(w http.ResponseWriter, _ *http.Request) {
	items := eklaim.AllIDRGUngroupables()
	w.Header().Set("Cache-Control", "private, max-age=3600")
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	}, false, "")
}

func (h CodingCatalogHandler) writeCatalogError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, coding.ErrInactiveMaster):
		writeError(w, http.StatusServiceUnavailable, "CODING_MASTER_INACTIVE", "Master kode belum aktif. Hubungi Admin IT.", nil)
	default:
		writeError(w, http.StatusInternalServerError, "CODING_CATALOG_ERROR", "Gagal membaca master kode.", nil)
	}
	return true
}
