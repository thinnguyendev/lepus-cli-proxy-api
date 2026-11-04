package management

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/util"
)

// SyncZAIStartAccounts refreshes every configured account's verified Start Plan grants.
func (h *Handler) SyncZAIStartAccounts(c *gin.Context) {
	h.mu.Lock()
	snapshot := h.cfg.CloneForRuntime()
	h.mu.Unlock()
	type grant struct {
		key        string
		credential zaiStartCredential
		data       zaiStartData
		proxy      string
		empty      bool
	}
	grants := []grant{}
	results := []gin.H{}
	active := 0
	for pi, p := range snapshot.OpenAICompatibility {
		if !strings.EqualFold(p.Name, "zai") {
			continue
		}
		for ki, key := range p.APIKeyEntries {
			if c.Request.Context().Err() != nil {
				c.JSON(499, gin.H{"error": "sync cancelled"})
				return
			}
			id := strconv.Itoa(pi) + ":" + strconv.Itoa(ki)
			credential, err := h.loadZAIStartCredential(key.APIKey)
			if err != nil {
				results = append(results, gin.H{"id": id, "status": "no_session"})
				continue
			}
			sdkConfig := snapshot.SDKConfig
			if key.ProxyURL != "" {
				sdkConfig.ProxyURL = key.ProxyURL
			}
			client := util.SetProxy(&sdkConfig, &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }})
			z := zaiClient{client: client, zcode: "https://zcode.z.ai"}
			data, err := z.startQuota(c.Request.Context(), credential)
			if err != nil {
				results = append(results, gin.H{"id": id, "status": "unavailable"})
				continue
			}
			probe := &config.Config{}
			err = upsertZAIStartRoute(probe, credential, data, key.ProxyURL)
			if err != nil && !errors.Is(err, errNoZAIStartQuota) {
				results = append(results, gin.H{"id": id, "status": "unavailable"})
				continue
			}
			empty := errors.Is(err, errNoZAIStartQuota)
			status := "active"
			if empty {
				status = "no_quota"
			} else {
				active++
			}
			grants = append(grants, grant{key: key.APIKey, credential: credential, data: data, proxy: key.ProxyURL, empty: empty})
			results = append(results, gin.H{"id": id, "status": status})
		}
	}
	h.mu.Lock()
	previous := h.cfg.ClaudeKey
	next := h.cfg.CloneForRuntime()
	for _, g := range grants {
		// A quota request can finish after the user deletes its account.
		present := false
		for _, provider := range next.OpenAICompatibility {
			if strings.EqualFold(provider.Name, "zai") {
				for _, entry := range provider.APIKeyEntries {
					present = present || entry.APIKey == g.key
				}
			}
		}
		if !present {
			continue
		}
		if g.empty {
			filtered := next.ClaudeKey[:0]
			for _, entry := range next.ClaudeKey {
				if entry.Headers["X-Device-Mid"] != g.credential.Device {
					filtered = append(filtered, entry)
				}
			}
			next.ClaudeKey = filtered
		} else {
			_ = upsertZAIStartRoute(next, g.credential, g.data, g.proxy)
			inheritZAIAccountDisabled(next, g.key, g.credential)
		}
	}
	h.cfg.ClaudeKey = next.ClaudeKey
	saved, ok := h.saveConfigAndSnapshotLocked(c)
	if !ok {
		h.cfg.ClaudeKey = previous
	}
	h.mu.Unlock()
	if !ok {
		return
	}
	h.reloadConfigAfterManagementSave(context.WithoutCancel(c.Request.Context()), saved)
	c.JSON(200, gin.H{"total": len(results), "active": active, "results": results})
}
