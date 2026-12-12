package metrics

import (
	"fmt"
	"sort"
)

// D09GroupInput represents aggregated cost-gap data for an SMF or case group.
// All rupiah amounts are strictly int64.
type D09GroupInput struct {
	SMFCode        string
	KelompokKasus  string
	TotalSEP       int64
	SumTarifINACBG int64
	SumBiayaRiil   int64
}

// D09GroupMetric holds calculated D09 metrics for a group.
type D09GroupMetric struct {
	SMFCode              string   `json:"smf_code"`
	KelompokKasus        string   `json:"kelompok_kasus,omitempty"`
	TotalSEP             int64    `json:"total_sep"`
	SumTarifINACBG       int64    `json:"sum_tarif_inacbg"`
	SumBiayaRiil         int64    `json:"sum_biaya_riil"`
	CostGap              int64    `json:"cost_gap"`
	CostCoverageRatioPct *float64 `json:"cost_coverage_ratio_pct"`
	CostGapPerKasus      *int64   `json:"cost_gap_per_kasus"`
}

// D09Result aggregates overall, per-SMF, and per-case-group Cost Gap metrics.
type D09Result struct {
	TotalSEP             int64            `json:"total_sep"`
	TotalTarifINACBG     int64            `json:"total_tarif_inacbg"`
	TotalBiayaRiil       int64            `json:"total_biaya_riil"`
	TotalCostGap         int64            `json:"total_cost_gap"`
	CostCoverageRatioPct *float64         `json:"cost_coverage_ratio_pct"`
	CostGapPerKasus      *int64           `json:"cost_gap_per_kasus"`
	BySMF                []D09GroupMetric `json:"by_smf"`
	ByCaseGroup          []D09GroupMetric `json:"by_case_group"`
}

// ComputeD09 calculates D09 Cost Gap metrics strictly per metrics_d01_d14.md.
func ComputeD09(rows []D09GroupInput) D09Result {
	var totalSEP, totalTarif, totalBiaya int64
	smfMap := make(map[string]*D09GroupInput)
	caseMap := make(map[string]*D09GroupInput)

	for _, r := range rows {
		totalSEP += r.TotalSEP
		totalTarif += r.SumTarifINACBG
		totalBiaya += r.SumBiayaRiil

		smfAgg, ok := smfMap[r.SMFCode]
		if !ok {
			smfAgg = &D09GroupInput{SMFCode: r.SMFCode}
			smfMap[r.SMFCode] = smfAgg
		}
		smfAgg.TotalSEP += r.TotalSEP
		smfAgg.SumTarifINACBG += r.SumTarifINACBG
		smfAgg.SumBiayaRiil += r.SumBiayaRiil

		if r.KelompokKasus != "" {
			key := r.SMFCode + "::" + r.KelompokKasus
			cgAgg, ok := caseMap[key]
			if !ok {
				cgAgg = &D09GroupInput{SMFCode: r.SMFCode, KelompokKasus: r.KelompokKasus}
				caseMap[key] = cgAgg
			}
			cgAgg.TotalSEP += r.TotalSEP
			cgAgg.SumTarifINACBG += r.SumTarifINACBG
			cgAgg.SumBiayaRiil += r.SumBiayaRiil
		}
	}

	buildMetric := func(in *D09GroupInput) D09GroupMetric {
		gap := in.SumTarifINACBG - in.SumBiayaRiil
		return D09GroupMetric{
			SMFCode:              in.SMFCode,
			KelompokKasus:        in.KelompokKasus,
			TotalSEP:             in.TotalSEP,
			SumTarifINACBG:       in.SumTarifINACBG,
			SumBiayaRiil:         in.SumBiayaRiil,
			CostGap:              gap,
			CostCoverageRatioPct: SafeDivPct(in.SumTarifINACBG, in.SumBiayaRiil),
			CostGapPerKasus:      SafeDivInt64(gap, in.TotalSEP),
		}
	}

	bySMF := make([]D09GroupMetric, 0, len(smfMap))
	for _, v := range smfMap {
		bySMF = append(bySMF, buildMetric(v))
	}
	// Sort ascending by CostGap so deepest deficits appear first.
	sort.Slice(bySMF, func(i, j int) bool {
		if bySMF[i].CostGap != bySMF[j].CostGap {
			return bySMF[i].CostGap < bySMF[j].CostGap
		}
		return bySMF[i].SMFCode < bySMF[j].SMFCode
	})

	byCase := make([]D09GroupMetric, 0, len(caseMap))
	for _, v := range caseMap {
		byCase = append(byCase, buildMetric(v))
	}
	sort.Slice(byCase, func(i, j int) bool {
		if byCase[i].CostGap != byCase[j].CostGap {
			return byCase[i].CostGap < byCase[j].CostGap
		}
		return byCase[i].KelompokKasus < byCase[j].KelompokKasus
	})

	totalGap := totalTarif - totalBiaya
	return D09Result{
		TotalSEP:             totalSEP,
		TotalTarifINACBG:     totalTarif,
		TotalBiayaRiil:       totalBiaya,
		TotalCostGap:         totalGap,
		CostCoverageRatioPct: SafeDivPct(totalTarif, totalBiaya),
		CostGapPerKasus:      SafeDivInt64(totalGap, totalSEP),
		BySMF:                bySMF,
		ByCaseGroup:          byCase,
	}
}

// D11SMFInput holds inpatient (jenis_rawat='RI') aggregates for ALOS & Readmission.
type D11SMFInput struct {
	SMFCode         string
	TotalRI         int64
	SumLOSHari      int64
	CountLOSPanjang int64 // STRICT: los_hari > long_los_threshold_days
	CountReadmisi30 int64 // is_readmisi_30_hari = TRUE
}

// D11SMFMetric holds calculated D11 metrics per SMF.
type D11SMFMetric struct {
	SMFCode                  string   `json:"smf_code"`
	TotalRI                  int64    `json:"total_ri"`
	ALOS                     *float64 `json:"alos"`
	CountLOSPanjang          int64    `json:"count_los_panjang"`
	ProporsiLOSPanjangPct    *float64 `json:"proporsi_los_panjang_pct"`
	CountReadmisi30          int64    `json:"count_readmisi_30_hari"`
	TingkatReadmisi30HariPct *float64 `json:"tingkat_readmisi_30_hari_pct"`
}

// D11Result aggregates overall and per-SMF ALOS, Long LOS, and 30-day Readmission metrics.
type D11Result struct {
	LongLOSThresholdDays     int            `json:"long_los_threshold_days"`
	TotalRI                  int64          `json:"total_ri"`
	ALOS                     *float64       `json:"alos"`
	ProporsiLOSPanjangPct    *float64       `json:"proporsi_los_panjang_pct"`
	TingkatReadmisi30HariPct *float64       `json:"tingkat_readmisi_30_hari_pct"`
	BySMF                    []D11SMFMetric `json:"by_smf"`
}

// ComputeD11 calculates D11 ALOS, Long LOS (> threshold), and 30-day Readmission per metrics_d01_d14.md.
func ComputeD11(rows []D11SMFInput, longLOSThresholdDays int) D11Result {
	var totalRI, totalLOS, totalLongLOS, totalReadmisi int64
	bySMF := make([]D11SMFMetric, 0, len(rows))

	for _, r := range rows {
		totalRI += r.TotalRI
		totalLOS += r.SumLOSHari
		totalLongLOS += r.CountLOSPanjang
		totalReadmisi += r.CountReadmisi30

		bySMF = append(bySMF, D11SMFMetric{
			SMFCode:                  r.SMFCode,
			TotalRI:                  r.TotalRI,
			ALOS:                     SafeDivAvg(r.SumLOSHari, r.TotalRI),
			CountLOSPanjang:          r.CountLOSPanjang,
			ProporsiLOSPanjangPct:    SafeDivPct(r.CountLOSPanjang, r.TotalRI),
			CountReadmisi30:          r.CountReadmisi30,
			TingkatReadmisi30HariPct: SafeDivPct(r.CountReadmisi30, r.TotalRI),
		})
	}

	sort.Slice(bySMF, func(i, j int) bool {
		return bySMF[i].SMFCode < bySMF[j].SMFCode
	})

	return D11Result{
		LongLOSThresholdDays:     longLOSThresholdDays,
		TotalRI:                  totalRI,
		ALOS:                     SafeDivAvg(totalLOS, totalRI),
		ProporsiLOSPanjangPct:    SafeDivPct(totalLongLOS, totalRI),
		TingkatReadmisi30HariPct: SafeDivPct(totalReadmisi, totalRI),
		BySMF:                    bySMF,
	}
}

// ComputeD11FromEpisodes computes D11 directly from raw inpatient LOS & readmission slices
// (strictly enforcing los > longLOSThresholdDays).
func ComputeD11FromEpisodes(smfCode string, losDays []int, readmissions []bool, longLOSThresholdDays int) D11Result {
	var sumLOS, countLong, countReadm int64
	for i, los := range losDays {
		sumLOS += int64(los)
		if los > longLOSThresholdDays {
			countLong++
		}
		if i < len(readmissions) && readmissions[i] {
			countReadm++
		}
	}
	return ComputeD11([]D11SMFInput{{
		SMFCode:         smfCode,
		TotalRI:         int64(len(losDays)),
		SumLOSHari:      sumLOS,
		CountLOSPanjang: countLong,
		CountReadmisi30: countReadm,
	}}, longLOSThresholdDays)
}

// GenerateCostAnalysisNarrative builds the deterministic "Jawaban Singkat" for Tab Biaya & Piutang (D09, D11).
func GenerateCostAnalysisNarrative(d09 D09Result, d11 D11Result) Narrative {
	severity := SeverityOK
	var bullets []string

	if d09.TotalCostGap < 0 {
		severity = SeverityCritical
		bullets = append(bullets, fmt.Sprintf("Total Cost Gap mengalami defisit sebesar %s (tarif INA-CBG %s vs biaya riil RS %s).",
			FormatIDR(d09.TotalCostGap), FormatIDR(d09.TotalTarifINACBG), FormatIDR(d09.TotalBiayaRiil)))
	} else {
		bullets = append(bullets, fmt.Sprintf("Total Cost Gap mencatat surplus sebesar %s (tarif INA-CBG %s vs biaya riil RS %s).",
			FormatIDR(d09.TotalCostGap), FormatIDR(d09.TotalTarifINACBG), FormatIDR(d09.TotalBiayaRiil)))
	}

	if len(d09.BySMF) > 0 && d09.BySMF[0].CostGap < 0 {
		worst := d09.BySMF[0]
		bullets = append(bullets, fmt.Sprintf("SMF dengan defisit terdalam: %s sebesar %s (%d kasus).",
			worst.SMFCode, FormatIDR(worst.CostGap), worst.TotalSEP))
	}

	if d11.ALOS != nil && d11.TingkatReadmisi30HariPct != nil {
		if *d11.TingkatReadmisi30HariPct > 5.0 && severity == SeverityOK {
			severity = SeverityWarning
		}
		bullets = append(bullets, fmt.Sprintf("Rawat Inap: ALOS %.2f hari, proporsi LOS > %d hari sebesar %.2f%%, dan tingkat readmisi ≤ 30 hari sebesar %.2f%%.",
			*d11.ALOS, d11.LongLOSThresholdDays, derefFloat(d11.ProporsiLOSPanjangPct), *d11.TingkatReadmisi30HariPct))
	}

	headline := "Kendali biaya dan lama rawat (ALOS) berada dalam kondisi terkendali."
	switch severity {
	case SeverityCritical:
		headline = "Perhatian: Terjadi defisit Cost Gap pada periode ini; tinjau kendali biaya SMF prioritas."
	case SeverityWarning:
		headline = "Perlu pemantauan: Indikator readmisi atau lama rawat memerlukan evaluasi klinis."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
