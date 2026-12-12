package metrics

import (
	"sort"
	"strings"
)

// RIChecklistItemSpec describes a canonical item in Bagian A or Bagian B of Bonus 4.
type RIChecklistItemSpec struct {
	Key     string `json:"key"`
	Section string `json:"section"` // A | B1 | B2 | B3
	Label   string `json:"label"`
}

// Canonical Bagian A (9 standard RI items) and Bagian B (conditional B1/B2/B3 items).
var (
	RIChecklistBagianASpecs = []RIChecklistItemSpec{
		{Key: "resume_medis_ttd", Section: "A", Label: "Resume Medis lengkap & bertanda tangan DPJP"},
		{Key: "diagnosis_jelas", Section: "A", Label: "Diagnosis Utama & Sekunder tertulis jelas"},
		{Key: "hasil_lab", Section: "A", Label: "Hasil Laboratorium terlampir"},
		{Key: "hasil_radiologi", Section: "A", Label: "Hasil Radiologi / Penunjang terlampir"},
		{Key: "cppt_lengkap", Section: "A", Label: "CPPT (Catatan Perkembangan Pasien Terintegrasi) lengkap"},
		{Key: "daftar_obat", Section: "A", Label: "Daftar Obat / Terapi lengkap"},
		{Key: "lembar_sep", Section: "A", Label: "Lembar SEP & Eligibilitas lengkap"},
		{Key: "informed_consent", Section: "A", Label: "Informed Consent tindakan / perawatan"},
		{Key: "surat_rujukan_spri", Section: "A", Label: "Surat Rujukan / SPRI terlampir"},
	}

	RIChecklistBagianBSpecs = []RIChecklistItemSpec{
		{Key: "laporan_operasi", Section: "B1", Label: "Laporan Operasi lengkap (Bedah)"},
		{Key: "laporan_anestesi", Section: "B1", Label: "Laporan Anestesi (Bedah)"},
		{Key: "hasil_pa", Section: "B1", Label: "Hasil Patologi Anatomi / PA (Bedah)"},
		{Key: "partograf_persalinan", Section: "B2", Label: "Partograf / Laporan Persalinan (Persalinan)"},
		{Key: "resume_bayi", Section: "B2", Label: "Resume Bayi Baru Lahir (Persalinan)"},
		{Key: "catatan_icu_ventilator", Section: "B3", Label: "Catatan ICU / Ventilator (Intensif / LOS Panjang)"},
		{Key: "surat_alih_rawat", Section: "B3", Label: "Catatan Alih Rawat / Konsul (Intensif / LOS Panjang)"},
	}

	riChecklistSpecLookup = buildRIChecklistSpecLookup()
)

func buildRIChecklistSpecLookup() map[string]RIChecklistItemSpec {
	m := make(map[string]RIChecklistItemSpec, len(RIChecklistBagianASpecs)+len(RIChecklistBagianBSpecs))
	for _, s := range RIChecklistBagianASpecs {
		m[s.Key] = s
	}
	for _, s := range RIChecklistBagianBSpecs {
		m[s.Key] = s
	}
	return m
}

// RIChecklistItemInput holds minimal Zero-PII fields for computing D12 companion completeness KPIs.
type RIChecklistItemInput struct {
	SMFCode           string
	BagianAItems      map[string]string
	KategoriKhusus    []string
	BagianBItems      map[string]string
	JumlahKurang      int
	StatusBerkas      string // LENGKAP | KURANG
	TglDikembalikan   *string
	TglKembaliLengkap *string
	LamaKembaliHari   *int
}

// RIChecklistMissingItemMetric summarizes missing-document frequency for one checklist item.
type RIChecklistMissingItemMetric struct {
	Key          string  `json:"key"`
	Section      string  `json:"section"`
	Label        string  `json:"label"`
	KurangCount  int     `json:"kurang_count"`
	AdaCount     int     `json:"ada_count"`
	NACount      int     `json:"na_count"`
	CheckedCount int     `json:"checked_count"`
	KurangPct    float64 `json:"kurang_pct"`
}

// RIChecklistSMFMetric summarizes RI pre-coding completeness per SMF.
type RIChecklistSMFMetric struct {
	SMFCode            string   `json:"smf_code"`
	TotalBerkas        int      `json:"total_berkas"`
	LengkapCount       int      `json:"lengkap_count"`
	KurangCount        int      `json:"kurang_count"`
	LengkapPct         float64  `json:"lengkap_pct"`
	AvgLamaKembaliHari *float64 `json:"avg_lama_kembali_hari,omitempty"`
}

// RIChecklistSummary aggregates Modul D (Pre-Coding RI Document Completeness) KPIs for D12.
type RIChecklistSummary struct {
	TotalBerkas        int                            `json:"total_berkas"`
	LengkapCount       int                            `json:"lengkap_count"`
	KurangCount        int                            `json:"kurang_count"`
	AktifDikembalikan  int                            `json:"aktif_dikembalikan"`
	LengkapPct         float64                        `json:"lengkap_pct"`
	AvgLamaKembaliHari *float64                       `json:"avg_lama_kembali_hari,omitempty"`
	TopMissingItems    []RIChecklistMissingItemMetric `json:"top_missing_items"`
	BySMF              []RIChecklistSMFMetric         `json:"by_smf"`
}

// CountRIChecklistMissing counts the exact number of items marked "KURANG" across Bagian A and Bagian B.
func CountRIChecklistMissing(bagianA, bagianB map[string]string) int {
	count := 0
	for _, v := range bagianA {
		if strings.ToUpper(strings.TrimSpace(v)) == "KURANG" {
			count++
		}
	}
	for _, v := range bagianB {
		if strings.ToUpper(strings.TrimSpace(v)) == "KURANG" {
			count++
		}
	}
	return count
}

// ComputeRIChecklistSummary computes deterministic pre-coding RI completeness KPIs,
// top missing document items, and per-SMF completeness breakdown.
func ComputeRIChecklistSummary(rows []RIChecklistItemInput) RIChecklistSummary {
	summary := RIChecklistSummary{
		TotalBerkas:     len(rows),
		TopMissingItems: make([]RIChecklistMissingItemMetric, 0),
		BySMF:           make([]RIChecklistSMFMetric, 0),
	}

	itemMap := make(map[string]*RIChecklistMissingItemMetric)
	type smfAgg struct {
		metric         RIChecklistSMFMetric
		returnDaysSum  int64
		returnDaysCnt  int64
	}
	smfMap := make(map[string]*smfAgg)

	var totalReturnDays int64
	var totalReturnCount int64

	recordItem := func(defaultSection, key, rawVal string) {
		k := strings.TrimSpace(key)
		if k == "" {
			return
		}
		m, ok := itemMap[k]
		if !ok {
			spec, found := riChecklistSpecLookup[k]
			sec := defaultSection
			lbl := k
			if found {
				sec = spec.Section
				lbl = spec.Label
			}
			m = &RIChecklistMissingItemMetric{
				Key:     k,
				Section: sec,
				Label:   lbl,
			}
			itemMap[k] = m
		}
		switch strings.ToUpper(strings.TrimSpace(rawVal)) {
		case "KURANG":
			m.KurangCount++
			m.CheckedCount++
		case "NA", "N/A":
			m.NACount++
		default:
			m.AdaCount++
			m.CheckedCount++
		}
	}

	for _, r := range rows {
		for k, v := range r.BagianAItems {
			recordItem("A", k, v)
		}
		for k, v := range r.BagianBItems {
			recordItem("B", k, v)
		}

		smf := strings.TrimSpace(r.SMFCode)
		if smf == "" {
			smf = "LAINNYA"
		}
		sa, ok := smfMap[smf]
		if !ok {
			sa = &smfAgg{metric: RIChecklistSMFMetric{SMFCode: smf}}
			smfMap[smf] = sa
		}
		sa.metric.TotalBerkas++

		status := strings.ToUpper(strings.TrimSpace(r.StatusBerkas))
		if status == "" {
			if CountRIChecklistMissing(r.BagianAItems, r.BagianBItems) > 0 {
				status = "KURANG"
			} else {
				status = "LENGKAP"
			}
		}
		if status == "KURANG" {
			summary.KurangCount++
			sa.metric.KurangCount++
			if r.TglKembaliLengkap == nil || strings.TrimSpace(*r.TglKembaliLengkap) == "" {
				summary.AktifDikembalikan++
			}
		} else {
			summary.LengkapCount++
			sa.metric.LengkapCount++
		}

		if r.LamaKembaliHari != nil && *r.LamaKembaliHari >= 0 {
			totalReturnDays += int64(*r.LamaKembaliHari)
			totalReturnCount++
			sa.returnDaysSum += int64(*r.LamaKembaliHari)
			sa.returnDaysCnt++
		}
	}

	if summary.TotalBerkas > 0 {
		if pct := SafeDivPct(int64(summary.LengkapCount), int64(summary.TotalBerkas)); pct != nil {
			summary.LengkapPct = *pct
		}
	}
	if totalReturnCount > 0 {
		summary.AvgLamaKembaliHari = SafeDivAvg(totalReturnDays, totalReturnCount)
	}

	for _, m := range itemMap {
		if m.KurangCount == 0 {
			continue
		}
		if m.CheckedCount > 0 {
			if pct := SafeDivPct(int64(m.KurangCount), int64(m.CheckedCount)); pct != nil {
				m.KurangPct = *pct
			}
		}
		summary.TopMissingItems = append(summary.TopMissingItems, *m)
	}
	sort.Slice(summary.TopMissingItems, func(i, j int) bool {
		if summary.TopMissingItems[i].KurangCount != summary.TopMissingItems[j].KurangCount {
			return summary.TopMissingItems[i].KurangCount > summary.TopMissingItems[j].KurangCount
		}
		return summary.TopMissingItems[i].Key < summary.TopMissingItems[j].Key
	})

	smfKeys := make([]string, 0, len(smfMap))
	for k := range smfMap {
		smfKeys = append(smfKeys, k)
	}
	sort.Strings(smfKeys)
	for _, k := range smfKeys {
		sa := smfMap[k]
		if sa.metric.TotalBerkas > 0 {
			if pct := SafeDivPct(int64(sa.metric.LengkapCount), int64(sa.metric.TotalBerkas)); pct != nil {
				sa.metric.LengkapPct = *pct
			}
		}
		if sa.returnDaysCnt > 0 {
			sa.metric.AvgLamaKembaliHari = SafeDivAvg(sa.returnDaysSum, sa.returnDaysCnt)
		}
		summary.BySMF = append(summary.BySMF, sa.metric)
	}

	return summary
}
