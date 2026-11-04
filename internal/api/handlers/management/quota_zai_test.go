package management

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
)

func TestZAIQuota(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		fail       bool
	}{
		{"windows", `{"code":200,"success":true,"data":{"level":"pro","limits":[{"type":"CREDIT_LIMIT","percentage":25,"unit":3,"number":5,"nextResetTime":1787905548392},{"type":"CREDIT_LIMIT","percentage":10,"unit":6,"number":1}]}}`, 200, false},
		{"no-plan", `{"code":500,"success":false,"msg":"当前用户不存在coding plan"}`, 200, true},
		{"empty", `{"data":{"limits":[]}}`, 200, true},
		{"expired", `secret-test-key`, 401, true},
		{"business-error", `{"code":500,"msg":"secret-test-key","data":{}}`, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/monitor/usage/quota/limit" || r.Header.Get("Authorization") != "Bearer secret-test-key" {
					t.Error("incorrect quota request")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			z := zaiClient{client: server.Client(), business: server.URL}
			data, err := z.quota(context.Background(), "secret-test-key")
			if (err != nil) != tc.fail {
				t.Fatalf("unexpected error: %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "secret-test-key") {
				t.Fatal("credential leaked")
			}
			if !tc.fail && (len(data.Limits) != 2 || *data.Limits[0].Percentage != 25 || data.Limits[1].Unit != 6) {
				t.Fatalf("incorrect quota: %+v", data)
			}
		})
	}
}

// Optional read-only check against the configured account inventory and Start billing API.
func TestZAIQuotaAccountMappingLive(t *testing.T) {
	path := os.Getenv("ZAI_QUOTA_DISPLAY_CONFIG")
	if path == "" {
		t.Skip("ZAI_QUOTA_DISPLAY_CONFIG is not set")
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal("cannot read live configuration")
	}
	h := &Handler{cfg: cfg, configFilePath: path}
	auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
	if err != nil {
		t.Fatal("cannot synthesize live account inventory")
	}
	groups := h.zaiAccountGroups(auths)
	names := map[string]string{}
	for i, group := range groups {
		names[group.id] = h.buildZAIAccountEntry(group, i+1)["label"].(string)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/zai-quota", nil)
	h.GetZAIQuota(c)
	var body struct {
		Accounts []struct {
			AuthFileID string `json:"auth_file_id"`
			Name       string `json:"name"`
		} `json:"accounts"`
	}
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Accounts) == 0 || len(body.Accounts) != len(groups) {
		t.Fatal("quota and Auth Files account counts do not match")
	}
	for _, account := range body.Accounts {
		if names[account.AuthFileID] != account.Name {
			t.Fatal("quota and Auth Files account identities or names differ")
		}
		delete(names, account.AuthFileID)
	}
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/zai-quota?plan=start&id="+body.Accounts[0].AuthFileID, nil)
	h.GetZAIQuota(c)
	if w.Code != http.StatusOK {
		t.Fatalf("canonical Start quota lookup returned HTTP %d", w.Code)
	}
	t.Logf("Matched %d quota accounts to Auth Files; canonical Start quota lookup returned HTTP 200", len(body.Accounts))
}

func TestZAIQuotaListDoesNotExposeCredentials(t *testing.T) {
	h := &Handler{cfg: &config.Config{OpenAICompatibility: []config.OpenAICompatibility{{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "secret-test-key", ProxyURL: "https://secret-proxy"}}}}}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/zai-quota", nil)
	h.GetZAIQuota(c)
	if w.Code != 200 || strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), `"id":"0:0"`) {
		t.Fatalf("unsafe quota account listing: %s", w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("quota should not be cached")
	}
}

func TestZAIQuotaListMatchesGroupedAuthAccountIdentities(t *testing.T) {
	cfg := &config.Config{OpenAICompatibility: []config.OpenAICompatibility{{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "coding-a"}, {APIKey: "coding-b", Disabled: true}}}}, ClaudeKey: []config.ClaudeKey{{APIKey: "start-session", BaseURL: "http://127.0.0.1:8318/anthropic", Headers: map[string]string{"X-Device-Mid": "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}}}}
	h := &Handler{cfg: cfg, configFilePath: filepath.Join(t.TempDir(), "config.yaml")}
	if err := h.writeZAIStartCredential("coding-a", zaiStartCredential{Token: "start-session", Device: "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}); err != nil {
		t.Fatal(err)
	}
	auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for i, group := range h.zaiAccountGroups(auths) {
		names[group.id] = h.buildZAIAccountEntry(group, i+1)["label"].(string)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/zai-quota", nil)
	h.GetZAIQuota(c)
	var body struct {
		Accounts []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			AuthFileID string `json:"auth_file_id"`
			Disabled   bool   `json:"disabled"`
		} `json:"accounts"`
	}
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Accounts) != 2 {
		t.Fatal("invalid account list")
	}
	for _, account := range body.Accounts {
		if names[account.AuthFileID] != account.Name {
			t.Fatal("quota and Auth Files use different account identities or names")
		}
		if account.ID == "0:1" && !account.Disabled {
			t.Fatal("disabled state was lost")
		}
		if account.ID != "0:0" && account.ID != "0:1" {
			t.Fatal("quota lookup ID changed")
		}
	}
}
