package management

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	log "github.com/sirupsen/logrus"
)

// Delete a local account connection, including both plans; never delete the upstream account.
func (h *Handler) deleteZAIAccount(c *gin.Context, name string) bool {
	if !strings.HasPrefix(name, "zai-account-") {
		return false
	}
	group := h.findZAIAccount(name)
	if group == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Z.ai account not found"})
		return true
	}
	h.mu.Lock()
	next := h.cfg.CloneForRuntime()
	startKeys := map[string]bool{}
	for _, member := range group.members {
		if zaiAuthPlan(member) == "start" {
			startKeys[member.Attributes["api_key"]] = true
		}
	}
	removedKeys := []string{}
	compat := next.OpenAICompatibility[:0]
	for i := range next.OpenAICompatibility {
		provider := &next.OpenAICompatibility[i]
		if !strings.EqualFold(provider.Name, "zai") || strings.TrimRight(provider.BaseURL, "/") != "https://api.z.ai/api/coding/paas/v4" {
			compat = append(compat, *provider)
			continue
		}
		entries := provider.APIKeyEntries[:0]
		for _, entry := range provider.APIKeyEntries {
			id := zaiAccountID(entry.APIKey, "")
			credential, err := h.loadZAIStartCredential(entry.APIKey)
			if err == nil {
				id = zaiAccountID(entry.APIKey, credential.Token)
			}
			if id == name {
				removedKeys = append(removedKeys, entry.APIKey)
				if err == nil {
					startKeys[credential.Token] = true
				}
			} else {
				entries = append(entries, entry)
			}
		}
		provider.APIKeyEntries = entries
		// Empty compatibility providers synthesize an anonymous credential.
		if len(entries) > 0 {
			compat = append(compat, *provider)
		}
	}
	next.OpenAICompatibility = compat
	removedStart := 0
	claude := next.ClaudeKey[:0]
	for _, entry := range next.ClaudeKey {
		// Include newly synchronized routes not yet present in the runtime inventory.
		matched := startKeys[entry.APIKey] && isZAIStartBaseURL(entry.BaseURL)
		if matched {
			removedStart++
		} else {
			claude = append(claude, entry)
		}
	}
	next.ClaudeKey = claude
	if len(removedKeys)+removedStart == 0 {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{"error": "account configuration changed; refresh before deleting"})
		return true
	}
	oldClaude, oldCompat := h.cfg.ClaudeKey, h.cfg.OpenAICompatibility
	h.cfg.ClaudeKey, h.cfg.OpenAICompatibility = next.ClaudeKey, next.OpenAICompatibility
	snapshot, saved := h.saveConfigAndSnapshotLocked(c)
	if !saved {
		h.cfg.ClaudeKey, h.cfg.OpenAICompatibility = oldClaude, oldCompat
		h.mu.Unlock()
		return true
	}
	for _, key := range removedKeys {
		if err := os.Remove(h.zaiStartPath(key)); err != nil && !os.IsNotExist(err) {
			log.Warn("failed to remove detached Z.ai Start credential file")
		}
	}
	h.mu.Unlock()
	ctx := context.WithoutCancel(c.Request.Context())
	for _, member := range group.members {
		h.removeAuth(ctx, member.ID)
		registry.GetGlobalRegistry().UnregisterClient(member.ID)
	}
	h.reloadConfigAfterManagementSave(ctx, snapshot)
	c.JSON(http.StatusOK, gin.H{"status": "ok", "deleted": 1, "files": []string{name}})
	return true
}
