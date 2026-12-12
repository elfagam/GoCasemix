package metrics

import "testing"

func assertFloatPtr(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %.2f", name, want)
	}
	if *got != want {
		t.Fatalf("%s: got %.4f, want %.4f", name, *got, want)
	}
}

func assertInt64Ptr(t *testing.T, name string, got *int64, want int64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %d", name, want)
	}
	if *got != want {
		t.Fatalf("%s: got %d, want %d", name, *got, want)
	}
}

// TestVector_D01 verifies exact numbers from metrics_d01_d14.md Section 2 (D01).
func TestVector_D01(t *testing.T) {
	targets := DefaultTargets()

	// Vector: 100 SEP terkirim (tarif=500_000_000, disetujui=460_000_000, 4 PENDING, 10 BELUM_KIRIM); audit sampel=40, benar=39
	res := ComputeD01(D01Input{
		TotalSEP:            110,
		SubmittedSEP:        100,
		PendingSEP:          4,
		TotalTarifDiajukan:  500_000_000,
		TotalNilaiDisetujui: 460_000_000,
		AuditSampel:         40,
		AuditBenar:          39,
	}, targets)

	assertFloatPtr(t, "RasioPersetujuanPct", res.RasioPersetujuanPct, 92.00)
	assertFloatPtr(t, "RasioPendingPct", res.RasioPendingPct, 4.00)
	if res.RasioPendingStatus != StatusOnTarget {
		t.Fatalf("RasioPendingStatus: got %s, want %s", res.RasioPendingStatus, StatusOnTarget)
	}
	assertFloatPtr(t, "AkurasiKodingTimPct", res.AkurasiKodingTimPct, 97.50)
	if res.AkurasiKodingStatus != StatusOnTarget {
		t.Fatalf("AkurasiKodingStatus: got %s, want %s", res.AkurasiKodingStatus, StatusOnTarget)
	}

	// Edge case: 0 SEP terkirim -> RasioPersetujuanPct = nil, RasioPendingPct = nil
	zero := ComputeD01(D01Input{TotalSEP: 5, SubmittedSEP: 0}, targets)
	if zero.RasioPersetujuanPct != nil || zero.RasioPendingPct != nil {
		t.Fatalf("expected nil ratios when 0 SEP submitted, got approval=%v pending=%v",
			zero.RasioPersetujuanPct, zero.RasioPendingPct)
	}
	if zero.RasioPendingStatus != StatusNoData {
		t.Fatalf("expected NO_DATA, got %s", zero.RasioPendingStatus)
	}
}

// TestVector_D02 verifies exact numbers from metrics_d01_d14.md Section 2 (D02).
func TestVector_D02(t *testing.T) {
	res := ComputeD02([]D02RawRow{
		{Tahun: 2027, Bulan: 1, StatusKlaim: "LAYAK", Count: 80, Nominal: 400_000_000},
		{Tahun: 2027, Bulan: 1, StatusKlaim: "PENDING", Count: 10, Nominal: 50_000_000},
		{Tahun: 2027, Bulan: 1, StatusKlaim: "DISPUTE", Count: 5, Nominal: 25_000_000},
		{Tahun: 2027, Bulan: 1, StatusKlaim: "BELUM_KIRIM", Count: 5, Nominal: 25_000_000},
	})

	if len(res.Months) != 1 {
		t.Fatalf("expected 1 month, got %d", len(res.Months))
	}
	jan := res.Months[0]
	if jan.TotalSEP != 100 {
		t.Fatalf("TotalSEP: got %d, want 100", jan.TotalSEP)
	}
	assertFloatPtr(t, "LAYAK", jan.Statuses["LAYAK"].ProporsiPct, 80.00)
	assertFloatPtr(t, "PENDING", jan.Statuses["PENDING"].ProporsiPct, 10.00)
	assertFloatPtr(t, "DISPUTE", jan.Statuses["DISPUTE"].ProporsiPct, 5.00)
	assertFloatPtr(t, "BELUM_KIRIM", jan.Statuses["BELUM_KIRIM"].ProporsiPct, 5.00)
}

// TestVector_D09 verifies exact numbers from metrics_d01_d14.md Section 2 (D09).
func TestVector_D09(t *testing.T) {
	res := ComputeD09([]D09GroupInput{
		{
			SMFCode:        "BEDAH",
			KelompokKasus:  "Prosedur Bedah Mayor",
			TotalSEP:       4,
			SumTarifINACBG: 40_000_000,
			SumBiayaRiil:   50_000_000,
		},
	})

	if res.TotalCostGap != -10_000_000 {
		t.Fatalf("CostGap: got %d, want -10000000", res.TotalCostGap)
	}
	assertFloatPtr(t, "CostCoverageRatioPct", res.CostCoverageRatioPct, 80.00)
	assertInt64Ptr(t, "CostGapPerKasus", res.CostGapPerKasus, -2_500_000)

	if len(res.BySMF) != 1 || res.BySMF[0].CostGap != -10_000_000 {
		t.Fatalf("unexpected BySMF: %+v", res.BySMF)
	}
}

// TestVector_D11 verifies exact numbers from metrics_d01_d14.md Section 2 (D11).
func TestVector_D11(t *testing.T) {
	// 5 pasien RI: LOS [3, 5, 10, 12, 15] (ambang strict > 10), 1 pasien readmisi
	res := ComputeD11FromEpisodes(
		"PENYAKIT_DALAM",
		[]int{3, 5, 10, 12, 15},
		[]bool{false, false, false, true, false},
		10,
	)

	assertFloatPtr(t, "ALOS", res.ALOS, 9.00)
	assertFloatPtr(t, "ProporsiLOSPanjangPct", res.ProporsiLOSPanjangPct, 40.00)
	assertFloatPtr(t, "TingkatReadmisi30HariPct", res.TingkatReadmisi30HariPct, 20.00)
}

// TestVector_D12 verifies exact numbers from metrics_d01_d14.md Section 2 (D12).
func TestVector_D12(t *testing.T) {
	res := ComputeD12([]D12SMFInput{
		{
			SMFCode:        "ANAK",
			Resume24hCount: 18,
			EligibleCount:  20,
		},
	}, 90.0)

	assertFloatPtr(t, "KepatuhanResume24JamPct", res.KepatuhanResume24JamPct, 90.00)
	if res.Status != StatusOnTarget {
		t.Fatalf("Status: got %s, want %s", res.Status, StatusOnTarget)
	}
}

func TestMath_SafeDivAndHalfUpRounding(t *testing.T) {
	if SafeDivPct(10, 0) != nil || SafeDivAvg(10, 0) != nil || SafeDivInt64(10, 0) != nil {
		t.Fatal("SafeDiv functions MUST return nil on division by zero")
	}
	if got := RoundHalfUp2(1.005); got != 1.01 {
		t.Fatalf("RoundHalfUp2(1.005) = %.4f, want 1.01", got)
	}
	if got := RoundHalfUp2(-1.005); got != -1.01 {
		t.Fatalf("RoundHalfUp2(-1.005) = %.4f, want -1.01", got)
	}
	if got := FormatIDR(-10_000_000); got != "-Rp 10.000.000" {
		t.Fatalf("FormatIDR(-10000000) = %q", got)
	}
}

func TestNarratives_Deterministic(t *testing.T) {
	d01 := ComputeD01(D01Input{
		TotalSEP: 100, SubmittedSEP: 100, PendingSEP: 8,
		TotalTarifDiajukan: 500_000_000, TotalNilaiDisetujui: 450_000_000,
		AuditSampel: 50, AuditBenar: 48,
	}, DefaultTargets())
	n1 := GenerateSummaryNarrative(d01, 2)
	if n1.Severity != SeverityCritical || len(n1.Bullets) == 0 {
		t.Fatalf("expected CRITICAL summary narrative, got %+v", n1)
	}

	d09 := ComputeD09([]D09GroupInput{{SMFCode: "BEDAH", TotalSEP: 4, SumTarifINACBG: 40_000_000, SumBiayaRiil: 50_000_000}})
	d11 := ComputeD11FromEpisodes("BEDAH", []int{3, 5, 10, 12, 15}, []bool{false, false, false, true, false}, 10)
	n2 := GenerateCostAnalysisNarrative(d09, d11)
	if n2.Severity != SeverityCritical || len(n2.Bullets) < 2 {
		t.Fatalf("expected CRITICAL cost narrative, got %+v", n2)
	}

	d12 := ComputeD12([]D12SMFInput{{SMFCode: "ANAK", Resume24hCount: 18, EligibleCount: 20}}, 90.0)
	n3 := GenerateDocumentationNarrative(d12)
	if n3.Severity != SeverityOK || len(n3.Bullets) == 0 {
		t.Fatalf("expected OK documentation narrative, got %+v", n3)
	}
}
