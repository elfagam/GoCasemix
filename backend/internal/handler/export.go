package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// ExportHandler serves Zero-PII CSV exports with formula-injection protection and audit logging.
type ExportHandler struct {
	repo repository.Repository
}

func NewExportHandler(repo repository.Repository) *ExportHandler {
	return &ExportHandler{repo: repo}
}

// sanitizeCSVCell prevents CSV / Spreadsheet Formula Injection (OWASP)
// by prefixing string cells beginning with =, +, -, @, tab, or CR with a single quote.
func sanitizeCSVCell(s string) string {
	trimmed := strings.TrimLeft(s, " ")
	if trimmed == "" {
		return s
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ReconciliationsCSV handles GET /api/v1/exports/reconciliations.csv (DIREKSI, KEPALA_PENJAMINAN, KEUANGAN).
func (h *ExportHandler) ReconciliationsCSV(w http.ResponseWriter, r *http.Request) {
	tahun := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("tahun")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2020 || parsed > 2100 {
			writeError(w, http.StatusBadRequest, "INVALID_FILTER", "invalid query parameter: tahun", nil)
			return
		}
		tahun = parsed
	}

	ctx := r.Context()
	items, err := h.repo.ListReconciliations(ctx, tahun)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor data rekonsiliasi.", nil)
		return
	}

	filename := fmt.Sprintf("reconciliations-%s.csv", time.Now().UTC().Format("20060102"))
	if tahun > 0 {
		filename = fmt.Sprintf("reconciliations-%d.csv", tahun)
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"id", "tahun", "bulan_pelayanan", "status",
		"tgl_kirim", "tgl_ba", "tgl_jatuh_tempo", "tgl_bayar",
		"total_diajukan", "total_disetujui_ba", "total_dibayar",
		"selisih_ba", "piutang", "penjelasan_selisih",
	})
	for _, rec := range items {
		_ = cw.Write([]string{
			strconv.FormatInt(rec.ID, 10),
			strconv.Itoa(rec.Tahun),
			strconv.Itoa(rec.BulanPelayanan),
			sanitizeCSVCell(rec.Status),
			sanitizeCSVCell(derefStr(rec.TglKirim)),
			sanitizeCSVCell(derefStr(rec.TglBA)),
			sanitizeCSVCell(derefStr(rec.TglJatuhTempo)),
			sanitizeCSVCell(derefStr(rec.TglBayar)),
			strconv.FormatInt(rec.TotalDiajukan, 10),
			strconv.FormatInt(rec.TotalDisetujuiBA, 10),
			strconv.FormatInt(rec.TotalDibayar, 10),
			strconv.FormatInt(rec.SelisihBA, 10),
			strconv.FormatInt(rec.Piutang, 10),
			sanitizeCSVCell(rec.PenjelasanSelisih),
		})
	}
	cw.Flush()

	middleware.RecordAudit(ctx, h.repo, r, "EXPORT_CSV", "reconciliations", filename, nil, map[string]any{"rows": len(items), "tahun": tahun}, "export reconciliations.csv")
}

// ClaimsSummaryCSV handles GET /api/v1/exports/claims-summary.csv (DIREKSI, KEPALA_PENJAMINAN, KEUANGAN).
func (h *ExportHandler) ClaimsSummaryCSV(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	rows, err := h.repo.ListClaimsForExport(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor rekap klaim.", nil)
		return
	}

	filename := fmt.Sprintf("claims-summary-%d.csv", filter.Tahun)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"no_sep", "tgl_pulang", "jenis_rawat", "smf_code", "kelas_rawat", "kode_dpjp",
		"ina_cbg_code", "severity_inacbg", "tarif_inacbg", "biaya_riil_rs",
		"nilai_disetujui", "status_klaim", "los_hari",
	})
	for _, row := range rows {
		_ = cw.Write([]string{
			sanitizeCSVCell(row.NoSEP),
			sanitizeCSVCell(row.TglPulang),
			sanitizeCSVCell(row.JenisRawat),
			sanitizeCSVCell(row.SMFCode),
			sanitizeCSVCell(row.KelasRawat),
			sanitizeCSVCell(row.KodeDPJP),
			sanitizeCSVCell(row.INACBGCode),
			sanitizeCSVCell(row.SeverityINACBG),
			strconv.FormatInt(row.TarifINACBG, 10),
			strconv.FormatInt(row.BiayaRiilRS, 10),
			strconv.FormatInt(row.NilaiDisetujui, 10),
			sanitizeCSVCell(row.StatusKlaim),
			strconv.Itoa(row.LOSHari),
		})
	}
	cw.Flush()

	middleware.RecordAudit(ctx, h.repo, r, "EXPORT_CSV", "claims", filename, nil, map[string]any{"rows": len(rows), "tahun": filter.Tahun}, "export claims-summary.csv")
}

// WatchlistCSV handles GET /api/v1/exports/watchlist.csv (DIREKSI, KEPALA_PENJAMINAN, VERIFIKATOR).
func (h *ExportHandler) WatchlistCSV(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D01).", nil)
		return
	}
	pendings, disputes, err := h.repo.QueryD03Inputs(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D03).", nil)
		return
	}
	d04Claims, err := h.repo.QueryD04Claims(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D04).", nil)
		return
	}
	d05Rows, err := h.repo.QueryD05Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D05).", nil)
		return
	}
	d08Queries, err := h.repo.QueryD08Queries(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D08).", nil)
		return
	}
	d10Periods, err := h.repo.QueryD10Periods(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D10).", nil)
		return
	}
	d12Rows, err := h.repo.QueryD12Rows(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D12).", nil)
		return
	}
	d13Findings, err := h.repo.QueryD13Findings(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor watchlist (D13).", nil)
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

	filename := fmt.Sprintf("watchlist-%s.csv", now.Format("20060102"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"rule_code", "severity", "title", "metric_value", "threshold_value", "unit", "action_tab", "description",
	})
	for _, it := range wl.Items {
		_ = cw.Write([]string{
			sanitizeCSVCell(it.RuleCode),
			sanitizeCSVCell(it.Severity),
			sanitizeCSVCell(it.Title),
			strconv.FormatFloat(it.MetricValue, 'f', 2, 64),
			strconv.FormatFloat(it.ThresholdValue, 'f', 2, 64),
			sanitizeCSVCell(it.Unit),
			sanitizeCSVCell(it.ActionTab),
			sanitizeCSVCell(it.Description),
		})
	}
	cw.Flush()

	middleware.RecordAudit(ctx, h.repo, r, "EXPORT_CSV", "watchlist", filename, nil, map[string]any{"rows": len(wl.Items), "tahun": filter.Tahun}, "export watchlist.csv")
}
