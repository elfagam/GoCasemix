package handler

import (
	"net/http"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
)

// Reconciliation handles GET /api/v1/dashboard/reconciliation (D10 + deterministic narrative).
func (h *DashboardHandler) Reconciliation(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	asOf := time.Now().UTC()

	periods, err := h.repo.QueryD10Periods(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data rekonsiliasi (D10).", nil)
		return
	}

	d10 := metrics.ComputeD10(periods, targets.PaymentDueDaysAfterBA, asOf)
	narrative := metrics.GenerateReconciliationNarrative(d10)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"d10":       d10,
		"narrative": narrative,
	}, enableIDRG, filter.SMFCode)
}

// AuditHR handles GET /api/v1/dashboard/audit-hr (D13, D14 + deterministic narrative).
func (h *DashboardHandler) AuditHR(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	asOf := time.Now().UTC()

	findings, err := h.repo.QueryD13Findings(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data temuan audit (D13).", nil)
		return
	}
	workloads, err := h.repo.QueryD14Workloads(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data produktivitas koder (D14).", nil)
		return
	}

	d13 := metrics.ComputeD13(findings, targets.EarlyWarningDays, asOf)
	d14 := metrics.ComputeD14(workloads)
	narrative := metrics.GenerateAuditHRNarrative(d13, d14)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"d13":       d13,
		"d14":       d14,
		"narrative": narrative,
	}, enableIDRG, filter.SMFCode)
}
