package handler

import "net/http"

// EKlaim510xSummary handles GET /api/v1/dashboard/eklaim-510x-summary.
// Returns Zero-PII E-Klaim 5.10.x risk signals, 36xxxxx ungroupable Pareto,
// and KRIS/Top-Up financial contribution scoped by period, jenis_rawat, and SMF.
func (h *DashboardHandler) EKlaim510xSummary(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	summary, err := h.repo.QueryEKlaim510xSummary(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil ringkasan analitik E-Klaim 5.10.x.", nil)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, summary, h.enableIDRG, filter.SMFCode)
}
