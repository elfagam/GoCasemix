package vklaim

import (
	"fmt"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/config"
)

// NewProvider constructs the configured VKlaimProvider (mock | live).
func NewProvider(cfg config.Config) (VKlaimProvider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.VKlaimAdapterMode)) {
	case "", "mock":
		return NewMockAdapter(), nil
	case "live":
		if strings.TrimSpace(cfg.VKlaimBaseURL) == "" ||
			strings.TrimSpace(cfg.VKlaimConsID) == "" ||
			strings.TrimSpace(cfg.VKlaimSecretKey) == "" ||
			strings.TrimSpace(cfg.VKlaimUserKey) == "" {
			return nil, fmt.Errorf("VKLAIM_BASE_URL, VKLAIM_CONS_ID, VKLAIM_SECRET_KEY, and VKLAIM_USER_KEY are required when VKLAIM_ADAPTER_MODE=live")
		}
		return NewLiveAdapter(cfg.VKlaimBaseURL, cfg.VKlaimConsID, cfg.VKlaimSecretKey, cfg.VKlaimUserKey, nil), nil
	default:
		return nil, fmt.Errorf("unsupported VKLAIM_ADAPTER_MODE %q (allowed: mock, live)", cfg.VKlaimAdapterMode)
	}
}
