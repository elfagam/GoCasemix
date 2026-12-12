package handler

import (
	"net/http"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// DashboardHandler serves Wave 1 analytics endpoints (D01, D02, D09, D11, D12).
type DashboardHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

func NewDashboardHandler(repo repository.Repository, enableIDRG bool) *DashboardHandler {
	return &DashboardHandler{repo: repo, enableIDRG: enableIDRG}
}

// Summary handles GET /api/v1/dashboard/summary (D01, D02 + deterministic narrative).
func (h *DashboardHandler) Summary(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	targets := loadTargets(r.Context(), h.repo)
	d01Input, d02Rows, err := h.repo.QueryDashboardSummary(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D01–D02.", nil)
		return
	}

	d01 := metrics.ComputeD01(d01Input, targets)
	d02 := metrics.ComputeD02(d02Rows)
	narrative := metrics.GenerateSummaryNarrative(d01, 0)

	writeJSON(w, http.StatusOK, map[string]any{
		"d01":       d01,
		"d02":       d02,
		"narrative": narrative,
	}, h.enableIDRG, filter.SMFCode)
}

// CostAnalysis handles GET /api/v1/dashboard/cost-analysis (D09, D11 + deterministic narrative).
func (h *DashboardHandler) CostAnalysis(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	targets := loadTargets(r.Context(), h.repo)
	d09Rows, err := h.repo.QueryD09Rows(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D09.", nil)
		return
	}
	d11Rows, err := h.repo.QueryD11Rows(r.Context(), filter, targets.LongLOSThresholdDays)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D11.", nil)
		return
	}

	d09 := metrics.ComputeD09(d09Rows)
	d11 := metrics.ComputeD11(d11Rows, targets.LongLOSThresholdDays)
	narrative := metrics.GenerateCostAnalysisNarrative(d09, d11)

	writeJSON(w, http.StatusOK, map[string]any{
		"d09":       d09,
		"d11":       d11,
		"narrative": narrative,
	}, h.enableIDRG, filter.SMFCode)
}

// Documentation handles GET /api/v1/dashboard/documentation (D12 + deterministic narrative).
func (h *DashboardHandler) Documentation(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	targets := loadTargets(r.Context(), h.repo)
	d12Rows, err := h.repo.QueryD12Rows(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil data D12.", nil)
		return
	}

	d12 := metrics.ComputeD12(d12Rows, targets.Resume24hMinPct)
	narrative := metrics.GenerateDocumentationNarrative(d12)

	riSummary, err := h.repo.QueryRIDocumentChecklistSummary(r.Context(), repository.RIChecklistFilter{
		Tahun:   filter.Tahun,
		Bulan:   filter.Bulan,
		SMFCode: filter.SMFCode,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUERY_ERROR", "Gagal mengambil ringkasan kelengkapan berkas RI.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"d12":                     d12,
		"ri_pre_coding_checklist": riSummary,
		"narrative":               narrative,
	}, h.enableIDRG, filter.SMFCode)
}
