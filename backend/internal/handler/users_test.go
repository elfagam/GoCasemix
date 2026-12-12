package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rsas/gocasemix/backend/internal/auth"
)

func authedRequest(method, path string, body any, cookies []*http.Cookie) *http.Request {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
		if c.Name == auth.CSRFCookieName {
			req.Header.Set(auth.CSRFHeaderName, c.Value)
		}
	}
	return req
}

func TestHandler_UsersRBACAndNoPasswordHashLeakage(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Non-admin roles must receive 403 FORBIDDEN on /api/v1/users
	for _, username := range []string{"koder_01", "direksi", "spi"} {
		cookies := loginAs(t, router, username, "CasemixRSAS2027!")
		req := authedRequest(http.MethodGet, "/api/v1/users", nil, cookies)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for %s on GET /api/v1/users, got %d body=%s", username, rec.Code, rec.Body.String())
		}
	}

	// ADMIN_IT receives 200 OK with users + summary and zero password_hash leakage
	adminCookies := loginAs(t, router, "admin_it", "CasemixRSAS2027!")
	req := authedRequest(http.MethodGet, "/api/v1/users", nil, adminCookies)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin_it on GET /api/v1/users, got %d body=%s", rec.Code, rec.Body.String())
	}
	rawBody := rec.Body.String()
	if strings.Contains(rawBody, "password_hash") || strings.Contains(rawBody, "$argon2id$") {
		t.Fatalf("SECURITY VIOLATION: password_hash leaked in GET /api/v1/users response: %s", rawBody)
	}

	var resp struct {
		Data struct {
			Users   []map[string]any `json:"users"`
			Summary struct {
				Total      int            `json:"total"`
				Active     int            `json:"active"`
				Inactive   int            `json:"inactive"`
				RoleCounts map[string]int `json:"role_counts"`
			} `json:"summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal GET /api/v1/users: %v", err)
	}
	if resp.Data.Summary.Total < 9 || len(resp.Data.Users) != resp.Data.Summary.Total {
		t.Fatalf("unexpected users count: users=%d total=%d", len(resp.Data.Users), resp.Data.Summary.Total)
	}
	if resp.Data.Summary.RoleCounts[auth.RoleSPI] != 1 {
		t.Fatalf("expected 1 SPI user in role_counts, got %+v", resp.Data.Summary.RoleCounts)
	}
}

func TestHandler_UsersCRUDGuardsAndSessionRevocation(t *testing.T) {
	router, repo := setupTestRouter(t)
	adminCookies := loginAs(t, router, "admin_it", "CasemixRSAS2027!")

	// 1. KETUA_SMF missing smf_code -> 400 SMF_REQUIRED
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/users", map[string]any{
		"username":  "ketua_baru",
		"full_name": "Ketua SMF Baru",
		"password":  "StrongPass2027!",
		"role_code": "KETUA_SMF",
	}, adminCookies))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "SMF_REQUIRED") {
		t.Fatalf("expected 400 SMF_REQUIRED, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Weak password -> 400 WEAK_PASSWORD
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/users", map[string]any{
		"username":  "koder_baru",
		"full_name": "Koder Baru",
		"password":  "weak",
		"role_code": "KODER",
	}, adminCookies))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "WEAK_PASSWORD") {
		t.Fatalf("expected 400 WEAK_PASSWORD, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Create valid user -> 201 Created, zero password_hash leakage
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "koder_baru",
		"full_name":     "Koder Baru RSAS",
		"employee_code": "NIP-9001",
		"password":      "StrongPass2027!",
		"role_code":     "KODER",
		"kode_koder":    "KDR-09",
		"frm024_ref":    "FRM-024/2027/009",
	}, adminCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "$argon2id$") {
		t.Fatalf("password_hash leaked in POST /api/v1/users")
	}
	var createdResp struct {
		Data struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
			IsActive bool   `json:"is_active"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("unmarshal created user: %v", err)
	}
	newUserID := createdResp.Data.ID
	if newUserID <= 0 || !createdResp.Data.IsActive {
		t.Fatalf("unexpected created user: %+v", createdResp.Data)
	}

	// 4. Duplicate username -> 409 CONFLICT
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/users", map[string]any{
		"username":  "koder_baru",
		"full_name": "Duplicate Koder",
		"password":  "StrongPass2027!",
		"role_code": "KODER",
	}, adminCookies))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 CONFLICT for duplicate username, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Newly created user can log in and gets a valid refresh token
	userCookies := loginAs(t, router, "koder_baru", "StrongPass2027!")
	userRefresh := findCookie(userCookies, auth.RefreshTokenCookieName)
	if userRefresh == nil {
		t.Fatal("expected refresh cookie for newly created user")
	}

	// 6. Anti-self-deactivate guard -> 400 CANNOT_DEACTIVATE_SELF
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPatch, "/api/v1/users/1", map[string]any{
		"is_active": false,
	}, adminCookies))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "CANNOT_DEACTIVATE_SELF") {
		t.Fatalf("expected 400 CANNOT_DEACTIVATE_SELF, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. Anti-self-demote / last-admin guard -> 409 LAST_ADMIN_PROTECTED
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPatch, "/api/v1/users/1", map[string]any{
		"role_code": "KODER",
	}, adminCookies))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "LAST_ADMIN_PROTECTED") {
		t.Fatalf("expected 409 LAST_ADMIN_PROTECTED, got %d %s", rec.Code, rec.Body.String())
	}

	// 8. Admin resets koder_baru password -> 200 OK & revokes active refresh token
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/reset-password", newUserID), map[string]any{
		"new_password": "ResetPass2027!",
	}, adminCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on reset-password, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "ResetPass2027!") {
		t.Fatalf("sensitive credential leaked in reset-password response")
	}

	// Old refresh token must be revoked now
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refreshReq.AddCookie(userRefresh)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, refreshReq)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh after admin password reset, got %d %s", rec.Code, rec.Body.String())
	}

	// Login with new password works
	userCookies2 := loginAs(t, router, "koder_baru", "ResetPass2027!")
	userRefresh2 := findCookie(userCookies2, auth.RefreshTokenCookieName)

	// 9. Deactivating koder_baru revokes refresh token and blocks refresh
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", newUserID), map[string]any{
		"is_active": false,
	}, adminCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on deactivate user, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password_hash") {
		t.Fatalf("password_hash leaked in PATCH /api/v1/users/{id}")
	}

	refreshReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refreshReq2.AddCookie(userRefresh2)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, refreshReq2)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh after user deactivation, got %d %s", rec.Code, rec.Body.String())
	}

	if repo.AuditLogsCount() < 4 {
		t.Fatalf("expected audit logs for USER_CREATE, USER_RESET_PASSWORD, USER_DEACTIVATE, got %d", repo.AuditLogsCount())
	}
}

func TestHandler_ChangePasswordAndSessionRevocation(t *testing.T) {
	router, _ := setupTestRouter(t)

	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	koderRefresh := findCookie(koderCookies, auth.RefreshTokenCookieName)

	// 1. Wrong current password -> 401 INVALID_CURRENT_PASSWORD
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"current_password": "WrongPassword99!",
		"new_password":     "NewStrongPass2027!",
	}, koderCookies))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "INVALID_CURRENT_PASSWORD") {
		t.Fatalf("expected 401 INVALID_CURRENT_PASSWORD, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Weak new password -> 400 WEAK_PASSWORD
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"current_password": "CasemixRSAS2027!",
		"new_password":     "short1A",
	}, koderCookies))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "WEAK_PASSWORD") {
		t.Fatalf("expected 400 WEAK_PASSWORD, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Same password -> 400 SAME_PASSWORD
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"current_password": "CasemixRSAS2027!",
		"new_password":     "CasemixRSAS2027!",
	}, koderCookies))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "SAME_PASSWORD") {
		t.Fatalf("expected 400 SAME_PASSWORD, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Valid change-password -> 200 OK & revokes active refresh tokens
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"current_password": "CasemixRSAS2027!",
		"new_password":     "NewKoderPass2027!",
	}, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on change-password, got %d %s", rec.Code, rec.Body.String())
	}

	refreshReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refreshReq.AddCookie(koderRefresh)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, refreshReq)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh after change-password, got %d %s", rec.Code, rec.Body.String())
	}

	// Login with new password succeeds
	_ = loginAs(t, router, "koder_01", "NewKoderPass2027!")
}

func TestHandler_LoginRateLimit429AndResetOnSuccess(t *testing.T) {
	router, _ := setupTestRouter(t)

	doLogin := func(ip, username, password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"username": username, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 10 failed attempts for same IP+username -> 401 each
	for i := 0; i < 10; i++ {
		rec := doLogin("10.10.10.1", "koder_01", "WrongPass123!")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d %s", i+1, rec.Code, rec.Body.String())
		}
	}

	// 11th attempt -> 429 TOO_MANY_REQUESTS with Retry-After header
	rec := doLogin("10.10.10.1", "koder_01", "CasemixRSAS2027!")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 TOO_MANY_REQUESTS, got %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
	if !strings.Contains(rec.Body.String(), "RATE_LIMITED") {
		t.Fatalf("expected RATE_LIMITED error code, got %s", rec.Body.String())
	}

	// Different IP for same user is still allowed and resets its own counter on success
	for i := 0; i < 5; i++ {
		r := doLogin("10.10.10.2", "koder_01", "WrongPass123!")
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("other IP attempt %d: expected 401, got %d", i+1, r.Code)
		}
	}
	okRec := doLogin("10.10.10.2", "koder_01", "CasemixRSAS2027!")
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on other IP valid login, got %d %s", okRec.Code, okRec.Body.String())
	}
	// After reset, another 6 failures should NOT hit 429 (counter was reset to 0)
	for i := 0; i < 6; i++ {
		r := doLogin("10.10.10.2", "koder_01", "WrongPass123!")
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("post-reset attempt %d: expected 401, got %d", i+1, r.Code)
		}
	}
}
