package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

func TestCodingCatalogCheck_ContextValidationAndBackwardCompat(t *testing.T) {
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
	koder := loginAs(t, router, "koder_01", "CasemixRSAS2027!")

	// 1. Invalid jenis_rawat -> 400
	r1 := authedReq(http.MethodPost, "/api/v1/coding-catalog/check",
		`{"master":"IDRG","codes":[{"code":"A16.2","kind":"DIAGNOSIS","primary":true}],"context":{"jenis_rawat":"IGD"}}`, koder)
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, r1)
	if w1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid jenis_rawat, got %d: %s", w1.Code, w1.Body.String())
	}

	// 2. Invalid gender -> 400
	r2 := authedReq(http.MethodPost, "/api/v1/coding-catalog/check",
		`{"master":"IDRG","codes":[{"code":"A16.2","kind":"DIAGNOSIS","primary":true}],"context":{"gender":"X"}}`, koder)
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, r2)
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid gender, got %d: %s", w2.Code, w2.Body.String())
	}

	// 3. Negative umur_hari -> 400
	r3 := authedReq(http.MethodPost, "/api/v1/coding-catalog/check",
		`{"master":"IDRG","codes":[{"code":"A16.2","kind":"DIAGNOSIS","primary":true}],"context":{"umur_hari":-1}}`, koder)
	w3 := httptest.NewRecorder()
	router.ServeHTTP(w3, r3)
	if w3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative umur_hari, got %d: %s", w3.Code, w3.Body.String())
	}

	// 4. Valid context passes request validation (503 CODING_MASTER_INACTIVE because Pool=nil in memory test)
	r4 := authedReq(http.MethodPost, "/api/v1/coding-catalog/check",
		`{"master":"IDRG","codes":[{"code":"86.22+2","kind":"PROCEDURE"}],"context":{"jenis_rawat":"RI","umur_hari":1,"gender":"P"}}`, koder)
	w4 := httptest.NewRecorder()
	router.ServeHTTP(w4, r4)
	if w4.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected valid context to pass validation and reach catalog (503 without PG pool), got %d: %s", w4.Code, w4.Body.String())
	}
}
