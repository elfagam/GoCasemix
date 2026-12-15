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
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

type claimStatusProviderStub struct {
	idrgSyncProviderFixture
	status *eklaim.EKlaimClaimStatus
	err    error
}

func (s *claimStatusProviderStub) GetClaimStatus(_ context.Context, _ string) (*eklaim.EKlaimClaimStatus, error) {
	return s.status, s.err
}

func TestCodingMasterIDRGUngroupablesEndpoint(t *testing.T) {
	repo := repository.NewMemoryRepository()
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
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/api/v1/coding-master/idrg-ungroupables", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated request, got %d", unauthRec.Code)
	}

	// 2. Authenticated -> 200 with 17 items and Cache-Control
	koder := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	req := authedReq(http.MethodGet, "/api/v1/coding-master/idrg-ungroupables", "", koder)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=3600" {
		t.Errorf("Cache-Control = %q, want private, max-age=3600", cc)
	}
	var env struct {
		Data struct {
			Total int                      `json:"total"`
			Items []eklaim.UngroupableInfo `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Data.Total != 17 || len(env.Data.Items) != 17 {
		t.Fatalf("expected 17 ungroupable items, got total=%d len=%d", env.Data.Total, len(env.Data.Items))
	}
}

func TestSyncClaimStatusEndpointFeatureGateAndSuccess(t *testing.T) {
	ctx := context.Background()
	const sep = "1801R0010526V005199"
	repo := repository.NewMemoryRepository()
	_ = repo.UpsertClaimFromSIMRS(ctx, simrs.SIMRSEpisode{
		NoSEP:      sep,
		SMFCode:    "BEDAH",
		JenisRawat: "RI",
		TglPulang:  time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC),
	})
	tokens, err := auth.NewTokenManager("test-secret-key-min-32-characters-long", 15*time.Minute, time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	prov := &claimStatusProviderStub{
		status: &eklaim.EKlaimClaimStatus{NoSEP: sep, Status: "final", KlaimStatusCD: "final"},
	}
	eng := worker.NewEngine(repo, nil, prov, nil, worker.EngineOptions{EnableIDRG: true})

	// 1. Default flag EnableEKlaimClaimStatus=false -> 503
	routerDisabled := NewRouter(RouterDeps{
		Config: config.Config{AppEnv: "development", EnableIDRG: true, EKlaimAdapterMode: "live", EnableEKlaimClaimStatus: false},
		Repo:   repo,
		Tokens: tokens,
		Engine: eng,
	})
	koderDisabled := loginAs(t, routerDisabled, "koder_01", "CasemixRSAS2027!")
	req1 := authedReq(http.MethodPost, "/api/v1/idrg-parallel/claim-status", "", koderDisabled)
	req1.Header.Set("X-Claim-SEP", sep)
	rec1 := httptest.NewRecorder()
	routerDisabled.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when EnableEKlaimClaimStatus=false, got %d: %s", rec1.Code, rec1.Body.String())
	}

	// 2. Enabled flag EnableEKlaimClaimStatus=true -> 200
	routerEnabled := NewRouter(RouterDeps{
		Config: config.Config{AppEnv: "development", EnableIDRG: true, EKlaimAdapterMode: "live", EnableEKlaimClaimStatus: true},
		Repo:   repo,
		Tokens: tokens,
		Engine: eng,
	})
	koderEnabled := loginAs(t, routerEnabled, "koder_01", "CasemixRSAS2027!")
	req2 := authedReq(http.MethodPost, "/api/v1/idrg-parallel/claim-status", "", koderEnabled)
	req2.Header.Set("X-Claim-SEP", sep)
	rec2 := httptest.NewRecorder()
	routerEnabled.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 when EnableEKlaimClaimStatus=true, got %d: %s", rec2.Code, rec2.Body.String())
	}
}
