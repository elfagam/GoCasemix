package handler

import (
	"net/http"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
)

// PendingAging handles GET /api/v1/dashboard/pending-aging (D03, D04 + deterministic narrative).
func (h *DashboardHandler) PendingAging(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	asOf := time.Now().UTC()

	pendings, disputes, err := h.repo.QueryD03Inputs(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D03.", nil)
		return
	}
	d04Claims, err := h.repo.QueryD04Claims(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D04.", nil)
		return
	}

	th := metrics.D04AgingThresholds{
		GreenMaxDays:  targets.D04GreenMaxDays,
		YellowMaxDays: targets.D04YellowMaxDays,
		OrangeMaxDays: targets.D04OrangeMaxDays,
		RedMaxDays:    targets.D04RedMaxDays,
	}

	d03 := metrics.ComputeD03(pendings, disputes, asOf)
	d04 := metrics.ComputeD04(d04Claims, asOf, th)
	narrative := metrics.GeneratePendingAgingNarrative(d03, d04)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"d03":       d03,
		"d04":       d04,
		"narrative": narrative,
	}, enableIDRG, filter.SMFCode)
}

// CodingIDRG handles GET /api/v1/dashboard/coding-idrg (D05, D06, D07 + deterministic narrative).
func (h *DashboardHandler) CodingIDRG(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)

	d05Rows, err := h.repo.QueryD05Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D05.", nil)
		return
	}
	d06Rows, d07Rows, err := h.repo.QueryD06D07Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D06/D07.", nil)
		return
	}

	d05 := metrics.ComputeD05(d05Rows, targets.CodingAccuracyMinPct)
	d06 := metrics.ComputeD06(d06Rows, enableIDRG)
	d07 := metrics.ComputeD07(d07Rows, enableIDRG)
	narrative := metrics.GenerateCodingIDRGNarrative(enableIDRG, d05, d06, d07)

	writeJSON(w, http.StatusOK, map[string]any{
		"enable_idrg": enableIDRG,
		"d05":         d05,
		"d06":         d06,
		"d07":         d07,
		"narrative":   narrative,
	}, enableIDRG, filter.SMFCode)
}

// DPJPQueries handles GET /api/v1/dashboard/dpjp-queries (D08 + deterministic narrative).
func (h *DashboardHandler) DPJPQueries(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	now := time.Now().UTC()

	queries, err := h.repo.QueryD08Queries(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D08.", nil)
		return
	}

	d08 := metrics.ComputeD08(queries, targets.SLADPJPQueryHours, now)
	narrative := metrics.GenerateDPJPQueryNarrative(d08)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"d08":       d08,
		"narrative": narrative,
	}, enableIDRG, filter.SMFCode)
}

// Watchlist handles GET /api/v1/dashboard/watchlist (unified early-warning signals).
func (h *DashboardHandler) Watchlist(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	now := time.Now().UTC()

	d01In, err := h.repo.QueryD01Input(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D01).", nil)
		return
	}
	pendings, disputes, err := h.repo.QueryD03Inputs(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D03).", nil)
		return
	}
	d04Claims, err := h.repo.QueryD04Claims(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D04).", nil)
		return
	}
	d05Rows, err := h.repo.QueryD05Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D05).", nil)
		return
	}
	d08Queries, err := h.repo.QueryD08Queries(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D08).", nil)
		return
	}
	d12Rows, err := h.repo.QueryD12Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D12).", nil)
		return
	}
	d10Periods, err := h.repo.QueryD10Periods(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D10).", nil)
		return
	}
	d13Findings, err := h.repo.QueryD13Findings(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data Watchlist (D13).", nil)
		return
	}

	th := metrics.D04AgingThresholds{
		GreenMaxDays:  targets.D04GreenMaxDays,
		YellowMaxDays: targets.D04YellowMaxDays,
		OrangeMaxDays: targets.D04OrangeMaxDays,
		RedMaxDays:    targets.D04RedMaxDays,
	}

	wl := metrics.EvaluateWatchlist(metrics.WatchlistInput{
		D01:     metrics.ComputeD01(d01In, targets),
		D03:     metrics.ComputeD03(pendings, disputes, now),
		D04:     metrics.ComputeD04(d04Claims, now, th),
		D05:     metrics.ComputeD05(d05Rows, targets.CodingAccuracyMinPct),
		D08:     metrics.ComputeD08(d08Queries, targets.SLADPJPQueryHours, now),
		D10:     metrics.ComputeD10(d10Periods, targets.PaymentDueDaysAfterBA, now),
		D12:     metrics.ComputeD12(d12Rows, targets.Resume24hMinPct),
		D13:     metrics.ComputeD13(d13Findings, targets.EarlyWarningDays, now),
		Targets: targets,
	})

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, wl, enableIDRG, filter.SMFCode)
}
