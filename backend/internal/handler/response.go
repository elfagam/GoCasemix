package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// Meta is the standard response envelope metadata per api_contracts.md Section 2.1.
type Meta struct {
	GeneratedAt time.Time `json:"generated_at"`
	EnableIDRG  bool      `json:"enable_idrg"`
	SMFScope    string    `json:"smf_scope"`
}

func writeJSON(w http.ResponseWriter, status int, data any, enableIDRG bool, smfScope string) {
	if smfScope == "" {
		smfScope = "ALL"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": data,
		"meta": Meta{
			GeneratedAt: time.Now().UTC(),
			EnableIDRG:  enableIDRG,
			SMFScope:    smfScope,
		},
	})
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	errObj := map[string]any{
		"code":    code,
		"message": message,
	}
	if details != nil {
		errObj["details"] = details
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": errObj,
	})
}

func parseDashboardFilter(r *http.Request) (repository.DashboardFilter, error) {
	q := r.URL.Query()
	tahun := time.Now().UTC().Year()
	if raw := strings.TrimSpace(q.Get("tahun")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2020 || parsed > 2100 {
			return repository.DashboardFilter{}, errInvalidParam("tahun")
		}
		tahun = parsed
	}

	var bulan *int
	if raw := strings.TrimSpace(q.Get("bulan")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 12 {
			return repository.DashboardFilter{}, errInvalidParam("bulan")
		}
		bulan = &parsed
	}

	jenisRawat := strings.ToUpper(strings.TrimSpace(q.Get("jenis_rawat")))
	if jenisRawat != "" && jenisRawat != "RI" && jenisRawat != "RJ" {
		return repository.DashboardFilter{}, errInvalidParam("jenis_rawat")
	}

	smfScope := middleware.SMFScopeFromContext(r.Context())

	return repository.DashboardFilter{
		Tahun:      tahun,
		Bulan:      bulan,
		JenisRawat: jenisRawat,
		SMFCode:    smfScope,
	}, nil
}

type paramError struct {
	field string
}

func (e paramError) Error() string { return "invalid query parameter: " + e.field }
func errInvalidParam(f string) error { return paramError{field: f} }

func loadTargets(ctx context.Context, repo repository.Repository) metrics.Targets {
	targets := metrics.DefaultTargets()
	settings, err := repo.ListSettings(ctx)
	if err != nil {
		return targets
	}
	for _, s := range settings {
		switch s.Key {
		case "target_pending_ratio_max_pct":
			if v, err := strconv.ParseFloat(s.Value, 64); err == nil {
				targets.PendingRatioMaxPct = v
			}
		case "target_coding_accuracy_min_pct":
			if v, err := strconv.ParseFloat(s.Value, 64); err == nil {
				targets.CodingAccuracyMinPct = v
			}
		case "target_resume_24h_min_pct":
			if v, err := strconv.ParseFloat(s.Value, 64); err == nil {
				targets.Resume24hMinPct = v
			}
		case "long_los_threshold_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.LongLOSThresholdDays = v
			}
		case "sla_dpjp_query_hours":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.SLADPJPQueryHours = v
			}
		case "sla_pending_admin_koding_bdays":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.SLAPendingAdminKodingDay = v
			}
		case "sla_pending_medis_bdays":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.SLAPendingMedisDay = v
			}
		case "sla_dpjp_telaah_pending_bdays":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.SLADPJPTealahPendingDay = v
			}
		case "d04_green_max_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.D04GreenMaxDays = v
			}
		case "d04_yellow_max_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.D04YellowMaxDays = v
			}
		case "d04_orange_max_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.D04OrangeMaxDays = v
			}
		case "d04_red_max_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.D04RedMaxDays = v
			}
		case "payment_due_days_after_ba":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.PaymentDueDaysAfterBA = v
			}
		case "early_warning_days":
			if v, err := strconv.Atoi(s.Value); err == nil && v > 0 {
				targets.EarlyWarningDays = v
			}
		}
	}
	return targets
}

func effectiveEnableIDRG(ctx context.Context, repo repository.Repository, cfgFlag bool) bool {
	if cfgFlag {
		return true
	}
	settings, err := repo.ListSettings(ctx)
	if err != nil {
		return cfgFlag
	}
	for _, s := range settings {
		if s.Key == "enable_idrg" {
			return strings.EqualFold(strings.TrimSpace(s.Value), "true")
		}
	}
	return cfgFlag
}

func parseOperationalFilter(r *http.Request) (repository.OperationalFilter, error) {
	q := r.URL.Query()
	var f repository.OperationalFilter
	f.SMFCode = middleware.SMFScopeFromContext(r.Context())
	f.Status = strings.ToUpper(strings.TrimSpace(q.Get("status")))
	f.NoSEP = strings.TrimSpace(q.Get("no_sep"))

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
