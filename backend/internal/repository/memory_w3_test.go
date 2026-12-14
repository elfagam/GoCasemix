package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

func TestMemoryRepository_UpdateClaimFromEKlaimNonDestructiveAndOrdering(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	// Clear seeded claims for isolated test
	repo.claims = make(map[string]*memClaim)

	oldDate := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	newDate := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)

	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-OLD", TglPulang: oldDate, JenisRawat: "RI", SIMRSUpdatedAt: oldDate,
	})
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-NEW", TglPulang: newDate, JenisRawat: "RJ", SIMRSUpdatedAt: newDate,
	})

	// ListPendingEKlaimSEPs must prioritize newest TglPulang first.
	pending, err := repo.ListPendingEKlaimSEPs(ctx, 10)
	if err != nil {
		t.Fatalf("ListPendingEKlaimSEPs failed: %v", err)
	}
	if len(pending) != 2 || pending[0] != "SEP-NEW" || pending[1] != "SEP-OLD" {
		t.Fatalf("expected newest-first [SEP-NEW SEP-OLD], got %v", pending)
	}

	// Populate valid grouping + long strings to test rune truncation.
	sentAt := time.Date(2026, 4, 16, 9, 0, 0, 0, time.UTC)
	err = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP:          "SEP-NEW",
		KodeKoder:      strings.Repeat("A", 45),
		KelompokKasus:  strings.Repeat("B", 150),
		INACBGCode:     "Q-5-44-0",
		SeverityINACBG: "0",
		TarifINACBG:    250000,
		TglKirimKlaim:  &sentAt,
	}, false)
	if err != nil {
		t.Fatalf("UpdateClaimFromEKlaim failed: %v", err)
	}

	c := repo.claims["SEP-NEW"]
	if len([]rune(c.KodeKoder)) != 32 {
		t.Errorf("expected KodeKoder truncated to 32 runes, got %d", len([]rune(c.KodeKoder)))
	}
	if len([]rune(c.KelompokKasus)) != 120 {
		t.Errorf("expected KelompokKasus truncated to 120 runes, got %d", len([]rune(c.KelompokKasus)))
	}
	if c.SeverityINACBG != "0" || c.TarifINACBG != 250000 || c.StatusKlaim != "TERKIRIM" {
		t.Errorf("unexpected claim state: sev=%q tarif=%d status=%s", c.SeverityINACBG, c.TarifINACBG, c.StatusKlaim)
	}

	// Empty / partial update (simulating E2004 or ungrouped) must NOT overwrite existing values.
	if err := repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{NoSEP: "SEP-NEW"}, false); err != nil {
		t.Fatalf("non-destructive UpdateClaimFromEKlaim failed: %v", err)
	}
	if c.TarifINACBG != 250000 || c.INACBGCode != "Q-5-44-0" || c.SeverityINACBG != "0" || c.TglKirimKlaim == nil {
		t.Errorf("non-destructive update wiped fields: %+v", c)
	}
}

func TestMemoryRepository_QueryD14Workloads_LiveBridgeAndManualOverride(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	// Reset claims and coderWorkloads for deterministic D14 bridge test.
	repo.claims = make(map[string]*memClaim)
	repo.coderWorkloads = nil

	kirimDay1 := time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC)
	kirimDay2 := time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC)

	// 1. Live-only coder KDR-LIVE01: 2 RI + 1 RJ across 2 distinct active days in 2026-04.
	repo.claims["SEP-1"] = &memClaim{
		NoSEP: "SEP-1", TglPulang: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RI", KodeKoder: "KDR-LIVE01", TglKirimKlaim: &kirimDay1,
	}
	repo.claims["SEP-2"] = &memClaim{
		NoSEP: "SEP-2", TglPulang: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RI", KodeKoder: "KDR-LIVE01", TglKirimKlaim: &kirimDay2,
	}
	repo.claims["SEP-3"] = &memClaim{
		NoSEP: "SEP-3", TglPulang: time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RJ", KodeKoder: "KDR-LIVE01", TglKirimKlaim: &kirimDay2,
	}
	// Claim with empty KodeKoder must be ignored.
	repo.claims["SEP-EMPTY"] = &memClaim{
		NoSEP: "SEP-EMPTY", TglPulang: time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RI", KodeKoder: "   ",
	}

	// 2. Hybrid coder KDR-HYBRID: live claims (1 RI, 2 RJ) + manual override for jenjang/hari_kerja/pending/lembur (berkas_ri=0, berkas_rj=0 -> uses live counts).
	repo.claims["SEP-4"] = &memClaim{
		NoSEP: "SEP-4", TglPulang: time.Date(2026, 4, 3, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RI", KodeKoder: "KDR-HYBRID",
	}
	repo.claims["SEP-5"] = &memClaim{
		NoSEP: "SEP-5", TglPulang: time.Date(2026, 4, 4, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RJ", KodeKoder: "KDR-HYBRID",
	}
	repo.claims["SEP-6"] = &memClaim{
		NoSEP: "SEP-6", TglPulang: time.Date(2026, 4, 4, 0, 0, 0, 0, time.UTC),
		JenisRawat: "RJ", KodeKoder: "KDR-HYBRID",
	}
	_, _ = repo.UpsertCoderWorkload(ctx, CoderWorkloadRecord{
		Tahun: 2026, Bulan: 4, KodeKoder: "KDR-HYBRID",
		Jenjang: "SENIOR", HariKerja: 20, BerkasRI: 0, BerkasRJ: 0, PendingDijawab: 12, JamLembur: 4.5,
	})

	// 3. Manual-only coder KDR-MANUAL with explicit berkas counts.
	_, _ = repo.UpsertCoderWorkload(ctx, CoderWorkloadRecord{
		Tahun: 2026, Bulan: 4, KodeKoder: "KDR-MANUAL",
		Jenjang: "MADYA", HariKerja: 18, BerkasRI: 50, BerkasRJ: 120, PendingDijawab: 5, JamLembur: 2.0,
	})

	bulan4 := 4
	rows, err := repo.QueryD14Workloads(ctx, DashboardFilter{Tahun: 2026, Bulan: &bulan4})
	if err != nil {
		t.Fatalf("QueryD14Workloads failed: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 merged coders without duplicates, got %d: %+v", len(rows), rows)
	}

	byCode := make(map[string]metrics.D14WorkloadInput, len(rows))
	for _, r := range rows {
		byCode[r.KodeKoder] = r
	}

	live := byCode["KDR-LIVE01"]
	if live.Jenjang != "Koder E-Klaim" || live.HariKerja != 2 || live.BerkasRI != 2 || live.BerkasRJ != 1 {
		t.Errorf("unexpected KDR-LIVE01 row: %+v", live)
	}

	hybrid := byCode["KDR-HYBRID"]
	if hybrid.Jenjang != "SENIOR" || hybrid.HariKerja != 20 || hybrid.BerkasRI != 1 || hybrid.BerkasRJ != 2 || hybrid.PendingDijawab != 12 || hybrid.JamLembur != 4.5 {
		t.Errorf("unexpected KDR-HYBRID merged row: %+v", hybrid)
	}

	manual := byCode["KDR-MANUAL"]
	if manual.Jenjang != "MADYA" || manual.HariKerja != 18 || manual.BerkasRI != 50 || manual.BerkasRJ != 120 {
		t.Errorf("unexpected KDR-MANUAL row: %+v", manual)
	}

	d14 := metrics.ComputeD14(rows)
	if d14.TotalKoder != 3 || d14.TotalBerkasRI != 53 || d14.TotalBerkasRJ != 123 || d14.TotalBerkas != 176 {
		t.Errorf("unexpected ComputeD14 summary: %+v", d14)
	}
}
