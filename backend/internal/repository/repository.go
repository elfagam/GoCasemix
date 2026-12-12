package repository

import (
	"context"
	"errors"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/worker"
)

var (
	ErrNotFound = errors.New("record not found")
)

// UserRecord represents a row in the users table (Zero PII — system account only).
type UserRecord struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	FullName     string     `json:"full_name"`
	PasswordHash string     `json:"-"`
	RoleCode     string     `json:"role_code"`
	SMFCode      *string    `json:"smf_code,omitempty"`
	KodeKoder    *string    `json:"kode_koder,omitempty"`
	IsActive     bool       `json:"is_active"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

// RefreshTokenRecord represents a row in user_refresh_tokens (SHA-256 hashed).
type RefreshTokenRecord struct {
	ID            int64
	UserID        int64
	TokenFamilyID string
	TokenHash     string
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	ReplacedByID  *int64
	UserAgent     string
	IPAddress     string
}

// SystemSetting represents a configurable parameter in system_settings.
type SystemSetting struct {
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	ValueType   string    `json:"value_type"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DashboardFilter carries global query parameters for Wave 1 dashboard endpoints.
type DashboardFilter struct {
	Tahun      int
	Bulan      *int
	JenisRawat string // optional: RI | RJ
	SMFCode    string // enforced for KETUA_SMF
}

// Repository unifies Auth, Settings, Sync Worker, Audit Log, and Wave 1 Dashboard data access.
type Repository interface {
	worker.Store
	middleware.AuditRecorder

	// Auth & Sessions
	GetUserByUsername(ctx context.Context, username string) (*UserRecord, error)
	GetUserByID(ctx context.Context, id int64) (*UserRecord, error)
	UpdateUserLastLogin(ctx context.Context, userID int64, ts time.Time) error

	CreateRefreshToken(ctx context.Context, tok RefreshTokenRecord) (int64, error)
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*RefreshTokenRecord, error)
	RotateRefreshToken(ctx context.Context, oldID int64, newTok RefreshTokenRecord) (int64, error)
	RevokeRefreshTokenByHash(ctx context.Context, tokenHash string) error
	RevokeRefreshTokenFamily(ctx context.Context, familyID string) error

	// Settings
	ListSettings(ctx context.Context) ([]SystemSetting, error)
	UpsertSettings(ctx context.Context, updates map[string]string, updatedBy *int64) error

	// Wave 1 Dashboard Queries (D01, D02, D09, D11, D12)
	QueryD01Input(ctx context.Context, filter DashboardFilter) (metrics.D01Input, error)
	QueryD02Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D02RawRow, error)
	QueryD09Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D09GroupInput, error)
	QueryD11Rows(ctx context.Context, filter DashboardFilter, longLOSThreshold int) ([]metrics.D11SMFInput, error)
	QueryD12Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D12SMFInput, error)
}
