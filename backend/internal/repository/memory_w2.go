package repository

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/calendar"
	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

func (r *MemoryRepository) seedWave2Defaults(now time.Time) {
	y := now.Year()
	tTrue, tFalse := true, false

	// Populate INA-CBG severity on existing Wave 1 claims for D07 baseline
	if c, ok := r.claims["1801R0010127V000001"]; ok {
		c.INACBGCode = "A-4-10-II"
		c.SeverityINACBG = "II"
	}
	if c, ok := r.claims["1801R0010127V000002"]; ok {
		c.INACBGCode = "K-1-12-III"
		c.SeverityINACBG = "III"
	}
	if c, ok := r.claims["1801R0010127V000003"]; ok {
		c.INACBGCode = "P-8-10-I"
		c.SeverityINACBG = "I"
	}

	// Add unsent claims (tgl_kirim_klaim == nil) across D04 aging buckets
	unsentClaims := []*memClaim{
		{
			NoSEP: "1801R0010127V000004", TglPulang: now.AddDate(0, 0, -15),
			JenisRawat: "RI", SMFCode: "PENYAKIT_DALAM", KelasRawat: "KELAS_2", KodeDPJP: "DPJP-PD-02",
			BiayaRiilRS: 5500000, LOSHari: 4, IsResume24Jam: &tTrue,
			KelompokKasus: "Infeksi & Penyakit Dalam", INACBGCode: "A-4-10-I", SeverityINACBG: "I",
			TarifINACBG: 6200000, TglKirimKlaim: nil, StatusKlaim: "BELUM_KIRIM", SIMRSUpdatedAt: now,
		},
		{
			NoSEP: "1801R0010127V000005", TglPulang: now.AddDate(0, 0, -75),
			JenisRawat: "RI", SMFCode: "BEDAH", KelasRawat: "KELAS_1", KodeDPJP: "DPJP-BD-02",
			BiayaRiilRS: 11200000, LOSHari: 8, IsResume24Jam: &tFalse,
			KelompokKasus: "Prosedur Bedah Mayor", INACBGCode: "K-1-12-II", SeverityINACBG: "II",
			TarifINACBG: 10500000, TglKirimKlaim: nil, StatusKlaim: "BELUM_KIRIM", SIMRSUpdatedAt: now,
		},
	}
	for _, c := range unsentClaims {
		r.claims[c.NoSEP] = c
	}

	// Seed public holidays (example national holiday)
	r.publicHolidays = []time.Time{
		time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(y, 8, 17, 0, 0, 0, 0, time.UTC),
	}

	// Seed claim_pendings (1 open overdue MEDIS, 1 open on-time KODING)
	telaah := now.AddDate(0, 0, -7).Format("2006-01-02")
	jpBedaTafsir := "BEDA_TAFSIR"
	jpDiagnosis := "DIAGNOSIS"
	spInternal := "INTERNAL"
	tpQueryDPJP := "QUERY_DPJP"
	tpDiagnosis := "PEMILIHAN_DIAGNOSIS"
	r.pendings = []ClaimPendingRecord{
		{
			ID:                r.nextID(),
			NoSEP:             "1801R0010127V000002",
			SMFCode:           "BEDAH",
			TglUmpanBalik:     now.AddDate(0, 0, -10).Format("2006-01-02"),
			Kategori:          "MEDIS",
			Penyebab:          "INDIKASI_RANAP",
			UnitAsal:          "RAWAT_INAP",
			NilaiKlaim:        pendingNominal(12000000),
			PICName:           "dr. Bedah PIC",
			TenggatInternal:   now.AddDate(0, 0, -3).Format("2006-01-02"),
			TenggatTelaahDPJP: &telaah,
			Hasil:             "TERBUKA",
			Catatan:           "Menunggu klarifikasi indikasi rawat inap DPJP",
			JenisPending:      &jpBedaTafsir,
			SumberPenyebab:    &spInternal,
			TitikPencegahan:   &tpQueryDPJP,
			PelajaranUntukTim: "Lakukan query klarifikasi indikasi ranap sebelum klaim dikirim.",
			CreatedAt:         now,
			UpdatedAt:         now,
		},
		{
			ID:                r.nextID(),
			NoSEP:             "1801R0010127V000001",
			SMFCode:           "PENYAKIT_DALAM",
			TglUmpanBalik:     now.AddDate(0, 0, -1).Format("2006-01-02"),
			Kategori:          "KODING",
			Penyebab:          "KODE_DIAGNOSIS",
			UnitAsal:          "CASEMIX",
			NilaiKlaim:        pendingNominal(8500000),
			PICName:           "Koder Casemix 01",
			TenggatInternal:   now.AddDate(0, 0, 3).Format("2006-01-02"),
			Hasil:             "TERBUKA",
			JenisPending:      &jpDiagnosis,
			SumberPenyebab:    &spInternal,
			TitikPencegahan:   &tpDiagnosis,
			PelajaranUntukTim: "Pastikan diagnosis utama sesuai sebab utama dirawat dan didukung penunjang.",
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}

	// Seed claim_disputes (1 open >60d)
	sep2 := "1801R0010127V000002"
	r.disputes = []ClaimDisputeRecord{
		{
			ID:             r.nextID(),
			NoSEP:          &sep2,
			TglAjukan:      now.AddDate(0, 0, -70).Format("2006-01-02"),
			PokokPerbedaan: "Perbedaan interpretasi prosedur bedah mayor",
			SMFCode:        "BEDAH",
			JumlahKasus:    1,
			NilaiDiajukan:  12000000,
			Tingkat:        "TKMKB_CABANG",
			Status:         "PROSES",
			NilaiDisetujui: 0,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}

	// Seed dpjp_queries (1 answered <=48h, 1 open >48h)
	q1Ask := now.Add(-40 * time.Hour)
	q1Ans := q1Ask.Add(18 * time.Hour)
	dur1 := 18.0
	ok48 := true
	q2Ask := now.Add(-60 * time.Hour)
	r.dpjpQueries = []DPJPQueryRecord{
		{
			ID:            r.nextID(),
			NoSEP:         "1801R0010127V000001",
			WaktuQuery:    q1Ask,
			SMFCode:       "PENYAKIT_DALAM",
			KodeDPJP:      "DPJP-PD-01",
			Isu:           "Konfirmasi diagnosis sekunder sepsis",
			WaktuJawab:    &q1Ans,
			KodeBerubah:   &tTrue,
			DurasiJam:     &dur1,
			TepatWaktu48j: &ok48,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		{
			ID:         r.nextID(),
			NoSEP:      "1801R0010127V000002",
			WaktuQuery: q2Ask,
			SMFCode:    "BEDAH",
			KodeDPJP:   "DPJP-BD-01",
			Isu:        "Klarifikasi detail tindakan operasi",
			CreatedAt:  now,
			UpdatedAt:  now,
		},
	}

	// Seed coding_audits (with required smf_code per C1)
	r.codingAudits = []CodingAuditRecord{
		{
			ID: r.nextID(), Tahun: y, Bulan: 1, KodeKoder: "KDR-01", SMFCode: "PENYAKIT_DALAM",
			Sampel: 20, Benar: 19, SalahBerdampakTarif: 1, KesalahanUtama: "Diagnosis sekunder tidak tercatat",
			CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: r.nextID(), Tahun: y, Bulan: 1, KodeKoder: "KDR-02", SMFCode: "BEDAH",
			Sampel: 20, Benar: 19, SalahBerdampakTarif: 0, KesalahanUtama: "Kode prosedur kurang spesifik",
			CreatedAt: now, UpdatedAt: now,
		},
	}
}

func (r *MemoryRepository) nextID() int64 {
	id := r.nextOpID
	r.nextOpID++
	return id
}

func (r *MemoryRepository) ListPublicHolidays(_ context.Context) ([]time.Time, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]time.Time, len(r.publicHolidays))
	copy(out, r.publicHolidays)
	return out, nil
}

func (r *MemoryRepository) UpsertPublicHoliday(_ context.Context, date time.Time, _ string, _ *int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.publicHolidays {
		if existing.Format(time.DateOnly) == date.Format(time.DateOnly) {
			return nil
		}
	}
	r.publicHolidays = append(r.publicHolidays, date)
	return nil
}

func (r *MemoryRepository) LookupClaimBySEP(_ context.Context, noSEP string) (*ClaimLookup, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.claims[noSEP]
	if !ok {
		return nil, ErrNotFound
	}
	return &ClaimLookup{
		NoSEP:          c.NoSEP,
		SMFCode:        c.SMFCode,
		JenisRawat:     c.JenisRawat,
		KodeDPJP:       c.KodeDPJP,
		INACBGCode:     c.INACBGCode,
		SeverityINACBG: c.SeverityINACBG,
		TarifINACBG:    c.TarifINACBG,
		NilaiDiajukan:  pendingNominal(c.NilaiDiajukan),
	}, nil
}

func (r *MemoryRepository) SearchOperationalClaims(_ context.Context, noSEP, smfScope string) ([]OperationalClaimOption, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	checklists := make(map[string]int64, len(r.riDocChecklists))
	for _, rec := range r.riDocChecklists {
		checklists[rec.NoSEP] = rec.ID
	}
	items := make([]OperationalClaimOption, 0)
	suffix := isSEPSuffix(noSEP)
	upperSEP := strings.ToUpper(noSEP)
	for _, c := range r.claims {
		if smfScope != "" && c.SMFCode != smfScope {
			continue
		}
		if !strings.HasPrefix(c.NoSEP, noSEP) && !strings.HasPrefix(c.NoSEP, upperSEP) &&
			!(suffix && strings.HasSuffix(c.NoSEP, noSEP)) {
			continue
		}
		item := OperationalClaimOption{
			NoSEP: c.NoSEP, SMFCode: c.SMFCode, JenisRawat: c.JenisRawat, TglPulang: c.TglPulang.Format(time.DateOnly), KodeDPJP: c.KodeDPJP,
		}
		if id, ok := checklists[c.NoSEP]; ok && c.JenisRawat == "RI" {
			item.RIChecklistID = &id
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if (items[i].NoSEP == noSEP) != (items[j].NoSEP == noSEP) {
			return items[i].NoSEP == noSEP
		}
		if (items[i].NoSEP == upperSEP) != (items[j].NoSEP == upperSEP) {
			return items[i].NoSEP == upperSEP
		}
		if suffix && strings.HasSuffix(items[i].NoSEP, noSEP) != strings.HasSuffix(items[j].NoSEP, noSEP) {
			return strings.HasSuffix(items[i].NoSEP, noSEP)
		}
		if items[i].TglPulang != items[j].TglPulang {
			return items[i].TglPulang > items[j].TglPulang
		}
		return items[i].NoSEP < items[j].NoSEP
	})
	return items[:min(len(items), 15)], nil
}

func pendingNominal(amount int64) *int64 {
	if amount <= 0 {
		return nil
	}
	return &amount
}

func (r *MemoryRepository) SearchPendingClaims(_ context.Context, filter DashboardFilter, noSEP string) ([]PendingClaimOption, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]PendingClaimOption, 0)
	registered := make(map[string]bool, len(r.pendings))
	for _, p := range r.pendings {
		registered[p.NoSEP] = true
	}
	suffix := isSEPSuffix(noSEP)
	upperSEP := strings.ToUpper(noSEP)
	for _, c := range r.claims {
		if filter.SMFCode != "" && c.SMFCode != filter.SMFCode {
			continue
		}
		if c.NoSEP != noSEP && c.NoSEP != upperSEP {
			if c.StatusKlaim != "PENDING" || c.TglPulang.Year() != filter.Tahun ||
				(filter.Bulan != nil && int(c.TglPulang.Month()) != *filter.Bulan) ||
				(filter.JenisRawat != "" && c.JenisRawat != filter.JenisRawat) {
				continue
			}
			if noSEP == "" && registered[c.NoSEP] {
				continue
			}
			if noSEP != "" && !strings.HasPrefix(c.NoSEP, noSEP) && !strings.HasPrefix(c.NoSEP, upperSEP) &&
				!(suffix && strings.HasSuffix(c.NoSEP, noSEP)) {
				continue
			}
		}
		items = append(items, PendingClaimOption{
			NoSEP: c.NoSEP, TglPulang: c.TglPulang.Format(time.DateOnly), JenisRawat: c.JenisRawat,
			SMFCode: c.SMFCode, StatusKlaim: c.StatusKlaim, NilaiDiajukan: pendingNominal(c.NilaiDiajukan), HasRegister: registered[c.NoSEP],
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if (items[i].NoSEP == noSEP) != (items[j].NoSEP == noSEP) {
			return items[i].NoSEP == noSEP
		}
		if (items[i].NoSEP == upperSEP) != (items[j].NoSEP == upperSEP) {
			return items[i].NoSEP == upperSEP
		}
		if suffix && strings.HasSuffix(items[i].NoSEP, noSEP) != strings.HasSuffix(items[j].NoSEP, noSEP) {
			return strings.HasSuffix(items[i].NoSEP, noSEP)
		}
		if items[i].TglPulang != items[j].TglPulang {
			return items[i].TglPulang > items[j].TglPulang
		}
		return items[i].NoSEP < items[j].NoSEP
	})
	return items[:min(len(items), PendingClaimSearchLimit)], nil
}

func parseDateStr(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (r *MemoryRepository) QueryD03Inputs(_ context.Context, filter DashboardFilter) ([]metrics.D03PendingItem, []metrics.D03DisputeItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var pendings []metrics.D03PendingItem
	for _, p := range r.pendings {
		if filter.SMFCode != "" && p.SMFCode != filter.SMFCode {
			continue
		}
		if t, ok := parseDateStr(p.TglUmpanBalik); ok {
			if filter.Tahun > 0 && t.Year() != filter.Tahun {
				continue
			}
			if filter.Bulan != nil && int(t.Month()) != *filter.Bulan {
				continue
			}
		}
		if filter.JenisRawat != "" {
			if c, ok := r.claims[p.NoSEP]; ok && c.JenisRawat != filter.JenisRawat {
				continue
			}
		}
		tglUmpanBalik, _ := parseDateStr(p.TglUmpanBalik)
		tenggat, _ := parseDateStr(p.TenggatInternal)
		var selesai *time.Time
		if p.TglSelesai != nil && *p.TglSelesai != "" {
			if ts, ok := parseDateStr(*p.TglSelesai); ok {
				selesai = &ts
			}
		}
		enriched := enrichPendingOverdue(p, time.Now().UTC())
		item := metrics.D03PendingItem{
			Kategori:             p.Kategori,
			Penyebab:             p.Penyebab,
			UnitAsal:             p.UnitAsal,
			SMFCode:              p.SMFCode,
			NominalMissing:       p.NilaiKlaim == nil,
			TglUmpanBalik:        tglUmpanBalik,
			TenggatInternal:      tenggat,
			TglSelesai:           selesai,
			LamaPenyelesaianHari: enriched.LamaPenyelesaianHari,
		}
		if p.JenisPending != nil {
			item.JenisPending = *p.JenisPending
		}
		if p.SumberPenyebab != nil {
			item.SumberPenyebab = *p.SumberPenyebab
		}
		if p.TitikPencegahan != nil {
			item.TitikPencegahan = *p.TitikPencegahan
		}
		if p.NilaiKlaim != nil {
			item.NilaiKlaim = *p.NilaiKlaim
		}
		pendings = append(pendings, item)
	}

	var disputes []metrics.D03DisputeItem
	for _, d := range r.disputes {
		if filter.SMFCode != "" && d.SMFCode != filter.SMFCode {
			continue
		}
		if t, ok := parseDateStr(d.TglAjukan); ok {
			if filter.Tahun > 0 && t.Year() != filter.Tahun && d.Status != "PROSES" {
				continue
			}
			if filter.Bulan != nil && int(t.Month()) != *filter.Bulan && d.Status != "PROSES" {
				continue
			}
		}
		tglAjukan, _ := parseDateStr(d.TglAjukan)
		disputes = append(disputes, metrics.D03DisputeItem{
			SMFCode:       d.SMFCode,
			TglAjukan:     tglAjukan,
			Status:        d.Status,
			JumlahKasus:   int64(d.JumlahKasus),
			NilaiDiajukan: d.NilaiDiajukan,
		})
	}

	return pendings, disputes, nil
}

func (r *MemoryRepository) QueryD04Claims(_ context.Context, filter DashboardFilter) ([]metrics.D04RawClaim, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []metrics.D04RawClaim
	for _, c := range r.claims {
		if c.TglKirimKlaim != nil || c.StatusKlaim != "BELUM_KIRIM" || !matchesClaimFilter(c, filter) {
			continue
		}
		nominal := c.TarifINACBG
		if nominal == 0 {
			nominal = c.BiayaRiilRS
		}
		out = append(out, metrics.D04RawClaim{
			SMFCode:     c.SMFCode,
			TglPulang:   c.TglPulang,
			Count:       1,
			TarifINACBG: nominal,
		})
	}
	return out, nil
}

func (r *MemoryRepository) QueryD03RegistrationCoverage(_ context.Context, filter DashboardFilter) (D03RegistrationCoverage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	registered := make(map[string]struct{}, len(r.pendings))
	for _, item := range r.pendings {
		registered[item.NoSEP] = struct{}{}
	}
	var coverage D03RegistrationCoverage
	for _, claim := range r.claims {
		if claim.StatusKlaim != "PENDING" || !matchesClaimFilter(claim, filter) {
			continue
		}
		coverage.PendingSEP++
		if _, found := registered[claim.NoSEP]; !found {
			coverage.WithoutRegisterSEP++
		}
	}
	return coverage, nil
}

func (r *MemoryRepository) QueryD05Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D05AuditRow, error) {
	audits, err := r.ListCodingAudits(ctx, OperationalFilter{Tahun: filter.Tahun, Bulan: filter.Bulan, SMFCode: filter.SMFCode})
	if err != nil {
		return nil, err
	}
	var out []metrics.D05AuditRow
	for _, a := range audits {
		out = append(out, metrics.D05AuditRow{
			KodeKoder:           a.KodeKoder,
			SMFCode:             a.SMFCode,
			Sampel:              int64(a.Sampel),
			Benar:               int64(a.Benar),
			SalahBerdampakTarif: int64(a.SalahBerdampakTarif),
		})
	}
	return out, nil
}

func (r *MemoryRepository) QueryD06D07Rows(_ context.Context, filter DashboardFilter) ([]metrics.D06RowInput, []metrics.D07RowInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	d06Map := make(map[string]*metrics.D06RowInput)
	var d07Rows []metrics.D07RowInput
	ready := make(map[string]IDRGGrouping)
	for _, entry := range r.idrgParallels {
		if entry.Status == IDRGParallelReady {
			ready[entry.NoSEP] = entry.IDRGGrouping
		}
	}

	for _, c := range r.claims {
		if !matchesClaimFilter(c, filter) {
			continue
		}
		agg, ok := d06Map[c.SMFCode]
		if !ok {
			agg = &metrics.D06RowInput{SMFCode: c.SMFCode}
			d06Map[c.SMFCode] = agg
		}
		agg.TotalSEP++
		grouping, manual := ready[c.NoSEP]
		if !manual && c.hasActiveIDRGGrouping() {
			grouping = c.IDRGGrouping
		}
		if c.hasValidINACBGBaseline() && c.TarifINACBG > 0 && grouping.TarifIDRGSimulasi != nil && *grouping.TarifIDRGSimulasi > 0 {
			agg.ParalelCount++
			agg.SumTarifINACBGParalel += c.TarifINACBG
			agg.SumTarifIDRGSimulasi += *grouping.TarifIDRGSimulasi
		}

		sevINACBG := c.SeverityINACBG
		if sevINACBG == "" || !c.hasValidINACBGBaseline() {
			sevINACBG = "NONE"
		}
		d07Rows = append(d07Rows, metrics.D07RowInput{
			SeverityINACBG: sevINACBG,
			SeverityIDRG:   grouping.SeverityIDRG,
			Count:          1,
		})
	}

	d06Rows := make([]metrics.D06RowInput, 0, len(d06Map))
	for _, v := range d06Map {
		d06Rows = append(d06Rows, *v)
	}
	return d06Rows, d07Rows, nil
}

func dpjpInPeriod(askedAt time.Time, tahun int, bulan *int) bool {
	local := askedAt.In(calendar.WITA)
	return (tahun == 0 || local.Year() == tahun) && (bulan == nil || int(local.Month()) == *bulan)
}

func (r *MemoryRepository) QueryD08Queries(_ context.Context, filter DashboardFilter) ([]metrics.D08QueryItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []metrics.D08QueryItem
	for _, q := range r.dpjpQueries {
		if filter.SMFCode != "" && q.SMFCode != filter.SMFCode {
			continue
		}
		inPeriod := dpjpInPeriod(q.WaktuQuery, filter.Tahun, filter.Bulan)
		if !inPeriod && q.WaktuJawab != nil {
			continue
		}
		var formatQuery string
		if q.FormatQuery != nil {
			formatQuery = *q.FormatQuery
		}
		out = append(out, metrics.D08QueryItem{
			KodeDPJP:      q.KodeDPJP,
			SMFCode:       q.SMFCode,
			WaktuQuery:    q.WaktuQuery,
			WaktuJawab:    q.WaktuJawab,
			DurasiJam:     q.DurasiJam,
			KodeBerubah:   q.KodeBerubah,
			FormatQuery:   formatQuery,
			OutsidePeriod: !inPeriod,
		})
	}
	return out, nil
}

func enrichPendingOverdue(p ClaimPendingRecord, asOfDate time.Time) ClaimPendingRecord {
	tenggat, ok := parseDateStr(p.TenggatInternal)
	var selesai *time.Time
	if p.TglSelesai != nil && *p.TglSelesai != "" {
		if ts, okS := parseDateStr(*p.TglSelesai); okS {
			selesai = &ts
		}
	}
	if ok {
		p.IsOverdue = metrics.IsPendingOverdue(tenggat, selesai, asOfDate)
	}
	if selesai != nil {
		if umpanBalik, okU := parseDateStr(p.TglUmpanBalik); okU {
			days := int(selesai.Sub(umpanBalik).Hours() / 24)
			p.LamaPenyelesaianHari = &days
		}
	} else {
		p.LamaPenyelesaianHari = nil
	}
	return p
}

func (r *MemoryRepository) ListClaimPendings(_ context.Context, filter OperationalFilter, asOfDate time.Time) ([]ClaimPendingRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ClaimPendingRecord, 0, len(r.pendings))
	for _, p := range r.pendings {
		if filter.SMFCode != "" && p.SMFCode != filter.SMFCode {
			continue
		}
		if filter.Status != "" && p.Hasil != filter.Status {
			continue
		}
		if filter.NoSEP != "" && p.NoSEP != filter.NoSEP {
			continue
		}
		if filter.Tahun > 0 || filter.Bulan != nil {
			if t, ok := parseDateStr(p.TglUmpanBalik); ok {
				if filter.Tahun > 0 && t.Year() != filter.Tahun {
					continue
				}
				if filter.Bulan != nil && int(t.Month()) != *filter.Bulan {
					continue
				}
			}
		}
		out = append(out, enrichPendingOverdue(p, asOfDate))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (r *MemoryRepository) GetClaimPendingByID(_ context.Context, id int64, asOfDate time.Time) (*ClaimPendingRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.pendings {
		if p.ID == id {
			cp := enrichPendingOverdue(p, asOfDate)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) CreateClaimPending(_ context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	if rec.Hasil == "" {
		rec.Hasil = "TERBUKA"
	}
	if rec.SMFCode == "" {
		if c, ok := r.claims[rec.NoSEP]; ok {
			rec.SMFCode = c.SMFCode
		}
	}
	r.pendings = append(r.pendings, rec)
	return enrichPendingOverdue(rec, now), nil
}

func (r *MemoryRepository) UpdateClaimPending(_ context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for i := range r.pendings {
		if r.pendings[i].ID == rec.ID {
			rec.CreatedAt = r.pendings[i].CreatedAt
			rec.UpdatedAt = now
			r.pendings[i] = rec
			return enrichPendingOverdue(rec, now), nil
		}
	}
	return ClaimPendingRecord{}, ErrNotFound
}

func (r *MemoryRepository) ListClaimDisputes(_ context.Context, filter OperationalFilter) ([]ClaimDisputeRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ClaimDisputeRecord, 0, len(r.disputes))
	for _, d := range r.disputes {
		if filter.SMFCode != "" && d.SMFCode != filter.SMFCode {
			continue
		}
		if filter.Status != "" && d.Status != filter.Status {
			continue
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (r *MemoryRepository) GetClaimDisputeByID(_ context.Context, id int64) (*ClaimDisputeRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, d := range r.disputes {
		if d.ID == id {
			cp := d
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) CreateClaimDispute(_ context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	if rec.Status == "" {
		rec.Status = "PROSES"
	}
	if rec.JumlahKasus <= 0 {
		rec.JumlahKasus = 1
	}
	r.disputes = append(r.disputes, rec)
	return rec, nil
}

func (r *MemoryRepository) UpdateClaimDispute(_ context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for i := range r.disputes {
		if r.disputes[i].ID == rec.ID {
			rec.CreatedAt = r.disputes[i].CreatedAt
			rec.UpdatedAt = now
			r.disputes[i] = rec
			return rec, nil
		}
	}
	return ClaimDisputeRecord{}, ErrNotFound
}

func cloneStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	cp := make([]string, len(in))
	copy(cp, in)
	return cp
}

func enrichDPJPQuery(q DPJPQueryRecord, slaHours int) DPJPQueryRecord {
	if slaHours <= 0 {
		slaHours = 48
	}
	if q.WaktuJawab != nil {
		dur := metrics.ComputeQueryDurationHours(q.WaktuQuery, *q.WaktuJawab)
		q.DurasiJam = &dur
		ok := metrics.QueryWithinSLA(q.WaktuQuery, *q.WaktuJawab, slaHours)
		q.TepatWaktu48j = &ok
	}
	q.OpsiJawaban = cloneStringSlice(q.OpsiJawaban)
	fakta := ""
	if q.FaktaKlinis != nil {
		fakta = *q.FaktaKlinis
	}
	q.EthicsWarnings = metrics.LintQueryNeutrality(q.Isu, fakta, q.OpsiJawaban)
	return q
}

func (r *MemoryRepository) ListDPJPQueries(_ context.Context, filter OperationalFilter, slaHours int) ([]DPJPQueryRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]DPJPQueryRecord, 0, len(r.dpjpQueries))
	for _, q := range r.dpjpQueries {
		if filter.SMFCode != "" && q.SMFCode != filter.SMFCode {
			continue
		}
		if filter.NoSEP != "" && q.NoSEP != filter.NoSEP {
			continue
		}
		inPeriod := dpjpInPeriod(q.WaktuQuery, filter.Tahun, filter.Bulan)
		if !inPeriod && q.WaktuJawab != nil {
			continue
		}
		q.OutsidePeriod = !inPeriod
		if claim := r.claims[q.NoSEP]; claim != nil {
			q.JenisRawat = claim.JenisRawat
		}
		out = append(out, enrichDPJPQuery(q, slaHours))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (r *MemoryRepository) GetDPJPQueryByID(_ context.Context, id int64, slaHours int) (*DPJPQueryRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, q := range r.dpjpQueries {
		if q.ID == id {
			if claim := r.claims[q.NoSEP]; claim != nil {
				q.JenisRawat = claim.JenisRawat
			}
			cp := enrichDPJPQuery(q, slaHours)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) CreateDPJPQuery(_ context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var parent *DPJPQueryRecord
	if rec.ParentQueryID != nil {
		for i := range r.dpjpQueries {
			q := &r.dpjpQueries[i]
			if q.ID == *rec.ParentQueryID && q.NoSEP == rec.NoSEP && q.SMFCode == rec.SMFCode {
				parent = q
				break
			}
		}
		if parent == nil {
			return DPJPQueryRecord{}, ErrNotFound
		}
		if parent.LatestVerification == nil || parent.LatestVerification.Outcome != DPJPReviewClarification {
			return DPJPQueryRecord{}, ErrInvalidState
		}
		if parent.FollowUpQueryID != nil {
			return DPJPQueryRecord{}, ErrConflict
		}
	}
	now := time.Now().UTC()
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	if rec.WaktuQuery.IsZero() {
		rec.WaktuQuery = now
	}
	rec = enrichDPJPQuery(rec, slaHours)
	if parent != nil {
		parent.FollowUpQueryID = &rec.ID
	}
	r.dpjpQueries = append(r.dpjpQueries, rec)
	return rec, nil
}

func (r *MemoryRepository) UpdateDPJPQuery(_ context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for i := range r.dpjpQueries {
		if r.dpjpQueries[i].ID == rec.ID {
			existing := r.dpjpQueries[i]
			rec.CreatedAt = existing.CreatedAt
			rec.DPJPAssignment = existing.DPJPAssignment
			rec.ParentQueryID, rec.FollowUpQueryID, rec.LatestVerification = existing.ParentQueryID, existing.FollowUpQueryID, existing.LatestVerification
			if existing.DPJPUserID != nil || existing.LatestVerification != nil {
				rec.WaktuJawab, rec.JawabanDPJP = existing.WaktuJawab, existing.JawabanDPJP
			}
			if existing.DPJPOpenedAt != nil || existing.LatestVerification != nil {
				rec.Isu, rec.FormatQuery, rec.FaktaKlinis = existing.Isu, existing.FormatQuery, existing.FaktaKlinis
				rec.OpsiJawaban, rec.EtikaNetralConfirmed = existing.OpsiJawaban, existing.EtikaNetralConfirmed
			}
			rec.UpdatedAt = now
			rec = enrichDPJPQuery(rec, slaHours)
			r.dpjpQueries[i] = rec
			return rec, nil
		}
	}
	return DPJPQueryRecord{}, ErrNotFound
}

func (r *MemoryRepository) ListCodingAudits(_ context.Context, filter OperationalFilter) ([]CodingAuditRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CodingAuditRecord, 0, len(r.codingAudits))
	matches := func(a CodingAuditRecord) bool {
		return (filter.SMFCode == "" || a.SMFCode == filter.SMFCode) &&
			(filter.Tahun == 0 || a.Tahun == filter.Tahun) && (filter.Bulan == nil || a.Bulan == *filter.Bulan)
	}
	for _, a := range r.codingAudits {
		if matches(a) {
			a.Source = "MANUAL"
			out = append(out, a)
		}
	}
	type key struct {
		tahun, bulan int
		smf, koder   string
	}
	groups := make(map[key]CodingAuditRecord)
	for _, row := range r.codingAuditCases {
		k := key{row.Tahun, row.Bulan, row.SMFCode, row.KodeKoder}
		a, ok := groups[k]
		if !ok {
			unmeasured := 0
			a = CodingAuditRecord{ID: -row.ID, Tahun: row.Tahun, Bulan: row.Bulan, KodeKoder: row.KodeKoder, SMFCode: row.SMFCode,
				Source: "SEP", CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, DampakBelumDinilai: &unmeasured}
		}
		if !row.MasukD05 || !matches(a) {
			continue
		}
		a.Sampel++
		if row.Hasil == AuditCorrect {
			a.Benar++
		}
		if row.Hasil == AuditCorrection {
			if row.TarifAwal == nil || row.TarifKoreksi == nil {
				(*a.DampakBelumDinilai)++
			} else if *row.TarifAwal != *row.TarifKoreksi {
				a.SalahBerdampakTarif++
			}
		}
		if row.ID < -a.ID {
			a.ID = -row.ID
		}
		if row.CreatedAt.Before(a.CreatedAt) {
			a.CreatedAt = row.CreatedAt
		}
		if row.UpdatedAt.After(a.UpdatedAt) {
			a.UpdatedAt = row.UpdatedAt
		}
		groups[k] = a
	}
	for _, a := range groups {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) CreateCodingAudit(_ context.Context, rec CodingAuditRecord) (CodingAuditRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	rec.Source = "MANUAL"
	for _, row := range r.codingAuditCases {
		if row.MasukD05 && row.sameGroup(rec) {
			return rec, ErrCodingAuditMixedSource
		}
	}
	for i := range r.codingAudits {
		a := r.codingAudits[i]
		if a.Tahun == rec.Tahun && a.Bulan == rec.Bulan && strings.EqualFold(a.KodeKoder, rec.KodeKoder) && a.SMFCode == rec.SMFCode {
			rec.ID, rec.KodeKoder = a.ID, a.KodeKoder
			rec.CreatedAt = a.CreatedAt
			rec.UpdatedAt = now
			r.codingAudits[i] = rec
			return rec, nil
		}
	}
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	r.codingAudits = append(r.codingAudits, rec)
	return rec, nil
}

func (c *memClaim) hasActiveIDRGGrouping() bool {
	return c.IDRGEKlaimSyncedAt != nil && !eklaim.InvalidIDRGCode(c.IDRGCode) &&
		(c.EKlaimCoding == nil || !c.EKlaimCoding.IDRG.Ungroupable())
}

func (c *memClaim) hasValidINACBGBaseline() bool {
	return !eklaim.InvalidINACBGCode(c.INACBGCode) && (c.EKlaimCoding == nil || !c.EKlaimCoding.INACBG.Ungroupable())
}

func idrgParallelBaselineForClaim(c *memClaim) IDRGParallelBaseline {
	baseline := IDRGParallelBaseline{
		NoSEP: c.NoSEP, SMFCode: c.SMFCode, JenisRawat: c.JenisRawat, TglPulang: c.TglPulang.Format(time.DateOnly),
		INACBGCode: c.INACBGCode, SeverityINACBG: c.SeverityINACBG, TarifINACBG: c.TarifINACBG,
	}
	if !c.hasValidINACBGBaseline() {
		baseline.SeverityINACBG = ""
		baseline.TarifINACBG = 0
	}
	return baseline
}

func (r *MemoryRepository) ListIDRGParallelCases(_ context.Context, filter DashboardFilter, noSEP string) ([]IDRGParallelRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]IDRGParallelRecord, 0, len(r.idrgParallels))
	for _, p := range r.idrgParallels {
		c := r.claims[p.NoSEP]
		if c == nil || !matchesClaimFilter(c, filter) || (noSEP != "" && noSEP != p.NoSEP) {
			continue
		}
		p.IDRGParallelBaseline = idrgParallelBaselineForClaim(c)
		p.setComparisons()
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (r *MemoryRepository) GetIDRGParallelDetail(_ context.Context, noSEP, smfScope string) (IDRGParallelDetail, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	c := r.claims[noSEP]
	if c == nil || (smfScope != "" && c.SMFCode != smfScope) {
		return IDRGParallelDetail{}, ErrNotFound
	}
	detail := IDRGParallelDetail{IDRGParallelBaseline: idrgParallelBaselineForClaim(c), Coding: c.EKlaimCoding}
	if c.hasActiveIDRGGrouping() {
		detail.EKlaim = &IDRGEKlaimGrouping{IDRGGrouping: c.IDRGGrouping, SyncedAt: *c.IDRGEKlaimSyncedAt}
	}
	populateIDRGParallel510x(&detail, c.EKlaimAuditFlags)
	for _, p := range r.idrgParallels {
		if p.NoSEP == noSEP {
			p.IDRGParallelBaseline = detail.IDRGParallelBaseline
			p.setComparisons()
			detail.Record = &p
			break
		}
	}
	return detail, nil
}

func (r *MemoryRepository) UpsertIDRGParallelCase(_ context.Context, rec IDRGParallelRecord, smfScope string) (IDRGParallelRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	c := r.claims[rec.NoSEP]
	if c == nil || (smfScope != "" && c.SMFCode != smfScope) {
		return IDRGParallelRecord{}, ErrNotFound
	}
	rec.IDRGParallelBaseline = idrgParallelBaselineForClaim(c)
	rec.setComparisons()
	if rec.Status == IDRGParallelReady && !rec.canCompare() {
		return IDRGParallelRecord{}, ErrInvalidState
	}

	now := time.Now().UTC()
	for i := range r.idrgParallels {
		if r.idrgParallels[i].NoSEP == rec.NoSEP {
			rec.ID = r.idrgParallels[i].ID
			rec.CreatedAt = r.idrgParallels[i].CreatedAt
			rec.UpdatedAt = now
			r.idrgParallels[i] = rec
			return rec, nil
		}
	}

	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	r.idrgParallels = append(r.idrgParallels, rec)
	return rec, nil
}
