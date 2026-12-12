package metrics

import (
	"fmt"
	"sort"
)

// D01Input holds aggregated whole-IDR and count inputs for D01.
// All rupiah amounts are strictly int64.
type D01Input struct {
	TotalSEP            int64
	SubmittedSEP        int64 // COUNT(status_klaim <> 'BELUM_KIRIM')
	PendingSEP          int64 // COUNT(status_klaim = 'PENDING')
	TotalTarifDiajukan  int64 // SUM(tarif_inacbg) WHERE status_klaim <> 'BELUM_KIRIM'
	TotalNilaiDisetujui int64 // SUM(nilai_disetujui)
	AuditSampel         int64 // SUM(coding_audits.sampel)
	AuditBenar          int64 // SUM(coding_audits.benar)
}

// D01Result is the deterministic KPI summary for Tab Ringkasan (D01).
type D01Result struct {
	TotalSEP               int64    `json:"total_sep"`
	SubmittedSEP           int64    `json:"submitted_sep"`
	PendingSEP             int64    `json:"pending_sep"`
	TotalTarifDiajukan     int64    `json:"total_tarif_diajukan"`
	TotalNilaiDisetujui    int64    `json:"total_nilai_disetujui"`
	RasioPersetujuanPct    *float64 `json:"rasio_persetujuan_pct"`
	RasioPendingPct        *float64 `json:"rasio_pending_pct"`
	RasioPendingStatus     string   `json:"rasio_pending_status"`
	AkurasiKodingTimPct    *float64 `json:"akurasi_koding_tim_pct"`
	AkurasiKodingStatus    string   `json:"akurasi_koding_status"`
	TargetPendingMaxPct    float64  `json:"target_pending_max_pct"`
	TargetCodingAccMinPct  float64  `json:"target_coding_acc_min_pct"`
}

// ComputeD01 calculates D01 KPIs strictly per metrics_d01_d14.md.
func ComputeD01(in D01Input, targets Targets) D01Result {
	res := D01Result{
		TotalSEP:              in.TotalSEP,
		SubmittedSEP:          in.SubmittedSEP,
		PendingSEP:            in.PendingSEP,
		TotalTarifDiajukan:    in.TotalTarifDiajukan,
		TotalNilaiDisetujui:   in.TotalNilaiDisetujui,
		RasioPersetujuanPct:   SafeDivPct(in.TotalNilaiDisetujui, in.TotalTarifDiajukan),
		RasioPendingPct:       SafeDivPct(in.PendingSEP, in.SubmittedSEP),
		RasioPendingStatus:    StatusNoData,
		AkurasiKodingTimPct:   SafeDivPct(in.AuditBenar, in.AuditSampel),
		AkurasiKodingStatus:   StatusNoData,
		TargetPendingMaxPct:   targets.PendingRatioMaxPct,
		TargetCodingAccMinPct: targets.CodingAccuracyMinPct,
	}

	if res.RasioPendingPct != nil {
		if *res.RasioPendingPct <= targets.PendingRatioMaxPct {
			res.RasioPendingStatus = StatusOnTarget
		} else {
			res.RasioPendingStatus = StatusOffTarget
		}
	}
	if res.AkurasiKodingTimPct != nil {
		if *res.AkurasiKodingTimPct >= targets.CodingAccuracyMinPct {
			res.AkurasiKodingStatus = StatusOnTarget
		} else {
			res.AkurasiKodingStatus = StatusOffTarget
		}
	}
	return res
}

// D02RawRow represents one aggregated status bucket from mv_d01_d02_claim_monthly.
type D02RawRow struct {
	Tahun       int
	Bulan       int
	StatusKlaim string
	Count       int64
	Nominal     int64 // SUM(tarif_inacbg) in whole IDR
}

// D02StatusBucket holds count, whole-IDR nominal, and proportion for a single status.
type D02StatusBucket struct {
	Status      string   `json:"status"`
	Count       int64    `json:"count"`
	Nominal     int64    `json:"nominal"`
	ProporsiPct *float64 `json:"proporsi_pct"`
}

// D02MonthSeries holds all status buckets for one (tahun, bulan).
type D02MonthSeries struct {
	Tahun    int                        `json:"tahun"`
	Bulan    int                        `json:"bulan"`
	TotalSEP int64                      `json:"total_sep"`
	Statuses map[string]D02StatusBucket `json:"statuses"`
}

// D02Result is the monthly claim status trend for Tab Ringkasan (D02).
type D02Result struct {
	Months []D02MonthSeries `json:"months"`
}

// ComputeD02 aggregates monthly claim statuses and proportions per metrics_d01_d14.md.
func ComputeD02(rows []D02RawRow) D02Result {
	type ymKey struct {
		y, m int
	}
	grouped := make(map[ymKey]*D02MonthSeries)
	keys := make([]ymKey, 0)

	for _, r := range rows {
		k := ymKey{y: r.Tahun, m: r.Bulan}
		ms, ok := grouped[k]
		if !ok {
			ms = &D02MonthSeries{
				Tahun:    r.Tahun,
				Bulan:    r.Bulan,
				Statuses: make(map[string]D02StatusBucket),
			}
			grouped[k] = ms
			keys = append(keys, k)
		}
		b := ms.Statuses[r.StatusKlaim]
		b.Status = r.StatusKlaim
		b.Count += r.Count
		b.Nominal += r.Nominal
		ms.Statuses[r.StatusKlaim] = b
		ms.TotalSEP += r.Count
	}

	sort.Slice(keys, func(i, j int) bool {
		if keys[i].y != keys[j].y {
			return keys[i].y < keys[j].y
		}
		return keys[i].m < keys[j].m
	})

	months := make([]D02MonthSeries, 0, len(keys))
	for _, k := range keys {
		ms := grouped[k]
		for status, b := range ms.Statuses {
			b.ProporsiPct = SafeDivPct(b.Count, ms.TotalSEP)
			ms.Statuses[status] = b
		}
		months = append(months, *ms)
	}
	return D02Result{Months: months}
}

// GenerateSummaryNarrative builds the deterministic "Jawaban Singkat" for Tab Ringkasan (D01, D02).
func GenerateSummaryNarrative(d01 D01Result, watchlistRedCount int) Narrative {
	severity := SeverityOK
	var bullets []string

	if d01.RasioPendingPct != nil {
		if d01.RasioPendingStatus == StatusOffTarget {
			severity = SeverityCritical
			bullets = append(bullets, fmt.Sprintf("Rasio pending %.2f%% melampaui batas target ≤ %.2f%% (%d SEP pending dari %d SEP terkirim).",
				*d01.RasioPendingPct, d01.TargetPendingMaxPct, d01.PendingSEP, d01.SubmittedSEP))
		} else {
			bullets = append(bullets, fmt.Sprintf("Rasio pending terjaga di %.2f%% (memenuhi target ≤ %.2f%%).",
				*d01.RasioPendingPct, d01.TargetPendingMaxPct))
		}
	} else {
		bullets = append(bullets, "Belum ada SEP terkirim pada periode ini untuk menghitung rasio pending.")
	}

	if d01.AkurasiKodingTimPct != nil {
		if d01.AkurasiKodingStatus == StatusOffTarget {
			if severity == SeverityOK {
				severity = SeverityWarning
			}
			bullets = append(bullets, fmt.Sprintf("Akurasi koding tim %.2f%% masih di bawah target ≥ %.2f%%.",
				*d01.AkurasiKodingTimPct, d01.TargetCodingAccMinPct))
		} else {
			bullets = append(bullets, fmt.Sprintf("Akurasi koding tim mencapai %.2f%% (memenuhi target ≥ %.2f%%).",
				*d01.AkurasiKodingTimPct, d01.TargetCodingAccMinPct))
		}
	}

	if d01.RasioPersetujuanPct != nil {
		bullets = append(bullets, fmt.Sprintf("Realisasi persetujuan BPJS %.2f%% (%s disetujui dari %s diajukan).",
			*d01.RasioPersetujuanPct, FormatIDR(d01.TotalNilaiDisetujui), FormatIDR(d01.TotalTarifDiajukan)))
	}

	if watchlistRedCount > 0 {
		if severity == SeverityOK {
			severity = SeverityWarning
		}
		bullets = append(bullets, fmt.Sprintf("Terdapat %d item merah pada Watchlist yang memerlukan tindak lanjut segera.", watchlistRedCount))
	}

	headline := "Kinerja klaim JKN berada pada jalur target."
	switch severity {
	case SeverityCritical:
		headline = "Perhatian: Rasio pending klaim JKN melewati ambang target RSAS."
	case SeverityWarning:
		headline = "Perlu pemantauan: Terdapat indikator kinerja atau item Watchlist yang perlu ditindaklanjuti."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}
