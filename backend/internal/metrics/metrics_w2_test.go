package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/calendar"
)

func TestD03_UnitTestVectorAndPareto(t *testing.T) {
	// Vector D03 from metrics_d01_d14.md:
	// tgl_umpan_balik = 2027-01-08 (Friday), kategori MEDIS, no holidays next week
	// -> tenggat_telaah_dpjp = 2027-01-12 (Tuesday, +2 business days)
	// -> tenggat_internal = 2027-01-15 (Friday, +5 business days)
	// as_of_date = 2027-01-16 with tgl_selesai = NULL -> is_overdue = true
	cal := calendar.NewBusinessCalendar(nil, time.UTC)
	tglUmpanBalik := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)
	tenggatTelaah := cal.AddBusinessDays(tglUmpanBalik, 2)
	tenggatInternal := cal.AddBusinessDays(tglUmpanBalik, 5)

	if tenggatTelaah.Format("2006-01-02") != "2027-01-12" {
		t.Fatalf("tenggat_telaah_dpjp: got %s, want 2027-01-12", tenggatTelaah.Format("2006-01-02"))
	}
	if tenggatInternal.Format("2006-01-02") != "2027-01-15" {
		t.Fatalf("tenggat_internal: got %s, want 2027-01-15", tenggatInternal.Format("2006-01-02"))
	}

	asOf := time.Date(2027, 1, 16, 0, 0, 0, 0, time.UTC)
	if !IsPendingOverdue(tenggatInternal, nil, asOf) {
		t.Fatal("expected pending to be overdue on 2027-01-16")
	}
	if IsPendingOverdue(tenggatInternal, nil, time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected pending NOT overdue on exact deadline 2027-01-15")
	}

	doneDate := time.Date(2027, 1, 14, 0, 0, 0, 0, time.UTC)
	pendings := []D03PendingItem{
		{Kategori: "MEDIS", Penyebab: "INDIKASI_RANAP", UnitAsal: "RAWAT_INAP", SMFCode: "PENYAKIT_DALAM", NilaiKlaim: 12_000_000, TenggatInternal: tenggatInternal, TglSelesai: nil},
		{Kategori: "KODING", Penyebab: "KODE_DIAGNOSIS", UnitAsal: "CASEMIX", SMFCode: "BEDAH", NilaiKlaim: 8_000_000, TenggatInternal: time.Date(2027, 1, 13, 0, 0, 0, 0, time.UTC), TglSelesai: &doneDate},
	}
	disputes := []D03DisputeItem{
		{SMFCode: "BEDAH", TglAjukan: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Status: "PROSES", JumlahKasus: 1, NilaiDiajukan: 15_000_000}, // > 60 days
		{SMFCode: "ANAK", TglAjukan: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Status: "PROSES", JumlahKasus: 1, NilaiDiajukan: 5_000_000},    // 15 days
	}

	res := ComputeD03(pendings, disputes, asOf)
	if res.TotalPendingCount != 2 || res.TotalPendingNominal != 20_000_000 {
		t.Fatalf("unexpected pending totals: count=%d nominal=%d", res.TotalPendingCount, res.TotalPendingNominal)
	}
	if res.OpenPendingCount != 1 || res.OverduePendingCount != 1 {
		t.Fatalf("expected open=1 overdue=1, got open=%d overdue=%d", res.OpenPendingCount, res.OverduePendingCount)
	}
	if len(res.TopCauses) != 2 || res.TopCauses[0].Penyebab != "INDIKASI_RANAP" {
		t.Fatalf("expected top cause INDIKASI_RANAP first, got %+v", res.TopCauses)
	}
	assertFloatPtr(t, "top_cause[0].cum", res.TopCauses[0].KontribusiKumulatifPct, 60.00)
	assertFloatPtr(t, "top_cause[1].cum", res.TopCauses[1].KontribusiKumulatifPct, 100.00)
	if res.TotalDisputeCount != 2 || res.OpenDisputeOver60dCnt != 1 {
		t.Fatalf("expected dispute total=2 over60d=1, got total=%d over60d=%d", res.TotalDisputeCount, res.OpenDisputeOver60dCnt)
	}
}

func TestD03_ModulBPreventionAndResolutionMetrics(t *testing.T) {
	asOf := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC)
	d1Start := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	d1Done := time.Date(2027, 2, 5, 0, 0, 0, 0, time.UTC) // 4 days
	d2Start := time.Date(2027, 2, 2, 0, 0, 0, 0, time.UTC)
	d2Done := time.Date(2027, 2, 8, 0, 0, 0, 0, time.UTC) // 6 days

	pendings := []D03PendingItem{
		{
			Kategori:        "MEDIS",
			Penyebab:        "INDIKASI_RANAP",
			SMFCode:         "BEDAH",
			NilaiKlaim:      10_000_000,
			TglUmpanBalik:   d1Start,
			TenggatInternal: time.Date(2027, 2, 8, 0, 0, 0, 0, time.UTC),
			TglSelesai:      &d1Done,
			JenisPending:    "BEDA_TAFSIR",
			SumberPenyebab:  "INTERNAL",
			TitikPencegahan: "QUERY_DPJP",
		},
		{
			Kategori:        "KODING",
			Penyebab:        "KODE_DIAGNOSIS",
			SMFCode:         "PENYAKIT_DALAM",
			NominalMissing:  true, // Must still count in prevention metrics & avg resolution days!
			TglUmpanBalik:   d2Start,
			TenggatInternal: time.Date(2027, 2, 5, 0, 0, 0, 0, time.UTC),
			TglSelesai:      &d2Done,
			JenisPending:    "DIAGNOSIS",
			SumberPenyebab:  "INTERNAL",
			TitikPencegahan: "QUERY_DPJP",
		},
		{
			Kategori:        "ADMINISTRASI",
			Penyebab:        "BERKAS_KURANG",
			SMFCode:         "ANAK",
			NilaiKlaim:      4_000_000,
			TglUmpanBalik:   time.Date(2027, 2, 6, 0, 0, 0, 0, time.UTC),
			TenggatInternal: time.Date(2027, 2, 11, 0, 0, 0, 0, time.UTC),
			TglSelesai:      nil,
			JenisPending:    "KEKURANGAN_DOKUMEN",
			SumberPenyebab:  "EKSTERNAL",
			TitikPencegahan: "CEK_KELENGKAPAN_BERKAS",
		},
	}

	res := ComputeD03(pendings, nil, asOf)
	assertFloatPtr(t, "avg_lama_penyelesaian_hari", res.AvgLamaPenyelesaianHari, 5.00)

	if len(res.ByTitikPencegahan) != 2 || res.ByTitikPencegahan[0].TitikPencegahan != "QUERY_DPJP" || res.ByTitikPencegahan[0].Count != 2 {
		t.Fatalf("unexpected by_titik_pencegahan: %+v", res.ByTitikPencegahan)
	}
	if len(res.BySumberPenyebab) != 2 || res.BySumberPenyebab[0].SumberPenyebab != "INTERNAL" || res.BySumberPenyebab[0].Count != 2 {
		t.Fatalf("unexpected by_sumber_penyebab: %+v", res.BySumberPenyebab)
	}
	if len(res.ByJenisPending) != 3 {
		t.Fatalf("expected 3 jenis_pending buckets, got %+v", res.ByJenisPending)
	}
}

func TestD04_UnitTestVector5Buckets(t *testing.T) {
	// Vector D04 from metrics_d01_d14.md (as_of_date = 2027-07-10):
	// SEP-1 tgl_pulang=2027-06-10 -> 30d -> HIJAU
	// SEP-2 tgl_pulang=2027-06-09 -> 31d -> KUNING
	// SEP-3 tgl_pulang=2027-05-10 -> 61d -> ORANYE
	// SEP-4 tgl_pulang=2027-01-11 -> 180d -> MERAH
	// SEP-5 tgl_pulang=2027-01-10 -> 181d -> KEDALUWARSA
	asOf := time.Date(2027, 7, 10, 0, 0, 0, 0, time.UTC)
	th := DefaultD04Thresholds()

	claims := []D04RawClaim{
		{SMFCode: "PENYAKIT_DALAM", TglPulang: time.Date(2027, 6, 10, 0, 0, 0, 0, time.UTC), Count: 1, TarifINACBG: 1_000_000},
		{SMFCode: "PENYAKIT_DALAM", TglPulang: time.Date(2027, 6, 9, 0, 0, 0, 0, time.UTC), Count: 1, TarifINACBG: 2_000_000},
		{SMFCode: "BEDAH", TglPulang: time.Date(2027, 5, 10, 0, 0, 0, 0, time.UTC), Count: 1, TarifINACBG: 3_000_000},
		{SMFCode: "BEDAH", TglPulang: time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC), Count: 1, TarifINACBG: 4_000_000},
		{SMFCode: "ANAK", TglPulang: time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC), Count: 1, TarifINACBG: 5_000_000},
	}

	res := ComputeD04(claims, asOf, th)
	if res.TotalUnsentCount != 5 || res.TotalUnsentNominal != 15_000_000 {
		t.Fatalf("unexpected totals: count=%d nominal=%d", res.TotalUnsentCount, res.TotalUnsentNominal)
	}
	if res.Over60dCount != 3 || res.Over60dNominal != 12_000_000 {
		t.Fatalf("expected over60d count=3 nominal=12000000, got count=%d nominal=%d", res.Over60dCount, res.Over60dNominal)
	}

	wantBuckets := []struct {
		name    string
		count   int64
		nominal int64
	}{
		{BucketHijau, 1, 1_000_000},
		{BucketKuning, 1, 2_000_000},
		{BucketOranye, 1, 3_000_000},
		{BucketMerah, 1, 4_000_000},
		{BucketKedaluwarsa, 1, 5_000_000},
	}
	if len(res.Buckets) != 5 {
		t.Fatalf("expected 5 buckets, got %d", len(res.Buckets))
	}
	for i, w := range wantBuckets {
		b := res.Buckets[i]
		if b.Bucket != w.name || b.Count != w.count || b.Nominal != w.nominal {
			t.Fatalf("bucket[%d]: got %+v, want %+v", i, b, w)
		}
	}
	if res.Buckets[4].MaxDays != nil {
		t.Fatalf("expected KEDALUWARSA max_days=nil, got %v", *res.Buckets[4].MaxDays)
	}
}

func TestD05_UnitTestVector(t *testing.T) {
	// Vector D05: KDR-01 (sampel=30, benar=28, salah_berdampak_tarif=1)
	// Output: AkurasiPct = 93.33 (OFF_TARGET), RasioSalahBerdampakTarifPct = 3.33
	res := ComputeD05([]D05AuditRow{
		{KodeKoder: "KDR-01", SMFCode: "PENYAKIT_DALAM", Sampel: 30, Benar: 28, SalahBerdampakTarif: 1},
	}, 95.0)

	assertFloatPtr(t, "team_acc", res.AkurasiKodingTimPct, 93.33)
	if res.Status != StatusOffTarget {
		t.Fatalf("expected status OFF_TARGET, got %s", res.Status)
	}
	if len(res.ByKoder) != 1 {
		t.Fatalf("expected 1 koder, got %d", len(res.ByKoder))
	}
	assertFloatPtr(t, "koder.acc", res.ByKoder[0].AkurasiPct, 93.33)
	assertFloatPtr(t, "koder.salah_pct", res.ByKoder[0].RasioSalahBerdampakTarifPct, 3.33)
	if res.ByKoder[0].Status != StatusOffTarget {
		t.Fatalf("expected koder status OFF_TARGET, got %s", res.ByKoder[0].Status)
	}
}

func TestD06_UnitTestVectorAndFallback(t *testing.T) {
	// Vector D06:
	// 2 SEP paralel (tarif_inacbg=10_000_000, tarif_idrg_simulasi=9_200_000) + 1 SEP non-paralel (tarif_inacbg=5_000_000)
	// Output: CakupanParalelPct = 66.67, SelisihTarifIDRG = -800_000, DampakPersentasePct = -8.00
	res := ComputeD06([]D06RowInput{
		{
			SMFCode:               "PENYAKIT_DALAM",
			TotalSEP:              3,
			ParalelCount:          2,
			SumTarifINACBGParalel: 10_000_000,
			SumTarifIDRGSimulasi:  9_200_000,
		},
	}, true)

	if res.IDRGStatus != "ACTIVE" {
		t.Fatalf("expected ACTIVE, got %s", res.IDRGStatus)
	}
	assertFloatPtr(t, "cakupan_paralel_pct", res.CakupanParalelPct, 66.67)
	assertInt64Ptr(t, "selisih_tarif_idrg", res.SelisihTarifIDRG, -800_000)
	assertFloatPtr(t, "dampak_persentase_pct", res.DampakPersentasePct, -8.00)

	// Fallback scenario: ENABLE_IDRG=false and 0 parallel cases -> null selisih & dampak, INACTIVE_FALLBACK
	fb := ComputeD06([]D06RowInput{
		{SMFCode: "BEDAH", TotalSEP: 5, ParalelCount: 0, SumTarifINACBGParalel: 0, SumTarifIDRGSimulasi: 0},
	}, false)
	if fb.IDRGStatus != "INACTIVE_FALLBACK" {
		t.Fatalf("expected INACTIVE_FALLBACK, got %s", fb.IDRGStatus)
	}
	if fb.SelisihTarifIDRG != nil || fb.DampakPersentasePct != nil {
		t.Fatalf("expected nil selisih & dampak on fallback, got %v / %v", fb.SelisihTarifIDRG, fb.DampakPersentasePct)
	}

	// Narrative fallback text verification
	d05 := ComputeD05(nil, 95.0)
	d07 := ComputeD07([]D07RowInput{{SeverityINACBG: "II", SeverityIDRG: "NONE", Count: 5}}, false)
	nar := GenerateCodingIDRGNarrative(false, d05, fb, d07)
	foundFallbackText := false
	for _, b := range nar.Bullets {
		if strings.Contains(b, "Simulasi iDRG belum aktif") {
			foundFallbackText = true
			break
		}
	}
	if !foundFallbackText {
		t.Fatalf("expected fallback narrative text when ENABLE_IDRG=false, got bullets=%+v", nar.Bullets)
	}
}

func TestD07_UnitTestVectorSeverityDrop(t *testing.T) {
	// Vector D07: 10 SEP paralel: 3 drop (III->II, III->I, II->I), 6 same, 1 up (I->II)
	// Output: SeverityDropCount = 3, SeverityDropPct = 30.00
	res := ComputeD07([]D07RowInput{
		{SeverityINACBG: "III", SeverityIDRG: "II", Count: 1},
		{SeverityINACBG: "III", SeverityIDRG: "I", Count: 1},
		{SeverityINACBG: "II", SeverityIDRG: "I", Count: 1},
		{SeverityINACBG: "II", SeverityIDRG: "II", Count: 6},
		{SeverityINACBG: "I", SeverityIDRG: "II", Count: 1},
	}, true)

	if res.TotalParalel != 10 || res.SeverityDropCount != 3 {
		t.Fatalf("expected total=10 drop=3, got total=%d drop=%d", res.TotalParalel, res.SeverityDropCount)
	}
	assertFloatPtr(t, "severity_drop_pct", res.SeverityDropPct, 30.00)
}

func TestD08_UnitTestVector(t *testing.T) {
	// Vector D08:
	// Q1 answered in 24.0h (kode_berubah=true)
	// Q2 answered in 50.5h (kode_berubah=false)
	// Q3 unanswered (age 60h)
	// Output: KepatuhanSLAPct = 50.00, RataDurasiJam = 37.25, TerbukaLewat48jCount = 1, RasioKodeBerubahPct = 50.00
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	q1Ask := now.Add(-72 * time.Hour)
	q1Ans := q1Ask.Add(24 * time.Hour)
	q2Ask := now.Add(-80 * time.Hour)
	q2Ans := q2Ask.Add(50*time.Hour + 30*time.Minute)
	q3Ask := now.Add(-60 * time.Hour)
	tTrue, tFalse := true, false

	res := ComputeD08([]D08QueryItem{
		{KodeDPJP: "DPJP-PD-01", SMFCode: "PENYAKIT_DALAM", WaktuQuery: q1Ask, WaktuJawab: &q1Ans, KodeBerubah: &tTrue},
		{KodeDPJP: "DPJP-PD-01", SMFCode: "PENYAKIT_DALAM", WaktuQuery: q2Ask, WaktuJawab: &q2Ans, KodeBerubah: &tFalse},
		{KodeDPJP: "DPJP-BD-01", SMFCode: "BEDAH", WaktuQuery: q3Ask, WaktuJawab: nil, KodeBerubah: nil},
	}, 48, now)

	if res.TotalQuery != 3 || res.TerjawabCount != 2 || res.TepatWaktuSLACount != 1 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	assertFloatPtr(t, "kepatuhan_sla_pct", res.KepatuhanSLAPct, 50.00)
	assertFloatPtr(t, "rata_durasi_jam", res.RataDurasiJam, 37.25)
	if res.TerbukaLewat48jCount != 1 {
		t.Fatalf("expected terbuka_lewat_48j_count=1, got %d", res.TerbukaLewat48jCount)
	}
	assertFloatPtr(t, "rasio_kode_berubah_pct", res.RasioKodeBerubahPct, 50.00)
}

func TestD08ChecksExactSLAAndSeparatesBacklogOutsidePeriod(t *testing.T) {
	start := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	exact := start.Add(48 * time.Hour)
	late := exact.Add(10 * time.Second)
	rounded := ComputeQueryDurationHours(start, late)
	res := ComputeD08([]D08QueryItem{
		{WaktuQuery: start, WaktuJawab: &exact},
		{WaktuQuery: start, WaktuJawab: &late, DurasiJam: &rounded},
		{WaktuQuery: start.Add(-72 * time.Hour), OutsidePeriod: true, KodeDPJP: "OLD"},
	}, 48, late)
	if rounded != 48 || res.TotalQuery != 2 || res.TepatWaktuSLACount != 1 ||
		res.OpenBacklogCount != 1 || res.TerbukaLewat48jCount != 1 || len(res.ByDPJP) != 1 {
		t.Fatalf("rounding or cross-period backlog affected compliance: %+v", res)
	}
}

func TestD03AndD04UseWITACalendarMidnight(t *testing.T) {
	deadline := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	midnightWITA := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
	if IsPendingOverdue(deadline, nil, midnightWITA.Add(-time.Second)) ||
		!IsPendingOverdue(deadline, nil, midnightWITA) {
		t.Fatal("pending should become overdue precisely at WITA midnight after its deadline")
	}
	result := ComputeD04([]D04RawClaim{
		{TglPulang: deadline, Count: 2, TarifINACBG: 20},
		{TglPulang: deadline.AddDate(0, 0, 2), Count: 3, TarifINACBG: 30},
	}, midnightWITA, DefaultD04Thresholds())
	if result.AsOfDate != "2026-12-12" || result.FutureDischargeCount != 3 ||
		result.TotalUnsentCount != 2 || result.TotalUnsentNominal != 20 || result.Buckets[0].Count != 2 {
		t.Fatalf("unexpected WITA aging and future-discharge anomaly: %+v", result)
	}
}

func TestWatchlistEvaluator_AllRules(t *testing.T) {
	targets := DefaultTargets()
	pendingPct := 8.5
	accPct := 92.0
	resumePct := 85.0

	wl := EvaluateWatchlist(WatchlistInput{
		D01:     D01Result{EverPendingPct: &pendingPct, EverPendingSEP: 17, SubmittedSEP: 200},
		D03:     D03Result{OverduePendingCount: 3, OpenDisputeOver60dCnt: 2},
		D04:     D04Result{Over60dCount: 4, Over60dNominal: 35_000_000},
		D05:     D05Result{AkurasiKodingTimPct: &accPct, SalahBerdampakTarif: 2, TotalSampel: 50},
		D08:     D08Result{TerbukaLewat48jCount: 2},
		D12:     D12Result{KepatuhanResume24JamPct: &resumePct},
		Targets: targets,
	})

	if len(wl.Items) != 7 {
		t.Fatalf("expected all 7 watchlist rules triggered, got %d: %+v", len(wl.Items), wl.Items)
	}
	if wl.TotalCritical != 3 || wl.TotalWarning != 4 {
		t.Fatalf("expected 3 critical & 4 warning, got critical=%d warning=%d", wl.TotalCritical, wl.TotalWarning)
	}
	if wl.Items[0].Severity != SeverityCritical {
		t.Fatalf("expected CRITICAL items sorted first, got %s", wl.Items[0].Severity)
	}
}
