package auth

import (
	internalconfig "github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"net/http"
)

func (m *Manager) checkModelAccess(model string, providers []string) error {
	cfg, _ := m.runtimeConfig.Load().(*internalconfig.Config)
	if cfg == nil {
		return nil
	}
	if cfg.ModelAccess.ModelDisabled(model) {
		return NewRequestScopedError("model is disabled by administrator", http.StatusForbidden)
	}
	if len(providers) > 0 && len(m.normalizeProviders(providers)) == 0 {
		return NewRequestScopedError("provider is disabled by administrator", http.StatusForbidden)
	}
	return nil
}
