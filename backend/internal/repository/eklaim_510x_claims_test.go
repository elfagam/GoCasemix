package repository

import (
	"context"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

func TestMemoryRepository_QueryEKlaim510xClaims(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	bulan7 := 7

	// Claim 1: INTERNA, RI, Jul 10 — Ungroupable 3615229 (CRITICAL) + TB w/o SITB (WARNING)
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-Q-001", SMFCode: "INTERNA", JenisRawat: "RI",
		TglPulang: time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC),
	})
	diagTB := "A16.2"
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP:       "SEP-Q-001",
		INACBGCode:  "A-4-10-II",
		TarifINACBG: 7500000,
		Coding: eklaim.ClaimCoding{
			IDRGDiagnoses: &diagTB,
			IDRG: &eklaim.GroupingSummary{
				Code:                  "3615229",
				State:                 eklaim.GroupingUngroupable,
				UngroupableReasonCode: "3615229",
			},
		},
	}, true)

	// Claim 2: BEDAH, RI, Jul 15 — Upgrade Class Kelas 3 (CRITICAL only)
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-Q-002", SMFCode: "BEDAH", JenisRawat: "RI",
		TglPulang: time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC),
	})
	upgradeInd := 1
	validCode := "04102"
	validTarif := int64(9000000)
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP:             "SEP-Q-002",
		INACBGCode:        "I-4-10-II",
		TarifINACBG:       9200000,
		IDRGFromEKlaim:    true,
		IDRGCode:          &validCode,
		TarifIDRGSimulasi: &validTarif,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{Code: validCode, State: eklaim.GroupingAvailable},
			Clinical: &eklaim.ClinicalIndicators{
				UpgradeClassInd:   &upgradeInd,
				KelasRawat:        "3",
				UpgradeClassClass: "kelas_1",
			},
		},
	}, true)

	// Claim 3: BEDAH, RJ, Jul 20 — Clean claim (no flags, no ungroupable) -> MUST NOT appear
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-Q-CLEAN", SMFCode: "BEDAH", JenisRawat: "RJ",
		TglPulang: time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC),
	})
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-Q-CLEAN", INACBGCode: "Q-5-44-0", TarifINACBG: 250000,
		IDRGFromEKlaim: true, IDRGCode: &validCode,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{Code: validCode, State: eklaim.GroupingAvailable},
		},
	}, true)

	// 1. All flagged claims in Jul 2026 (sorted TglPulang DESC: SEP-Q-002 then SEP-Q-001)
	all, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7},
	})
	if err != nil {
		t.Fatalf("QueryEKlaim510xClaims all: %v", err)
	}
	if all.Total != 2 || len(all.Items) != 2 || all.Limit != 50 || all.Offset != 0 {
		t.Fatalf("unexpected all result: total=%d len=%d limit=%d offset=%d", all.Total, len(all.Items), all.Limit, all.Offset)
	}
	if all.Items[0].NoSEP != "SEP-Q-002" || all.Items[1].NoSEP != "SEP-Q-001" {
		t.Fatalf("expected TglPulang DESC ordering [SEP-Q-002, SEP-Q-001], got [%s, %s]", all.Items[0].NoSEP, all.Items[1].NoSEP)
	}
	if all.Items[1].UngroupableInfo == nil || all.Items[1].UngroupableInfo.Code != "3615229" {
		t.Fatalf("expected enriched UngroupableInfo for 3615229, got %+v", all.Items[1].UngroupableInfo)
	}

	// 2. Filter by audit_code=AUDIT_TB_SITB
	tb, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7},
		AuditCode:       "audit_tb_sitb",
	})
	if err != nil || tb.Total != 1 || tb.Items[0].NoSEP != "SEP-Q-001" {
		t.Fatalf("expected only SEP-Q-001 for AUDIT_TB_SITB, got %+v (err=%v)", tb, err)
	}

	// 3. Filter by severity=WARNING
	warn, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7},
		Severity:        "WARNING",
	})
	if err != nil || warn.Total != 1 || warn.Items[0].NoSEP != "SEP-Q-001" {
		t.Fatalf("expected only SEP-Q-001 for WARNING, got %+v (err=%v)", warn, err)
	}

	// 4. Filter by ungroupable_code=3615229
	ug, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7},
		UngroupableCode: "3615229",
	})
	if err != nil || ug.Total != 1 || ug.Items[0].NoSEP != "SEP-Q-001" {
		t.Fatalf("expected only SEP-Q-001 for 3615229, got %+v (err=%v)", ug, err)
	}

	// 5. SMF filter + pagination (limit=1, offset=1)
	page2, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7},
		Limit:           1,
		Offset:          1,
	})
	if err != nil || page2.Total != 2 || len(page2.Items) != 1 || page2.Items[0].NoSEP != "SEP-Q-001" {
		t.Fatalf("unexpected page 2 result: %+v (err=%v)", page2, err)
	}

	smfOnly, err := repo.QueryEKlaim510xClaims(ctx, EKlaim510xClaimFilter{
		DashboardFilter: DashboardFilter{Tahun: 2026, Bulan: &bulan7, SMFCode: "BEDAH"},
	})
	if err != nil || smfOnly.Total != 1 || smfOnly.Items[0].NoSEP != "SEP-Q-002" {
		t.Fatalf("expected only BEDAH SEP-Q-002, got %+v (err=%v)", smfOnly, err)
	}
}
