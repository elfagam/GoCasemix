package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mapLookup(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFromLookup(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("expected default dev config to be valid, got error: %v", err)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want development", cfg.AppEnv)
	}
	if cfg.AppTZ != "Asia/Makassar" {
		t.Errorf("AppTZ = %q, want Asia/Makassar", cfg.AppTZ)
	}
	if cfg.APIPort != 8080 {
		t.Errorf("APIPort = %d, want 8080", cfg.APIPort)
	}
	if cfg.EnableIDRG {
		t.Errorf("EnableIDRG = true, want false by default")
	}
	if cfg.EKlaimDebugMode {
		t.Errorf("EKlaimDebugMode = true, want false by default")
	}
	if cfg.SIMRSAdapterMode != "mock" || cfg.EKlaimAdapterMode != "mock" || cfg.VKlaimAdapterMode != "mock" {
		t.Errorf("expected all adapters to default to mock, got simrs=%s eklaim=%s vklaim=%s",
			cfg.SIMRSAdapterMode, cfg.EKlaimAdapterMode, cfg.VKlaimAdapterMode)
	}
	if cfg.JWTAccessTTL != 15*time.Minute {
		t.Errorf("JWTAccessTTL = %v, want 15m", cfg.JWTAccessTTL)
	}
}

func TestLoadEKlaimIntranetModes(t *testing.T) {
	disabled, err := LoadFromLookup(mapLookup(map[string]string{"EKLAIM_ADAPTER_MODE": "disabled"}))
	if err != nil || disabled.EKlaimAdapterMode != "disabled" {
		t.Fatalf("disabled mode should load without credentials: %v", err)
	}

	key := strings.Repeat("ab", 32)
	live, err := LoadFromLookup(mapLookup(map[string]string{
		"EKLAIM_ADAPTER_MODE": "live",
		"INACBG_BASE_URL":     "http://eklaim.internal/E-Klaim/ws.php",
		"INACBG_KEY":          key,
	}))
	if err != nil {
		t.Fatalf("live mode should accept intranet aliases: %v", err)
	}
	if live.EKlaimBaseURL != "http://eklaim.internal/E-Klaim/ws.php" || live.EKlaimSecretKey != key {
		t.Fatal("intranet URL or key was not loaded")
	}
}

func TestLoadProductionValidation(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV": "production",
	}))
	if err == nil {
		t.Fatal("expected production config without secrets/DB/CookieSecure to fail")
	}
	for _, want := range []string{"DATABASE_URL", "JWT_SECRET", "COOKIE_SECURE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected error to mention %s, got: %v", want, err)
		}
	}

	validProd, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":       "production",
		"DATABASE_URL":  "postgres://u:p@db:5432/casemix_hub?sslmode=require",
		"JWT_SECRET":    "super-strong-random-production-secret-key-2027-rsas",
		"COOKIE_SECURE": "true",
		"ENABLE_IDRG":   "true",
	}))
	if err != nil {
		t.Fatalf("expected valid production config to pass, got: %v", err)
	}
	if !validProd.EnableIDRG {
		t.Errorf("expected EnableIDRG=true")
	}
}

func TestLoadAdapterModeValidation(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "invalid simrs mode",
			env:     map[string]string{"SIMRS_ADAPTER_MODE": "ftp"},
			wantErr: "unsupported SIMRS_ADAPTER_MODE",
		},
		{
			name:    "simrs http missing url",
			env:     map[string]string{"SIMRS_ADAPTER_MODE": "http"},
			wantErr: "SIMRS_API_BASE_URL",
		},
		{
			name:    "simrs mysql_ro missing dsn",
			env:     map[string]string{"SIMRS_ADAPTER_MODE": "mysql_ro"},
			wantErr: "SIMRS_MYSQL_RO_DSN",
		},
		{
			name:    "eklaim live short key",
			env:     map[string]string{"EKLAIM_ADAPTER_MODE": "live", "EKLAIM_BASE_URL": "http://eklaim", "EKLAIM_SECRET_KEY": "short"},
			wantErr: "64-char hex EKLAIM_SECRET_KEY",
		},
		{
			name:    "vklaim live missing creds",
			env:     map[string]string{"VKLAIM_ADAPTER_MODE": "live"},
			wantErr: "VKLAIM_CONS_ID",
		},
		{
			name:    "invalid port",
			env:     map[string]string{"API_PORT": "99999"},
			wantErr: "API_PORT",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFromLookup(mapLookup(tc.env))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestLoadDotEnvIfPresent(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := strings.Join([]string{
		"# full line comment",
		"   # indented comment",
		"",
		"TEST_DOTENV_PLAIN=hello_world # inline comment",
		`TEST_DOTENV_DQUOTE="value with spaces # inside" # trailing comment`,
		`TEST_DOTENV_SQUOTE='single # quoted' # trailing comment`,
		`export TEST_DOTENV_EXPORT="exported_val" # comment`,
		"TEST_DOTENV_EXISTING=from_file",
		"TEST_DOTENV_HASH_NO_SPACE=pass#123",
	}, "\n")
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp env: %v", err)
	}

	keys := []string{
		"TEST_DOTENV_PLAIN",
		"TEST_DOTENV_DQUOTE",
		"TEST_DOTENV_SQUOTE",
		"TEST_DOTENV_EXPORT",
		"TEST_DOTENV_EXISTING",
		"TEST_DOTENV_HASH_NO_SPACE",
	}
	for _, k := range keys {
		t.Cleanup(func() { _ = os.Unsetenv(k) })
		_ = os.Unsetenv(k)
	}
	t.Setenv("TEST_DOTENV_EXISTING", "from_os_env")

	LoadDotEnvIfPresent(filepath.Join(dir, "missing.env"), envPath)

	want := map[string]string{
		"TEST_DOTENV_PLAIN":         "hello_world",
		"TEST_DOTENV_DQUOTE":        "value with spaces # inside",
		"TEST_DOTENV_SQUOTE":        "single # quoted",
		"TEST_DOTENV_EXPORT":        "exported_val",
		"TEST_DOTENV_EXISTING":      "from_os_env",
		"TEST_DOTENV_HASH_NO_SPACE": "pass#123",
	}
	for k, w := range want {
		if got := os.Getenv(k); got != w {
			t.Errorf("env %s = %q, want %q", k, got, w)
		}
	}
}

func TestLoadAliasesAndTrailingSlash(t *testing.T) {
	hexKey := strings.Repeat("ab", 32)
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"SIMRS_ADAPTER_MODE":    "http",
		"SIMRS_API_BASE_URL":    "http://simrs.internal:8081///",
		"EKLAIM_ADAPTER_MODE":   "live",
		"EKLAIM_WS_URL":         "http://eklaim.internal/E-Klaim/ws.php/",
		"EKLAIM_ENCRYPTION_KEY": hexKey,
		"EKLAIM_KODE_RS":        "7371001",
		"VKLAIM_ADAPTER_MODE":   "live",
		"BPJS_BASE_URL":         "https://apijkn.bpjs-kesehatan.go.id/vclaim-rest/",
		"BPJS_CONS_ID":          "12345",
		"BPJS_SECRET_KEY":       "bpjs-secret",
		"BPJS_USER_KEY":         "bpjs-user-key",
	}))
	if err != nil {
		t.Fatalf("expected aliased config to pass, got error: %v", err)
	}

	if cfg.SIMRSAPIBaseURL != "http://simrs.internal:8081" {
		t.Errorf("SIMRSAPIBaseURL = %q", cfg.SIMRSAPIBaseURL)
	}
	if cfg.EKlaimBaseURL != "http://eklaim.internal/E-Klaim/ws.php" {
		t.Errorf("EKlaimBaseURL = %q", cfg.EKlaimBaseURL)
	}
	if cfg.EKlaimSecretKey != hexKey {
		t.Errorf("EKlaimSecretKey mismatch")
	}
	if cfg.EKLAIMKodeRS != "7371001" {
		t.Errorf("EKLAIMKodeRS = %q, want 7371001", cfg.EKLAIMKodeRS)
	}
	if cfg.VKlaimBaseURL != "https://apijkn.bpjs-kesehatan.go.id/vclaim-rest" {
		t.Errorf("VKlaimBaseURL = %q", cfg.VKlaimBaseURL)
	}
	if cfg.VKlaimConsID != "12345" || cfg.VKlaimSecretKey != "bpjs-secret" || cfg.VKlaimUserKey != "bpjs-user-key" {
		t.Errorf("VKlaim alias fields not mapped: cons=%q secret=%q user=%q", cfg.VKlaimConsID, cfg.VKlaimSecretKey, cfg.VKlaimUserKey)
	}
}

func TestLoadSIMRSMySQLDSNAssembly(t *testing.T) {
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"SIMRS_ADAPTER_MODE": "mysql_ro",
		"SIMRS_DB_HOST":      "10.10.0.5",
		"SIMRS_DB_NAME":      "sik_khanza",
		"SIMRS_DB_USER":      "casemix_ro",
		"SIMRS_DB_PASS":      "s3cr#t",
	}))
	if err != nil {
		t.Fatalf("expected assembled MySQL DSN config to pass, got error: %v", err)
	}
	for _, substr := range []string{
		"casemix_ro:s3cr#t@tcp(10.10.0.5:3306)/sik_khanza",
		"parseTime=true",
		"loc=Asia%2FMakassar",
		"timeout=5s",
		"readTimeout=15s",
	} {
		if !strings.Contains(cfg.SIMRSMySQLRODSN, substr) {
			t.Errorf("assembled DSN %q missing %q", cfg.SIMRSMySQLRODSN, substr)
		}
	}

	// Explicit SIMRS_MYSQL_RO_DSN takes precedence over SIMRS_DB_* fields.
	explicit := "custom:pw@tcp(127.0.0.1:3307)/db?parseTime=true"
	cfg2, err := LoadFromLookup(mapLookup(map[string]string{
		"SIMRS_ADAPTER_MODE": "mysql_ro",
		"SIMRS_MYSQL_RO_DSN": explicit,
		"SIMRS_DB_HOST":      "ignored-host",
		"SIMRS_DB_NAME":      "ignored-db",
		"SIMRS_DB_USER":      "ignored-user",
	}))
	if err != nil {
		t.Fatalf("explicit DSN failed: %v", err)
	}
	if cfg2.SIMRSMySQLRODSN != explicit {
		t.Errorf("SIMRSMySQLRODSN = %q, want %q", cfg2.SIMRSMySQLRODSN, explicit)
	}
}

func TestLoadEKlaimDebugModeGuard(t *testing.T) {
	// Blocked in APP_ENV=production
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":           "production",
		"DATABASE_URL":      "postgres://u:p@db:5432/casemix_hub?sslmode=require",
		"JWT_SECRET":        "super-strong-random-production-secret-key-2027-rsas",
		"COOKIE_SECURE":     "true",
		"EKLAIM_DEBUG_MODE": "true",
	}))
	if err == nil || !strings.Contains(err.Error(), "EKLAIM_DEBUG_MODE") {
		t.Fatalf("expected EKLAIM_DEBUG_MODE error in production, got: %v", err)
	}

	// Blocked in APP_ENV=prod
	_, err = LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":           "prod",
		"EKLAIM_DEBUG_MODE": "true",
	}))
	if err == nil || !strings.Contains(err.Error(), "EKLAIM_DEBUG_MODE") {
		t.Fatalf("expected EKLAIM_DEBUG_MODE error in prod, got: %v", err)
	}

	// Allowed in development
	devCfg, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":             "development",
		"EKLAIM_ADAPTER_MODE": "live",
		"EKLAIM_BASE_URL":     "http://localhost:8088/E-Klaim/ws.php",
		"EKLAIM_DEBUG_MODE":   "true",
	}))
	if err != nil {
		t.Fatalf("expected EKLAIM_DEBUG_MODE=true to be allowed in development, got: %v", err)
	}
	if !devCfg.EKlaimDebugMode {
		t.Errorf("expected EKlaimDebugMode=true")
	}
}
