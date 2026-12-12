package simrs

import (
	"fmt"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/config"
)

// NewProvider constructs the configured SIMRSProvider (mock | http | mysql_ro).
func NewProvider(cfg config.Config) (SIMRSProvider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.SIMRSAdapterMode)) {
	case "", "mock":
		return NewMockAdapter(), nil
	case "http":
		if strings.TrimSpace(cfg.SIMRSAPIBaseURL) == "" {
			return nil, fmt.Errorf("SIMRS_API_BASE_URL is required when SIMRS_ADAPTER_MODE=http")
		}
		return NewHTTPAdapter(cfg.SIMRSAPIBaseURL, cfg.SIMRSAPIToken, nil), nil
	case "mysql_ro":
		if strings.TrimSpace(cfg.SIMRSMySQLRODSN) == "" {
			return nil, fmt.Errorf("SIMRS_MYSQL_RO_DSN is required when SIMRS_ADAPTER_MODE=mysql_ro")
		}
		return NewMySQLROAdapter(cfg.SIMRSMySQLRODSN)
	default:
		return nil, fmt.Errorf("unsupported SIMRS_ADAPTER_MODE %q (allowed: mock, http, mysql_ro)", cfg.SIMRSAdapterMode)
	}
}
