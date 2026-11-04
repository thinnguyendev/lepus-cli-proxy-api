package management

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

var officialOpenCodeFreeModelIDs = map[string]struct{}{
	"big-pickle":                      {},
	"deepseek-v4-flash-free":          {},
	"mimo-v2.5-free":                  {},
	"hy3-free":                        {},
	"laguna-s-2.1-free":               {},
	"nemotron-3-ultra-free":           {},
	"nemotron-3.5-lightning-free":     {},
	"muse-spark-1.2-contributor-free": {},
}

func isAgentRouterCompatName(name string) bool {
	p := strings.ToLower(strings.TrimSpace(name))
	p = strings.ReplaceAll(p, " ", "")
	p = strings.ReplaceAll(p, "-", "")
	p = strings.ReplaceAll(p, "_", "")
	return strings.Contains(p, "agentrouter")
}

func isOfficialOpenCodeFreeModelID(id string) bool {
	_, ok := officialOpenCodeFreeModelIDs[strings.ToLower(strings.TrimSpace(id))]
	if ok {
		return true
	}
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(id)), "-free")
}

func filterOpenCodeZenModelsBody(body []byte) []byte {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}
	raw, ok := payload["data"]
	if !ok {
		return body
	}
	items, ok := raw.([]any)
	if !ok {
		return body
	}
	filtered := make([]any, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := obj["id"].(string)
		if isOfficialOpenCodeFreeModelID(id) {
			filtered = append(filtered, obj)
		}
	}
	payload["data"] = filtered
	out, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return out
}

func maybeFilterCompatModelCatalog(requestURL string, body []byte) []byte {
	u := strings.ToLower(requestURL)
	if strings.Contains(u, "opencode.ai") && strings.Contains(u, "/models") {
		return filterOpenCodeZenModelsBody(body)
	}
	return body
}

// fileManagedCompatCredentials resolves credentials from the auth-file-backed runtime record.
// This keeps model refresh working after API keys are moved out of config.yaml.
func (h *Handler) fileManagedCompatCredentials(entry config.OpenAICompatibility) (string, map[string]string, string) {
	name := strings.TrimSpace(entry.Name)
	if h == nil || h.authManager == nil || name == "" {
		return "", nil, ""
	}
	for _, auth := range h.authManager.List() {
		if auth == nil {
			continue
		}
		compatName := strings.TrimSpace(auth.Attributes["compat_name"])
		if !strings.EqualFold(compatName, name) && !strings.EqualFold(strings.TrimSpace(auth.Provider), name) {
			continue
		}
		apiKey := strings.TrimSpace(auth.Attributes[coreauth.AttributeAPIKey])
		if apiKey == "" {
			apiKey = strings.TrimSpace(auth.Attributes["api-key"])
		}
		baseURL := strings.TrimSpace(auth.Attributes["base_url"])
		headers := make(map[string]string)
		for key, value := range auth.Attributes {
			if strings.HasPrefix(key, "header:") {
				headers[strings.TrimPrefix(key, "header:")] = value
			}
		}
		return apiKey, headers, baseURL
	}
	return "", nil, ""
}

type compatModelRefreshRequest struct {
	Name  string `json:"name"`
	Index *int   `json:"index"`
}

// RefreshOpenAICompatModels fetches the provider /models catalog and writes it into config.
func (h *Handler) RefreshOpenAICompatModels(c *gin.Context) {
	var body compatModelRefreshRequest
	_ = c.ShouldBindJSON(&body)
	h.mu.Lock()
	defer h.mu.Unlock()
	idx := -1
	if body.Index != nil && *body.Index >= 0 && *body.Index < len(h.cfg.OpenAICompatibility) {
		idx = *body.Index
	}
	if idx < 0 {
		want := strings.TrimSpace(body.Name)
		if want == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name or index required"})
			return
		}
		for i := range h.cfg.OpenAICompatibility {
			if strings.EqualFold(h.cfg.OpenAICompatibility[i].Name, want) {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "openai-compatibility provider not found"})
		return
	}
	entry := h.cfg.OpenAICompatibility[idx]
	apiKey, authHeaders, authBaseURL := h.fileManagedCompatCredentials(entry)
	base := strings.TrimRight(strings.TrimSpace(authBaseURL), "/")
	if base == "" {
		base = strings.TrimRight(strings.TrimSpace(entry.BaseURL), "/")
	}
	if base == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider base-url is empty"})
		return
	}
	modelsURL := base + "/models"
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, modelsURL, nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	req.Header.Set("Accept", "application/json")
	if apiKey == "" && len(entry.APIKeyEntries) > 0 {
		apiKey = strings.TrimSpace(entry.APIKeyEntries[0].APIKey)
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range entry.Headers {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	for k, v := range authHeaders {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	if isAgentRouterCompatName(entry.Name) {
		ua := strings.TrimSpace(req.Header.Get("User-Agent"))
		if ua == "" || strings.HasPrefix(strings.ToLower(ua), "go-http-client") {
			req.Header.Set("User-Agent", "claude-cli/2.1.0 (external, cli)")
		}
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to fetch models: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("upstream %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))})
		return
	}
	raw = maybeFilterCompatModelCatalog(modelsURL, raw)
	models, err := parseCompatModelList(raw, entry.Name)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	if len(models) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "upstream returned no models"})
		return
	}
	h.cfg.OpenAICompatibility[idx].Models = models
	if !h.persistLocked(c) {
		return
	}
}

func parseCompatModelList(raw []byte, providerName string) ([]config.OpenAICompatibilityModel, error) {
	var payload struct {
		Data []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ContextLength int    `json:"context_length"`
			MaxContext    int    `json:"max_context_length"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("invalid models payload")
	}
	out := make([]config.OpenAICompatibilityModel, 0, len(payload.Data))
	seen := map[string]struct{}{}
	label := strings.TrimSpace(providerName)
	if label == "" {
		label = "compat"
	}
	for _, item := range payload.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		display := strings.TrimSpace(item.Name)
		if display == "" {
			display = id
		}
		ctx := item.ContextLength
		if ctx == 0 {
			ctx = item.MaxContext
		}
		out = append(out, config.OpenAICompatibilityModel{
			Name:             id,
			Alias:            id,
			DisplayName:      display,
			MaxContextLength: ctx,
		})
	}
	return out, nil
}
