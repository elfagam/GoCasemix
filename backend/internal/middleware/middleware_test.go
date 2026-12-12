package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
)

func TestMiddleware_AuthRBACAndSMFIsolation(t *testing.T) {
	tm, err := auth.NewTokenManager("test-secret-key-at-least-32-characters-long", 15*time.Minute, 7*24*time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	smfAnak := "ANAK"
	ketuaToken, _, err := tm.GenerateAccessToken(auth.AuthUser{
		UserID:   7,
		Username: "ketua_anak",
		FullName: "dr. Ketua Anak",
		Role:     auth.RoleKetuaSMF,
		SMFCode:  &smfAnak,
	})
	if err != nil {
		t.Fatalf("GenerateAccessToken: %v", err)
	}

	var observedScope string
	handler := Authenticate(tm)(
		RequirePermission(auth.PermDashboardSummary)(
			EnforceSMFIsolation()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				observedScope = SMFScopeFromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			})),
		),
	)

	// 1. Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// 2. KETUA_SMF with no smf_code -> 200 and forced to ANAK
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	req.AddCookie(&http.Cookie{Name: auth.AccessTokenCookieName, Value: ketuaToken})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || observedScope != "ANAK" {
		t.Fatalf("expected 200 & scope ANAK, got code=%d scope=%q", rec.Code, observedScope)
	}

	// 3. KETUA_SMF querying BEDAH -> 403
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary?smf_code=BEDAH", nil)
	req.AddCookie(&http.Cookie{Name: auth.AccessTokenCookieName, Value: ketuaToken})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-SMF query, got %d", rec.Code)
	}

	// 4. Sync trigger endpoint requires ADMIN_IT -> KETUA_SMF gets 403
	syncHandler := Authenticate(tm)(
		RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/sync/trigger/WORKER_A_SIMRS", nil)
	req.AddCookie(&http.Cookie{Name: auth.AccessTokenCookieName, Value: ketuaToken})
	rec = httptest.NewRecorder()
	syncHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-ADMIN_IT sync trigger, got %d", rec.Code)
	}
}

func TestMiddleware_CSRFProtect(t *testing.T) {
	protected := CSRFProtect()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// GET passes without CSRF token
	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected GET 200, got %d", rec.Code)
	}

	// POST /api/v1/auth/login is exempt
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected login POST 200, got %d", rec.Code)
	}

	// PUT /api/v1/settings without CSRF fails 403
	req = httptest.NewRequest(http.MethodPut, "/api/v1/settings", nil)
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", rec.Code)
	}

	// PUT /api/v1/settings with matching cookie & header passes 200
	req = httptest.NewRequest(http.MethodPut, "/api/v1/settings", nil)
	req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: "csrf-token-123"})
	req.Header.Set(auth.CSRFHeaderName, "csrf-token-123")
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid CSRF, got %d", rec.Code)
	}
}
