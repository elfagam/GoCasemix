package metrics

import (
	"fmt"
	"sort"
	"time"
)

const (
	DueStatusLunas           = "LUNAS"
	DueStatusLewatJatuhTempo = "LEWAT_JATUH_TEMPO"
	DueStatusBelumJatuhTempo = "BELUM_JATUH_TEMPO"
	DueStatusMenungguBA      = "MENUNGGU_BA"
)

// D10PeriodInput represents one monthly reconciliation header for D10 computation.
type D10PeriodInput struct {
	ID                int64
	Tahun             int
	Bulan             int
	Status            string
	TglKirim          *time.Time
	TglBA             *time.Time
	TglJatuhTempo     *time.Time
	TglBayar          *time.Time
	TotalDiajukan     int64
	TotalDisetujuiBA  int64
	TotalDibayar      int64
	PenjelasanSelisih string
}

// D10PeriodResult is the exact JSON contract for each reconciliation period in D10.
type D10PeriodResult struct {
	ID                int64   `json:"id"`
	Tahun             int     `json:"tahun"`
	Bulan             int     `json:"bulan"`
	Status            string  `json:"status"`
	TglKirim          *string `json:"tgl_kirim,omitempty"`
	TglBA             *string `json:"tgl_ba,omitempty"`
	TglJatuhTempo     *string `json:"tgl_jatuh_tempo,omitempty"`
	TglBayar          *string `json:"tgl_bayar,omitempty"`
	TotalDiajukan     int64   `json:"total_diajukan"`
	TotalDisetujuiBA  int64   `json:"total_disetujui_ba"`
	TotalDibayar      int64   `json:"total_dibayar"`
	SelisihBA         int64   `json:"selisih_ba"`
	Piutang           int64   `json:"piutang"`
	StatusJatuhTempo  string  `json:"status_jatuh_tempo"`
	HariTerlambat     int     `json:"hari_terlambat"`
	IsOverdue         bool    `json:"is_overdue"`
	PenjelasanSelisih string  `json:"penjelasan_selisih,omitempty"`
}

// D10Result aggregates reconciliation & receivables (Piutang Klaim) per metrics_d01_d14.md.
type D10Result struct {
	TotalDiajukan          int64             `json:"total_diajukan"`
	TotalDisetujuiBA       int64             `json:"total_disetujui_ba"`
	TotalDibayar           int64             `json:"total_dibayar"`
	TotalSelisihBA         int64             `json:"total_selisih_ba"`
	TotalPiutang           int64             `json:"total_piutang"`
	OverduePiutangCount    int64             `json:"overdue_piutang_count"`
	OverduePiutangNominal  int64             `json:"overdue_piutang_nominal"`
	RasioRealisasiBayarPct *float64          `json:"rasio_realisasi_bayar_pct"`
	Periods                []D10PeriodResult `json:"periods"`
}

func truncateUTCDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func formatDatePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := truncateUTCDate(*t).Format("2006-01-02")
	return &s
}

// ComputeD10 computes D10 Reconciliation & Receivables metrics using int64 rupiah arithmetic.
func ComputeD10(periods []D10PeriodInput, paymentDueDays int, asOf time.Time) D10Result {
	if paymentDueDays <= 0 {
		paymentDueDays = 15
	}
	asOfDate := truncateUTCDate(asOf)

	sorted := make([]D10PeriodInput, len(periods))
	copy(sorted, periods)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Tahun != sorted[j].Tahun {
			return sorted[i].Tahun < sorted[j].Tahun
		}
		return sorted[i].Bulan < sorted[j].Bulan
	})

	res := D10Result{
		Periods: make([]D10PeriodResult, 0, len(sorted)),
	}

	for _, p := range sorted {
		selisihBA := p.TotalDiajukan - p.TotalDisetujuiBA
		piutang := p.TotalDisetujuiBA - p.TotalDibayar

		var dueDate *time.Time
		if p.TglJatuhTempo != nil {
			d := truncateUTCDate(*p.TglJatuhTempo)
			dueDate = &d
		} else if p.TglBA != nil {
			d := truncateUTCDate(*p.TglBA).AddDate(0, 0, paymentDueDays)
			dueDate = &d
		}

		statusDue := DueStatusMenungguBA
		hariTerlambat := 0
		isOverdue := false

		if p.TglBA == nil && dueDate == nil {
			statusDue = DueStatusMenungguBA
		} else if piutang <= 0 && p.TotalDisetujuiBA > 0 {
			statusDue = DueStatusLunas
		} else if piutang > 0 && dueDate != nil && asOfDate.After(*dueDate) {
			statusDue = DueStatusLewatJatuhTempo
			isOverdue = true
			hariTerlambat = int(asOfDate.Sub(*dueDate).Hours() / 24)
			if hariTerlambat < 0 {
				hariTerlambat = 0
			}
		} else if dueDate != nil {
			statusDue = DueStatusBelumJatuhTempo
		}

		res.TotalDiajukan += p.TotalDiajukan
		res.TotalDisetujuiBA += p.TotalDisetujuiBA
		res.TotalDibayar += p.TotalDibayar
		res.TotalSelisihBA += selisihBA
		res.TotalPiutang += piutang

		if isOverdue {
			res.OverduePiutangCount++
			res.OverduePiutangNominal += piutang
		}

		res.Periods = append(res.Periods, D10PeriodResult{
			ID:                p.ID,
			Tahun:             p.Tahun,
			Bulan:             p.Bulan,
			Status:            p.Status,
			TglKirim:          formatDatePtr(p.TglKirim),
			TglBA:             formatDatePtr(p.TglBA),
			TglJatuhTempo:     formatDatePtr(dueDate),
			TglBayar:          formatDatePtr(p.TglBayar),
			TotalDiajukan:     p.TotalDiajukan,
			TotalDisetujuiBA:  p.TotalDisetujuiBA,
			TotalDibayar:      p.TotalDibayar,
			SelisihBA:         selisihBA,
			Piutang:           piutang,
			StatusJatuhTempo:  statusDue,
			HariTerlambat:     hariTerlambat,
			IsOverdue:         isOverdue,
			PenjelasanSelisih: p.PenjelasanSelisih,
		})
	}

	res.RasioRealisasiBayarPct = SafeDivPct(res.TotalDibayar, res.TotalDisetujuiBA)
	return res
}

// GenerateReconciliationNarrative builds the deterministic "Jawaban Singkat" block for Tab Rekonsiliasi & Piutang (D10).
func GenerateReconciliationNarrative(d10 D10Result) Narrative {
	if len(d10.Periods) == 0 {
		return Narrative{
			Headline: "Belum ada periode rekonsiliasi klaim yang tercatat pada filter aktif.",
			Bullets: []string{
				"Unit Casemix dapat membuat draft rekonsiliasi bulanan untuk memulai pelacakan BA dan piutang.",
			},
			Severity: SeverityOK,
		}
	}

	realisasiStr := "—"
	if d10.RasioRealisasiBayarPct != nil {
		realisasiStr = fmt.Sprintf("%.2f%%", *d10.RasioRealisasiBayarPct)
	}

	bullets := []string{
		fmt.Sprintf("Total diajukan %s, disetujui BA %s (selisih BA %s), dan telah dibayar %s (realisasi %s).",
			FormatIDR(d10.TotalDiajukan), FormatIDR(d10.TotalDisetujuiBA), FormatIDR(d10.TotalSelisihBA), FormatIDR(d10.TotalDibayar), realisasiStr),
		fmt.Sprintf("Total piutang berjalan sebesar %s dari %d periode rekonsiliasi.",
			FormatIDR(d10.TotalPiutang), len(d10.Periods)),
	}

	if d10.OverduePiutangCount > 0 {
		bullets = append(bullets, fmt.Sprintf("Terdapat %d periode piutang melewati jatuh tempo senilai %s — segera koordinasi penagihan dengan BPJS Kesehatan.",
			d10.OverduePiutangCount, FormatIDR(d10.OverduePiutangNominal)))
		return Narrative{
			Headline: fmt.Sprintf("Piutang Lewat Jatuh Tempo: %d periode (%s) memerlukan tindak lanjut segera.",
				d10.OverduePiutangCount, FormatIDR(d10.OverduePiutangNominal)),
			Bullets:  bullets,
			Severity: SeverityCritical,
		}
	}

	if d10.TotalPiutang > 0 || d10.TotalSelisihBA != 0 {
		return Narrative{
			Headline: fmt.Sprintf("Rekonsiliasi berjalan terkendali dengan piutang aktif %s dan realisasi bayar %s.",
				FormatIDR(d10.TotalPiutang), realisasiStr),
			Bullets:  bullets,
			Severity: SeverityWarning,
		}
	}

	return Narrative{
		Headline: fmt.Sprintf("Seluruh periode rekonsiliasi telah lunas dengan realisasi pembayaran %s.", realisasiStr),
		Bullets:  bullets,
		Severity: SeverityOK,
	}
}
