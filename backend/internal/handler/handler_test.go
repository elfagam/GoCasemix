package handler

import (
	"bytes"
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
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

func setupTestRouter(t *testing.T) (http.Handler, *repository.MemoryRepository) {
	t.Helper()
	repo := repository.NewMemoryRepository()
	tm, err := auth.NewTokenManager("test-secret-key-at-least-32-characters-long", 15*time.Minute, 7*24*time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	eng := worker.NewEngine(
		repo,
		simrs.NewMockAdapter(),
		eklaim.NewMockAdapter(false),
		vklaim.NewMockAdapter(),
		worker.EngineOptions{
			EnableIDRG:       false,
			MaxRetries:       2,
			BaseBackoff:      time.Millisecond,
			MVDebounceWindow: time.Millisecond,
		},
	)
	cfg := config.Config{
		AppEnv:             "test",
		EnableIDRG:         false,
		CORSAllowedOrigins: []string{"http://localhost:5173"},
	}
	return NewRouter(RouterDeps{
		Config: cfg,
		Repo:   repo,
		Tokens: tm,
		Engine: eng,
	}), repo
}

func loginAs(t *testing.T, router http.Handler, username, password string) []*http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("loginAs(%s) failed: status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestHandler_AuthLifecycleAndRefreshReuseDetection(t *testing.T) {
	router, repo := setupTestRouter(t)

	// 1. Login as admin_it
	cookies := loginAs(t, router, "admin_it", "CasemixRSAS2027!")
	accessCookie := findCookie(cookies, auth.AccessTokenCookieName)
	refreshCookie1 := findCookie(cookies, auth.RefreshTokenCookieName)
	csrfCookie := findCookie(cookies, auth.CSRFCookieName)
	if accessCookie == nil || refreshCookie1 == nil || csrfCookie == nil {
		t.Fatal("expected access, refresh, and csrf cookies on login")
	}
	if !accessCookie.HttpOnly || !refreshCookie1.HttpOnly || csrfCookie.HttpOnly {
		t.Fatal("cookie HttpOnly flags mismatch")
	}

	// 2. GET /api/v1/auth/me
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(accessCookie)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/me failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. POST /api/v1/auth/refresh rotates refresh token
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(refreshCookie1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/refresh failed: %d %s", rec.Code, rec.Body.String())
	}
	rotatedCookies := rec.Result().Cookies()
	refreshCookie2 := findCookie(rotatedCookies, auth.RefreshTokenCookieName)
	if refreshCookie2 == nil || refreshCookie2.Value == refreshCookie1.Value {
		t.Fatal("expected refresh token rotation")
	}

	// 4. Reusing old refreshCookie1 triggers reuse detection and revokes the entire family!
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(refreshCookie1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh token reuse, got %d", rec.Code)
	}

	// 5. Consequently, refreshCookie2 (same family) is also revoked now!
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(refreshCookie2)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after family revocation, got %d", rec.Code)
	}

	// 6. Logout requires CSRF header
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(accessCookie)
	req.AddCookie(csrfCookie)
	req.Header.Set(auth.CSRFHeaderName, csrfCookie.Value)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/logout failed: %d %s", rec.Code, rec.Body.String())
	}

	if repo.AuditLogsCount() < 2 {
		t.Fatalf("expected LOGIN and LOGOUT audit logs, got %d", repo.AuditLogsCount())
	}
}

func TestHandler_Wave1DashboardsRBACAndSMFIsolation(t *testing.T) {
	router, _ := setupTestRouter(t)

	// KETUA_SMF (PENYAKIT_DALAM)
	ketuaCookies := loginAs(t, router, "ketua_pd", "CasemixRSAS2027!")
	ketuaAccess := findCookie(ketuaCookies, auth.AccessTokenCookieName)

	// 1. Summary without smf_code -> 200 and meta.smf_scope == PENYAKIT_DALAM
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	req.AddCookie(ketuaAccess)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary failed: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Meta struct {
			SMFScope string `json:"smf_scope"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if env.Meta.SMFScope != "PENYAKIT_DALAM" {
		t.Fatalf("expected forced smf_scope=PENYAKIT_DALAM, got %q", env.Meta.SMFScope)
	}

	// 2. KETUA_SMF querying BEDAH -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/cost-analysis?smf_code=BEDAH", nil)
	req.AddCookie(ketuaAccess)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KETUA_SMF cross-SMF cost-analysis, got %d", rec.Code)
	}

	// 3. KEUANGAN accessing documentation (D12) -> 403 Forbidden
	keuCookies := loginAs(t, router, "keuangan", "CasemixRSAS2027!")
	keuAccess := findCookie(keuCookies, auth.AccessTokenCookieName)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/documentation", nil)
	req.AddCookie(keuAccess)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN accessing documentation, got %d", rec.Code)
	}

	// 4. DIREKSI accessing all 3 Wave 1 dashboards -> 200 OK
	dirCookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")
	dirAccess := findCookie(dirCookies, auth.AccessTokenCookieName)
	for _, path := range []string{
		"/api/v1/dashboard/summary",
		"/api/v1/dashboard/cost-analysis",
		"/api/v1/dashboard/documentation",
	} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(dirAccess)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("DIREKSI GET %s failed: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestHandler_SettingsAndSyncTrigger(t *testing.T) {
	router, repo := setupTestRouter(t)

	adminCookies := loginAs(t, router, "admin_it", "CasemixRSAS2027!")
	adminAccess := findCookie(adminCookies, auth.AccessTokenCookieName)
	adminCSRF := findCookie(adminCookies, auth.CSRFCookieName)

	// 1. PUT /api/v1/settings updates parameter and triggers MV refresh
	payload := `{"settings":{"long_los_threshold_days":"12"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", bytes.NewBufferString(payload))
	req.AddCookie(adminAccess)
	req.AddCookie(adminCSRF)
	req.Header.Set(auth.CSRFHeaderName, adminCSRF.Value)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /settings failed: %d %s", rec.Code, rec.Body.String())
	}
	if repo.MVRefreshCount() < 1 {
		t.Fatal("expected PUT /settings to trigger MV refresh")
	}

	// 2. POST /api/v1/sync/trigger/WORKER_A_SIMRS as ADMIN_IT -> 200 OK
	req = httptest.NewRequest(http.MethodPost, "/api/v1/sync/trigger/WORKER_A_SIMRS", nil)
	req.AddCookie(adminAccess)
	req.AddCookie(adminCSRF)
	req.Header.Set(auth.CSRFHeaderName, adminCSRF.Value)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /sync/trigger/WORKER_A_SIMRS failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. GET /api/v1/sync/status -> 200 OK with recent log
	req = httptest.NewRequest(http.MethodGet, "/api/v1/sync/status", nil)
	req.AddCookie(adminAccess)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sync/status failed: %d %s", rec.Code, rec.Body.String())
	}
}
