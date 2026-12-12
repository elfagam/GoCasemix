package metrics

import (
	"fmt"
	"sort"
)

// D12SMFInput holds inpatient resume compliance aggregates for one SMF.
// Filter invariant: jenis_rawat = 'RI' AND is_resume_24_jam IS NOT NULL.
type D12SMFInput struct {
	SMFCode        string
	Resume24hCount int64
	EligibleCount  int64
}

// D12SMFMetric holds calculated D12 compliance for one SMF.
type D12SMFMetric struct {
	SMFCode                 string   `json:"smf_code"`
	Resume24hCount          int64    `json:"resume_24h_count"`
	EligibleCount           int64    `json:"eligible_count"`
	KepatuhanResume24JamPct *float64 `json:"kepatuhan_resume_24_jam_pct"`
	Status                  string   `json:"status"` // ON_TARGET | OFF_TARGET | NO_DATA
}

// D12Result holds overall and per-SMF Resume Medis <= 24 Jam compliance.
type D12Result struct {
	TargetMinPct            float64        `json:"target_min_pct"`
	Resume24hCount          int64          `json:"resume_24h_count"`
	EligibleCount           int64          `json:"eligible_count"`
	KepatuhanResume24JamPct *float64       `json:"kepatuhan_resume_24_jam_pct"`
	Status                  string         `json:"status"`
	BySMF                   []D12SMFMetric `json:"by_smf"`
}

// ComputeD12 calculates D12 Resume Medis <= 24 Jam compliance per metrics_d01_d14.md.
func ComputeD12(rows []D12SMFInput, targetMinPct float64) D12Result {
	var totalOK, totalEligible int64
	bySMF := make([]D12SMFMetric, 0, len(rows))

	for _, r := range rows {
		totalOK += r.Resume24hCount
		totalEligible += r.EligibleCount

		pct := SafeDivPct(r.Resume24hCount, r.EligibleCount)
		status := StatusNoData
		if pct != nil {
			if *pct >= targetMinPct {
				status = StatusOnTarget
			} else {
				status = StatusOffTarget
			}
		}
		bySMF = append(bySMF, D12SMFMetric{
			SMFCode:                 r.SMFCode,
			Resume24hCount:          r.Resume24hCount,
			EligibleCount:           r.EligibleCount,
			KepatuhanResume24JamPct: pct,
			Status:                  status,
		})
	}

	// Sort ascending by compliance percentage so lowest-performing SMF is easily visible.
	sort.Slice(bySMF, func(i, j int) bool {
		pi, pj := bySMF[i].KepatuhanResume24JamPct, bySMF[j].KepatuhanResume24JamPct
		if pi == nil && pj == nil {
			return bySMF[i].SMFCode < bySMF[j].SMFCode
		}
		if pi == nil {
			return false
		}
		if pj == nil {
			return true
		}
		if *pi != *pj {
			return *pi < *pj
		}
		return bySMF[i].SMFCode < bySMF[j].SMFCode
	})

	overallPct := SafeDivPct(totalOK, totalEligible)
	overallStatus := StatusNoData
	if overallPct != nil {
		if *overallPct >= targetMinPct {
			overallStatus = StatusOnTarget
		} else {
			overallStatus = StatusOffTarget
		}
	}

	return D12Result{
		TargetMinPct:            targetMinPct,
		Resume24hCount:          totalOK,
		EligibleCount:           totalEligible,
		KepatuhanResume24JamPct: overallPct,
		Status:                  overallStatus,
		BySMF:                   bySMF,
	}
}

// GenerateDocumentationNarrative builds the deterministic "Jawaban Singkat" for Tab Dokumentasi (D12).
func GenerateDocumentationNarrative(d12 D12Result) Narrative {
	severity := SeverityOK
	var bullets []string

	if d12.KepatuhanResume24JamPct != nil {
		if d12.Status == StatusOffTarget {
			severity = SeverityWarning
			if *d12.KepatuhanResume24JamPct < d12.TargetMinPct-10.0 {
				severity = SeverityCritical
			}
			bullets = append(bullets, fmt.Sprintf("Kepatuhan Resume Medis RI ≤ 24 jam sebesar %.2f%% masih di bawah target ≥ %.2f%% (%d dari %d berkas RI).",
				*d12.KepatuhanResume24JamPct, d12.TargetMinPct, d12.Resume24hCount, d12.EligibleCount))
		} else {
			bullets = append(bullets, fmt.Sprintf("Kepatuhan Resume Medis RI ≤ 24 jam mencapai %.2f%% (memenuhi target ≥ %.2f%%).",
				*d12.KepatuhanResume24JamPct, d12.TargetMinPct))
		}
	} else {
		bullets = append(bullets, "Belum ada berkas Rawat Inap pada periode ini untuk mengevaluasi kepatuhan Resume Medis ≤ 24 jam.")
	}

	if len(d12.BySMF) > 0 && d12.BySMF[0].KepatuhanResume24JamPct != nil {
		lowest := d12.BySMF[0]
		bullets = append(bullets, fmt.Sprintf("SMF dengan capaian terendah: %s sebesar %.2f%% (%d/%d berkas).",
			lowest.SMFCode, *lowest.KepatuhanResume24JamPct, lowest.Resume24hCount, lowest.EligibleCount))
	}

	headline := "Kepatuhan kelengkapan Resume Medis RI ≤ 24 jam memenuhi target."
	switch severity {
	case SeverityCritical:
		headline = "Perhatian: Kepatuhan Resume Medis RI ≤ 24 jam jauh di bawah target."
	case SeverityWarning:
		headline = "Perlu percepatan: Kepatuhan Resume Medis RI ≤ 24 jam belum mencapai target 90%."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}
