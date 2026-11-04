package management

import (
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
)

func (h *Handler) GetModelAccess(c *gin.Context) {
	h.mu.Lock()
	policy := config.ModelAccessConfig{
		DisabledProviders: normalizeAccessList(h.cfg.ModelAccess.DisabledProviders),
		DisabledModels:    normalizeAccessList(h.cfg.ModelAccess.DisabledModels),
	}
	h.mu.Unlock()
	c.JSON(200, gin.H{"policy": policy, "catalog": registry.GetGlobalRegistry().ModelAccessCatalog()})
}

func normalizeAccessList(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if value != "" && !seen[key] {
			result = append(result, value)
			seen[key] = true
		}
	}
	sort.Strings(result)
	return result
}

func (h *Handler) PutModelAccess(c *gin.Context) {
	var body struct {
		Providers *[]string `json:"disabled-providers"`
		Models    *[]string `json:"disabled-models"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Providers == nil || body.Models == nil {
		c.JSON(400, gin.H{"error": "disabled-providers and disabled-models must be arrays"})
		return
	}
	policy := config.ModelAccessConfig{DisabledProviders: normalizeAccessList(*body.Providers), DisabledModels: normalizeAccessList(*body.Models)}
	h.mu.Lock()
	previous := h.cfg.ModelAccess
	h.cfg.ModelAccess = policy
	snapshot, ok := h.saveConfigAndSnapshotLocked(c)
	if !ok {
		h.cfg.ModelAccess = previous
	}
	h.mu.Unlock()
	if !ok {
		return
	}
	h.reloadConfigAfterManagementSave(c.Request.Context(), snapshot)
	c.JSON(200, gin.H{"status": "ok"})
}
