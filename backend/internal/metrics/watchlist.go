package metrics

import (
	"fmt"
	"sort"
)

// WatchlistItem represents a single actionable red/yellow alert for the Ringkasan Watchlist.
type WatchlistItem struct {
	RuleCode       string  `json:"rule_code"`
	Title          string  `json:"title"`
	Severity       string  `json:"severity"` // CRITICAL | WARNING
	MetricValue    float64 `json:"metric_value"`
	ThresholdValue float64 `json:"threshold_value"`
	Unit           string  `json:"unit"` // PERCENT | COUNT | HOURS | CALENDAR_DAYS | BUSINESS_DAYS
	Description    string  `json:"description"`
	ActionTab      string  `json:"action_tab"`
}

// WatchlistResult aggregates all triggered Watchlist alerts.
type WatchlistResult struct {
	TotalCritical int             `json:"total_critical"`
	TotalWarning  int             `json:"total_warning"`
	Items         []WatchlistItem `json:"items"`
}

// WatchlistInput bundles Wave 1, Wave 2, and Wave 3 dashboard metrics for unified early-warning evaluation.
type WatchlistInput struct {
	D01     D01Result
	D03     D03Result
	D04     D04Result
	D05     D05Result
	D08     D08Result
	D10     D10Result
	D12     D12Result
	D13     D13Result
	Targets Targets
}

// EvaluateWatchlist evaluates all RSAS early-warning rules deterministically.
func EvaluateWatchlist(in WatchlistInput) WatchlistResult {
	items := make([]WatchlistItem, 0, 7)

	// 1. Rasio pending > 5% (target_pending_ratio_max_pct)
	if in.D01.RasioPendingPct != nil && *in.D01.RasioPendingPct > in.Targets.PendingRatioMaxPct {
		items = append(items, WatchlistItem{
			RuleCode:       "PENDING_RATIO_HIGH",
			Title:          "Rasio Klaim Pending Melampaui Target",
			Severity:       SeverityCritical,
			MetricValue:    *in.D01.RasioPendingPct,
			ThresholdValue: in.Targets.PendingRatioMaxPct,
			Unit:           "PERCENT",
			Description: fmt.Sprintf("Rasio pending %.2f%% melewati ambang maksimal ≤ %.2f%% (%d dari %d SEP terkirim).",
				*in.D01.RasioPendingPct, in.Targets.PendingRatioMaxPct, in.D01.PendingSEP, in.D01.SubmittedSEP),
			ActionTab: "pending-aging",
		})
	}

	// 2. Klaim pending terbuka melewati tenggat internal
	if in.D03.OverduePendingCount > 0 {
		items = append(items, WatchlistItem{
			RuleCode:       "PENDING_OVERDUE",
			Title:          "Pending Terbuka Lewat Tenggat Internal",
			Severity:       SeverityCritical,
			MetricValue:    float64(in.D03.OverduePendingCount),
			ThresholdValue: 0,
			Unit:           "COUNT",
			Description: fmt.Sprintf("Terdapat %d klaim pending terbuka yang melewati tenggat internal (3 hari kerja Admin/Koding, 5 hari kerja Medis).",
				in.D03.OverduePendingCount),
			ActionTab: "pending-aging",
		})
	}

	// 3. Klaim belum terkirim > 60 hari / mendekati 180 hari (D04)
	if in.D04.Over60dCount > 0 {
		items = append(items, WatchlistItem{
			RuleCode:       "AGING_GT_60",
			Title:          "Klaim Belum Terkirim > 60 Hari / Risiko Kedaluwarsa",
			Severity:       SeverityCritical,
			MetricValue:    float64(in.D04.Over60dCount),
			ThresholdValue: float64(in.Targets.D04YellowMaxDays),
			Unit:           "CALENDAR_DAYS",
			Description: fmt.Sprintf("%d berkas senilai %s berumur > %d hari kalender dan berisiko mendekati batas kedaluwarsa 180 hari.",
				in.D04.Over60dCount, FormatIDR(in.D04.Over60dNominal), in.Targets.D04YellowMaxDays),
			ActionTab: "pending-aging",
		})
	}

	// 4. Akurasi koding tim < 95% (D05)
	if in.D05.AkurasiKodingTimPct != nil && *in.D05.AkurasiKodingTimPct < in.Targets.CodingAccuracyMinPct {
		sev := SeverityWarning
		if *in.D05.AkurasiKodingTimPct < in.Targets.CodingAccuracyMinPct-5.0 {
			sev = SeverityCritical
		}
		items = append(items, WatchlistItem{
			RuleCode:       "CODING_ACCURACY_LOW",
			Title:          "Akurasi Koding Tim Di Bawah Target",
			Severity:       sev,
			MetricValue:    *in.D05.AkurasiKodingTimPct,
			ThresholdValue: in.Targets.CodingAccuracyMinPct,
			Unit:           "PERCENT",
			Description: fmt.Sprintf("Akurasi koding tim %.2f%% di bawah target ≥ %.2f%% (%d salah berdampak tarif dari %d sampel).",
				*in.D05.AkurasiKodingTimPct, in.Targets.CodingAccuracyMinPct, in.D05.SalahBerdampakTarif, in.D05.TotalSampel),
			ActionTab: "coding-idrg",
		})
	}

	// 5. Query DPJP terbuka melewati 48 jam (D08)
	if in.D08.TerbukaLewat48jCount > 0 {
		sla := in.Targets.SLADPJPQueryHours
		if sla <= 0 {
			sla = 48
		}
		items = append(items, WatchlistItem{
			RuleCode:       "QUERY_GT_48H",
			Title:          "Query DPJP Terbuka Lewat 48 Jam",
			Severity:       SeverityWarning,
			MetricValue:    float64(in.D08.TerbukaLewat48jCount),
			ThresholdValue: float64(sla),
			Unit:           "HOURS",
			Description: fmt.Sprintf("Terdapat %d query DPJP yang masih terbuka melampaui batas SLA %d jam.",
				in.D08.TerbukaLewat48jCount, sla),
			ActionTab: "documentation",
		})
	}

	// 6. Dispute terbuka > 60 hari kalender (D03)
	if in.D03.OpenDisputeOver60dCnt > 0 {
		items = append(items, WatchlistItem{
			RuleCode:       "DISPUTE_GT_60",
			Title:          "Klaim Dispute Terbuka > 60 Hari",
			Severity:       SeverityWarning,
			MetricValue:    float64(in.D03.OpenDisputeOver60dCnt),
			ThresholdValue: 60,
			Unit:           "CALENDAR_DAYS",
			Description: fmt.Sprintf("Terdapat %d klaim dispute masih berstatus PROSES lebih dari 60 hari kalender.",
				in.D03.OpenDisputeOver60dCnt),
			ActionTab: "pending-aging",
		})
	}

	// 7. Kelengkapan Resume Medis RI <= 24 Jam < 90% (D12)
	if in.D12.KepatuhanResume24JamPct != nil && *in.D12.KepatuhanResume24JamPct < in.Targets.Resume24hMinPct {
		sev := SeverityWarning
		if *in.D12.KepatuhanResume24JamPct < in.Targets.Resume24hMinPct-10.0 {
			sev = SeverityCritical
		}
		items = append(items, WatchlistItem{
			RuleCode:       "RESUME_24H_LOW",
			Title:          "Kepatuhan Resume Medis ≤ 24 Jam Di Bawah Target",
			Severity:       sev,
			MetricValue:    *in.D12.KepatuhanResume24JamPct,
			ThresholdValue: in.Targets.Resume24hMinPct,
			Unit:           "PERCENT",
			Description: fmt.Sprintf("Kepatuhan resume medis RI ≤ 24 jam sebesar %.2f%% di bawah target ≥ %.2f%%.",
				*in.D12.KepatuhanResume24JamPct, in.Targets.Resume24hMinPct),
			ActionTab: "documentation",
		})
	}

	// 8. Piutang klaim melewati tanggal jatuh tempo BA (D10)
	if in.D10.OverduePiutangCount > 0 {
		items = append(items, WatchlistItem{
			RuleCode:       "AR_OVERDUE",
			Title:          "Piutang Klaim Lewat Tanggal Jatuh Tempo",
			Severity:       SeverityCritical,
			MetricValue:    float64(in.D10.OverduePiutangCount),
			ThresholdValue: 0,
			Unit:           "CALENDAR_DAYS",
			Description: fmt.Sprintf("Terdapat %d periode piutang senilai %s melewati tanggal jatuh tempo pembayaran BA.",
				in.D10.OverduePiutangCount, FormatIDR(in.D10.OverduePiutangNominal)),
			ActionTab: "reconciliation",
		})
	}

	// 9. Temuan audit mendekati atau melewati tenggat (D13)
	if in.D13.LewatTenggatCount > 0 || in.D13.PeringatanDiniCount > 0 {
		ewDays := in.Targets.EarlyWarningDays
		if ewDays <= 0 {
			ewDays = 14
		}
		sev := SeverityWarning
		if in.D13.LewatTenggatCount > 0 {
			sev = SeverityCritical
		}
		items = append(items, WatchlistItem{
			RuleCode:       "FINDING_DUE_SOON",
			Title:          "Temuan Audit Mendekati atau Melewati Tenggat",
			Severity:       sev,
			MetricValue:    float64(in.D13.LewatTenggatCount + in.D13.PeringatanDiniCount),
			ThresholdValue: float64(ewDays),
			Unit:           "CALENDAR_DAYS",
			Description: fmt.Sprintf("Terdapat %d temuan melewati tenggat dan %d temuan dalam peringatan dini ≤ %d hari kalender (dampak terbuka %s).",
				in.D13.LewatTenggatCount, in.D13.PeringatanDiniCount, ewDays, FormatIDR(in.D13.TotalNilaiDampakTerbuka)),
			ActionTab: "audit-hr",
		})
	}

	// Sort CRITICAL first, then WARNING, then RuleCode
	sort.Slice(items, func(i, j int) bool {
		if items[i].Severity != items[j].Severity {
			return items[i].Severity == SeverityCritical
		}
		return items[i].RuleCode < items[j].RuleCode
	})

	var res WatchlistResult
	res.Items = items
	for _, it := range items {
		switch it.Severity {
		case SeverityCritical:
			res.TotalCritical++
		case SeverityWarning:
			res.TotalWarning++
		}
	}
	return res
}
