package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/auth"
)

type ctxKey string

const (
	ctxKeyAuthUser ctxKey = "auth_user"
	ctxKeySMFScope ctxKey = "smf_scope"
)

// AuthUserFromContext extracts the authenticated user from request context.
func AuthUserFromContext(ctx context.Context) (*auth.AuthUser, bool) {
	u, ok := ctx.Value(ctxKeyAuthUser).(*auth.AuthUser)
	return u, ok && u != nil
}

// SMFScopeFromContext extracts the enforced SMF scope (empty string means ALL).
func SMFScopeFromContext(ctx context.Context) string {
	s, _ := ctx.Value(ctxKeySMFScope).(string)
	return s
}

// WithAuthUser returns a new context containing the given AuthUser (useful in tests).
func WithAuthUser(ctx context.Context, user *auth.AuthUser) context.Context {
	return context.WithValue(ctx, ctxKeyAuthUser, user)
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

// Authenticate validates the HttpOnly JWT cookie (or Bearer token fallback) and populates context.
func Authenticate(tm *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var rawToken string
			if c, err := r.Cookie(auth.AccessTokenCookieName); err == nil && c.Value != "" {
				rawToken = c.Value
			} else if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
				rawToken = strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
			}

			if rawToken == "" {
				writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
				return
			}

			user, err := tm.ParseAccessToken(rawToken)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Sesi tidak valid atau telah kedaluwarsa.")
				return
			}

			ctx := context.WithValue(r.Context(), ctxKeyAuthUser, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoles restricts access to users holding one of the allowed roles.
func RequireRoles(allowed ...string) func(http.Handler) http.Handler {
	allowedSet := make(map[string]bool, len(allowed))
	for _, r := range allowed {
		allowedSet[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := AuthUserFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
				return
			}
			if !allowedSet[user.Role] {
				writeJSONError(w, http.StatusForbidden, "FORBIDDEN", "Peran Anda tidak memiliki izin untuk mengakses sumber daya ini.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequirePermission enforces RBAC permissions defined in auth.HasPermission.
func RequirePermission(perm auth.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := AuthUserFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
				return
			}
			if !auth.HasPermission(user.Role, perm) {
				writeJSONError(w, http.StatusForbidden, "FORBIDDEN", "Peran Anda tidak memiliki izin untuk fitur ini.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// EnforceSMFIsolation enforces row-level SMF scope for KETUA_SMF on query parameter ?smf_code=...
func EnforceSMFIsolation() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := AuthUserFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
				return
			}
			requested := r.URL.Query().Get("smf_code")
			enforced, err := auth.EnforceSMFScope(user, requested)
			if err != nil {
				writeJSONError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "Ketua SMF hanya dapat mengakses data SMF miliknya sendiri.")
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeySMFScope, enforced)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// CSRFProtect enforces double-submit cookie verification (X-CSRF-Token == casemix_csrf_token)
// on all state-changing HTTP methods (POST, PUT, PATCH, DELETE), exempting login and refresh.
func CSRFProtect() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				if r.URL.Path == "/api/v1/auth/login" || r.URL.Path == "/api/v1/auth/refresh" {
					next.ServeHTTP(w, r)
					return
				}
				cookie, err := r.Cookie(auth.CSRFCookieName)
				headerVal := r.Header.Get(auth.CSRFHeaderName)
				if err != nil || cookie.Value == "" || headerVal == "" ||
					subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(headerVal)) != 1 {
					writeJSONError(w, http.StatusForbidden, "CSRF_INVALID", "Token CSRF tidak valid atau tidak ditemukan.")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORS applies credential-aware CORS headers for whitelisted origins.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.TrimSpace(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP extracts a clean IP address string (without port) for immutable audit logs.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if ip := net.ParseIP(first); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(r.RemoteAddr)); ip != nil {
		return ip.String()
	}
	return "127.0.0.1"
}
