package repository

import (
	"context"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

func TestMemoryRepository_EKlaim510xPersistenceAndUngroupableClear(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	const sep = "1801R0010526V005103"

	if err := repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP:      sep,
		SMFCode:    "INTERNA",
		JenisRawat: "RI",
		TglPulang:  time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("UpsertClaimFromSIMRS: %v", err)
	}

	// 1. First sync: Ungroupable iDRG 3615229 + TB without SITB -> persists ungroupable code & audit flags
	diagTB := "A16.2"
	ungroupableRes := eklaim.EKlaimGroupingResult{
		NoSEP: sep,
		Coding: eklaim.ClaimCoding{
			IDRGDiagnoses: &diagTB,
			IDRG: &eklaim.GroupingSummary{
				Code:                  "3615229",
				State:                 eklaim.GroupingUngroupable,
				UngroupableReasonCode: "3615229",
			},
		},
	}
	if err := repo.SaveClaimIDRGFromEKlaim(ctx, ungroupableRes, ""); err != nil {
		t.Fatalf("SaveClaimIDRGFromEKlaim ungroupable: %v", err)
	}

	detail, err := repo.GetIDRGParallelDetail(ctx, sep, "")
	if err != nil {
		t.Fatalf("GetIDRGParallelDetail: %v", err)
	}
	if detail.UngroupableInfo == nil || detail.UngroupableInfo.Code != "3615229" {
		t.Fatalf("expected UngroupableInfo for 3615229, got %+v", detail.UngroupableInfo)
	}
	if len(detail.AuditFlags) < 2 {
		t.Fatalf("expected AUDIT_TB_SITB + AUDIT_IDRG_UNGROUPABLE flags, got %+v", detail.AuditFlags)
	}
	if c := repo.claims[sep]; c.IDRGUngroupableCode == nil || *c.IDRGUngroupableCode != "3615229" {
		t.Fatalf("expected memClaim.IDRGUngroupableCode=3615229, got %v", c.IDRGUngroupableCode)
	}

	// 2. Subsequent sync: valid iDRG with KRIS weight & Top-Up clears idrg_ungroupable_code to nil
	validCode := "04102"
	validTarif := int64(9100000)
	topupTotal := int64(2500000)
	resolvedRes := eklaim.EKlaimGroupingResult{
		NoSEP:             sep,
		IDRGFromEKlaim:    true,
		IDRGCode:          &validCode,
		TarifIDRGSimulasi: &validTarif,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{
				Code:             validCode,
				State:            eklaim.GroupingAvailable,
				CostWeight:       "1.2500",
				KRISCostWeight:   "1.3100",
				TotalCostWeight:  "1.5600",
				TopupTotalTariff: &topupTotal,
			},
			Clinical: &eklaim.ClinicalIndicators{
				SITBNoRegisterPresent: true,
				SITBValidated:         true,
			},
		},
	}
	if err := repo.UpdateClaimFromEKlaim(ctx, resolvedRes, true); err != nil {
		t.Fatalf("UpdateClaimFromEKlaim resolved: %v", err)
	}

	c := repo.claims[sep]
	if c.IDRGUngroupableCode != nil {
		t.Fatalf("expected IDRGUngroupableCode cleared to nil, got %q", *c.IDRGUngroupableCode)
	}
	if c.IDRGCostWeight == nil || *c.IDRGCostWeight != "1.2500" ||
		c.IDRGKRISCostWeight == nil || *c.IDRGKRISCostWeight != "1.3100" ||
		c.IDRGTotalCostWeight == nil || *c.IDRGTotalCostWeight != "1.5600" ||
		c.IDRGTopupTotalTarif != 2500000 {
		t.Fatalf("expected 5.10.x weights & topup persisted, got cw=%v kris=%v total=%v topup=%d",
			c.IDRGCostWeight, c.IDRGKRISCostWeight, c.IDRGTotalCostWeight, c.IDRGTopupTotalTarif)
	}

	detail2, err := repo.GetIDRGParallelDetail(ctx, sep, "")
	if err != nil {
		t.Fatalf("GetIDRGParallelDetail after resolve: %v", err)
	}
	if detail2.UngroupableInfo != nil {
		t.Fatalf("expected UngroupableInfo=nil after valid grouping, got %+v", detail2.UngroupableInfo)
	}

	// 3. Optional P2 UpdateBPJSClaimStatus
	if err := repo.UpdateBPJSClaimStatus(ctx, sep, "final", "INTERNA"); err != nil {
		t.Fatalf("UpdateBPJSClaimStatus: %v", err)
	}
	if c.BPJSClaimStatus != "final" || c.BPJSClaimStatusSyncedAt == nil {
		t.Fatalf("expected BPJSClaimStatus=final and synced timestamp, got %q / %v", c.BPJSClaimStatus, c.BPJSClaimStatusSyncedAt)
	}
}

func TestMemoryRepository_QueryEKlaim510xSummary(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	bulan5 := 5

	// Claim 1: INTERNA, RI, May 2026 — Ungroupable 3615229 + TB without SITB
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-510X-1", SMFCode: "INTERNA", JenisRawat: "RI",
		TglPulang: time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC),
	})
	diagTB := "A16.2"
	_ = repo.SaveClaimIDRGFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-510X-1",
		Coding: eklaim.ClaimCoding{
			IDRGDiagnoses: &diagTB,
			IDRG: &eklaim.GroupingSummary{
				Code:                  "3615229",
				State:                 eklaim.GroupingUngroupable,
				UngroupableReasonCode: "3615229",
			},
		},
	}, "")

	// Claim 2: BEDAH, RI, May 2026 — Valid iDRG with Top-Up 4,500,000 + KRIS weight
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-510X-2", SMFCode: "BEDAH", JenisRawat: "RI",
		TglPulang: time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC),
	})
	code2 := "04102"
	tarif2 := int64(12000000)
	topup2 := int64(4500000)
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-510X-2", IDRGFromEKlaim: true, IDRGCode: &code2, TarifIDRGSimulasi: &tarif2,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{
				Code:             code2,
				State:            eklaim.GroupingAvailable,
				CostWeight:       "1.2000",
				KRISCostWeight:   "1.3000",
				TotalCostWeight:  "1.5000",
				TopupTotalTariff: &topup2,
			},
		},
	}, true)

	// Claim 3: BEDAH, RJ, May 2026 — Valid iDRG with Top-Up 1,250,000 + KRIS weight
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-510X-3", SMFCode: "BEDAH", JenisRawat: "RJ",
		TglPulang: time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC),
	})
	code3 := "05101"
	tarif3 := int64(2500000)
	topup3 := int64(1250000)
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-510X-3", IDRGFromEKlaim: true, IDRGCode: &code3, TarifIDRGSimulasi: &tarif3,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{
				Code:             code3,
				State:            eklaim.GroupingAvailable,
				CostWeight:       "0.8000",
				KRISCostWeight:   "0.9000",
				TotalCostWeight:  "1.1000",
				TopupTotalTariff: &topup3,
			},
		},
	}, true)

	// Overall May 2026 summary
	sum, err := repo.QueryEKlaim510xSummary(ctx, DashboardFilter{Tahun: 2026, Bulan: &bulan5})
	if err != nil {
		t.Fatalf("QueryEKlaim510xSummary: %v", err)
	}
	if sum.TotalSyncedClaims != 3 || sum.UngroupableTotal != 1 {
		t.Fatalf("unexpected totals: %+v", sum)
	}
	if len(sum.UngroupablePareto) != 1 || sum.UngroupablePareto[0].Code != "3615229" || sum.UngroupablePareto[0].Count != 1 {
		t.Fatalf("unexpected ungroupable pareto: %+v", sum.UngroupablePareto)
	}
	if sum.AuditFlagSummary.CriticalCount != 1 || sum.AuditFlagSummary.WarningCount != 1 || sum.AuditFlagSummary.TBUnvalidated != 1 {
		t.Fatalf("unexpected audit flag summary: %+v", sum.AuditFlagSummary)
	}
	if sum.TopupKRISSummary.ClaimsWithTopup != 2 || sum.TopupKRISSummary.TotalTopupTarif != 5750000 {
		t.Fatalf("unexpected topup summary: %+v", sum.TopupKRISSummary)
	}
	if sum.TopupKRISSummary.AvgCostWeight == nil || *sum.TopupKRISSummary.AvgCostWeight != 1.0 ||
		sum.TopupKRISSummary.AvgKRISCostWeight == nil || *sum.TopupKRISSummary.AvgKRISCostWeight != 1.1 ||
		sum.TopupKRISSummary.AvgTotalCostWeight == nil || *sum.TopupKRISSummary.AvgTotalCostWeight != 1.3 {
		t.Fatalf("unexpected avg weights: cw=%v kris=%v total=%v",
			sum.TopupKRISSummary.AvgCostWeight, sum.TopupKRISSummary.AvgKRISCostWeight, sum.TopupKRISSummary.AvgTotalCostWeight)
	}
	if len(sum.TopupKRISSummary.BySMF) != 1 || sum.TopupKRISSummary.BySMF[0].SMFCode != "BEDAH" || sum.TopupKRISSummary.BySMF[0].TotalTopupTarif != 5750000 {
		t.Fatalf("unexpected by_smf: %+v", sum.TopupKRISSummary.BySMF)
	}

	// SMF-scoped filter (INTERNA only)
	internaSum, err := repo.QueryEKlaim510xSummary(ctx, DashboardFilter{Tahun: 2026, Bulan: &bulan5, SMFCode: "INTERNA"})
	if err != nil {
		t.Fatalf("QueryEKlaim510xSummary INTERNA: %v", err)
	}
	if internaSum.TotalSyncedClaims != 1 || internaSum.UngroupableTotal != 1 || internaSum.TopupKRISSummary.TotalTopupTarif != 0 {
		t.Fatalf("unexpected INTERNA summary: %+v", internaSum)
	}
}
