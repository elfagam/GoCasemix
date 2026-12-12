package config

import (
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
	if cfg.SIMRSAdapterMode != "mock" || cfg.EKlaimAdapterMode != "mock" || cfg.VKlaimAdapterMode != "mock" {
		t.Errorf("expected all adapters to default to mock, got simrs=%s eklaim=%s vklaim=%s",
			cfg.SIMRSAdapterMode, cfg.EKlaimAdapterMode, cfg.VKlaimAdapterMode)
	}
	if cfg.JWTAccessTTL != 15*time.Minute {
		t.Errorf("JWTAccessTTL = %v, want 15m", cfg.JWTAccessTTL)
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
