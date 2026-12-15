package eklaim

import (
	"fmt"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/config"
)

// NewProvider returns nil when E-Klaim is disabled.
func NewProvider(cfg config.Config) (EKlaimProvider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.EKlaimAdapterMode)) {
	case "disabled":
		return nil, nil
	case "", "mock":
		return NewMockAdapter(cfg.EnableIDRG), nil
	case "live":
		if cfg.EKlaimDebugMode && isProductionEnv(cfg.AppEnv) {
			return nil, ErrDebugModeForbiddenInProd
		}
		if strings.TrimSpace(cfg.EKlaimBaseURL) == "" || (!cfg.EKlaimDebugMode && len(strings.TrimSpace(cfg.EKlaimSecretKey)) != 64) {
			return nil, fmt.Errorf("EKLAIM_BASE_URL and 64-char hex EKLAIM_SECRET_KEY are required when EKLAIM_ADAPTER_MODE=live")
		}
		adapter := NewLiveAdapter(cfg.EKlaimBaseURL, cfg.EKlaimSecretKey, cfg.EKLAIMKodeRS, cfg.EnableIDRG, nil)
		if cfg.EKlaimDebugMode {
			if err := adapter.SetDebugMode(true, cfg.AppEnv); err != nil {
				return nil, err
			}
		}
		return adapter, nil
	default:
		return nil, fmt.Errorf("unsupported EKLAIM_ADAPTER_MODE %q (allowed: disabled, mock, live)", cfg.EKlaimAdapterMode)
	}
}
