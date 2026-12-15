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
