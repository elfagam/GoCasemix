package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

// AuthHandler handles standalone authentication endpoints (/api/v1/auth/*).
type AuthHandler struct {
	repo        repository.Repository
	tokens      *auth.TokenManager
	enableIDRG  bool
	rateLimiter *middleware.LoginRateLimiter
}

func NewAuthHandler(repo repository.Repository, tokens *auth.TokenManager, enableIDRG bool) *AuthHandler {
	return &AuthHandler{
		repo:        repo,
		tokens:      tokens,
		enableIDRG:  enableIDRG,
		rateLimiter: middleware.NewLoginRateLimiter(middleware.DefaultLoginMaxAttempts, middleware.DefaultLoginWindow),
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Payload login tidak valid.", nil)
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "MISSING_CREDENTIALS", "Username dan password wajib diisi.", nil)
		return
	}

	limitKey := middleware.LoginRateLimitKey(middleware.ClientIP(r), username)
	if allowed, retryAfter := h.rateLimiter.Allow(limitKey); !allowed {
		retrySec := int(math.Ceil(retryAfter.Seconds()))
		if retrySec < 1 {
			retrySec = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak percobaan login gagal. Silakan coba lagi beberapa saat lagi.", map[string]any{
			"retry_after_seconds": retrySec,
		})
		return
	}

	userRec, err := h.repo.GetUserByUsername(r.Context(), username)
	if err != nil || !userRec.IsActive {
		h.rateLimiter.RecordFailure(limitKey)
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Username atau password salah.", nil)
		return
	}

	ok, err := auth.VerifyPassword(req.Password, userRec.PasswordHash)
	if err != nil || !ok {
		h.rateLimiter.RecordFailure(limitKey)
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Username atau password salah.", nil)
		return
	}

	h.rateLimiter.Reset(limitKey)

	authUser := auth.AuthUser{
		UserID:    userRec.ID,
		Username:  userRec.Username,
		FullName:  userRec.FullName,
		Role:      userRec.RoleCode,
		SMFCode:   userRec.SMFCode,
		KodeKoder: userRec.KodeKoder,
	}

	accessTok, _, err := h.tokens.GenerateAccessToken(authUser)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat sesi akses.", nil)
		return
	}
	refreshTok, err := auth.GenerateOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat refresh token.", nil)
		return
	}
	csrfTok, err := auth.GenerateOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat token CSRF.", nil)
		return
	}
	familyID, err := auth.GenerateUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat keluarga sesi.", nil)
		return
	}

	now := time.Now().UTC()
	_, err = h.repo.CreateRefreshToken(r.Context(), repository.RefreshTokenRecord{
		UserID:        userRec.ID,
		TokenFamilyID: familyID,
		TokenHash:     auth.HashRefreshToken(refreshTok),
		ExpiresAt:     now.Add(h.tokens.RefreshTTL()),
		UserAgent:     r.UserAgent(),
		IPAddress:     middleware.ClientIP(r),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SESSION_ERROR", "Gagal menyimpan sesi refresh token.", nil)
		return
	}
	_ = h.repo.UpdateUserLastLogin(r.Context(), userRec.ID, now)

	ctxWithUser := middleware.WithAuthUser(r.Context(), &authUser)
	middleware.RecordAudit(ctxWithUser, h.repo, r, "LOGIN", "users", userRec.Username, nil, map[string]any{
		"role": userRec.RoleCode,
	}, "")

	h.tokens.SetAuthCookies(w, accessTok, refreshTok, csrfTok)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        authUser,
		"permissions": auth.PermissionsForRole(authUser.Role),
		"csrf_token":  csrfTok,
	}, h.enableIDRG, "")
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(auth.RefreshTokenCookieName)
	if err != nil || cookie.Value == "" {
		writeError(w, http.StatusUnauthorized, "REFRESH_MISSING", "Refresh token tidak ditemukan.", nil)
		return
	}

	tokenHash := auth.HashRefreshToken(cookie.Value)
	rec, err := h.repo.GetRefreshTokenByHash(r.Context(), tokenHash)
	if err != nil {
		h.tokens.ClearAuthCookies(w)
		writeError(w, http.StatusUnauthorized, "REFRESH_INVALID", "Refresh token tidak valid.", nil)
		return
	}

	// Reuse detection: if an already-revoked refresh token is presented, revoke the entire session family.
	if rec.RevokedAt != nil {
		_ = h.repo.RevokeRefreshTokenFamily(r.Context(), rec.TokenFamilyID)
		h.tokens.ClearAuthCookies(w)
		writeError(w, http.StatusUnauthorized, "REFRESH_REUSE_DETECTED", "Penggunaan ulang refresh token terdeteksi; seluruh sesi dicabut.", nil)
		return
	}

	if time.Now().UTC().After(rec.ExpiresAt) {
		h.tokens.ClearAuthCookies(w)
		writeError(w, http.StatusUnauthorized, "REFRESH_EXPIRED", "Refresh token telah kedaluwarsa.", nil)
		return
	}

	userRec, err := h.repo.GetUserByID(r.Context(), rec.UserID)
	if err != nil || !userRec.IsActive {
		h.tokens.ClearAuthCookies(w)
		writeError(w, http.StatusUnauthorized, "USER_INACTIVE", "Akun tidak aktif.", nil)
		return
	}

	authUser := auth.AuthUser{
		UserID:    userRec.ID,
		Username:  userRec.Username,
		FullName:  userRec.FullName,
		Role:      userRec.RoleCode,
		SMFCode:   userRec.SMFCode,
		KodeKoder: userRec.KodeKoder,
	}

	accessTok, _, err := h.tokens.GenerateAccessToken(authUser)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat sesi akses baru.", nil)
		return
	}
	newRefreshTok, err := auth.GenerateOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal merotasi refresh token.", nil)
		return
	}
	csrfTok, err := auth.GenerateOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "Gagal membuat token CSRF.", nil)
		return
	}

	_, err = h.repo.RotateRefreshToken(r.Context(), rec.ID, repository.RefreshTokenRecord{
		UserID:        userRec.ID,
		TokenFamilyID: rec.TokenFamilyID,
		TokenHash:     auth.HashRefreshToken(newRefreshTok),
		ExpiresAt:     time.Now().UTC().Add(h.tokens.RefreshTTL()),
		UserAgent:     r.UserAgent(),
		IPAddress:     middleware.ClientIP(r),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SESSION_ERROR", "Gagal merotasi refresh token.", nil)
		return
	}

	h.tokens.SetAuthCookies(w, accessTok, newRefreshTok, csrfTok)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        authUser,
		"permissions": auth.PermissionsForRole(authUser.Role),
		"csrf_token":  csrfTok,
	}, h.enableIDRG, "")
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(auth.RefreshTokenCookieName); err == nil && cookie.Value != "" {
		_ = h.repo.RevokeRefreshTokenByHash(r.Context(), auth.HashRefreshToken(cookie.Value))
	}
	if user, ok := middleware.AuthUserFromContext(r.Context()); ok {
		middleware.RecordAudit(r.Context(), h.repo, r, "LOGOUT", "users", user.Username, nil, nil, "")
	}
	h.tokens.ClearAuthCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"}, h.enableIDRG, "")
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.", nil)
		return
	}
	scope := "ALL"
	if user.Role == auth.RoleKetuaSMF && user.SMFCode != nil {
		scope = *user.SMFCode
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        user,
		"permissions": auth.PermissionsForRole(user.Role),
		"enable_idrg": h.enableIDRG,
	}, h.enableIDRG, scope)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.", nil)
		return
	}

	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Payload ganti password tidak valid.", nil)
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Password saat ini dan password baru wajib diisi.", nil)
		return
	}

	userRec, err := h.repo.GetUserByID(r.Context(), actor.UserID)
	if err != nil || !userRec.IsActive {
		writeError(w, http.StatusUnauthorized, "USER_INACTIVE", "Akun tidak ditemukan atau tidak aktif.", nil)
		return
	}

	matched, err := auth.VerifyPassword(req.CurrentPassword, userRec.PasswordHash)
	if err != nil || !matched {
		writeError(w, http.StatusUnauthorized, "INVALID_CURRENT_PASSWORD", "Password saat ini tidak sesuai.", nil)
		return
	}

	if err := auth.ValidatePasswordPolicy(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error(), nil)
		return
	}

	if req.CurrentPassword == req.NewPassword {
		writeError(w, http.StatusBadRequest, "SAME_PASSWORD", "Password baru tidak boleh sama dengan password saat ini.", nil)
		return
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HASH_ERROR", "Gagal memproses password baru.", nil)
		return
	}

	if err := h.repo.UpdateUserPassword(r.Context(), userRec.ID, newHash); err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memperbarui password.", nil)
		return
	}
	_ = h.repo.RevokeAllUserRefreshTokens(r.Context(), userRec.ID)

	middleware.RecordAudit(r.Context(), h.repo, r, "CHANGE_PASSWORD", "users", userRec.Username, nil, map[string]any{
		"user_id":                userRec.ID,
		"revoked_refresh_tokens": true,
	}, "")

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "password_changed",
	}, h.enableIDRG, "")
}
