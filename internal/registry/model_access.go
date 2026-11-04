package registry

import (
	"sort"
	"strings"
)

// ModelAccessConfig applies to all credentials, including API key providers.
type ModelAccessConfig struct {
	DisabledProviders []string `yaml:"disabled-providers" json:"disabled-providers"`
	DisabledModels    []string `yaml:"disabled-models" json:"disabled-models"`
}

func accessContains(values []string, value string) bool {
	for _, item := range values {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

// ProviderDisabled matches the registered provider key, including compatibility names.
func (p ModelAccessConfig) ProviderDisabled(provider string) bool {
	return accessContains(p.DisabledProviders, provider)
}

// ModelDisabled also covers reasoning suffix variants of a model ID.
func (p ModelAccessConfig) ModelDisabled(model string) bool {
	model = strings.TrimSpace(model)
	if accessContains(p.DisabledModels, model) {
		return true
	}
	if i := strings.LastIndex(model, "("); i > 0 && strings.HasSuffix(model, ")") {
		return accessContains(p.DisabledModels, model[:i])
	}
	return false
}

// AccessAllowed checks the final provider and model immediately before execution.
func (r *ModelRegistry) AccessAllowed(provider, model string) bool {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	return !r.modelAccess.ProviderDisabled(provider) && !r.modelAccess.ModelDisabled(model)
}

// ModelAccessDisabled distinguishes administrative blocks from unknown models.
func (r *ModelRegistry) ModelAccessDisabled(model string) bool {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	if r.modelAccess.ModelDisabled(model) {
		return true
	}
	reg := r.models[model]
	return reg != nil && len(reg.Providers) > 0 && !r.modelAllowedLocked(reg)
}

// SetModelAccess updates visibility and selection together without deleting registrations.
func (r *ModelRegistry) SetModelAccess(policy ModelAccessConfig) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.modelAccess = ModelAccessConfig{
		DisabledProviders: append([]string(nil), policy.DisabledProviders...),
		DisabledModels:    append([]string(nil), policy.DisabledModels...),
	}
	r.availableModelsCache = nil
}

func (r *ModelRegistry) modelAllowedLocked(reg *ModelRegistration) bool {
	if reg == nil || reg.Info == nil || r.modelAccess.ModelDisabled(reg.Info.ID) {
		return false
	}
	for provider, count := range reg.Providers {
		if count > 0 && !r.modelAccess.ProviderDisabled(provider) {
			return true
		}
	}
	return false
}

// ModelAccessCatalog includes disabled registrations so administrators can re-enable them.
func (r *ModelRegistry) ModelAccessCatalog() map[string][]string {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	catalog := make(map[string][]string)
	for id, reg := range r.models {
		if reg == nil {
			continue
		}
		for provider, count := range reg.Providers {
			if count > 0 {
				catalog[provider] = append(catalog[provider], id)
			}
		}
	}
	for provider := range catalog {
		sort.Strings(catalog[provider])
	}
	return catalog
}
