package management

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/util"
)

type zaiQuotaLimit struct {
	Type          string   `json:"type"`
	Percentage    *float64 `json:"percentage"`
	Number        float64  `json:"number"`
	Unit          float64  `json:"unit"`
	NextResetTime int64    `json:"nextResetTime"`
}
type zaiQuotaData struct {
	Level  string          `json:"level"`
	Limits []zaiQuotaLimit `json:"limits"`
}

func (z zaiClient) quota(ctx context.Context, key string) (zaiQuotaData, error) {
	var data zaiQuotaData
	err := z.request(ctx, http.MethodGet, z.business+"/api/monitor/usage/quota/limit", key, nil, &data)
	if err == nil && len(data.Limits) == 0 {
		err = fmt.Errorf("Z.ai returned no quota limits")
	}
	return data, err
}

// GetZAIQuota lists credentials without exposing keys, or queries one selected key.
func (h *Handler) GetZAIQuota(c *gin.Context) {
	h.mu.Lock()
	sdkConfig := h.cfg.SDKConfig
	type account struct {
		ID         string `json:"id"`
		Identity   string `json:"identity"`
		Name       string `json:"name"`
		AuthFileID string `json:"auth_file_id"`
		Disabled   bool   `json:"disabled"`
		key, proxy string
	}
	accounts := make([]account, 0)
	for pi, provider := range h.cfg.OpenAICompatibility {
		if !strings.EqualFold(provider.Name, "zai") || strings.TrimRight(provider.BaseURL, "/") != "https://api.z.ai/api/coding/paas/v4" {
			continue
		}
		for ki, entry := range provider.APIKeyEntries {
			if strings.TrimSpace(entry.APIKey) == "" {
				continue
			}
			authFileID := zaiAccountID(entry.APIKey, "")
			if credential, err := h.loadZAIStartCredential(entry.APIKey); err == nil {
				authFileID = zaiAccountID(entry.APIKey, credential.Token)
			}
			accounts = append(accounts, account{Identity: fmt.Sprintf("%x", sha256.Sum256([]byte(entry.APIKey))), ID: fmt.Sprintf("%d:%d", pi, ki), AuthFileID: authFileID, Disabled: entry.Disabled || provider.Disabled, key: entry.APIKey, proxy: entry.ProxyURL})
		}
	}
	h.mu.Unlock()
	sort.SliceStable(accounts, func(i, j int) bool { return accounts[i].AuthFileID < accounts[j].AuthFileID })
	for i := range accounts {
		accounts[i].Name = fmt.Sprintf("Z.ai · %d", i+1)
	}
	c.Header("Cache-Control", "no-store")
	id := c.Query("id")
	if id == "" {
		c.JSON(http.StatusOK, gin.H{"accounts": accounts})
		return
	}
	for _, a := range accounts {
		if a.ID != id && a.AuthFileID != id {
			continue
		}
		client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
		if a.proxy != "" {
			sdkConfig.ProxyURL = a.proxy
		}
		z := zaiClient{client: util.SetProxy(&sdkConfig, client), business: "https://api.z.ai", zcode: "https://zcode.z.ai"}
		if c.Query("plan") == "start" {
			credential, err := h.loadZAIStartCredential(a.key)
			if err != nil {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
				return
			}
			data, err := z.startQuota(c.Request.Context(), credential)
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, data)
			return
		}
		data, err := z.quota(c.Request.Context(), a.key)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, data)
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "Z.ai credential not found"})
}
