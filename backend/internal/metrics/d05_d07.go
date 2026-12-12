package metrics

import (
	"fmt"
	"sort"
	"strings"
)

// D05AuditRow represents aggregated coding_audits input per (kode_koder, smf_code).
type D05AuditRow struct {
	KodeKoder           string
	SMFCode             string
	Sampel              int64
	Benar               int64
	SalahBerdampakTarif int64
}

// D05KoderMetric holds D05 coding accuracy metrics for one coder & SMF.
type D05KoderMetric struct {
	KodeKoder                   string   `json:"kode_koder"`
	SMFCode                     string   `json:"smf_code"`
	Sampel                      int64    `json:"sampel"`
	Benar                       int64    `json:"benar"`
	SalahBerdampakTarif         int64    `json:"salah_berdampak_tarif"`
	AkurasiPct                  *float64 `json:"akurasi_pct"`
	RasioSalahBerdampakTarifPct *float64 `json:"rasio_salah_berdampak_tarif_pct"`
	Status                      string   `json:"status"` // ON_TARGET | OFF_TARGET | NO_DATA
}

// D05Result is the complete D05 Coding Accuracy response payload.
type D05Result struct {
	TargetMinPct        float64          `json:"target_min_pct"`
	TotalSampel         int64            `json:"total_sampel"`
	TotalBenar          int64            `json:"total_benar"`
	SalahBerdampakTarif int64            `json:"salah_berdampak_tarif"`
	AkurasiKodingTimPct *float64         `json:"akurasi_koding_tim_pct"`
	Status              string           `json:"status"`
	ByKoder             []D05KoderMetric `json:"by_koder"`
}

// ComputeD05 calculates D05 Coding Accuracy per coder & team per metrics_d01_d14.md.
func ComputeD05(rows []D05AuditRow, targetMinPct float64) D05Result {
	type koderKey struct {
		kodeKoder string
		smfCode   string
	}
	grouped := make(map[koderKey]*D05AuditRow)
	var totalSampel, totalBenar, totalSalahTarif int64

	for _, r := range rows {
		totalSampel += r.Sampel
		totalBenar += r.Benar
		totalSalahTarif += r.SalahBerdampakTarif

		k := koderKey{kodeKoder: r.KodeKoder, smfCode: r.SMFCode}
		agg, ok := grouped[k]
		if !ok {
			agg = &D05AuditRow{KodeKoder: r.KodeKoder, SMFCode: r.SMFCode}
			grouped[k] = agg
		}
		agg.Sampel += r.Sampel
		agg.Benar += r.Benar
		agg.SalahBerdampakTarif += r.SalahBerdampakTarif
	}

	byKoder := make([]D05KoderMetric, 0, len(grouped))
	for _, agg := range grouped {
		acc := SafeDivPct(agg.Benar, agg.Sampel)
		salahPct := SafeDivPct(agg.SalahBerdampakTarif, agg.Sampel)
		status := StatusNoData
		if acc != nil {
			if *acc >= targetMinPct {
				status = StatusOnTarget
			} else {
				status = StatusOffTarget
			}
		}
		byKoder = append(byKoder, D05KoderMetric{
			KodeKoder:                   agg.KodeKoder,
			SMFCode:                     agg.SMFCode,
			Sampel:                      agg.Sampel,
			Benar:                       agg.Benar,
			SalahBerdampakTarif:         agg.SalahBerdampakTarif,
			AkurasiPct:                  acc,
			RasioSalahBerdampakTarifPct: salahPct,
			Status:                      status,
		})
	}

	sort.Slice(byKoder, func(i, j int) bool {
		ai, aj := byKoder[i].AkurasiPct, byKoder[j].AkurasiPct
		if ai == nil && aj == nil {
			if byKoder[i].KodeKoder != byKoder[j].KodeKoder {
				return byKoder[i].KodeKoder < byKoder[j].KodeKoder
			}
			return byKoder[i].SMFCode < byKoder[j].SMFCode
		}
		if ai == nil {
			return false
		}
		if aj == nil {
			return true
		}
		if *ai != *aj {
			return *ai < *aj
		}
		if byKoder[i].KodeKoder != byKoder[j].KodeKoder {
			return byKoder[i].KodeKoder < byKoder[j].KodeKoder
		}
		return byKoder[i].SMFCode < byKoder[j].SMFCode
	})

	teamAcc := SafeDivPct(totalBenar, totalSampel)
	teamStatus := StatusNoData
	if teamAcc != nil {
		if *teamAcc >= targetMinPct {
			teamStatus = StatusOnTarget
		} else {
			teamStatus = StatusOffTarget
		}
	}

	return D05Result{
		TargetMinPct:        targetMinPct,
		TotalSampel:         totalSampel,
		TotalBenar:          totalBenar,
		SalahBerdampakTarif: totalSalahTarif,
		AkurasiKodingTimPct: teamAcc,
		Status:              teamStatus,
		ByKoder:             byKoder,
	}
}

// D06RowInput represents aggregated iDRG vs INA-CBG tariff comparison per SMF.
// Uses SumTarifINACBGParalel strictly for cases where tarif_idrg_simulasi IS NOT NULL.
type D06RowInput struct {
	SMFCode               string
	TotalSEP              int64
	ParalelCount          int64
	SumTarifINACBGParalel int64 // whole IDR, ONLY for cases with iDRG simulation
	SumTarifIDRGSimulasi  int64 // whole IDR
}

// D06SMFMetric holds iDRG tariff simulation impact for one SMF.
type D06SMFMetric struct {
	SMFCode               string   `json:"smf_code"`
	ParalelCount          int64    `json:"paralel_count"`
	SumTarifINACBGParalel int64    `json:"sum_tarif_inacbg_paralel"`
	SumTarifIDRGSimulasi  int64    `json:"sum_tarif_idrg_simulasi"`
	SelisihTarifIDRG      *int64   `json:"selisih_tarif_idrg"`
	DampakPersentasePct   *float64 `json:"dampak_persentase_pct"`
}

// D06Result is the complete D06 iDRG Tariff Impact response payload.
type D06Result struct {
	EnableIDRG            bool           `json:"enable_idrg"`
	IDRGStatus            string         `json:"idrg_status"` // ACTIVE | INACTIVE_FALLBACK | NO_DATA
	ParalelCount          int64          `json:"paralel_count"`
	TotalSEP              int64          `json:"total_sep"`
	CakupanParalelPct     *float64       `json:"cakupan_paralel_pct"`
	SumTarifINACBGParalel int64          `json:"sum_tarif_inacbg_paralel"`
	SumTarifIDRGSimulasi  int64          `json:"sum_tarif_idrg_simulasi"`
	SelisihTarifIDRG      *int64         `json:"selisih_tarif_idrg"`
	DampakPersentasePct   *float64       `json:"dampak_persentase_pct"`
	BySMF                 []D06SMFMetric `json:"by_smf"`
}

// ComputeD06 calculates D06 iDRG vs INA-CBG tariff impact with graceful fallback when ENABLE_IDRG=false.
func ComputeD06(rows []D06RowInput, enableIDRG bool) D06Result {
	var totalSEP, paralelCount, sumINACBGParalel, sumIDRG int64
	smfMap := make(map[string]*D06RowInput)

	for _, r := range rows {
		totalSEP += r.TotalSEP
		paralelCount += r.ParalelCount
		sumINACBGParalel += r.SumTarifINACBGParalel
		sumIDRG += r.SumTarifIDRGSimulasi

		agg, ok := smfMap[r.SMFCode]
		if !ok {
			agg = &D06RowInput{SMFCode: r.SMFCode}
			smfMap[r.SMFCode] = agg
		}
		agg.TotalSEP += r.TotalSEP
		agg.ParalelCount += r.ParalelCount
		agg.SumTarifINACBGParalel += r.SumTarifINACBGParalel
		agg.SumTarifIDRGSimulasi += r.SumTarifIDRGSimulasi
	}

	res := D06Result{
		EnableIDRG:            enableIDRG,
		ParalelCount:          paralelCount,
		TotalSEP:              totalSEP,
		CakupanParalelPct:     SafeDivPct(paralelCount, totalSEP),
		SumTarifINACBGParalel: sumINACBGParalel,
		SumTarifIDRGSimulasi:  sumIDRG,
		BySMF:                 make([]D06SMFMetric, 0, len(smfMap)),
	}

	if !enableIDRG && paralelCount == 0 {
		res.IDRGStatus = "INACTIVE_FALLBACK"
		return res
	}
	if paralelCount == 0 {
		res.IDRGStatus = "NO_DATA"
		return res
	}

	res.IDRGStatus = "ACTIVE"
	selisih := sumIDRG - sumINACBGParalel
	res.SelisihTarifIDRG = &selisih
	res.DampakPersentasePct = SafeDivPct(selisih, sumINACBGParalel)

	for _, agg := range smfMap {
		m := D06SMFMetric{
			SMFCode:               agg.SMFCode,
			ParalelCount:          agg.ParalelCount,
			SumTarifINACBGParalel: agg.SumTarifINACBGParalel,
			SumTarifIDRGSimulasi:  agg.SumTarifIDRGSimulasi,
		}
		if agg.ParalelCount > 0 {
			diff := agg.SumTarifIDRGSimulasi - agg.SumTarifINACBGParalel
			m.SelisihTarifIDRG = &diff
			m.DampakPersentasePct = SafeDivPct(diff, agg.SumTarifINACBGParalel)
		}
		res.BySMF = append(res.BySMF, m)
	}

	sort.Slice(res.BySMF, func(i, j int) bool {
		di, dj := int64(0), int64(0)
		if res.BySMF[i].SelisihTarifIDRG != nil {
			di = *res.BySMF[i].SelisihTarifIDRG
		}
		if res.BySMF[j].SelisihTarifIDRG != nil {
			dj = *res.BySMF[j].SelisihTarifIDRG
		}
		if di != dj {
			return di < dj
		}
		return res.BySMF[i].SMFCode < res.BySMF[j].SMFCode
	})

	return res
}

// SeverityOrdinal maps RSAS severity level strings ('0','I','II','III') to ordinal integers.
func SeverityOrdinal(sev string) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(sev)) {
	case "0":
		return 0, true
	case "I":
		return 1, true
	case "II":
		return 2, true
	case "III":
		return 3, true
	default:
		return -1, false
	}
}

// IsSeverityDrop returns true when both severities are valid and ord(idrg) < ord(inacbg).
func IsSeverityDrop(sevINACBG, sevIDRG string) bool {
	oi, okI := SeverityOrdinal(sevINACBG)
	od, okD := SeverityOrdinal(sevIDRG)
	if !okI || !okD {
		return false
	}
	return od < oi
}

// D07RowInput represents aggregated severity pair counts from mv_d06_d07_idrg_severity.
type D07RowInput struct {
	SeverityINACBG string // '0','I','II','III' or ''/'NONE'
	SeverityIDRG   string // '0','I','II','III' or ''/'NONE'
	Count          int64
}

// D07MatrixCell represents one cell in the INA-CBG vs iDRG severity transition matrix.
type D07MatrixCell struct {
	SeverityINACBG string `json:"severity_inacbg"`
	SeverityIDRG   string `json:"severity_idrg"`
	Count          int64  `json:"count"`
}

// D07Result is the complete D07 Severity Distribution & Severity Drop response payload.
type D07Result struct {
	EnableIDRG        bool            `json:"enable_idrg"`
	TotalParalel      int64           `json:"total_paralel"`
	SeverityDropCount int64           `json:"severity_drop_count"`
	SeverityDropPct   *float64        `json:"severity_drop_pct"`
	Matrix            []D07MatrixCell `json:"matrix"`
}

// ComputeD07 calculates D07 severity transition matrix and severity drop rate per metrics_d01_d14.md.
func ComputeD07(rows []D07RowInput, enableIDRG bool) D07Result {
	type pairKey struct {
		inacbg string
		idrg   string
	}
	matrixMap := make(map[pairKey]int64)
	var totalParalel, dropCount int64

	for _, r := range rows {
		if r.Count <= 0 {
			continue
		}
		inSev := strings.ToUpper(strings.TrimSpace(r.SeverityINACBG))
		idSev := strings.ToUpper(strings.TrimSpace(r.SeverityIDRG))
		_, okI := SeverityOrdinal(inSev)
		_, okD := SeverityOrdinal(idSev)

		if okI && okD {
			totalParalel += r.Count
			if IsSeverityDrop(inSev, idSev) {
				dropCount += r.Count
			}
			k := pairKey{inacbg: inSev, idrg: idSev}
			matrixMap[k] += r.Count
		} else if okI && !enableIDRG {
			// Baseline INA-CBG distribution when iDRG is not yet active
			k := pairKey{inacbg: inSev, idrg: "NONE"}
			matrixMap[k] += r.Count
		}
	}

	matrix := make([]D07MatrixCell, 0, len(matrixMap))
	for k, cnt := range matrixMap {
		matrix = append(matrix, D07MatrixCell{
			SeverityINACBG: k.inacbg,
			SeverityIDRG:   k.idrg,
			Count:          cnt,
		})
	}
	sort.Slice(matrix, func(i, j int) bool {
		if matrix[i].SeverityINACBG != matrix[j].SeverityINACBG {
			return matrix[i].SeverityINACBG < matrix[j].SeverityINACBG
		}
		return matrix[i].SeverityIDRG < matrix[j].SeverityIDRG
	})

	return D07Result{
		EnableIDRG:        enableIDRG,
		TotalParalel:      totalParalel,
		SeverityDropCount: dropCount,
		SeverityDropPct:   SafeDivPct(dropCount, totalParalel),
		Matrix:            matrix,
	}
}

// GenerateCodingIDRGNarrative builds the deterministic "Jawaban Singkat" for Tab Koding & iDRG (D05–D07).
func GenerateCodingIDRGNarrative(enableIDRG bool, d05 D05Result, d06 D06Result, d07 D07Result) Narrative {
	severity := SeverityOK
	var bullets []string

	belowTargetCount := 0
	for _, k := range d05.ByKoder {
		if k.Status == StatusOffTarget {
			belowTargetCount++
		}
	}

	if d05.AkurasiKodingTimPct != nil {
		if d05.Status == StatusOffTarget || belowTargetCount > 0 {
			severity = SeverityWarning
			if *d05.AkurasiKodingTimPct < d05.TargetMinPct-5.0 {
				severity = SeverityCritical
			}
			bullets = append(bullets, fmt.Sprintf("Akurasi koding tim %.2f%% (target ≥ %.2f%%); terdapat %d entri koder/SMF di bawah target akurasi.",
				*d05.AkurasiKodingTimPct, d05.TargetMinPct, belowTargetCount))
		} else {
			bullets = append(bullets, fmt.Sprintf("Akurasi koding tim mencapai %.2f%% (memenuhi target ≥ %.2f%%; 0 koder di bawah target).",
				*d05.AkurasiKodingTimPct, d05.TargetMinPct))
		}
	} else {
		bullets = append(bullets, "Belum ada data audit koding pada periode ini.")
	}

	if !enableIDRG && d06.ParalelCount == 0 {
		bullets = append(bullets, "Simulasi iDRG belum aktif — menampilkan distribusi severity INA-CBG sebagai baseline.")
	} else if d06.ParalelCount > 0 && d06.SelisihTarifIDRG != nil {
		if *d06.SelisihTarifIDRG < 0 && severity == SeverityOK {
			severity = SeverityWarning
		}
		bullets = append(bullets, fmt.Sprintf("Simulasi iDRG (%d kasus paralel): selisih tarif %s (dampak %.2f%% terhadap INA-CBG paralel).",
			d06.ParalelCount, FormatIDR(*d06.SelisihTarifIDRG), derefFloat(d06.DampakPersentasePct)))
		if d07.TotalParalel > 0 {
			if d07.SeverityDropCount > 0 && severity == SeverityOK {
				severity = SeverityWarning
			}
			bullets = append(bullets, fmt.Sprintf("Deteksi severity drop iDRG: %d dari %d kasus paralel (%.2f%%) mengalami penurunan severity.",
				d07.SeverityDropCount, d07.TotalParalel, derefFloat(d07.SeverityDropPct)))
		}
	} else {
		bullets = append(bullets, "Mode iDRG aktif, namun belum ada kasus koding paralel yang tercatat pada periode ini.")
	}

	headline := "Kualitas koding dan kesiapan transisi iDRG berada pada jalur target."
	switch severity {
	case SeverityCritical:
		headline = "Perhatian: Akurasi koding tim berada jauh di bawah target 95%."
	case SeverityWarning:
		headline = "Perlu evaluasi: Terdapat koder di bawah target akurasi atau dampak penurunan tarif/severity pada simulasi iDRG."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}
