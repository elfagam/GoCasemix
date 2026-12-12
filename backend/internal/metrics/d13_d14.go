package metrics

import (
	"fmt"
	"sort"
	"time"
)

// D13FindingInput represents a single row from audit_findings for D13 computation.
type D13FindingInput struct {
	ID          int64
	KodeTemuan  string
	Tanggal     time.Time
	Sumber      string
	Kategori    string
	NilaiDampak int64
	Tenggat     time.Time
	Status      string // TERBUKA | PROSES | SELESAI | ESKALASI
}

// D13SumberBreakdown aggregates findings per audit source (INTERNAL, BPJS, SPI, RED_FLAG, etc.).
type D13SumberBreakdown struct {
	Sumber             string `json:"sumber"`
	Total              int64  `json:"total"`
	Terbuka            int64  `json:"terbuka"`
	NilaiDampakTerbuka int64  `json:"nilai_dampak_terbuka"`
}

// D13Result represents the exact JSON contract for D13 (Temuan Audit & Sinyal Potensi Fraud).
type D13Result struct {
	TotalTemuan             int64                `json:"total_temuan"`
	TerbukaCount            int64                `json:"terbuka_count"`
	SelesaiCount            int64                `json:"selesai_count"`
	LewatTenggatCount       int64                `json:"lewat_tenggat_count"`
	PeringatanDiniCount     int64                `json:"peringatan_dini_count"`
	TotalNilaiDampakTerbuka int64                `json:"total_nilai_dampak_terbuka"`
	BySumber                []D13SumberBreakdown `json:"by_sumber"`
}

// ComputeD13 computes audit findings & fraud signal metrics per metrics_d01_d14.md.
func ComputeD13(findings []D13FindingInput, earlyWarningDays int, asOf time.Time) D13Result {
	if earlyWarningDays <= 0 {
		earlyWarningDays = 14
	}
	asOfDate := truncateUTCDate(asOf)

	res := D13Result{
		BySumber: make([]D13SumberBreakdown, 0),
	}

	sumberMap := make(map[string]*D13SumberBreakdown)

	for _, f := range findings {
		res.TotalTemuan++
		sumber := f.Sumber
		if sumber == "" {
			sumber = "LAINNYA"
		}
		sb, ok := sumberMap[sumber]
		if !ok {
			sb = &D13SumberBreakdown{Sumber: sumber}
			sumberMap[sumber] = sb
		}
		sb.Total++

		if f.Status == "SELESAI" {
			res.SelesaiCount++
			continue
		}

		// Open statuses: TERBUKA, PROSES, ESKALASI
		res.TerbukaCount++
		res.TotalNilaiDampakTerbuka += f.NilaiDampak
		sb.Terbuka++
		sb.NilaiDampakTerbuka += f.NilaiDampak

		tenggatDate := truncateUTCDate(f.Tenggat)
		if asOfDate.After(tenggatDate) {
			res.LewatTenggatCount++
		} else {
			daysUntil := int(tenggatDate.Sub(asOfDate).Hours() / 24)
			if daysUntil >= 0 && daysUntil <= earlyWarningDays {
				res.PeringatanDiniCount++
			}
		}
	}

	for _, sb := range sumberMap {
		res.BySumber = append(res.BySumber, *sb)
	}
	sort.Slice(res.BySumber, func(i, j int) bool {
		if res.BySumber[i].NilaiDampakTerbuka != res.BySumber[j].NilaiDampakTerbuka {
			return res.BySumber[i].NilaiDampakTerbuka > res.BySumber[j].NilaiDampakTerbuka
		}
		if res.BySumber[i].Total != res.BySumber[j].Total {
			return res.BySumber[i].Total > res.BySumber[j].Total
		}
		return res.BySumber[i].Sumber < res.BySumber[j].Sumber
	})

	return res
}

// D14WorkloadInput represents a row from coder_workload for D14 computation.
type D14WorkloadInput struct {
	KodeKoder      string
	Jenjang        string
	HariKerja      int
	BerkasRI       int64
	BerkasRJ       int64
	PendingDijawab int64
	JamLembur      float64
}

// D14CoderResult represents productivity metrics for one coder.
type D14CoderResult struct {
	KodeKoder              string   `json:"kode_koder"`
	Jenjang                string   `json:"jenjang"`
	HariKerja              int64    `json:"hari_kerja"`
	BerkasRI               int64    `json:"berkas_ri"`
	BerkasRJ               int64    `json:"berkas_rj"`
	TotalBerkas            int64    `json:"total_berkas"`
	PendingDijawab         int64    `json:"pending_dijawab"`
	JamLembur              float64  `json:"jam_lembur"`
	RataBerkasRIPerHari    *float64 `json:"rata_berkas_ri_per_hari"`
	RataBerkasRJPerHari    *float64 `json:"rata_berkas_rj_per_hari"`
	RataTotalBerkasPerHari *float64 `json:"rata_total_berkas_per_hari"`
}

// D14Result represents the exact JSON contract for D14 (Produktivitas & Beban Kerja Koder).
type D14Result struct {
	TotalKoder           int64            `json:"total_koder"`
	TotalBerkasRI        int64            `json:"total_berkas_ri"`
	TotalBerkasRJ        int64            `json:"total_berkas_rj"`
	TotalBerkas          int64            `json:"total_berkas"`
	TotalPendingDijawab  int64            `json:"total_pending_dijawab"`
	TotalJamLembur       float64          `json:"total_jam_lembur"`
	RataBerkasPerHariTim *float64         `json:"rata_berkas_per_hari_tim"`
	ByKoder              []D14CoderResult `json:"by_koder"`
}

// ComputeD14 computes coder productivity and overtime metrics per metrics_d01_d14.md.
func ComputeD14(rows []D14WorkloadInput) D14Result {
	type acc struct {
		kodeKoder      string
		jenjang        string
		hariKerja      int64
		berkasRI       int64
		berkasRJ       int64
		pendingDijawab int64
		jamLembur      float64
	}

	byCoder := make(map[string]*acc)
	for _, r := range rows {
		a, ok := byCoder[r.KodeKoder]
		if !ok {
			a = &acc{kodeKoder: r.KodeKoder, jenjang: r.Jenjang}
			byCoder[r.KodeKoder] = a
		}
		if r.Jenjang != "" {
			a.jenjang = r.Jenjang
		}
		a.hariKerja += int64(r.HariKerja)
		a.berkasRI += r.BerkasRI
		a.berkasRJ += r.BerkasRJ
		a.pendingDijawab += r.PendingDijawab
		a.jamLembur += r.JamLembur
	}

	res := D14Result{
		ByKoder: make([]D14CoderResult, 0, len(byCoder)),
	}

	var totalHariKerja int64
	var rawTotalLembur float64

	for _, a := range byCoder {
		totalBerkas := a.berkasRI + a.berkasRJ
		lembur := RoundHalfUp2(a.jamLembur)

		res.TotalBerkasRI += a.berkasRI
		res.TotalBerkasRJ += a.berkasRJ
		res.TotalBerkas += totalBerkas
		res.TotalPendingDijawab += a.pendingDijawab
		totalHariKerja += a.hariKerja
		rawTotalLembur += a.jamLembur

		res.ByKoder = append(res.ByKoder, D14CoderResult{
			KodeKoder:              a.kodeKoder,
			Jenjang:                a.jenjang,
			HariKerja:              a.hariKerja,
			BerkasRI:               a.berkasRI,
			BerkasRJ:               a.berkasRJ,
			TotalBerkas:            totalBerkas,
			PendingDijawab:         a.pendingDijawab,
			JamLembur:              lembur,
			RataBerkasRIPerHari:    SafeDivAvg(a.berkasRI, a.hariKerja),
			RataBerkasRJPerHari:    SafeDivAvg(a.berkasRJ, a.hariKerja),
			RataTotalBerkasPerHari: SafeDivAvg(totalBerkas, a.hariKerja),
		})
	}

	sort.Slice(res.ByKoder, func(i, j int) bool {
		if res.ByKoder[i].TotalBerkas != res.ByKoder[j].TotalBerkas {
			return res.ByKoder[i].TotalBerkas > res.ByKoder[j].TotalBerkas
		}
		return res.ByKoder[i].KodeKoder < res.ByKoder[j].KodeKoder
	})

	res.TotalKoder = int64(len(res.ByKoder))
	res.TotalJamLembur = RoundHalfUp2(rawTotalLembur)
	res.RataBerkasPerHariTim = SafeDivAvg(res.TotalBerkas, totalHariKerja)
	return res
}

// GenerateAuditHRNarrative builds the deterministic "Jawaban Singkat" block for Tab Audit & SDM (D13 & D14).
func GenerateAuditHRNarrative(d13 D13Result, d14 D14Result) Narrative {
	bullets := make([]string, 0, 4)

	bullets = append(bullets, fmt.Sprintf("Temuan audit terbuka: %d kasus (lewat tenggat: %d, peringatan dini ≤ 14 hari: %d) dengan total nilai dampak terbuka %s.",
		d13.TerbukaCount, d13.LewatTenggatCount, d13.PeringatanDiniCount, FormatIDR(d13.TotalNilaiDampakTerbuka)))

	if len(d14.ByKoder) > 0 {
		topLoad := d14.ByKoder[0]
		topOvertime := d14.ByKoder[0]
		for _, k := range d14.ByKoder[1:] {
			if k.RataTotalBerkasPerHari != nil && (topLoad.RataTotalBerkasPerHari == nil || *k.RataTotalBerkasPerHari > *topLoad.RataTotalBerkasPerHari) {
				topLoad = k
			}
			if k.JamLembur > topOvertime.JamLembur {
				topOvertime = k
			}
		}
		topLoadRate := "—"
		if topLoad.RataTotalBerkasPerHari != nil {
			topLoadRate = fmt.Sprintf("%.2f berkas/hari", *topLoad.RataTotalBerkasPerHari)
		}
		timRate := "—"
		if d14.RataBerkasPerHariTim != nil {
			timRate = fmt.Sprintf("%.2f berkas/hari", *d14.RataBerkasPerHariTim)
		}
		bullets = append(bullets, fmt.Sprintf("Produktivitas tim: %d koder memproses %d berkas (rata-rata %s) dengan total lembur %.2f jam.",
			d14.TotalKoder, d14.TotalBerkas, timRate, d14.TotalJamLembur))
		bullets = append(bullets, fmt.Sprintf("Beban tertinggi pada %s (%s) dan jam lembur tertinggi pada %s (%.2f jam).",
			topLoad.KodeKoder, topLoadRate, topOvertime.KodeKoder, topOvertime.JamLembur))
	} else {
		bullets = append(bullets, "Belum ada catatan beban kerja koder (D14) pada periode terpilih.")
	}

	if d13.LewatTenggatCount > 0 {
		return Narrative{
			Headline: fmt.Sprintf("Perhatian Audit: %d temuan terbuka telah melewati tenggat dengan potensi dampak %s.",
				d13.LewatTenggatCount, FormatIDR(d13.TotalNilaiDampakTerbuka)),
			Bullets:  bullets,
			Severity: SeverityCritical,
		}
	}
	if d13.PeringatanDiniCount > 0 || d13.TerbukaCount > 0 {
		return Narrative{
			Headline: fmt.Sprintf("Terdapat %d temuan audit terbuka (%d mendekati tenggat) senilai %s.",
				d13.TerbukaCount, d13.PeringatanDiniCount, FormatIDR(d13.TotalNilaiDampakTerbuka)),
			Bullets:  bullets,
			Severity: SeverityWarning,
		}
	}
	return Narrative{
		Headline: "Seluruh temuan audit telah selesai dan beban kerja koder termonitor dengan baik.",
		Bullets:  bullets,
		Severity: SeverityOK,
	}
}
