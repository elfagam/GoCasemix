package metrics

import (
	"sort"
	"strings"
)

// SelfAuditItemInput holds the minimal fields required to compute non-punitive
// 8-point pre-submit self-audit summaries.
type SelfAuditItemInput struct {
	KodeKoder          string
	CekDUKonsisten     string
	CekDSBerbukti      string
	CekDSTidakTerlewat string
	CekSpesifikQuery   string
	CekKamusIMBenar    string
	CekProsedurSesuai  string
	CekBerkasLengkap   string
	CekGrouperWajar    string
	StatusPreSubmit    string
	JumlahTemuan       int
}

// SelfAuditCategoryMetric summarizes findings for one of the 8 self-audit checklist items.
type SelfAuditCategoryMetric struct {
	Key            string  `json:"key"`
	Nomor          int     `json:"nomor"`
	Label          string  `json:"label"`
	YaCount        int     `json:"ya_count"`
	TidakCount     int     `json:"tidak_count"`
	NACount        int     `json:"na_count"`
	DiperiksaCount int     `json:"diperiksa_count"`
	TemuanPct      float64 `json:"temuan_pct"`
}

// SelfAuditKoderMetric provides a non-punitive learning summary per coder.
type SelfAuditKoderMetric struct {
	KodeKoder        string  `json:"kode_koder"`
	BerkasDiaudit    int     `json:"berkas_diaudit"`
	ZeroFindingCount int     `json:"zero_finding_count"`
	TotalTemuan      int     `json:"total_temuan"`
	AvgTemuan        float64 `json:"avg_temuan"`
}

// SelfAuditSummary aggregates 8-point pre-submit self-audit metrics.
type SelfAuditSummary struct {
	TotalBerkas        int                       `json:"total_berkas"`
	ZeroFindingCount   int                       `json:"zero_finding_count"`
	ZeroFindingPct     float64                   `json:"zero_finding_pct"`
	TotalTemuan        int                       `json:"total_temuan"`
	AvgTemuanPerBerkas float64                   `json:"avg_temuan_per_berkas"`
	SiapKirimCount     int                       `json:"siap_kirim_count"`
	PerluRevisiCount   int                       `json:"perlu_revisi_count"`
	SelesaiRevisiCount int                       `json:"selesai_revisi_count"`
	ByKategori         []SelfAuditCategoryMetric `json:"by_kategori"`
	ByKoder            []SelfAuditKoderMetric    `json:"by_koder"`
}

type selfAuditCategorySpec struct {
	key   string
	nomor int
	label string
}

var selfAuditCategories = []selfAuditCategorySpec{
	{key: "cek_du_konsisten", nomor: 1, label: "DU konsisten dengan resume & sebab utama dirawat"},
	{key: "cek_ds_berbukti", nomor: 2, label: "DS didukung bukti klinis / terapi / penunjang"},
	{key: "cek_ds_tidak_terlewat", nomor: 3, label: "Tidak ada DS relevan yang terlewat"},
	{key: "cek_spesifik_query", nomor: 4, label: "Diagnosis sudah spesifik atau sudah di-query ke DPJP"},
	{key: "cek_kamus_im_benar", nomor: 5, label: "Penggunaan Kamus IM / aturan koding sesuai"},
	{key: "cek_prosedur_sesuai", nomor: 6, label: "Prosedur / tindakan sesuai laporan tindakan / OP"},
	{key: "cek_berkas_lengkap", nomor: 7, label: "Berkas pendukung utama lengkap"},
	{key: "cek_grouper_wajar", nomor: 8, label: "Hasil grouper wajar terhadap gambaran klinis"},
}

// CountSelfAuditFindings returns the exact number of "TIDAK" answers across the 8 checklist items.
func CountSelfAuditFindings(
	duKonsisten, dsBerbukti, dsTidakTerlewat, spesifikQuery,
	kamusIMBenar, prosedurSesuai, berkasLengkap, grouperWajar string,
) int {
	vals := [8]string{
		duKonsisten, dsBerbukti, dsTidakTerlewat, spesifikQuery,
		kamusIMBenar, prosedurSesuai, berkasLengkap, grouperWajar,
	}
	count := 0
	for _, v := range vals {
		if strings.ToUpper(strings.TrimSpace(v)) == "TIDAK" {
			count++
		}
	}
	return count
}

// ComputeSelfAuditSummary computes deterministic, non-punitive self-audit summary metrics
// across all 8 checklist categories and per coder.
func ComputeSelfAuditSummary(rows []SelfAuditItemInput) SelfAuditSummary {
	byCat := make([]SelfAuditCategoryMetric, len(selfAuditCategories))
	for i, spec := range selfAuditCategories {
		byCat[i] = SelfAuditCategoryMetric{
			Key:   spec.key,
			Nomor: spec.nomor,
			Label: spec.label,
		}
	}

	koderMap := make(map[string]*SelfAuditKoderMetric)

	summary := SelfAuditSummary{
		TotalBerkas: len(rows),
		ByKategori:  byCat,
		ByKoder:     make([]SelfAuditKoderMetric, 0),
	}

	for _, r := range rows {
		vals := [8]string{
			r.CekDUKonsisten,
			r.CekDSBerbukti,
			r.CekDSTidakTerlewat,
			r.CekSpesifikQuery,
			r.CekKamusIMBenar,
			r.CekProsedurSesuai,
			r.CekBerkasLengkap,
			r.CekGrouperWajar,
		}

		temuan := 0
		for i, raw := range vals {
			switch strings.ToUpper(strings.TrimSpace(raw)) {
			case "TIDAK":
				byCat[i].TidakCount++
				byCat[i].DiperiksaCount++
				temuan++
			case "NA":
				byCat[i].NACount++
			default:
				byCat[i].YaCount++
				byCat[i].DiperiksaCount++
			}
		}

		summary.TotalTemuan += temuan
		if temuan == 0 {
			summary.ZeroFindingCount++
		}

		switch strings.ToUpper(strings.TrimSpace(r.StatusPreSubmit)) {
		case "PERLU_REVISI":
			summary.PerluRevisiCount++
		case "SELESAI_REVISI":
			summary.SelesaiRevisiCount++
		default:
			summary.SiapKirimCount++
		}

		kode := strings.TrimSpace(r.KodeKoder)
		if kode == "" {
			kode = "UNKNOWN"
		}
		km, ok := koderMap[kode]
		if !ok {
			km = &SelfAuditKoderMetric{KodeKoder: kode}
			koderMap[kode] = km
		}
		km.BerkasDiaudit++
		km.TotalTemuan += temuan
		if temuan == 0 {
			km.ZeroFindingCount++
		}
	}

	if summary.TotalBerkas > 0 {
		if pct := SafeDivPct(int64(summary.ZeroFindingCount), int64(summary.TotalBerkas)); pct != nil {
			summary.ZeroFindingPct = *pct
		}
		if avg := SafeDivAvg(int64(summary.TotalTemuan), int64(summary.TotalBerkas)); avg != nil {
			summary.AvgTemuanPerBerkas = *avg
		}
	}

	for i := range byCat {
		if byCat[i].DiperiksaCount > 0 {
			if pct := SafeDivPct(int64(byCat[i].TidakCount), int64(byCat[i].DiperiksaCount)); pct != nil {
				byCat[i].TemuanPct = *pct
			}
		}
	}

	koderKeys := make([]string, 0, len(koderMap))
	for k := range koderMap {
		koderKeys = append(koderKeys, k)
	}
	sort.Strings(koderKeys)
	for _, k := range koderKeys {
		km := koderMap[k]
		if km.BerkasDiaudit > 0 {
			if avg := SafeDivAvg(int64(km.TotalTemuan), int64(km.BerkasDiaudit)); avg != nil {
				km.AvgTemuan = *avg
			}
		}
		summary.ByKoder = append(summary.ByKoder, *km)
	}

	return summary
}
