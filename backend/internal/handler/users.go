package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)

// UsersHandler handles ADMIN_IT user management endpoints (/api/v1/users*).
type UsersHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

func NewUsersHandler(repo repository.Repository, enableIDRG bool) *UsersHandler {
	return &UsersHandler{repo: repo, enableIDRG: enableIDRG}
}

type usersSummary struct {
	Total      int            `json:"total"`
	Active     int            `json:"active"`
	Inactive   int            `json:"inactive"`
	RoleCounts map[string]int `json:"role_counts"`
}

func (h *UsersHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := repository.UserFilter{
		Search:   strings.TrimSpace(q.Get("search")),
		RoleCode: strings.ToUpper(strings.TrimSpace(q.Get("role_code"))),
	}
	if rawActive := strings.TrimSpace(q.Get("is_active")); rawActive != "" {
		switch strings.ToLower(rawActive) {
		case "true", "1":
			v := true
			filter.IsActive = &v
		case "false", "0":
			v := false
			filter.IsActive = &v
		default:
			writeError(w, http.StatusBadRequest, "INVALID_PARAM", "Parameter is_active harus bernilai true atau false.", nil)
			return
		}
	}

	users, err := h.repo.ListUsers(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memuat daftar user.", nil)
		return
	}

	summarySource := users
	if filter.Search != "" || filter.RoleCode != "" || filter.IsActive != nil {
		allUsers, err := h.repo.ListUsers(r.Context(), repository.UserFilter{})
		if err == nil {
			summarySource = allUsers
		}
	}

	summary := usersSummary{
		Total:      len(summarySource),
		RoleCounts: make(map[string]int),
	}
	for _, u := range summarySource {
		if u.IsActive {
			summary.Active++
		} else {
			summary.Inactive++
		}
		summary.RoleCounts[u.RoleCode]++
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"users":   users,
		"summary": summary,
	}, h.enableIDRG, "")
}

type createUserRequest struct {
	Username     string  `json:"username"`
	FullName     string  `json:"full_name"`
	EmployeeCode *string `json:"employee_code"`
	Password     string  `json:"password"`
	RoleCode     string  `json:"role_code"`
	SMFCode      *string `json:"smf_code"`
	KodeKoder    *string `json:"kode_koder"`
	IsActive     *bool   `json:"is_active"`
	FRM024Ref    *string `json:"frm024_ref"`
}

func (h *UsersHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Payload pembuatan user tidak valid.", nil)
		return
	}

	username := strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(username) {
		writeError(w, http.StatusBadRequest, "INVALID_USERNAME", "Username harus 3-64 karakter (huruf, angka, titik, garis bawah, atau strip).", nil)
		return
	}

	fullName := strings.TrimSpace(req.FullName)
	if fullName == "" || len(fullName) > 150 {
		writeError(w, http.StatusBadRequest, "INVALID_FULL_NAME", "Nama lengkap wajib diisi (maksimal 150 karakter).", nil)
		return
	}

	roleCode := strings.ToUpper(strings.TrimSpace(req.RoleCode))
	if !auth.IsValidRole(roleCode) {
		writeError(w, http.StatusBadRequest, "INVALID_ROLE", "Role tidak dikenal.", nil)
		return
	}

	smfCode := normalizeOptionalUpper(req.SMFCode)
	if roleCode == auth.RoleKetuaSMF && smfCode == nil {
		writeError(w, http.StatusBadRequest, "SMF_REQUIRED", "Role KETUA_SMF wajib memiliki smf_code.", nil)
		return
	}

	if err := auth.ValidatePasswordPolicy(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error(), nil)
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HASH_ERROR", "Gagal memproses password.", nil)
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	created, err := h.repo.CreateUser(r.Context(), repository.CreateUserInput{
		Username:     username,
		FullName:     fullName,
		EmployeeCode: normalizeOptionalString(req.EmployeeCode),
		PasswordHash: hash,
		RoleCode:     roleCode,
		SMFCode:      smfCode,
		KodeKoder:    normalizeOptionalString(req.KodeKoder),
		IsActive:     isActive,
		FRM024Ref:    normalizeOptionalString(req.FRM024Ref),
	})
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "Username sudah digunakan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal membuat akun user.", nil)
		return
	}

	middleware.RecordAudit(r.Context(), h.repo, r, "USER_CREATE", "users", created.Username, nil, sanitizeUserAudit(created), "")
	writeJSON(w, http.StatusCreated, created, h.enableIDRG, "")
}

type updateUserRequest struct {
	FullName           *string `json:"full_name"`
	EmployeeCode       *string `json:"employee_code"`
	RoleCode           *string `json:"role_code"`
	SMFCode            *string `json:"smf_code"`
	KodeKoder          *string `json:"kode_koder"`
	IsActive           *bool   `json:"is_active"`
	FRM024Ref          *string `json:"frm024_ref"`
	LastAccessReviewAt *string `json:"last_access_review_at"`
}

func (h *UsersHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID user tidak valid.", nil)
		return
	}

	existing, err := h.repo.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "User tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memuat data user.", nil)
		return
	}

	var req updateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Payload pembaruan user tidak valid.", nil)
		return
	}

	next := repository.UpdateUserInput{
		FullName:           existing.FullName,
		EmployeeCode:       existing.EmployeeCode,
		RoleCode:           existing.RoleCode,
		SMFCode:            existing.SMFCode,
		KodeKoder:          existing.KodeKoder,
		IsActive:           existing.IsActive,
		FRM024Ref:          existing.FRM024Ref,
		LastAccessReviewAt: existing.LastAccessReviewAt,
	}

	if req.FullName != nil {
		fn := strings.TrimSpace(*req.FullName)
		if fn == "" || len(fn) > 150 {
			writeError(w, http.StatusBadRequest, "INVALID_FULL_NAME", "Nama lengkap wajib diisi (maksimal 150 karakter).", nil)
			return
		}
		next.FullName = fn
	}
	if req.EmployeeCode != nil {
		next.EmployeeCode = normalizeOptionalString(req.EmployeeCode)
	}
	if req.RoleCode != nil {
		rc := strings.ToUpper(strings.TrimSpace(*req.RoleCode))
		if !auth.IsValidRole(rc) {
			writeError(w, http.StatusBadRequest, "INVALID_ROLE", "Role tidak dikenal.", nil)
			return
		}
		next.RoleCode = rc
	}
	if req.SMFCode != nil {
		next.SMFCode = normalizeOptionalUpper(req.SMFCode)
	}
	if req.KodeKoder != nil {
		next.KodeKoder = normalizeOptionalString(req.KodeKoder)
	}
	if req.IsActive != nil {
		next.IsActive = *req.IsActive
	}
	if req.FRM024Ref != nil {
		next.FRM024Ref = normalizeOptionalString(req.FRM024Ref)
	}
	if req.LastAccessReviewAt != nil {
		raw := strings.TrimSpace(*req.LastAccessReviewAt)
		if raw == "" {
			next.LastAccessReviewAt = nil
		} else {
			parsed, err := parseFlexibleTimestamp(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_TIMESTAMP", "Format last_access_review_at tidak valid (gunakan RFC3339 atau YYYY-MM-DD).", nil)
				return
			}
			next.LastAccessReviewAt = &parsed
		}
	}

	if next.RoleCode == auth.RoleKetuaSMF && next.SMFCode == nil {
		writeError(w, http.StatusBadRequest, "SMF_REQUIRED", "Role KETUA_SMF wajib memiliki smf_code.", nil)
		return
	}

	// Anti-Lockout & Last-Admin Guard
	actor, _ := middleware.AuthUserFromContext(r.Context())
	if actor != nil && actor.UserID == existing.ID && !next.IsActive {
		writeError(w, http.StatusBadRequest, "CANNOT_DEACTIVATE_SELF", "Admin IT tidak dapat menonaktifkan akun dirinya sendiri.", nil)
		return
	}
	if actor != nil && actor.UserID == existing.ID && existing.RoleCode == auth.RoleAdminIT && next.RoleCode != auth.RoleAdminIT {
		writeError(w, http.StatusConflict, "LAST_ADMIN_PROTECTED", "Admin IT tidak dapat menurunkan role akun dirinya sendiri.", nil)
		return
	}
	if existing.RoleCode == auth.RoleAdminIT && existing.IsActive && (!next.IsActive || next.RoleCode != auth.RoleAdminIT) {
		activeAdmins, err := h.repo.CountActiveUsersByRole(r.Context(), auth.RoleAdminIT)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memeriksa jumlah Admin IT aktif.", nil)
			return
		}
		if activeAdmins <= 1 {
			writeError(w, http.StatusConflict, "LAST_ADMIN_PROTECTED", "Minimal harus ada satu akun ADMIN_IT aktif di sistem.", nil)
			return
		}
	}

	updated, err := h.repo.UpdateUser(r.Context(), id, next)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "User tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memperbarui data user.", nil)
		return
	}

	action := "USER_UPDATE"
	if existing.IsActive && !updated.IsActive {
		action = "USER_DEACTIVATE"
		_ = h.repo.RevokeAllUserRefreshTokens(r.Context(), updated.ID)
	}

	middleware.RecordAudit(r.Context(), h.repo, r, action, "users", updated.Username, sanitizeUserAudit(existing), sanitizeUserAudit(updated), "")
	writeJSON(w, http.StatusOK, updated, h.enableIDRG, "")
}

type resetPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

func (h *UsersHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID user tidak valid.", nil)
		return
	}

	target, err := h.repo.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "User tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memuat data user.", nil)
		return
	}

	var req resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Payload reset password tidak valid.", nil)
		return
	}
	if err := auth.ValidatePasswordPolicy(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error(), nil)
		return
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HASH_ERROR", "Gagal memproses password baru.", nil)
		return
	}

	if err := h.repo.UpdateUserPassword(r.Context(), target.ID, newHash); err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal mereset password user.", nil)
		return
	}
	_ = h.repo.RevokeAllUserRefreshTokens(r.Context(), target.ID)

	middleware.RecordAudit(r.Context(), h.repo, r, "USER_RESET_PASSWORD", "users", target.Username, nil, map[string]any{
		"user_id":                target.ID,
		"revoked_refresh_tokens": true,
	}, "")

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "password_reset",
		"user_id":  target.ID,
		"username": target.Username,
	}, h.enableIDRG, "")
}

func normalizeOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	return &s
}

func normalizeOptionalUpper(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.ToUpper(strings.TrimSpace(*v))
	if s == "" {
		return nil
	}
	return &s
}

func parseFlexibleTimestamp(raw string) (time.Time, error) {
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC(), nil
	}
	ts, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	return ts.UTC(), nil
}

// sanitizeUserAudit strips sensitive fields (never includes password_hash) before writing to audit_logs.
func sanitizeUserAudit(u *repository.UserRecord) map[string]any {
	if u == nil {
		return nil
	}
	return map[string]any{
		"id":                    u.ID,
		"username":              u.Username,
		"full_name":             u.FullName,
		"employee_code":         u.EmployeeCode,
		"role_code":             u.RoleCode,
		"smf_code":              u.SMFCode,
		"kode_koder":            u.KodeKoder,
		"is_active":             u.IsActive,
		"frm024_ref":            u.FRM024Ref,
		"last_access_review_at": u.LastAccessReviewAt,
	}
}
