package management

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/MoeForge/moego/base64"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

type zaiAccountGroup struct {
	id      string
	members []*coreauth.Auth
}

func zaiAccountID(key, token string) string {
	identity := key
	parts := strings.Split(token, ".")
	if len(parts) == 3 {
		if raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "=")); err == nil {
			var claims struct {
				Subject string `json:"sub"`
			}
			if json.Unmarshal(raw, &claims) == nil && claims.Subject != "" {
				identity = "zai-user:" + claims.Subject
			}
		}
	}
	sum := sha256.Sum256([]byte(identity))
	return fmt.Sprintf("zai-account-%x", sum[:16])
}

// Group configuration credentials using the saved Coding-key to Start-session association.
// This association never leaves the server. No credentials are merged or rewritten.
func (h *Handler) zaiAccountGroups(auths []*coreauth.Auth) []zaiAccountGroup {
	h.mu.Lock()
	cfg := h.cfg.CloneForRuntime()
	h.mu.Unlock()
	identities := map[string]string{}
	if cfg != nil {
		for _, provider := range cfg.OpenAICompatibility {
			if !strings.EqualFold(provider.Name, "zai") {
				continue
			}
			for _, key := range provider.APIKeyEntries {
				id := zaiAccountID(key.APIKey, "")
				if credential, err := h.loadZAIStartCredential(key.APIKey); err == nil {
					id = zaiAccountID(key.APIKey, credential.Token)
					identities[credential.Token] = id
				}
				identities[key.APIKey] = id
			}
		}
	}
	groups := map[string]*zaiAccountGroup{}
	for _, auth := range auths {
		if zaiAuthPlan(auth) == "" {
			continue
		}
		key := auth.Attributes["api_key"]
		id := identities[key]
		if id == "" {
			id = zaiAccountID(key, key)
		}
		if groups[id] == nil {
			groups[id] = &zaiAccountGroup{id: id}
		}
		groups[id].members = append(groups[id].members, auth)
	}
	result := make([]zaiAccountGroup, 0, len(groups))
	for _, group := range groups {
		sort.Slice(group.members, func(i, j int) bool {
			pi, pj := zaiAuthPlan(group.members[i]), zaiAuthPlan(group.members[j])
			if pi != pj {
				return pi == "start"
			}
			return group.members[i].ID < group.members[j].ID
		})
		result = append(result, *group)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].id < result[j].id })
	return result
}

func zaiCredentialDisabled(auth *coreauth.Auth) bool {
	if auth.Disabled || auth.Status == coreauth.StatusDisabled {
		return true
	}
	for _, value := range strings.Split(auth.Attributes["excluded_models"], ",") {
		if strings.TrimSpace(value) == "*" {
			return true
		}
	}
	return false
}

func inheritZAIAccountDisabled(cfg *config.Config, key string, credential zaiStartCredential) {
	disabled := false
	for _, provider := range cfg.OpenAICompatibility {
		if !strings.EqualFold(provider.Name, "zai") {
			continue
		}
		for _, entry := range provider.APIKeyEntries {
			if entry.APIKey == key && entry.Disabled {
				disabled = true
			}
		}
	}
	if !disabled {
		return
	}
	for i := range cfg.ClaudeKey {
		entry := &cfg.ClaudeKey[i]
		if entry.APIKey == credential.Token && entry.Headers["X-Device-Mid"] == credential.Device {
			entry.ExcludedModels = setConfigAPIKeyExcludedAll(entry.ExcludedModels, true)
		}
	}
}

func (h *Handler) buildZAIAccountEntry(group zaiAccountGroup, number int, contexts ...authFileQuotaContext) gin.H {
	quota := authFileQuotaContext{}
	if len(contexts) > 0 {
		quota = contexts[0]
	}
	entry := h.buildAuthFileEntry(group.members[0], quota)
	if entry == nil {
		return nil
	}
	entry["id"], entry["name"] = group.id, group.id
	entry["label"] = fmt.Sprintf("Z.ai · %d", number)
	entry["account_group"] = true
	entry["credential_count"] = len(group.members)
	delete(entry, "plan")
	delete(entry, "base_url")
	delete(entry, "compat_name")
	delete(entry, "api_key_masked")
	delete(entry, "has_api_key")
	plans := []gin.H{}
	planEnabled := map[string]bool{}
	var success, failed int64
	allDisabled, allUnavailable := true, true
	counts := map[string]coreauth.RecentRequestBucket{}
	now := time.Now()
	for _, member := range group.members {
		kind := zaiAuthPlan(member)
		enabled := !zaiCredentialDisabled(member)
		planEnabled[kind] = planEnabled[kind] || enabled
		allDisabled = allDisabled && !enabled
		allUnavailable = allUnavailable && (!enabled || member.Unavailable)
		success += member.Success
		failed += member.Failed
		for _, bucket := range member.RecentRequestsSnapshot(now) {
			merged := counts[bucket.Time]
			merged.Time = bucket.Time
			merged.Success += bucket.Success
			merged.Failed += bucket.Failed
			counts[bucket.Time] = merged
		}
	}
	for _, kind := range []string{"start", "coding"} {
		if enabled, ok := planEnabled[kind]; ok {
			plans = append(plans, gin.H{"type": kind, "enabled": enabled})
		}
	}
	buckets := make([]coreauth.RecentRequestBucket, 0, len(counts))
	for _, bucket := range counts {
		buckets = append(buckets, bucket)
	}
	sort.Slice(buckets, func(i, j int) bool { return buckets[i].Time < buckets[j].Time })
	entry["plans"], entry["disabled"], entry["unavailable"] = plans, allDisabled, allUnavailable && !allDisabled
	entry["success"], entry["failed"], entry["recent_requests"] = success, failed, buckets
	if allDisabled {
		entry["status"] = coreauth.StatusDisabled
	} else if !allUnavailable {
		entry["status"] = coreauth.StatusActive
		entry["status_message"] = ""
	}
	return entry
}

func (h *Handler) findZAIAccount(name string) *zaiAccountGroup {
	if !strings.HasPrefix(name, "zai-account-") || h.authManager == nil {
		return nil
	}
	for _, group := range h.zaiAccountGroups(h.authManager.List()) {
		if group.id == name {
			return &group
		}
	}
	return nil
}

func (h *Handler) patchZAIAccountStatus(c *gin.Context, name, index string, disabled bool) bool {
	if !strings.HasPrefix(name, "zai-account-") {
		return false
	}
	group := h.findZAIAccount(name)
	if group == nil {
		c.JSON(404, gin.H{"error": "Z.ai account not found"})
		return true
	}
	if index != "" && lockedAuthIndex(group.members[0]) != index {
		c.JSON(409, gin.H{"error": "account changed; refresh before updating"})
		return true
	}
	h.mu.Lock()
	next := h.cfg.CloneForRuntime()
	for _, member := range group.members {
		handled, err := toggleConfigAPIKeyExcludedAll(next, member, disabled)
		if err != nil || !handled {
			h.mu.Unlock()
			c.JSON(409, gin.H{"error": "account configuration changed; refresh before updating"})
			return true
		}
	}
	oldClaude, oldCompat := h.cfg.ClaudeKey, h.cfg.OpenAICompatibility
	h.cfg.ClaudeKey, h.cfg.OpenAICompatibility = next.ClaudeKey, next.OpenAICompatibility
	snapshot, saved := h.saveConfigAndSnapshotLocked(c)
	if !saved {
		h.cfg.ClaudeKey, h.cfg.OpenAICompatibility = oldClaude, oldCompat
	}
	h.mu.Unlock()
	if !saved {
		return true
	}
	h.reloadConfigAfterManagementSave(c.Request.Context(), snapshot)
	c.JSON(http.StatusOK, gin.H{"status": "ok", "disabled": disabled})
	return true
}
