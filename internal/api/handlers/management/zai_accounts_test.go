package management

import (
	"context"
	"encoding/json"
	"github.com/MoeForge/moego/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/synthesizer"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestZAIAccountGroupsPlansAndUpdatesBothCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("port: 8317\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{OpenAICompatibility: []config.OpenAICompatibility{{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "coding-one"}, {APIKey: "coding-two"}}}}, ClaudeKey: []config.ClaudeKey{{APIKey: "session-one", BaseURL: "http://127.0.0.1:8318/anthropic", Headers: map[string]string{"X-Device-Mid": "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}}}}
	manager := coreauth.NewManager(nil, nil, nil)
	h := &Handler{cfg: cfg, configFilePath: path, authManager: manager}
	if err := h.writeZAIStartCredential("coding-one", zaiStartCredential{Token: "session-one", Device: "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}); err != nil {
		t.Fatal(err)
	}
	synthesize := func(cfg *config.Config) []*coreauth.Auth {
		auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
		if err != nil {
			t.Fatal(err)
		}
		for _, auth := range auths {
			if _, err = manager.Register(context.Background(), auth); err != nil {
				t.Fatal(err)
			}
		}
		return auths
	}
	auths := synthesize(cfg)
	groups := h.zaiAccountGroups(auths)
	if len(groups) != 2 {
		t.Fatalf("expected two accounts for three plan credentials, got %d", len(groups))
	}
	var group zaiAccountGroup
	for _, g := range groups {
		if len(g.members) == 2 {
			group = g
		}
	}
	if group.id == "" {
		t.Fatal("Start and Coding were not grouped")
	}
	entry := h.buildZAIAccountEntry(group, 1)
	data, _ := json.Marshal(entry)
	if len(entry["plans"].([]gin.H)) != 2 || entry["account_group"] != true {
		t.Fatal("missing grouped plan metadata")
	}
	for _, secret := range []string{"coding-one", "session-one", "coding-two"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("group exposed a credential")
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/auth-files", nil)
	h.ListAuthFiles(c)
	var listed struct {
		Files []json.RawMessage `json:"files"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &listed)
	if len(listed.Files) != 2 {
		t.Fatalf("list duplicated accounts: %d", len(listed.Files))
	}
	reg := registry.GetGlobalRegistry()
	for _, auth := range group.members {
		reg.RegisterClient(auth.ID, auth.Provider, []*registry.ModelInfo{{ID: "shared-model"}, {ID: zaiAuthPlan(auth) + "-model"}})
		t.Cleanup(func() { reg.UnregisterClient(auth.ID) })
	}
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/auth-files/models?name="+group.id, nil)
	h.GetAuthFileModels(c)
	var models struct {
		Models []json.RawMessage `json:"models"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &models)
	if len(models.Models) != 3 {
		t.Fatalf("expected union without duplicate models, got %d", len(models.Models))
	}
	for _, disabled := range []bool{true, false} {
		body, _ := json.Marshal(gin.H{"name": group.id, "disabled": disabled})
		w = httptest.NewRecorder()
		c, _ = gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PATCH", "/auth-files/status", strings.NewReader(string(body)))
		c.Request.Header.Set("Content-Type", "application/json")
		h.PatchAuthFileStatus(c)
		if w.Code != 200 {
			t.Fatalf("account status failed: %s", w.Body.String())
		}
		if cfg.OpenAICompatibility[0].APIKeyEntries[0].Disabled != disabled {
			t.Fatal("Coding status was not updated")
		}
		if cfg.OpenAICompatibility[0].APIKeyEntries[1].Disabled {
			t.Fatal("another account was modified")
		}
		if strings.Contains(strings.Join(cfg.ClaudeKey[0].ExcludedModels, ","), "*") != disabled {
			t.Fatal("Start status was not updated")
		}
		auths = synthesize(cfg)
		for _, g := range h.zaiAccountGroups(auths) {
			if g.id == group.id && h.buildZAIAccountEntry(g, 1)["disabled"] != disabled {
				t.Fatal("aggregate status did not reflect both plans")
			}
		}
		loaded, err := config.LoadConfig(path)
		if err != nil || loaded.OpenAICompatibility[0].APIKeyEntries[0].Disabled != disabled {
			t.Fatal("account status did not persist")
		}
	}
}

func TestZAIAccountIdentitySurvivesCredentialRefresh(t *testing.T) {
	token := func(subject string) string {
		return "header." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"`+subject+`"}`)) + ".signature"
	}
	if zaiAccountID("old-coding-key", token("same-user")) != zaiAccountID("new-coding-key", token("same-user")) {
		t.Fatal("same account split after credential refresh")
	}
	if zaiAccountID("key", token("first")) == zaiAccountID("key", token("second")) {
		t.Fatal("distinct accounts were grouped together")
	}
}

func TestZAIStartRouteInheritsDisabledAccount(t *testing.T) {
	cfg := &config.Config{OpenAICompatibility: []config.OpenAICompatibility{{Name: "zai", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "coding-key", Disabled: true}}}}, ClaudeKey: []config.ClaudeKey{{APIKey: "session-key", Headers: map[string]string{"X-Device-Mid": "device"}}}}
	inheritZAIAccountDisabled(cfg, "coding-key", zaiStartCredential{Token: "session-key", Device: "device"})
	if len(cfg.ClaudeKey[0].ExcludedModels) != 1 || cfg.ClaudeKey[0].ExcludedModels[0] != "*" {
		t.Fatal("new Start route enabled a disabled account")
	}
}

// Optional read-only verification of the deployed credential-to-account mapping.
func TestZAIAccountInventoryLive(t *testing.T) {
	path := os.Getenv("ZAI_ACCOUNT_INVENTORY_CONFIG")
	if path == "" {
		t.Skip("ZAI_ACCOUNT_INVENTORY_CONFIG is not set")
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal("cannot read live configuration")
	}
	auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
	if err != nil {
		t.Fatal("cannot synthesize live credential inventory")
	}
	h := &Handler{cfg: cfg, configFilePath: path}
	groups := h.zaiAccountGroups(auths)
	start, coding := 0, 0
	for i, group := range groups {
		entry := h.buildZAIAccountEntry(group, i+1)
		encoded, _ := json.Marshal(entry)
		for _, member := range group.members {
			if zaiAuthPlan(member) == "start" {
				start++
			} else {
				coding++
			}
			if key := member.Attributes["api_key"]; key != "" && strings.Contains(string(encoded), key) {
				t.Fatal("group exposes a live credential")
			}
		}
	}
	if len(groups) == 0 {
		t.Fatal("no Z.ai accounts found")
	}
	t.Logf("Grouped Z.ai accounts: %d; Start credentials: %d; Coding credentials: %d", len(groups), start, coding)
}
