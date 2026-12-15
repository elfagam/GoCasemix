package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

func TestDashboardEKlaim510xSummaryEndpoint(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMemoryRepository()

	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-DASH-510X-1", SMFCode: "INTERNA", JenisRawat: "RI",
		TglPulang: time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC),
	})
	diagTB := "A15.0"
	_ = repo.SaveClaimIDRGFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-DASH-510X-1",
		Coding: eklaim.ClaimCoding{
			IDRGDiagnoses: &diagTB,
			IDRG: &eklaim.GroupingSummary{
				Code:                  "3614129",
				State:                 eklaim.GroupingUngroupable,
				UngroupableReasonCode: "3614129",
			},
		},
	}, "")

	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-DASH-510X-2", SMFCode: "BEDAH", JenisRawat: "RI",
		TglPulang: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
	})
	validCode := "04102"
	topup := int64(3200000)
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-DASH-510X-2", IDRGFromEKlaim: true, IDRGCode: &validCode,
		Coding: eklaim.ClaimCoding{
			IDRG: &eklaim.GroupingSummary{
				Code:             validCode,
				State:            eklaim.GroupingAvailable,
				CostWeight:       "1.4000",
				KRISCostWeight:   "1.5000",
				TotalCostWeight:  "1.7000",
				TopupTotalTariff: &topup,
			},
		},
	}, true)

	tokens, err := auth.NewTokenManager("test-secret-key-min-32-characters-long", 15*time.Minute, time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	router := NewRouter(RouterDeps{
		Config: config.Config{AppEnv: "development", EnableIDRG: true},
		Repo:   repo,
		Tokens: tokens,
	})

	// 1. Unauthenticated -> 401
	unauth := httptest.NewRecorder()
	router.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/eklaim-510x-summary?tahun=2026&bulan=6", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.Code)
	}

	// 2. Authenticated dashboard role -> 200 with Cache-Control: no-store
	direksi := loginAs(t, router, "direksi", "CasemixRSAS2027!")
	req := authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-summary?tahun=2026&bulan=6", "", direksi)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	var env struct {
		Data repository.EKlaim510xSummary `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Data.TotalSyncedClaims != 2 || env.Data.UngroupableTotal != 1 || env.Data.TopupKRISSummary.TotalTopupTarif != 3200000 {
		t.Fatalf("unexpected summary payload: %+v", env.Data)
	}
	if env.Data.AuditFlagSummary.TBUnvalidated != 1 || env.Data.AuditFlagSummary.CriticalCount != 1 {
		t.Fatalf("unexpected audit flag counts: %+v", env.Data.AuditFlagSummary)
	}

	// 3. Empty period degrades gracefully with empty arrays and 0 totals
	reqEmpty := authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-summary?tahun=2020&bulan=1", "", direksi)
	recEmpty := httptest.NewRecorder()
	router.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200 on empty period, got %d", recEmpty.Code)
	}
	var emptyEnv struct {
		Data repository.EKlaim510xSummary `json:"data"`
	}
	_ = json.Unmarshal(recEmpty.Body.Bytes(), &emptyEnv)
	if emptyEnv.Data.TotalSyncedClaims != 0 || emptyEnv.Data.UngroupablePareto == nil || emptyEnv.Data.TopupKRISSummary.BySMF == nil {
		t.Fatalf("expected zeroed summary with non-nil slices, got %+v", emptyEnv.Data)
	}
}

func TestDashboardEKlaim510xClaimsEndpoint(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMemoryRepository()

	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-DRILL-01", SMFCode: "INTERNA", JenisRawat: "RI",
		TglPulang: time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC),
	})
	diagTB := "A15.0"
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-DRILL-01", INACBGCode: "A-4-10-II", TarifINACBG: 8100000,
		Coding: eklaim.ClaimCoding{
			IDRGDiagnoses: &diagTB,
			IDRG: &eklaim.GroupingSummary{
				Code:                  "3614129",
				State:                 eklaim.GroupingUngroupable,
				UngroupableReasonCode: "3614129",
			},
		},
	}, true)

	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP: "SEP-DRILL-02", SMFCode: "BEDAH", JenisRawat: "RI",
		TglPulang: time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC),
	})
	upgradeInd := 1
	_ = repo.UpdateClaimFromEKlaim(ctx, eklaim.EKlaimGroupingResult{
		NoSEP: "SEP-DRILL-02", INACBGCode: "I-4-10-II", TarifINACBG: 9500000,
		Coding: eklaim.ClaimCoding{
			Clinical: &eklaim.ClinicalIndicators{
				UpgradeClassInd:   &upgradeInd,
				KelasRawat:        "3",
				UpgradeClassClass: "kelas_1",
			},
		},
	}, true)

	tokens, err := auth.NewTokenManager("test-secret-key-min-32-characters-long", 15*time.Minute, time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	router := NewRouter(RouterDeps{
		Config: config.Config{AppEnv: "development", EnableIDRG: true},
		Repo:   repo,
		Tokens: tokens,
	})

	// 1. Unauthenticated -> 401
	unauth := httptest.NewRecorder()
	router.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/eklaim-510x-claims?tahun=2026&bulan=8", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.Code)
	}

	direksi := loginAs(t, router, "direksi", "CasemixRSAS2027!")

	// 2. Invalid severity -> 400 INVALID_FILTER
	badSev := httptest.NewRecorder()
	router.ServeHTTP(badSev, authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-claims?severity=INVALID", "", direksi))
	if badSev.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid severity, got %d: %s", badSev.Code, badSev.Body.String())
	}

	// 3. Invalid negative offset -> 400
	badOff := httptest.NewRecorder()
	router.ServeHTTP(badOff, authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-claims?offset=-1", "", direksi))
	if badOff.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative offset, got %d", badOff.Code)
	}

	// 4. Filter by audit_code=AUDIT_TB_SITB -> 200, Cache-Control: no-store, Zero-PII
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-claims?tahun=2026&bulan=8&audit_code=AUDIT_TB_SITB&limit=10&offset=0", "", direksi))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	var env struct {
		Data repository.EKlaim510xClaimList `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode claims response: %v", err)
	}
	if env.Data.Total != 1 || len(env.Data.Items) != 1 || env.Data.Items[0].NoSEP != "SEP-DRILL-01" {
		t.Fatalf("unexpected drilldown payload: %+v", env.Data)
	}
	if env.Data.Items[0].UngroupableInfo == nil || env.Data.Items[0].UngroupableInfo.Code != "3614129" {
		t.Fatalf("expected UngroupableInfo for 3614129, got %+v", env.Data.Items[0].UngroupableInfo)
	}

	// 5. SMF-scoped user (ketua_bedah) only sees BEDAH claims
	ketuaBedah := loginAs(t, router, "ketua_bedah", "CasemixRSAS2027!")
	recSMF := httptest.NewRecorder()
	router.ServeHTTP(recSMF, authedReq(http.MethodGet, "/api/v1/dashboard/eklaim-510x-claims?tahun=2026&bulan=8", "", ketuaBedah))
	if recSMF.Code != http.StatusOK {
		t.Fatalf("expected 200 for ketua_bedah, got %d: %s", recSMF.Code, recSMF.Body.String())
	}
	var smfEnv struct {
		Data repository.EKlaim510xClaimList `json:"data"`
	}
	_ = json.Unmarshal(recSMF.Body.Bytes(), &smfEnv)
	if smfEnv.Data.Total != 1 || smfEnv.Data.Items[0].NoSEP != "SEP-DRILL-02" {
		t.Fatalf("expected SMF isolation to return only BEDAH SEP-DRILL-02, got %+v", smfEnv.Data)
	}
}
