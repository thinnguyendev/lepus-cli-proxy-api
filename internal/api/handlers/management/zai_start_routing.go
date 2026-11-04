package management

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/util"
)

const zaiStartInferenceURL = "https://zcode.z.ai/api/v1/zcode-plan/anthropic"

var errNoZAIStartQuota = errors.New("Z.ai Start Plan has no active model quota")

func zaiStartNumber(raw json.RawMessage) float64 {
	value, _ := strconv.ParseFloat(strings.Trim(string(raw), "\""), 64)
	return value
}

// Derive only currently usable model grants; never invent Start Plan entitlements.
func zaiStartModels(data zaiStartData, now time.Time) []config.ClaudeModel {
	seen := map[string]string{}
	for _, bucket := range data.Balances {
		expiry := zaiStartNumber(bucket.ExpiresAt)
		if expiry > 0 && expiry <= float64(now.Unix()) {
			continue
		}
		available := bucket.Available
		if len(available) == 0 || string(available) == "null" {
			available = bucket.Remaining
		}
		if zaiStartNumber(available) <= 0 {
			continue
		}
		active := false
		for _, p := range data.Plans {
			match := p.PlanID != "" && p.PlanID == bucket.PlanID
			if p.UserPlanID != "" && bucket.UserPlanID != "" {
				match = p.UserPlanID == bucket.UserPlanID
			}
			end, start := zaiStartNumber(p.EndsAt), zaiStartNumber(p.StartsAt)
			if match && strings.EqualFold(p.Status, "active") && (end <= 0 || end > float64(now.Unix())) && (start <= 0 || start <= float64(now.Unix())) {
				active = true
			}
		}
		if !active {
			continue
		}
		models := []string{}
		for _, capability := range bucket.Capabilities {
			if strings.HasPrefix(capability, "model:") {
				models = append(models, strings.TrimSpace(strings.TrimPrefix(capability, "model:")))
			}
		}
		if len(models) == 0 && strings.HasPrefix(strings.ToLower(bucket.ShowName), "glm-") {
			models = append(models, bucket.ShowName)
		}
		for _, name := range models {
			if name != "" {
				seen[strings.ToLower(name)] = name
			}
		}
	}
	aliases := make([]string, 0, len(seen))
	for alias := range seen {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	models := make([]config.ClaudeModel, 0, len(aliases)*2)
	for _, alias := range aliases {
		models = append(models, config.ClaudeModel{Name: seen[alias], Alias: alias}, config.ClaudeModel{Name: seen[alias], Alias: "start/" + alias})
	}
	return models
}

func upsertZAIStartRoute(cfg *config.Config, credential zaiStartCredential, data zaiStartData, proxy string) error {
	models := zaiStartModels(data, time.Now())
	if len(models) == 0 {
		return errNoZAIStartQuota
	}
	baseURL := zaiStartInferenceURL
	if bridge := strings.TrimRight(strings.TrimSpace(os.Getenv("ZAI_START_BRIDGE_URL")), "/"); bridge != "" {
		parsed, err := url.Parse(bridge)
		if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "::1" && parsed.Hostname() != "localhost") {
			return errors.New("ZAI_START_BRIDGE_URL must be a loopback HTTP URL")
		}
		baseURL, proxy = bridge, "direct"
	}
	route := config.ClaudeKey{APIKey: credential.Token, BaseURL: baseURL, Priority: 100, Models: models, ProxyURL: proxy, Headers: map[string]string{"X-Device-Mid": credential.Device, "X-ZCode-App-Version": zaiStartVersion}}
	for i, old := range cfg.ClaudeKey {
		if (old.BaseURL == zaiStartInferenceURL || old.BaseURL == baseURL) && old.Headers["X-Device-Mid"] == credential.Device {
			old.APIKey, old.BaseURL, old.Models, old.ProxyURL = route.APIKey, route.BaseURL, route.Models, route.ProxyURL
			if old.Headers == nil {
				old.Headers = map[string]string{}
			}
			for key, value := range route.Headers {
				old.Headers[key] = value
			}
			cfg.ClaudeKey[i] = old
			return nil
		}
	}
	cfg.ClaudeKey = append(cfg.ClaudeKey, route)
	return nil
}

func (h *Handler) enableZAIStartRoute(ctx context.Context, key, proxy string) error {
	credential, err := h.loadZAIStartCredential(key)
	if err != nil {
		return err
	}
	h.mu.Lock()
	sdkConfig := h.cfg.SDKConfig
	if proxy == "" {
		for _, p := range h.cfg.OpenAICompatibility {
			for _, k := range p.APIKeyEntries {
				if k.APIKey == key {
					proxy = k.ProxyURL
				}
			}
		}
	}
	h.mu.Unlock()
	if proxy != "" {
		sdkConfig.ProxyURL = proxy
	}
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	z := zaiClient{client: util.SetProxy(&sdkConfig, client), zcode: "https://zcode.z.ai"}
	data, err := z.startQuota(ctx, credential)
	if err != nil {
		return err
	}
	h.mu.Lock()
	next := h.cfg.CloneForRuntime()
	if err = upsertZAIStartRoute(next, credential, data, proxy); err != nil {
		h.mu.Unlock()
		return err
	}
	inheritZAIAccountDisabled(next, key, credential)
	if err = config.SaveConfigPreserveComments(h.configFilePath, next); err != nil {
		h.mu.Unlock()
		return errors.New("failed to save Z.ai Start Plan routing")
	}
	h.cfg.ClaudeKey = next.ClaudeKey
	snapshot := h.reloadSnapshotConfigLocked()
	h.mu.Unlock()
	h.reloadConfigAfterManagementSave(ctx, snapshot)
	return nil
}

// EnableZAIStartRouting provisions the current login for the Anthropic-compatible executor.
func (h *Handler) EnableZAIStartRouting(c *gin.Context) {
	h.mu.Lock()
	var key, proxy string
	for pi, p := range h.cfg.OpenAICompatibility {
		if !strings.EqualFold(p.Name, "zai") {
			continue
		}
		for ki, k := range p.APIKeyEntries {
			if strconv.Itoa(pi)+":"+strconv.Itoa(ki) == c.Query("id") {
				key, proxy = k.APIKey, k.ProxyURL
			}
		}
	}
	h.mu.Unlock()
	if key == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "Z.ai account not found"})
		return
	}
	if err := h.enableZAIStartRoute(c.Request.Context(), key, proxy); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
