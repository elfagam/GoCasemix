package metrics

import (
	"fmt"
	"sort"
	"time"

	"github.com/rsas/gocasemix/backend/internal/calendar"
)

const (
	BucketHijau       = "HIJAU"
	BucketKuning      = "KUNING"
	BucketOranye      = "ORANYE"
	BucketMerah       = "MERAH"
	BucketKedaluwarsa = "KEDALUWARSA"
)

// D03PendingItem represents a single claim_pendings record for dynamic overdue evaluation.
// All rupiah amounts are strictly int64.
type D03PendingItem struct {
	Kategori             string
	Penyebab             string
	UnitAsal             string
	SMFCode              string
	NilaiKlaim           int64
	NominalMissing       bool
	TglUmpanBalik        time.Time
	TenggatInternal      time.Time
	TglSelesai           *time.Time
	JenisPending         string
	SumberPenyebab       string
	TitikPencegahan      string
	LamaPenyelesaianHari *int
}

// D03DisputeItem represents a single claim_disputes record for dynamic >60d evaluation.
type D03DisputeItem struct {
	SMFCode       string
	TglAjukan     time.Time
	Status        string
	JumlahKasus   int64
	NilaiDiajukan int64
}

// D03CategoryMetric aggregates pending counts, nominal, and dynamic overdue count by category.
type D03CategoryMetric struct {
	Kategori     string `json:"kategori"`
	Count        int64  `json:"count"`
	Nominal      int64  `json:"nominal"`
	OverdueCount int64  `json:"overdue_count"`
}

// D03CauseMetric holds Pareto cause ranking sorted descending by nominal.
type D03CauseMetric struct {
	Penyebab               string   `json:"penyebab"`
	Count                  int64    `json:"count"`
	Nominal                int64    `json:"nominal"`
	KontribusiKumulatifPct *float64 `json:"kontribusi_kumulatif_pct"`
}

// D03TitikPencegahanMetric aggregates pending counts and nominal by upstream prevention point (Modul B).
type D03TitikPencegahanMetric struct {
	TitikPencegahan string `json:"titik_pencegahan"`
	Count           int64  `json:"count"`
	Nominal         int64  `json:"nominal"`
}

// D03SumberPenyebabMetric aggregates pending counts and nominal by root-cause source (INTERNAL vs EKSTERNAL).
type D03SumberPenyebabMetric struct {
	SumberPenyebab string `json:"sumber_penyebab"`
	Count          int64  `json:"count"`
	Nominal        int64  `json:"nominal"`
}

// D03JenisPendingMetric aggregates pending counts and nominal by Bonus 2 pending type.
type D03JenisPendingMetric struct {
	JenisPending string `json:"jenis_pending"`
	Count        int64  `json:"count"`
	Nominal      int64  `json:"nominal"`
}

// D03Result is the complete D03 Pending & Dispute response payload.
type D03Result struct {
	AsOfDate                string                     `json:"as_of_date"`
	TotalPendingCount       int64                      `json:"total_pending_count"`
	TotalPendingNominal     int64                      `json:"total_pending_nominal"`
	PendingWithoutNominal   int64                      `json:"pending_without_nominal_count"`
	OverduePendingCount     int64                      `json:"overdue_pending_count"`
	OpenPendingCount        int64                      `json:"open_pending_count"`
	ByCategory              []D03CategoryMetric        `json:"by_category"`
	TopCauses               []D03CauseMetric           `json:"top_causes"`
	ByTitikPencegahan       []D03TitikPencegahanMetric `json:"by_titik_pencegahan"`
	BySumberPenyebab        []D03SumberPenyebabMetric  `json:"by_sumber_penyebab"`
	ByJenisPending          []D03JenisPendingMetric    `json:"by_jenis_pending"`
	AvgLamaPenyelesaianHari *float64                   `json:"avg_lama_penyelesaian_hari"`
	TotalDisputeCount       int64                      `json:"total_dispute_count"`
	OpenDisputeOver60dCnt   int64                      `json:"open_dispute_over_60d_count"`
}

func dateOnlyUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func calendarDaysDiff(start, end time.Time) int {
	s := dateOnlyUTC(start)
	e := dateOnlyUTC(end)
	return int(e.Sub(s).Hours() / 24)
}

// IsPendingOverdue evaluates dynamically whether an open pending item has passed tenggat_internal as of asOfDate.
func IsPendingOverdue(tenggatInternal time.Time, tglSelesai *time.Time, asOfDate time.Time) bool {
	if tglSelesai != nil {
		return false
	}
	return dateOnlyUTC(asOfDate.In(calendar.WITA)).After(dateOnlyUTC(tenggatInternal))
}

// ComputeD03 calculates D03 Pending Pareto, dynamic overdue counts, Modul B prevention aggregates, and Dispute aging per metrics_d01_d14.md.
func ComputeD03(pendings []D03PendingItem, disputes []D03DisputeItem, asOfDate time.Time) D03Result {
	asOfDate = asOfDate.In(calendar.WITA)
	res := D03Result{AsOfDate: calendar.DateKey(asOfDate)}
	catMap := make(map[string]*D03CategoryMetric)
	causeMap := make(map[string]*D03CauseMetric)
	titikMap := make(map[string]*D03TitikPencegahanMetric)
	sumberMap := make(map[string]*D03SumberPenyebabMetric)
	jenisMap := make(map[string]*D03JenisPendingMetric)

	var totalResolutionDays int64
	var resolvedCount int64

	for _, p := range pendings {
		res.TotalPendingCount++
		isOpen := p.TglSelesai == nil
		isOverdue := IsPendingOverdue(p.TenggatInternal, p.TglSelesai, asOfDate)
		if isOpen {
			res.OpenPendingCount++
		}
		if isOverdue {
			res.OverduePendingCount++
		}

		// Accumulate Modul B resolution time (calendar days) when completed.
		if p.LamaPenyelesaianHari != nil {
			if *p.LamaPenyelesaianHari >= 0 {
				totalResolutionDays += int64(*p.LamaPenyelesaianHari)
				resolvedCount++
			}
		} else if p.TglSelesai != nil && !p.TglUmpanBalik.IsZero() {
			if d := calendarDaysDiff(p.TglUmpanBalik, *p.TglSelesai); d >= 0 {
				totalResolutionDays += int64(d)
				resolvedCount++
			}
		}

		// Accumulate Modul B prevention & root-cause dimensions (count always, nominal when available).
		nominal := int64(0)
		if !p.NominalMissing {
			nominal = p.NilaiKlaim
		}
		if p.TitikPencegahan != "" {
			tp, ok := titikMap[p.TitikPencegahan]
			if !ok {
				tp = &D03TitikPencegahanMetric{TitikPencegahan: p.TitikPencegahan}
				titikMap[p.TitikPencegahan] = tp
			}
			tp.Count++
			tp.Nominal += nominal
		}
		if p.SumberPenyebab != "" {
			sp, ok := sumberMap[p.SumberPenyebab]
			if !ok {
				sp = &D03SumberPenyebabMetric{SumberPenyebab: p.SumberPenyebab}
				sumberMap[p.SumberPenyebab] = sp
			}
			sp.Count++
			sp.Nominal += nominal
		}
		if p.JenisPending != "" {
			jp, ok := jenisMap[p.JenisPending]
			if !ok {
				jp = &D03JenisPendingMetric{JenisPending: p.JenisPending}
				jenisMap[p.JenisPending] = jp
			}
			jp.Count++
			jp.Nominal += nominal
		}

		cat, ok := catMap[p.Kategori]
		if !ok {
			cat = &D03CategoryMetric{Kategori: p.Kategori}
			catMap[p.Kategori] = cat
		}
		cat.Count++
		if isOverdue {
			cat.OverdueCount++
		}
		if p.NominalMissing {
			res.PendingWithoutNominal++
			continue
		}
		res.TotalPendingNominal += p.NilaiKlaim
		cat.Nominal += p.NilaiKlaim

		cause, ok := causeMap[p.Penyebab]
		if !ok {
			cause = &D03CauseMetric{Penyebab: p.Penyebab}
			causeMap[p.Penyebab] = cause
		}
		cause.Count++
		cause.Nominal += p.NilaiKlaim
	}

	res.ByCategory = make([]D03CategoryMetric, 0, len(catMap))
	for _, c := range catMap {
		res.ByCategory = append(res.ByCategory, *c)
	}
	sort.Slice(res.ByCategory, func(i, j int) bool {
		if res.ByCategory[i].Nominal != res.ByCategory[j].Nominal {
			return res.ByCategory[i].Nominal > res.ByCategory[j].Nominal
		}
		return res.ByCategory[i].Kategori < res.ByCategory[j].Kategori
	})

	res.TopCauses = make([]D03CauseMetric, 0, len(causeMap))
	for _, c := range causeMap {
		res.TopCauses = append(res.TopCauses, *c)
	}
	sort.Slice(res.TopCauses, func(i, j int) bool {
		if res.TopCauses[i].Nominal != res.TopCauses[j].Nominal {
			return res.TopCauses[i].Nominal > res.TopCauses[j].Nominal
		}
		return res.TopCauses[i].Penyebab < res.TopCauses[j].Penyebab
	})

	var runningNominal int64
	for i := range res.TopCauses {
		runningNominal += res.TopCauses[i].Nominal
		res.TopCauses[i].KontribusiKumulatifPct = SafeDivPct(runningNominal, res.TotalPendingNominal)
	}

	res.ByTitikPencegahan = make([]D03TitikPencegahanMetric, 0, len(titikMap))
	for _, tp := range titikMap {
		res.ByTitikPencegahan = append(res.ByTitikPencegahan, *tp)
	}
	sort.Slice(res.ByTitikPencegahan, func(i, j int) bool {
		if res.ByTitikPencegahan[i].Count != res.ByTitikPencegahan[j].Count {
			return res.ByTitikPencegahan[i].Count > res.ByTitikPencegahan[j].Count
		}
		if res.ByTitikPencegahan[i].Nominal != res.ByTitikPencegahan[j].Nominal {
			return res.ByTitikPencegahan[i].Nominal > res.ByTitikPencegahan[j].Nominal
		}
		return res.ByTitikPencegahan[i].TitikPencegahan < res.ByTitikPencegahan[j].TitikPencegahan
	})

	res.BySumberPenyebab = make([]D03SumberPenyebabMetric, 0, len(sumberMap))
	for _, sp := range sumberMap {
		res.BySumberPenyebab = append(res.BySumberPenyebab, *sp)
	}
	sort.Slice(res.BySumberPenyebab, func(i, j int) bool {
		if res.BySumberPenyebab[i].Count != res.BySumberPenyebab[j].Count {
			return res.BySumberPenyebab[i].Count > res.BySumberPenyebab[j].Count
		}
		if res.BySumberPenyebab[i].Nominal != res.BySumberPenyebab[j].Nominal {
			return res.BySumberPenyebab[i].Nominal > res.BySumberPenyebab[j].Nominal
		}
		return res.BySumberPenyebab[i].SumberPenyebab < res.BySumberPenyebab[j].SumberPenyebab
	})

	res.ByJenisPending = make([]D03JenisPendingMetric, 0, len(jenisMap))
	for _, jp := range jenisMap {
		res.ByJenisPending = append(res.ByJenisPending, *jp)
	}
	sort.Slice(res.ByJenisPending, func(i, j int) bool {
		if res.ByJenisPending[i].Count != res.ByJenisPending[j].Count {
			return res.ByJenisPending[i].Count > res.ByJenisPending[j].Count
		}
		if res.ByJenisPending[i].Nominal != res.ByJenisPending[j].Nominal {
			return res.ByJenisPending[i].Nominal > res.ByJenisPending[j].Nominal
		}
		return res.ByJenisPending[i].JenisPending < res.ByJenisPending[j].JenisPending
	})

	res.AvgLamaPenyelesaianHari = SafeDivAvg(totalResolutionDays, resolvedCount)

	for _, d := range disputes {
		res.TotalDisputeCount++
		if d.Status == "PROSES" && calendarDaysDiff(d.TglAjukan, asOfDate) > 60 {
			res.OpenDisputeOver60dCnt++
		}
	}

	return res
}

// D04AgingThresholds holds configurable calendar-day upper bounds from system_settings.
type D04AgingThresholds struct {
	GreenMaxDays  int // default 30
	YellowMaxDays int // default 60
	OrangeMaxDays int // default 120
	RedMaxDays    int // default 180
}

// DefaultD04Thresholds returns the locked RSAS D04 aging bucket bounds.
func DefaultD04Thresholds() D04AgingThresholds {
	return D04AgingThresholds{
		GreenMaxDays:  30,
		YellowMaxDays: 60,
		OrangeMaxDays: 120,
		RedMaxDays:    180,
	}
}

// D04RawClaim represents an unsent claim (tgl_kirim_klaim IS NULL) aggregated by (smf_code, tgl_pulang).
type D04RawClaim struct {
	SMFCode     string
	TglPulang   time.Time
	Count       int64
	TarifINACBG int64 // whole IDR
}

// D04BucketMetric represents one of the 5 color-coded aging buckets.
type D04BucketMetric struct {
	Bucket  string `json:"bucket"`
	Label   string `json:"label"`
	MinDays int    `json:"min_days"`
	MaxDays *int   `json:"max_days"`
	Count   int64  `json:"count"`
	Nominal int64  `json:"nominal"`
}

// D04SMFMetric aggregates unsent claim aging by SMF.
type D04SMFMetric struct {
	SMFCode      string `json:"smf_code"`
	Count        int64  `json:"count"`
	Nominal      int64  `json:"nominal"`
	Over60dCount int64  `json:"over_60d_count"`
}

// D04Result is the complete D04 Claim Aging response payload.
type D04Result struct {
	AsOfDate             string            `json:"as_of_date"`
	FutureDischargeCount int64             `json:"future_discharge_count"`
	RiskAfterDays        int               `json:"risk_after_days"`
	TotalUnsentCount     int64             `json:"total_unsent_count"`
	TotalUnsentNominal   int64             `json:"total_unsent_nominal"`
	Over60dCount         int64             `json:"over_60d_count"`
	Over60dNominal       int64             `json:"over_60d_nominal"`
	Buckets              []D04BucketMetric `json:"buckets"`
	BySMF                []D04SMFMetric    `json:"by_smf"`
}

// ClassifyD04Bucket classifies calendar-day age into one of the 5 RSAS buckets.
func ClassifyD04Bucket(umurHari int, th D04AgingThresholds) string {
	if umurHari < 0 {
		umurHari = 0
	}
	switch {
	case umurHari <= th.GreenMaxDays:
		return BucketHijau
	case umurHari <= th.YellowMaxDays:
		return BucketKuning
	case umurHari <= th.OrangeMaxDays:
		return BucketOranye
	case umurHari <= th.RedMaxDays:
		return BucketMerah
	default:
		return BucketKedaluwarsa
	}
}

func intPtr(v int) *int {
	return &v
}

// ComputeD04 computes D04 unsent claim aging dynamically against asOfDate using calendar days.
func ComputeD04(claims []D04RawClaim, asOfDate time.Time, th D04AgingThresholds) D04Result {
	if th.GreenMaxDays <= 0 {
		th = DefaultD04Thresholds()
	}

	buckets := []D04BucketMetric{
		{
			Bucket:  BucketHijau,
			Label:   fmt.Sprintf("Hijau (0–%d hari)", th.GreenMaxDays),
			MinDays: 0,
			MaxDays: intPtr(th.GreenMaxDays),
		},
		{
			Bucket:  BucketKuning,
			Label:   fmt.Sprintf("Kuning (%d–%d hari)", th.GreenMaxDays+1, th.YellowMaxDays),
			MinDays: th.GreenMaxDays + 1,
			MaxDays: intPtr(th.YellowMaxDays),
		},
		{
			Bucket:  BucketOranye,
			Label:   fmt.Sprintf("Oranye (%d–%d hari)", th.YellowMaxDays+1, th.OrangeMaxDays),
			MinDays: th.YellowMaxDays + 1,
			MaxDays: intPtr(th.OrangeMaxDays),
		},
		{
			Bucket:  BucketMerah,
			Label:   fmt.Sprintf("Merah (%d–%d hari)", th.OrangeMaxDays+1, th.RedMaxDays),
			MinDays: th.OrangeMaxDays + 1,
			MaxDays: intPtr(th.RedMaxDays),
		},
		{
			Bucket:  BucketKedaluwarsa,
			Label:   fmt.Sprintf("Kedaluwarsa (>%d hari)", th.RedMaxDays),
			MinDays: th.RedMaxDays + 1,
			MaxDays: nil,
		},
	}

	bucketIdx := map[string]int{
		BucketHijau:       0,
		BucketKuning:      1,
		BucketOranye:      2,
		BucketMerah:       3,
		BucketKedaluwarsa: 4,
	}

	asOfDate = asOfDate.In(calendar.WITA)
	res := D04Result{AsOfDate: calendar.DateKey(asOfDate), RiskAfterDays: th.YellowMaxDays}
	smfMap := make(map[string]*D04SMFMetric)

	for _, c := range claims {
		cnt := c.Count
		if cnt <= 0 {
			cnt = 1
		}
		umur := calendarDaysDiff(c.TglPulang, asOfDate)
		if umur < 0 {
			res.FutureDischargeCount += cnt
			continue
		}
		bKey := ClassifyD04Bucket(umur, th)
		idx := bucketIdx[bKey]

		buckets[idx].Count += cnt
		buckets[idx].Nominal += c.TarifINACBG

		res.TotalUnsentCount += cnt
		res.TotalUnsentNominal += c.TarifINACBG

		isOver60 := umur > th.YellowMaxDays
		if isOver60 {
			res.Over60dCount += cnt
			res.Over60dNominal += c.TarifINACBG
		}

		smf, ok := smfMap[c.SMFCode]
		if !ok {
			smf = &D04SMFMetric{SMFCode: c.SMFCode}
			smfMap[c.SMFCode] = smf
		}
		smf.Count += cnt
		smf.Nominal += c.TarifINACBG
		if isOver60 {
			smf.Over60dCount += cnt
		}
	}

	res.Buckets = buckets
	res.BySMF = make([]D04SMFMetric, 0, len(smfMap))
	for _, s := range smfMap {
		res.BySMF = append(res.BySMF, *s)
	}
	sort.Slice(res.BySMF, func(i, j int) bool {
		if res.BySMF[i].Over60dCount != res.BySMF[j].Over60dCount {
			return res.BySMF[i].Over60dCount > res.BySMF[j].Over60dCount
		}
		if res.BySMF[i].Nominal != res.BySMF[j].Nominal {
			return res.BySMF[i].Nominal > res.BySMF[j].Nominal
		}
		return res.BySMF[i].SMFCode < res.BySMF[j].SMFCode
	})

	return res
}

// GeneratePendingAgingNarrative builds the deterministic "Jawaban Singkat" for Tab Pending & Umur (D03, D04).
func GeneratePendingAgingNarrative(d03 D03Result, d04 D04Result) Narrative {
	severity := SeverityOK
	var bullets []string

	if len(d03.TopCauses) > 0 {
		top := d03.TopCauses[0]
		bullets = append(bullets, fmt.Sprintf("Penyebab pending terbesar #1: %s dengan %d kasus senilai %s.",
			top.Penyebab, top.Count, FormatIDR(top.Nominal)))
	} else if d03.TotalPendingCount == 0 {
		bullets = append(bullets, "Tidak terdapat catatan klaim pending pada periode ini.")
	}
	if d03.PendingWithoutNominal > 0 {
		bullets = append(bullets, fmt.Sprintf("Nominal pengajuan belum tersedia untuk %d klaim pending.", d03.PendingWithoutNominal))
	}

	if d03.OverduePendingCount > 0 {
		severity = SeverityCritical
		bullets = append(bullets, fmt.Sprintf("Terdapat %d klaim pending terbuka yang melewati tenggat internal (dari %d pending terbuka).",
			d03.OverduePendingCount, d03.OpenPendingCount))
	} else if d03.OpenPendingCount > 0 {
		bullets = append(bullets, fmt.Sprintf("Seluruh %d klaim pending terbuka masih berada dalam batas tenggat internal.", d03.OpenPendingCount))
	}

	if d04.Over60dCount > 0 {
		severity = SeverityCritical
		bullets = append(bullets, fmt.Sprintf("Ada %d SEP belum kirim dengan umur > %d hari kalender sejak pulang. Total tarif INA-CBG %s.",
			d04.Over60dCount, d04.RiskAfterDays, FormatIDR(d04.Over60dNominal)))
	} else {
		bullets = append(bullets, fmt.Sprintf("Tercatat %d SEP belum kirim dengan total tarif INA-CBG %s.",
			d04.TotalUnsentCount, FormatIDR(d04.TotalUnsentNominal)))
	}

	if d03.OpenDisputeOver60dCnt > 0 {
		if severity == SeverityOK {
			severity = SeverityWarning
		}
		bullets = append(bullets, fmt.Sprintf("Terdapat %d klaim dispute masih berstatus PROSES > 60 hari kalender.", d03.OpenDisputeOver60dCnt))
	}

	headline := "Ringkasan pending dan umur klaim belum kirim."
	switch severity {
	case SeverityCritical:
		headline = "Ada pending lewat tenggat atau klaim belum kirim yang melewati ambang umur."
	case SeverityWarning:
		headline = "Perlu pemantauan: Terdapat klaim dispute terbuka melewati 60 hari kalender."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}
