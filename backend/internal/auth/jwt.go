package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTokenCookieName  = "casemix_access_token"
	RefreshTokenCookieName = "casemix_refresh_token"
	CSRFCookieName         = "casemix_csrf_token"
	CSRFHeaderName         = "X-CSRF-Token"
)

var (
	ErrInvalidToken = errors.New("invalid or expired token")
	ErrWeakSecret   = errors.New("jwt secret must be at least 32 bytes")
)

// AuthUser represents the authenticated principal stored in JWT claims and request context.
// Zero PII: contains only system role/identity metadata, never patient data.
type AuthUser struct {
	UserID    int64   `json:"user_id"`
	Username  string  `json:"username"`
	FullName  string  `json:"full_name"`
	Role      string  `json:"role"`
	SMFCode   *string `json:"smf_code,omitempty"`
	KodeKoder *string `json:"kode_koder,omitempty"`
}

// Claims embeds AuthUser into standard JWT RegisteredClaims.
type Claims struct {
	UserID    int64   `json:"uid"`
	Username  string  `json:"usr"`
	FullName  string  `json:"name"`
	Role      string  `json:"role"`
	SMFCode   *string `json:"smf,omitempty"`
	KodeKoder *string `json:"kdr,omitempty"`
	jwt.RegisteredClaims
}

// TokenManager handles HS256 JWT access tokens, opaque refresh tokens, and cookie helpers.
type TokenManager struct {
	secret       []byte
	accessTTL    time.Duration
	refreshTTL   time.Duration
	cookieSecure bool
	nowFn        func() time.Time
}

// NewTokenManager constructs a TokenManager with validated HS256 secret.
func NewTokenManager(secret string, accessTTL, refreshTTL time.Duration, cookieSecure bool) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, ErrWeakSecret
	}
	if accessTTL <= 0 {
		accessTTL = 15 * time.Minute
	}
	if refreshTTL <= 0 {
		refreshTTL = 7 * 24 * time.Hour
	}
	return &TokenManager{
		secret:       []byte(secret),
		accessTTL:    accessTTL,
		refreshTTL:   refreshTTL,
		cookieSecure: cookieSecure,
		nowFn:        func() time.Time { return time.Now().UTC() },
	}, nil
}

// GenerateAccessToken signs an HS256 JWT for the given AuthUser.
func (tm *TokenManager) GenerateAccessToken(user AuthUser) (string, time.Time, error) {
	now := tm.nowFn()
	exp := now.Add(tm.accessTTL)
	claims := Claims{
		UserID:    user.UserID,
		Username:  user.Username,
		FullName:  user.FullName,
		Role:      user.Role,
		SMFCode:   user.SMFCode,
		KodeKoder: user.KodeKoder,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "casemix-hub",
			Subject:   fmt.Sprintf("%d", user.UserID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(tm.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt: %w", err)
	}
	return signed, exp, nil
}

// ParseAccessToken validates an HS256 JWT and returns the authenticated user.
func (tm *TokenManager) ParseAccessToken(tokenString string) (*AuthUser, error) {
	if tokenString == "" {
		return nil, ErrInvalidToken
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(tm.nowFn),
	)
	tok, err := parser.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		return tm.secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := tok.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}

	return &AuthUser{
		UserID:    claims.UserID,
		Username:  claims.Username,
		FullName:  claims.FullName,
		Role:      claims.Role,
		SMFCode:   claims.SMFCode,
		KodeKoder: claims.KodeKoder,
	}, nil
}

// RefreshTTL returns the configured refresh token lifetime.
func (tm *TokenManager) RefreshTTL() time.Duration {
	return tm.refreshTTL
}

// GenerateOpaqueToken generates a cryptographically secure 256-bit base64url token.
func GenerateOpaqueToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashRefreshToken returns the lowercase SHA-256 hex digest (64 chars) stored in user_refresh_tokens.
func HashRefreshToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// GenerateUUIDv4 generates a random RFC 4122 UUID v4 string for refresh token families.
func GenerateUUIDv4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// SetAuthCookies writes HttpOnly access/refresh cookies and readable CSRF double-submit cookie.
func (tm *TokenManager) SetAuthCookies(w http.ResponseWriter, accessToken, refreshToken, csrfToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     AccessTokenCookieName,
		Value:    accessToken,
		Path:     "/api",
		HttpOnly: true,
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(tm.accessTTL.Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshTokenCookieName,
		Value:    refreshToken,
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(tm.refreshTTL.Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false, // Must be readable by SPA to send X-CSRF-Token header
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(tm.refreshTTL.Seconds()),
	})
}

// ClearAuthCookies invalidates access, refresh, and CSRF cookies.
func (tm *TokenManager) ClearAuthCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     AccessTokenCookieName,
		Value:    "",
		Path:     "/api",
		HttpOnly: true,
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshTokenCookieName,
		Value:    "",
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		Secure:   tm.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
