package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config holds all runtime configuration for Casemix Data Hub API and Workers.
// Zero secrets are hardcoded; production values MUST be supplied via environment variables.
type Config struct {
	AppEnv     string
	AppTZ      string
	APIPort    int
	LogLevel   string
	EnableIDRG bool

	// PostgreSQL
	DatabaseURL       string
	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBConnectTimeout  time.Duration

	// Auth & Security
	JWTSecret          string
	JWTAccessTTL       time.Duration
	JWTRefreshTTL      time.Duration
	CookieSecure       bool
	CORSAllowedOrigins []string
	HTTPSOrigin        string

	// Worker A: SIMRS Khanza Read-Only
	SIMRSAdapterMode  string // mock | http | mysql_ro
	SIMRSPollInterval time.Duration
	SIMRSAPIBaseURL   string
	SIMRSAPIToken     string
	SIMRSMySQLRODSN   string

	// Worker B: E-Klaim Kemenkes
	EKlaimAdapterMode       string // disabled | mock | live
	EKlaimPollInterval      time.Duration
	EKlaimBaseURL           string
	EKlaimSecretKey         string
	EKLAIMKodeRS            string
	EKlaimDebugMode         bool
	EnableEKlaimClaimStatus bool

	// Worker C: V-Klaim BPJS Kesehatan
	VKlaimAdapterMode  string // mock | live
	VKlaimPollInterval time.Duration
	VKlaimBaseURL      string
	VKlaimConsID       string
	VKlaimSecretKey    string
	VKlaimUserKey      string
}

// Load reads environment variables, applies safe development defaults, and validates invariants.
func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup enables deterministic unit testing without mutating process env.
func LoadFromLookup(lookup func(string) (string, bool)) (Config, error) {
	getStr := func(key, def string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}

	getStrAlias := func(primary, fallback, def string) string {
		if v := getStr(primary, ""); v != "" {
			return v
		}
		return getStr(fallback, def)
	}

	var errs []error

	getInt := func(key string, def int) int {
		raw := getStr(key, "")
		if raw == "" {
			return def
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid integer for %s: %w", key, err))
			return def
		}
		return n
	}

	getBool := func(key string, def bool) bool {
		raw := getStr(key, "")
		if raw == "" {
			return def
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid boolean for %s: %w", key, err))
			return def
		}
		return b
	}

	getDur := func(key string, def time.Duration) time.Duration {
		raw := getStr(key, "")
		if raw == "" {
			return def
		}
		d, err := time.ParseDuration(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid duration for %s: %w", key, err))
			return def
		}
		return d
	}

	originsRaw := getStr("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	simrsMySQLDSN := getStr("SIMRS_MYSQL_RO_DSN", "")
	if simrsMySQLDSN == "" {
		dbHost := getStr("SIMRS_DB_HOST", "")
		dbName := getStr("SIMRS_DB_NAME", "")
		dbUser := getStr("SIMRS_DB_USER", "")
		if dbHost != "" && dbName != "" && dbUser != "" {
			dbPort := getStr("SIMRS_DB_PORT", "3306")
			dbPass := getStrAlias("SIMRS_DB_PASS", "SIMRS_DB_PASSWORD", "")
			loc, err := time.LoadLocation("Asia/Makassar")
			if err != nil {
				loc = time.FixedZone("WITA", 8*3600)
			}
			mc := mysql.NewConfig()
			mc.User = dbUser
			mc.Passwd = dbPass
			mc.Net = "tcp"
			mc.Addr = net.JoinHostPort(dbHost, dbPort)
			mc.DBName = dbName
			mc.ParseTime = true
			mc.Loc = loc
			mc.Timeout = 5 * time.Second
			mc.ReadTimeout = 15 * time.Second
			simrsMySQLDSN = mc.FormatDSN()
		}
	}

	cfg := Config{
		AppEnv:     strings.ToLower(getStr("APP_ENV", "development")),
		AppTZ:      getStr("APP_TZ", "Asia/Makassar"),
		APIPort:    getInt("API_PORT", 8080),
		LogLevel:   strings.ToLower(getStr("LOG_LEVEL", "info")),
		EnableIDRG: getBool("ENABLE_IDRG", false),

		DatabaseURL:       getStr("DATABASE_URL", ""),
		DBMaxConns:        int32(getInt("DB_MAX_CONNS", 20)),
		DBMinConns:        int32(getInt("DB_MIN_CONNS", 2)),
		DBMaxConnLifetime: getDur("DB_MAX_CONN_LIFETIME", 30*time.Minute),
		DBConnectTimeout:  getDur("DB_CONNECT_TIMEOUT", 5*time.Second),

		JWTSecret:          getStr("JWT_SECRET", "dev-only-insecure-jwt-secret-min-32-chars"),
		JWTAccessTTL:       getDur("JWT_ACCESS_TTL", 15*time.Minute),
		JWTRefreshTTL:      getDur("JWT_REFRESH_TTL", 7*24*time.Hour),
		CookieSecure:       getBool("COOKIE_SECURE", false),
		CORSAllowedOrigins: origins,
		HTTPSOrigin:        getStr("GOCASEMIX_HTTPS_ORIGIN", ""),

		SIMRSAdapterMode:  strings.ToLower(getStr("SIMRS_ADAPTER_MODE", "mock")),
		SIMRSPollInterval: getDur("SIMRS_POLL_INTERVAL", 15*time.Minute),
		SIMRSAPIBaseURL:   strings.TrimRight(getStr("SIMRS_API_BASE_URL", ""), "/"),
		SIMRSAPIToken:     getStr("SIMRS_API_TOKEN", ""),
		SIMRSMySQLRODSN:   simrsMySQLDSN,

		EKlaimAdapterMode:       strings.ToLower(getStr("EKLAIM_ADAPTER_MODE", "mock")),
		EKlaimPollInterval:      getDur("EKLAIM_POLL_INTERVAL", 30*time.Minute),
		EKlaimBaseURL:           strings.TrimRight(getStrAlias("EKLAIM_BASE_URL", "EKLAIM_WS_URL", getStr("INACBG_BASE_URL", "")), "/"),
		EKlaimSecretKey:         getStrAlias("EKLAIM_SECRET_KEY", "EKLAIM_ENCRYPTION_KEY", getStr("INACBG_KEY", "")),
		EKLAIMKodeRS:            getStr("EKLAIM_KODE_RS", ""),
		EKlaimDebugMode:         getBool("EKLAIM_DEBUG_MODE", false),
		EnableEKlaimClaimStatus: getBool("ENABLE_EKLAIM_CLAIM_STATUS", false),

		VKlaimAdapterMode:  strings.ToLower(getStr("VKLAIM_ADAPTER_MODE", "mock")),
		VKlaimPollInterval: getDur("VKLAIM_POLL_INTERVAL", 60*time.Minute),
		VKlaimBaseURL:      strings.TrimRight(getStrAlias("VKLAIM_BASE_URL", "BPJS_BASE_URL", ""), "/"),
		VKlaimConsID:       getStrAlias("VKLAIM_CONS_ID", "BPJS_CONS_ID", ""),
		VKlaimSecretKey:    getStrAlias("VKLAIM_SECRET_KEY", "BPJS_SECRET_KEY", ""),
		VKlaimUserKey:      getStrAlias("VKLAIM_USER_KEY", "BPJS_USER_KEY", ""),
	}

	if err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

func (c Config) HasLiveSIMRS() bool {
	return c.SIMRSAdapterMode == "mysql_ro" || c.SIMRSAdapterMode == "http"
}

func (c Config) SupportsHistoricalImport() bool {
	return c.HasLiveSIMRS() && c.VKlaimAdapterMode == "live"
}

// Validate enforces structural and security invariants on loaded configuration.
func (c Config) Validate() error {
	var errs []error

	if c.APIPort < 1 || c.APIPort > 65535 {
		errs = append(errs, fmt.Errorf("API_PORT must be between 1 and 65535, got %d", c.APIPort))
	}
	if _, err := time.LoadLocation(c.AppTZ); err != nil {
		errs = append(errs, fmt.Errorf("invalid APP_TZ %q: %w", c.AppTZ, err))
	}
	if c.DBMaxConns < 1 || c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		errs = append(errs, fmt.Errorf("invalid DB pool bounds: min=%d max=%d", c.DBMinConns, c.DBMaxConns))
	}
	if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 characters"))
	}
	if c.AppEnv == "production" {
		if c.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required in production"))
		}
		if strings.Contains(c.JWTSecret, "dev-only") || strings.Contains(c.JWTSecret, "change_me") {
			errs = append(errs, errors.New("JWT_SECRET must not use placeholder/dev value in production"))
		}
		if !c.CookieSecure {
			errs = append(errs, errors.New("COOKIE_SECURE must be true in production"))
		}
	}
	if (c.AppEnv == "production" || c.AppEnv == "prod") && c.EKlaimDebugMode {
		errs = append(errs, errors.New("EKLAIM_DEBUG_MODE must be false in production"))
	}

	switch c.SIMRSAdapterMode {
	case "mock":
	case "http":
		if c.SIMRSAPIBaseURL == "" {
			errs = append(errs, errors.New("SIMRS_API_BASE_URL is required when SIMRS_ADAPTER_MODE=http"))
		}
	case "mysql_ro":
		if c.SIMRSMySQLRODSN == "" {
			errs = append(errs, errors.New("SIMRS_MYSQL_RO_DSN is required when SIMRS_ADAPTER_MODE=mysql_ro"))
		}
	default:
		errs = append(errs, fmt.Errorf("unsupported SIMRS_ADAPTER_MODE %q (allowed: mock, http, mysql_ro)", c.SIMRSAdapterMode))
	}

	switch c.EKlaimAdapterMode {
	case "mock", "disabled":
	case "live":
		if c.EKlaimBaseURL == "" || (!c.EKlaimDebugMode && len(c.EKlaimSecretKey) != 64) {
			errs = append(errs, errors.New("EKLAIM_BASE_URL and 64-char hex EKLAIM_SECRET_KEY are required when EKLAIM_ADAPTER_MODE=live"))
		}
	default:
		errs = append(errs, fmt.Errorf("unsupported EKLAIM_ADAPTER_MODE %q (allowed: disabled, mock, live)", c.EKlaimAdapterMode))
	}

	switch c.VKlaimAdapterMode {
	case "mock":
	case "live":
		if c.VKlaimBaseURL == "" || c.VKlaimConsID == "" || c.VKlaimSecretKey == "" || c.VKlaimUserKey == "" {
			errs = append(errs, errors.New("VKLAIM_BASE_URL, VKLAIM_CONS_ID, VKLAIM_SECRET_KEY, and VKLAIM_USER_KEY are required when VKLAIM_ADAPTER_MODE=live"))
		}
	default:
		errs = append(errs, fmt.Errorf("unsupported VKLAIM_ADAPTER_MODE %q (allowed: mock, live)", c.VKlaimAdapterMode))
	}

	if c.SIMRSPollInterval <= 0 || c.EKlaimPollInterval <= 0 || c.VKlaimPollInterval <= 0 {
		errs = append(errs, errors.New("worker poll intervals must be positive durations"))
	}

	return errors.Join(errs...)
}
