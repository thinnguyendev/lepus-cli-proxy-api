package management

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
	log "github.com/sirupsen/logrus"
)

// Z.ai uses the ZCode CLI polling protocol, then exchanges the OAuth token
// for a Coding Plan key. No refresh grant is available. Protocol reference:
// decolua/9router, MIT, commit f39d8f07481ae8518e93175f0ecaaafa61573c6c.
type zaiClient struct {
	client          *http.Client
	zcode, business string
}

func (z zaiClient) request(ctx context.Context, method, endpoint, token string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return errors.New("invalid Z.ai endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := z.client.Do(req)
	if err != nil {
		return errors.New("Z.ai connection failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Z.ai request failed (HTTP %d)", resp.StatusCode)
	}
	var envelope struct {
		Code    json.RawMessage `json:"code"`
		Msg     string          `json:"msg"`
		Message string          `json:"message"`
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&envelope); err != nil {
		return errors.New("invalid Z.ai response")
	}
	code := strings.Trim(string(envelope.Code), "\"")
	if (code != "" && code != "null" && code != "0" && code != "200") || (envelope.Success != nil && !*envelope.Success) {
		if envelope.Msg == "当前用户不存在coding plan" || envelope.Message == "当前用户不存在coding plan" {
			return errors.New("Z.ai account has no active Coding Plan")
		}
		return errors.New("Z.ai rejected the request")
	}
	if err = json.Unmarshal(envelope.Data, out); err != nil {
		return errors.New("invalid Z.ai response data")
	}
	return nil
}

type zaiProject struct {
	ID   string          `json:"projectId"`
	Name string          `json:"projectName"`
	Type json.RawMessage `json:"projectType"`
}
type zaiOrganization struct {
	ID       string       `json:"organizationId"`
	Name     string       `json:"organizationName"`
	Projects []zaiProject `json:"projects"`
}

func zaiDefault(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "default") || strings.Contains(name, "默认机构") || strings.Contains(name, "默认项目")
}
func zaiLocation(orgs []zaiOrganization) (string, string, error) {
	var orgID, projectID string
	for _, org := range orgs {
		if org.ID == "" {
			continue
		}
		var project *zaiProject
		for i := range org.Projects {
			p := &org.Projects[i]
			if p.ID == "" || strings.Trim(string(p.Type), "\"") == "2" {
				continue
			}
			if project == nil || zaiDefault(p.Name) {
				project = p
			}
			if zaiDefault(p.Name) {
				break
			}
		}
		if project == nil {
			continue
		}
		if orgID == "" || zaiDefault(org.Name) {
			orgID, projectID = org.ID, project.ID
		}
		if zaiDefault(org.Name) {
			break
		}
	}
	if orgID == "" {
		return "", "", errors.New("no personal Z.ai organization/project available")
	}
	return orgID, projectID, nil
}
func (z zaiClient) planKey(ctx context.Context, access string) (string, error) {
	var login struct {
		Token string `json:"access_token"`
		Camel string `json:"accessToken"`
	}
	if err := z.request(ctx, "POST", z.business+"/api/auth/z/login", "", map[string]string{"token": access}, &login); err != nil {
		return "", err
	}
	token := strings.TrimSpace(login.Token)
	if token == "" {
		token = strings.TrimSpace(login.Camel)
	}
	if token == "" {
		return "", errors.New("Z.ai login returned no token")
	}
	var customer struct {
		Organizations []zaiOrganization `json:"organizations"`
	}
	if err := z.request(ctx, "GET", z.business+"/api/biz/customer/getCustomerInfo", token, nil, &customer); err != nil {
		return "", err
	}
	org, project, err := zaiLocation(customer.Organizations)
	if err != nil {
		return "", err
	}
	endpoint := z.business + "/api/biz/v1/organization/" + url.PathEscape(org) + "/projects/" + url.PathEscape(project) + "/api_keys"
	type keyEntry struct {
		Name string `json:"name"`
		Key  string `json:"apiKey"`
	}
	var keys []keyEntry
	if err = z.request(ctx, "GET", endpoint, token, nil, &keys); err != nil {
		return "", err
	}
	var key keyEntry
	for _, entry := range keys {
		if entry.Name == "zcode-api-key" {
			key = entry
			break
		}
	}
	if key.Key == "" {
		if err = z.request(ctx, "POST", endpoint, token, map[string]string{"name": "zcode-api-key"}, &key); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(key.Key) == "" {
		return "", errors.New("Z.ai returned no API key")
	}
	var secret struct {
		Key string `json:"secretKey"`
	}
	if err = z.request(ctx, "GET", endpoint+"/copy/"+url.PathEscape(key.Key), token, nil, &secret); err != nil {
		return "", err
	}
	if strings.TrimSpace(secret.Key) == "" {
		return "", errors.New("Z.ai returned no API key secret")
	}
	return strings.TrimSpace(key.Key) + "." + strings.TrimSpace(secret.Key), nil
}

// RequestZAIToken starts an authenticated management login, keeping poll tokens
// exclusively on the server. The resulting key uses the existing compatible
// executor, model registry, multi-key routing, and config hot reload.
func (h *Handler) RequestZAIToken(c *gin.Context) {
	z := zaiClient{client: &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, zcode: "https://zcode.z.ai", business: "https://api.z.ai"}
	h.mu.Lock()
	sdkConfig := h.cfg.SDKConfig
	h.mu.Unlock()
	z.client = util.SetProxy(&sdkConfig, z.client)
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		c.JSON(500, gin.H{"error": "failed to generate login token"})
		return
	}
	pollToken := hex.EncodeToString(tokenBytes)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	var init struct {
		Flow     string      `json:"flow_id"`
		URL      string      `json:"authorize_url"`
		Interval int         `json:"poll_interval_sec"`
		Expires  json.Number `json:"expires_at"`
	}
	if err := z.request(ctx, "POST", z.zcode+"/api/v1/oauth/cli/init", pollToken, map[string]string{"provider": "zai"}, &init); err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	u, err := url.Parse(init.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "chat.z.ai" && u.Host != "zcode.z.ai" && u.Host != "z.ai") || init.Flow == "" {
		c.JSON(502, gin.H{"error": "invalid Z.ai authorization URL"})
		return
	}
	stateBytes := make([]byte, 24)
	if _, err = rand.Read(stateBytes); err != nil {
		c.JSON(500, gin.H{"error": "failed to generate login state"})
		return
	}
	state := hex.EncodeToString(stateBytes)
	lifetime := 5 * time.Minute
	if epoch, e := init.Expires.Int64(); e == nil {
		if epoch > 1e12 {
			epoch /= 1000
		}
		lifetime = time.Until(time.Unix(epoch, 0))
		if lifetime > 30*time.Minute {
			lifetime = 30 * time.Minute
		}
	}
	if lifetime <= 0 {
		c.JSON(502, gin.H{"error": "Z.ai login already expired"})
		return
	}
	interval := time.Duration(init.Interval) * time.Second
	if interval < time.Second {
		interval = 3 * time.Second
	}
	if interval > 30*time.Second {
		interval = 30 * time.Second
	}
	RegisterOAuthSession(state, "zai")
	go h.pollZAI(z, state, pollToken, init.Flow, interval, lifetime)
	c.JSON(200, gin.H{"url": init.URL, "state": state, "flow": "device_code", "expires_in": int(lifetime.Seconds())})
}

func (h *Handler) pollZAI(z zaiClient, state, token, flow string, interval, lifetime time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), lifetime)
	defer cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			SetOAuthSessionError(state, "Z.ai login timed out; please sign in again")
			return
		case <-ticker.C:
		}
		if !IsOAuthSessionPending(state, "zai") {
			return
		}
		var data struct {
			Status     string `json:"status"`
			ZCodeToken string `json:"token"`
			ZAI        struct {
				Token string `json:"access_token"`
				Camel string `json:"accessToken"`
			} `json:"zai"`
			Token string `json:"access_token"`
			Camel string `json:"accessToken"`
		}
		if err := z.request(ctx, "GET", z.zcode+"/api/v1/oauth/cli/poll/"+url.PathEscape(flow), token, nil, &data); err != nil {
			SetOAuthSessionError(state, err.Error())
			return
		}
		if data.Status == "failed" {
			SetOAuthSessionError(state, "Z.ai login cancelled or rejected")
			return
		}
		if data.Status != "ready" {
			continue
		}
		access := data.ZAI.Token
		if access == "" {
			access = data.ZAI.Camel
		}
		if access == "" {
			access = data.Token
		}
		if access == "" {
			access = data.Camel
		}
		if access == "" {
			SetOAuthSessionError(state, "Z.ai returned no access token")
			return
		}
		if !IsOAuthSessionPending(state, "zai") {
			return
		}
		key, err := z.planKey(ctx, access)
		if err != nil {
			SetOAuthSessionError(state, err.Error())
			return
		}
		if !IsOAuthSessionPending(state, "zai") {
			return
		}
		if err = h.saveZAIStartCredential(key, data.ZCodeToken); err != nil {
			SetOAuthSessionError(state, "failed to save Z.ai Start Plan session")
			return
		}
		if err = h.saveZAIKey(state, key); err != nil {
			SetOAuthSessionError(state, "failed to save Z.ai Coding Plan key")
			return
		}
		// Start Plan uses the existing Claude-compatible protocol executor.
		// Paid-only accounts can finish login without a Start Plan grant.
		if errStart := h.enableZAIStartRoute(ctx, key, ""); errStart != nil {
			log.Warnf("Z.ai Start Plan routing: %s", errStart.Error())
		}
		CompleteOAuthSession(state)
		return
	}
}

func (h *Handler) saveZAIKey(state, key string) error {
	h.mu.Lock()
	if !IsOAuthSessionPending(state, "zai") {
		h.mu.Unlock()
		return errOAuthSessionNotPending
	}
	// Clone before mutation so failed persistence leaves runtime configuration intact.
	next := h.cfg.CloneForRuntime()
	var target *config.OpenAICompatibility
	for i := range next.OpenAICompatibility {
		entry := &next.OpenAICompatibility[i]
		if entry.Name == "zai" && entry.BaseURL == "https://api.z.ai/api/coding/paas/v4" {
			target = entry
			break
		}
	}
	if target == nil {
		entry := config.OpenAICompatibility{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4"}
		for _, model := range []string{"glm-5.3", "glm-5.3-flash", "glm-5.2", "glm-5.1", "glm-5-turbo", "glm-5", "glm-4.7", "glm-4.6v"} {
			entry.Models = append(entry.Models, config.OpenAICompatibilityModel{Name: model, Alias: model})
		}
		next.OpenAICompatibility = append(next.OpenAICompatibility, entry)
		target = &next.OpenAICompatibility[len(next.OpenAICompatibility)-1]
	}
	found := false
	for _, existing := range target.APIKeyEntries {
		if existing.APIKey == key {
			found = true
			break
		}
	}
	if !found {
		target.APIKeyEntries = append(target.APIKeyEntries, config.OpenAICompatibilityAPIKey{APIKey: key})
	}
	if err := config.SaveConfigPreserveComments(h.configFilePath, next); err != nil {
		h.mu.Unlock()
		return err
	}
	h.cfg.OpenAICompatibility = next.OpenAICompatibility
	snapshot := h.reloadSnapshotConfigLocked()
	h.mu.Unlock()
	h.reloadConfigAfterManagementSave(context.Background(), snapshot)
	return nil
}
