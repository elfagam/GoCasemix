package metrics

import (
	"fmt"
	"sort"
	"time"
)

// D08QueryItem represents a single dpjp_queries record for dynamic SLA & >48h open evaluation.
type D08QueryItem struct {
	KodeDPJP      string
	SMFCode       string
	WaktuQuery    time.Time
	WaktuJawab    *time.Time
	DurasiJam     *float64 // optional precomputed duration; computed from WaktuJawab-WaktuQuery when nil
	KodeBerubah   *bool
	FormatQuery   string // optional Bonus 1 structured format (FORMAT_A/B/C)
	OutsidePeriod bool   // open backlog from outside the selected reporting period
}

// D08FormatQueryMetric aggregates DPJP queries by Bonus 1 structured format (Modul C).
type D08FormatQueryMetric struct {
	FormatQuery string `json:"format_query"`
	Count       int64  `json:"count"`
}

// D08DPJPMetric holds D08 SLA metrics aggregated per (kode_dpjp, smf_code).
type D08DPJPMetric struct {
	KodeDPJP             string   `json:"kode_dpjp"`
	SMFCode              string   `json:"smf_code"`
	TotalQuery           int64    `json:"total_query"`
	TerjawabCount        int64    `json:"terjawab_count"`
	KepatuhanSLAPct      *float64 `json:"kepatuhan_sla_pct"`
	RataDurasiJam        *float64 `json:"rata_durasi_jam"`
	TerbukaLewat48jCount int64    `json:"terbuka_lewat_48j_count"`
}

// D08Result is the complete D08 DPJP Query SLA response payload.
type D08Result struct {
	BacklogAsOf          time.Time       `json:"backlog_as_of"`
	OpenBacklogCount     int64           `json:"open_backlog_count"`
	SLAHours             int             `json:"sla_hours"`
	TotalQuery           int64           `json:"total_query"`
	TerjawabCount        int64           `json:"terjawab_count"`
	TepatWaktuSLACount   int64           `json:"tepat_waktu_sla_count"`
	KepatuhanSLAPct      *float64        `json:"kepatuhan_sla_pct"`
	RataDurasiJam        *float64        `json:"rata_durasi_jam"`
	TerbukaLewat48jCount int64           `json:"terbuka_lewat_48j_count"`
	KodeBerubahCount     int64                  `json:"kode_berubah_count"`
	RasioKodeBerubahPct  *float64               `json:"rasio_kode_berubah_pct"`
	ByDPJP               []D08DPJPMetric        `json:"by_dpjp"`
	ByFormatQuery        []D08FormatQueryMetric `json:"by_format_query"`
}

// QueryWithinSLA compares instants before durations are rounded for display.
func QueryWithinSLA(start, end time.Time, slaHours int) bool {
	return !end.After(start.Add(time.Duration(slaHours) * time.Hour))
}

// ComputeQueryDurationHours calculates continuous hours between waktuQuery and waktuJawab rounded Half-Up to 2 decimals.
func ComputeQueryDurationHours(waktuQuery, waktuJawab time.Time) float64 {
	hours := waktuJawab.Sub(waktuQuery).Hours()
	if hours < 0 {
		hours = 0
	}
	return RoundHalfUp2(hours)
}

// ComputeD08 calculates D08 DPJP Query SLA compliance and dynamic >48h open count per metrics_d01_d14.md.
func ComputeD08(queries []D08QueryItem, slaHours int, now time.Time) D08Result {
	if slaHours <= 0 {
		slaHours = 48
	}
	type dpjpKey struct {
		kodeDPJP string
		smfCode  string
	}
	type dpjpAgg struct {
		kodeDPJP             string
		smfCode              string
		totalQuery           int64
		terjawabCount        int64
		tepatWaktuCount      int64
		sumDurasiJam         float64
		terbukaLewat48jCount int64
	}

	grouped := make(map[dpjpKey]*dpjpAgg)
	formatCounts := make(map[string]int64)
	var totalQuery, terjawabCount, tepatWaktuCount, terbukaLewat48j, kodeBerubahCount, openBacklog int64
	var sumDurasiJam float64

	for _, q := range queries {
		open := q.WaktuJawab == nil
		overdue := open && !QueryWithinSLA(q.WaktuQuery, now, slaHours)
		if open {
			openBacklog++
		}
		if overdue {
			terbukaLewat48j++
		}
		if q.OutsidePeriod {
			continue
		}
		totalQuery++
		if q.FormatQuery != "" {
			formatCounts[q.FormatQuery]++
		}
		k := dpjpKey{kodeDPJP: q.KodeDPJP, smfCode: q.SMFCode}
		agg, ok := grouped[k]
		if !ok {
			agg = &dpjpAgg{kodeDPJP: q.KodeDPJP, smfCode: q.SMFCode}
			grouped[k] = agg
		}
		agg.totalQuery++

		if q.WaktuJawab != nil {
			terjawabCount++
			agg.terjawabCount++

			var dur float64
			if q.DurasiJam != nil {
				dur = *q.DurasiJam
			} else {
				dur = ComputeQueryDurationHours(q.WaktuQuery, *q.WaktuJawab)
			}
			sumDurasiJam += dur
			agg.sumDurasiJam += dur

			if QueryWithinSLA(q.WaktuQuery, *q.WaktuJawab, slaHours) {
				tepatWaktuCount++
				agg.tepatWaktuCount++
			}
			if q.KodeBerubah != nil && *q.KodeBerubah {
				kodeBerubahCount++
			}
		} else if overdue {
			agg.terbukaLewat48jCount++
		}
	}

	byDPJP := make([]D08DPJPMetric, 0, len(grouped))
	for _, agg := range grouped {
		byDPJP = append(byDPJP, D08DPJPMetric{
			KodeDPJP:             agg.kodeDPJP,
			SMFCode:              agg.smfCode,
			TotalQuery:           agg.totalQuery,
			TerjawabCount:        agg.terjawabCount,
			KepatuhanSLAPct:      SafeDivPct(agg.tepatWaktuCount, agg.terjawabCount),
			RataDurasiJam:        SafeDivFloat(agg.sumDurasiJam, agg.terjawabCount),
			TerbukaLewat48jCount: agg.terbukaLewat48jCount,
		})
	}

	sort.Slice(byDPJP, func(i, j int) bool {
		if byDPJP[i].TerbukaLewat48jCount != byDPJP[j].TerbukaLewat48jCount {
			return byDPJP[i].TerbukaLewat48jCount > byDPJP[j].TerbukaLewat48jCount
		}
		if byDPJP[i].KodeDPJP != byDPJP[j].KodeDPJP {
			return byDPJP[i].KodeDPJP < byDPJP[j].KodeDPJP
		}
		return byDPJP[i].SMFCode < byDPJP[j].SMFCode
	})

	byFormatQuery := make([]D08FormatQueryMetric, 0, len(formatCounts))
	for fq, cnt := range formatCounts {
		byFormatQuery = append(byFormatQuery, D08FormatQueryMetric{
			FormatQuery: fq,
			Count:       cnt,
		})
	}
	sort.Slice(byFormatQuery, func(i, j int) bool {
		if byFormatQuery[i].Count != byFormatQuery[j].Count {
			return byFormatQuery[i].Count > byFormatQuery[j].Count
		}
		return byFormatQuery[i].FormatQuery < byFormatQuery[j].FormatQuery
	})

	return D08Result{
		BacklogAsOf:          now,
		OpenBacklogCount:     openBacklog,
		SLAHours:             slaHours,
		TotalQuery:           totalQuery,
		TerjawabCount:        terjawabCount,
		TepatWaktuSLACount:   tepatWaktuCount,
		KepatuhanSLAPct:      SafeDivPct(tepatWaktuCount, terjawabCount),
		RataDurasiJam:        SafeDivFloat(sumDurasiJam, terjawabCount),
		TerbukaLewat48jCount: terbukaLewat48j,
		KodeBerubahCount:     kodeBerubahCount,
		RasioKodeBerubahPct:  SafeDivPct(kodeBerubahCount, terjawabCount),
		ByDPJP:               byDPJP,
		ByFormatQuery:        byFormatQuery,
	}
}

// GenerateDPJPQueryNarrative builds the deterministic "Jawaban Singkat" for Tab Query DPJP (D08).
func GenerateDPJPQueryNarrative(d08 D08Result) Narrative {
	severity := SeverityOK
	var bullets []string

	if d08.KepatuhanSLAPct != nil {
		if *d08.KepatuhanSLAPct < 80.0 {
			severity = SeverityWarning
		}
		bullets = append(bullets, fmt.Sprintf("Ketepatan respons query DPJP ≤ %d jam mencapai %.2f%% (%d dari %d query terjawab, rata-rata %.2f jam).",
			d08.SLAHours, *d08.KepatuhanSLAPct, d08.TepatWaktuSLACount, d08.TerjawabCount, derefFloat(d08.RataDurasiJam)))
	} else {
		bullets = append(bullets, "Belum ada query DPJP yang terjawab pada periode ini.")
	}

	if d08.TerbukaLewat48jCount > 0 {
		severity = SeverityCritical
		bullets = append(bullets, fmt.Sprintf("Terdapat %d query DPJP masih terbuka melewati batas %d jam dan memerlukan eskalasi segera.",
			d08.TerbukaLewat48jCount, d08.SLAHours))
	} else {
		bullets = append(bullets, fmt.Sprintf("Tidak ada query DPJP terbuka yang melewati batas %d jam.", d08.SLAHours))
	}

	if d08.RasioKodeBerubahPct != nil {
		bullets = append(bullets, fmt.Sprintf("Rasio perubahan kode setelah klarifikasi DPJP sebesar %.2f%% (%d kasus).",
			*d08.RasioKodeBerubahPct, d08.KodeBerubahCount))
	}

	headline := "Kepatuhan respons dan backlog query DPJP."
	switch severity {
	case SeverityCritical:
		headline = fmt.Sprintf("Ada query DPJP terbuka yang melampaui SLA %d jam.", d08.SLAHours)
	case SeverityWarning:
		headline = "Perlu percepatan: Kepatuhan respons query DPJP di bawah 80%."
	}

	return Narrative{
		Headline: headline,
		Bullets:  bullets,
		Severity: severity,
	}
}
