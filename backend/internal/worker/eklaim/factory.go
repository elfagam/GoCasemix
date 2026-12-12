package eklaim

import (
	"fmt"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/config"
)

// NewProvider constructs the configured EKlaimProvider (mock | live).
func NewProvider(cfg config.Config) (EKlaimProvider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.EKlaimAdapterMode)) {
	case "", "mock":
		return NewMockAdapter(cfg.EnableIDRG), nil
	case "live":
		if strings.TrimSpace(cfg.EKlaimBaseURL) == "" || len(strings.TrimSpace(cfg.EKlaimSecretKey)) != 64 {
			return nil, fmt.Errorf("EKLAIM_BASE_URL and 64-char hex EKLAIM_SECRET_KEY are required when EKLAIM_ADAPTER_MODE=live")
		}
		return NewLiveAdapter(cfg.EKlaimBaseURL, cfg.EKlaimSecretKey, cfg.EKLAIMKodeRS, cfg.EnableIDRG, nil), nil
	default:
		return nil, fmt.Errorf("unsupported EKLAIM_ADAPTER_MODE %q (allowed: mock, live)", cfg.EKlaimAdapterMode)
	}
}
