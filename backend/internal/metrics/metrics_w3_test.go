package metrics

import (
	"testing"
	"time"
)

func TestComputeD10_PRDVector(t *testing.T) {
	// PRD Unit Test Vector D10:
	// total_diajukan=1_000_000_000, total_disetujui_ba=950_000_000, total_dibayar=500_000_000,
	// tgl_ba=2027-02-01, payment_due_days_after_ba=15, as_of_date=2027-02-20.
	// Expected: SelisihPengajuanBA=50_000_000, PiutangBerjalan=450_000_000,
	// TglJatuhTempo=2027-02-16, StatusJatuhTempo=LEWAT_JATUH_TEMPO, HariTerlambat=4.
	tglBA := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)

	res := ComputeD10([]D10PeriodInput{
		{
			ID:                1,
			Tahun:             2027,
			Bulan:             1,
			Status:            "VERIFIED_KEU",
			TglBA:             &tglBA,
			TotalDiajukan:     1_000_000_000,
			TotalDisetujuiBA:  950_000_000,
			TotalDibayar:      500_000_000,
			PenjelasanSelisih: "Koreksi 3 berkas pending medis hasil verifikasi BA",
		},
	}, 15, asOf)

	if res.TotalSelisihBA != 50_000_000 {
		t.Fatalf("TotalSelisihBA = %d, want 50000000", res.TotalSelisihBA)
	}
	if res.TotalPiutang != 450_000_000 {
		t.Fatalf("TotalPiutang = %d, want 450000000", res.TotalPiutang)
	}
	if res.OverduePiutangCount != 1 || res.OverduePiutangNominal != 450_000_000 {
		t.Fatalf("Overdue = (%d, %d), want (1, 450000000)", res.OverduePiutangCount, res.OverduePiutangNominal)
	}
	// 500_000_000 / 950_000_000 * 100 = 52.63157... -> 52.63
	if res.RasioRealisasiBayarPct == nil || *res.RasioRealisasiBayarPct != 52.63 {
		t.Fatalf("RasioRealisasiBayarPct = %v, want 52.63", res.RasioRealisasiBayarPct)
	}

	if len(res.Periods) != 1 {
		t.Fatalf("len(Periods) = %d, want 1", len(res.Periods))
	}
	p := res.Periods[0]
	if p.SelisihBA != 50_000_000 || p.Piutang != 450_000_000 {
		t.Fatalf("period selisih/piutang = (%d, %d), want (50000000, 450000000)", p.SelisihBA, p.Piutang)
	}
	if p.TglJatuhTempo == nil || *p.TglJatuhTempo != "2027-02-16" {
		t.Fatalf("TglJatuhTempo = %v, want 2027-02-16", p.TglJatuhTempo)
	}
	if p.StatusJatuhTempo != DueStatusLewatJatuhTempo || !p.IsOverdue || p.HariTerlambat != 4 {
		t.Fatalf("due status = (%s, overdue=%v, days=%d), want (LEWAT_JATUH_TEMPO, true, 4)",
			p.StatusJatuhTempo, p.IsOverdue, p.HariTerlambat)
	}

	nar := GenerateReconciliationNarrative(res)
	if nar.Severity != SeverityCritical {
		t.Fatalf("narrative severity = %s, want CRITICAL", nar.Severity)
	}
}

func TestComputeD10_EdgeCases(t *testing.T) {
	asOf := time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)
	baPaid := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	baOnTime := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

	res := ComputeD10([]D10PeriodInput{
		{ID: 1, Tahun: 2027, Bulan: 1, Status: "APPROVED_CMX", TglBA: &baPaid, TotalDiajukan: 100_000_000, TotalDisetujuiBA: 100_000_000, TotalDibayar: 100_000_000},
		{ID: 2, Tahun: 2027, Bulan: 2, Status: "DRAFT", TglBA: &baOnTime, TotalDiajukan: 200_000_000, TotalDisetujuiBA: 200_000_000, TotalDibayar: 0},
		{ID: 3, Tahun: 2027, Bulan: 3, Status: "DRAFT", TglBA: nil, TotalDiajukan: 50_000_000, TotalDisetujuiBA: 0, TotalDibayar: 0},
	}, 15, asOf)

	if res.Periods[0].StatusJatuhTempo != DueStatusLunas || res.Periods[0].IsOverdue {
		t.Fatalf("period 1 should be LUNAS, got %+v", res.Periods[0])
	}
	if res.Periods[1].StatusJatuhTempo != DueStatusBelumJatuhTempo || res.Periods[1].IsOverdue {
		t.Fatalf("period 2 should be BELUM_JATUH_TEMPO, got %+v", res.Periods[1])
	}
	if res.Periods[2].StatusJatuhTempo != DueStatusMenungguBA || res.Periods[2].TglJatuhTempo != nil {
		t.Fatalf("period 3 should be MENUNGGU_BA, got %+v", res.Periods[2])
	}

	// Empty input -> RasioRealisasiBayarPct must be nil
	empty := ComputeD10(nil, 15, asOf)
	if empty.RasioRealisasiBayarPct != nil {
		t.Fatalf("empty RasioRealisasiBayarPct = %v, want nil", *empty.RasioRealisasiBayarPct)
	}
	if nar := GenerateReconciliationNarrative(empty); nar.Severity != SeverityOK {
		t.Fatalf("empty narrative severity = %s, want OK", nar.Severity)
	}
}

func TestComputeD13_PRDVector(t *testing.T) {
	// PRD Unit Test Vector D13:
	// as_of_date=2027-03-01, early_warning_days=14:
	// T1 (tenggat=2027-02-25, TERBUKA, 10_000_000)
	// T2 (tenggat=2027-03-10, PROSES, 5_000_000)
	// T3 (tenggat=2027-03-20, SELESAI, 8_000_000)
	// Expected: TotalTemuanTerbuka=2, TemuanLewatTenggat=1, TemuanSegeraJatuhTempo=1, TotalNilaiDampakTerbuka=15_000_000.
	asOf := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

	res := ComputeD13([]D13FindingInput{
		{ID: 1, KodeTemuan: "TMN-001", Tanggal: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), Sumber: "SPI", Kategori: "KODING", NilaiDampak: 10_000_000, Tenggat: time.Date(2027, 2, 25, 0, 0, 0, 0, time.UTC), Status: "TERBUKA"},
		{ID: 2, KodeTemuan: "TMN-002", Tanggal: time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC), Sumber: "BPJS", Kategori: "SINYAL_FRAUD", NilaiDampak: 5_000_000, Tenggat: time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC), Status: "PROSES"},
		{ID: 3, KodeTemuan: "TMN-003", Tanggal: time.Date(2027, 2, 15, 0, 0, 0, 0, time.UTC), Sumber: "INTERNAL", Kategori: "ADMINISTRASI", NilaiDampak: 8_000_000, Tenggat: time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC), Status: "SELESAI"},
	}, 14, asOf)

	if res.TotalTemuan != 3 || res.TerbukaCount != 2 || res.SelesaiCount != 1 {
		t.Fatalf("counts = (%d, %d, %d), want (3, 2, 1)", res.TotalTemuan, res.TerbukaCount, res.SelesaiCount)
	}
	if res.LewatTenggatCount != 1 {
		t.Fatalf("LewatTenggatCount = %d, want 1", res.LewatTenggatCount)
	}
	if res.PeringatanDiniCount != 1 {
		t.Fatalf("PeringatanDiniCount = %d, want 1", res.PeringatanDiniCount)
	}
	if res.TotalNilaiDampakTerbuka != 15_000_000 {
		t.Fatalf("TotalNilaiDampakTerbuka = %d, want 15000000", res.TotalNilaiDampakTerbuka)
	}
	if len(res.BySumber) != 3 {
		t.Fatalf("len(BySumber) = %d, want 3", len(res.BySumber))
	}
	// Sorted by NilaiDampakTerbuka DESC -> SPI (10M), BPJS (5M), INTERNAL (0)
	if res.BySumber[0].Sumber != "SPI" || res.BySumber[0].NilaiDampakTerbuka != 10_000_000 {
		t.Fatalf("BySumber[0] = %+v, want SPI 10M", res.BySumber[0])
	}
}

func TestComputeD14_PRDVector(t *testing.T) {
	// PRD Unit Test Vector D14:
	// KDR-02: hari_kerja=20, berkas_ri=120, berkas_rj=380, pending_dijawab=15, jam_lembur=6.50
	// Expected: RataBerkasRIPerHari=6.00, RataBerkasRJPerHari=19.00, RataTotalBerkasPerHari=25.00, TotalJamLembur=6.50.
	res := ComputeD14([]D14WorkloadInput{
		{
			KodeKoder:      "KDR-02",
			Jenjang:        "SENIOR",
			HariKerja:      20,
			BerkasRI:       120,
			BerkasRJ:       380,
			PendingDijawab: 15,
			JamLembur:      6.50,
		},
	})

	if res.TotalKoder != 1 || res.TotalBerkas != 500 || res.TotalJamLembur != 6.50 {
		t.Fatalf("totals = (%d, %d, %.2f), want (1, 500, 6.50)", res.TotalKoder, res.TotalBerkas, res.TotalJamLembur)
	}
	if res.RataBerkasPerHariTim == nil || *res.RataBerkasPerHariTim != 25.00 {
		t.Fatalf("RataBerkasPerHariTim = %v, want 25.00", res.RataBerkasPerHariTim)
	}
	c := res.ByKoder[0]
	if c.RataBerkasRIPerHari == nil || *c.RataBerkasRIPerHari != 6.00 {
		t.Fatalf("RataBerkasRIPerHari = %v, want 6.00", c.RataBerkasRIPerHari)
	}
	if c.RataBerkasRJPerHari == nil || *c.RataBerkasRJPerHari != 19.00 {
		t.Fatalf("RataBerkasRJPerHari = %v, want 19.00", c.RataBerkasRJPerHari)
	}
	if c.RataTotalBerkasPerHari == nil || *c.RataTotalBerkasPerHari != 25.00 {
		t.Fatalf("RataTotalBerkasPerHari = %v, want 25.00", c.RataTotalBerkasPerHari)
	}

	// Zero hari_kerja edge case -> nil averages (no NaN/Inf)
	zero := ComputeD14([]D14WorkloadInput{{KodeKoder: "KDR-00", HariKerja: 0, BerkasRI: 10}})
	if zero.ByKoder[0].RataTotalBerkasPerHari != nil {
		t.Fatalf("expected nil RataTotalBerkasPerHari when hari_kerja=0")
	}

	// Narrative test
	d13 := ComputeD13([]D13FindingInput{
		{ID: 1, Sumber: "SPI", NilaiDampak: 10_000_000, Tenggat: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), Status: "TERBUKA"},
	}, 14, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC))
	nar := GenerateAuditHRNarrative(d13, res)
	if nar.Severity != SeverityCritical || len(nar.Bullets) < 2 {
		t.Fatalf("unexpected narrative: %+v", nar)
	}
}
