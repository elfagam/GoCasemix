package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/repository"
)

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

// EKlaim510xClaims handles GET /api/v1/dashboard/eklaim-510x-claims.
// Returns a paginated, Zero-PII list of claims matching E-Klaim 5.10.x audit flags
// or iDRG ungroupable codes for 1-click drill-down into /koding-idrg.
func (h *DashboardHandler) EKlaim510xClaims(w http.ResponseWriter, r *http.Request) {
	dashFilter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	q := r.URL.Query()
	auditCode := strings.ToUpper(strings.TrimSpace(q.Get("audit_code")))
	if len(auditCode) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter audit_code tidak valid.", nil)
		return
	}

	severity := strings.ToUpper(strings.TrimSpace(q.Get("severity")))
	if severity != "" && severity != "CRITICAL" && severity != "WARNING" && severity != "INFO" {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter severity harus CRITICAL, WARNING, atau INFO.", nil)
		return
	}

	ungroupableCode := strings.TrimSpace(q.Get("ungroupable_code"))
	if len(ungroupableCode) > 16 {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter ungroupable_code tidak valid.", nil)
		return
	}

	limit := 50
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, convErr := strconv.Atoi(rawLimit)
		if convErr != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter limit harus bilangan bulat positif.", nil)
			return
		}
		if n > 200 {
			n = 200
		}
		limit = n
	}

	offset := 0
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		n, convErr := strconv.Atoi(rawOffset)
		if convErr != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "INVALID_FILTER", "Parameter offset harus bilangan bulat >= 0.", nil)
			return
		}
		offset = n
	}

	list, err := h.repo.QueryEKlaim510xClaims(r.Context(), repository.EKlaim510xClaimFilter{
		DashboardFilter: dashFilter,
		AuditCode:       auditCode,
		Severity:        severity,
		UngroupableCode: ungroupableCode,
		Limit:           limit,
		Offset:          offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil antrean SEP audit E-Klaim 5.10.x.", nil)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, list, h.enableIDRG, dashFilter.SMFCode)
}
