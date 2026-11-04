package management

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestDeleteZAIAccountPreservesOtherAccountsInProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("port: 8317\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{OpenAICompatibility: []config.OpenAICompatibility{{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "keep-a"}, {APIKey: "delete-disabled", Disabled: true}, {APIKey: "keep-b"}}}}}
	manager := coreauth.NewManager(nil, nil, nil)
	h := &Handler{cfg: cfg, configFilePath: path, authManager: manager}
	auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
	if err != nil {
		t.Fatal(err)
	}
	for _, auth := range auths {
		if _, err = manager.Register(context.Background(), auth); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("DELETE", "/auth-files", strings.NewReader(`{"names":["`+zaiAccountID("delete-disabled", "")+`"]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.DeleteAuthFile(c)
	if w.Code != 200 {
		t.Fatalf("delete returned HTTP %d", w.Code)
	}
	keys := cfg.OpenAICompatibility[0].APIKeyEntries
	if len(keys) != 2 || keys[0].APIKey != "keep-a" || keys[1].APIKey != "keep-b" || len(h.zaiAccountGroups(manager.List())) != 2 {
		t.Fatal("another account was affected")
	}
}

func TestDeleteZAIAccount(t *testing.T) {
	for _, mode := range []string{"both", "coding", "start", "save-failure"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("port: 8317\n"), 0600); err != nil {
				t.Fatal(err)
			}
			cfg := &config.Config{OpenAICompatibility: []config.OpenAICompatibility{
				{Name: "zai", BaseURL: "https://api.z.ai/api/coding/paas/v4", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "target"}}},
				{Name: "other", BaseURL: "https://example.com", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "untouched"}}},
			}, ClaudeKey: []config.ClaudeKey{
				{APIKey: "start-token", BaseURL: "http://127.0.0.1:8318/anthropic", Headers: map[string]string{"X-Device-Mid": "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}},
				{APIKey: "unrelated", BaseURL: "https://example.com"},
			}}
			if mode == "coding" {
				cfg.ClaudeKey = cfg.ClaudeKey[1:]
			}
			if mode == "start" {
				cfg.OpenAICompatibility = cfg.OpenAICompatibility[1:]
			}
			manager := coreauth.NewManager(nil, nil, nil)
			h := &Handler{cfg: cfg, configFilePath: path, authManager: manager}
			if mode != "start" && mode != "coding" {
				if err := h.writeZAIStartCredential("target", zaiStartCredential{Token: "start-token", Device: "20ca52d4-0caf-457a-9b34-4f1f8483fc49"}); err != nil {
					t.Fatal(err)
				}
			}
			auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
			if err != nil {
				t.Fatal(err)
			}
			for _, auth := range auths {
				if _, err = manager.Register(context.Background(), auth); err != nil {
					t.Fatal(err)
				}
				registry.GetGlobalRegistry().RegisterClient(auth.ID, auth.Provider, []*registry.ModelInfo{{ID: "test-delete-model"}})
				t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(auth.ID) })
			}
			groups := h.zaiAccountGroups(auths)
			if len(groups) != 1 {
				t.Fatalf("unexpected groups: %d", len(groups))
			}
			if mode == "save-failure" {
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("DELETE", "/auth-files?name="+groups[0].id, nil)
			h.DeleteAuthFile(c)
			if mode == "save-failure" {
				if w.Code != 500 || len(cfg.OpenAICompatibility) != 2 || len(cfg.ClaudeKey) != 2 {
					t.Fatal("failed save changed configuration")
				}
				if _, err = os.Stat(h.zaiStartPath("target")); err != nil {
					t.Fatal("failed save deleted session data")
				}
				if len(h.zaiAccountGroups(manager.List())) != 1 {
					t.Fatal("failed save removed runtime credentials")
				}
				return
			}
			if w.Code != 200 {
				t.Fatalf("delete returned HTTP %d", w.Code)
			}
			if len(cfg.OpenAICompatibility) != 1 || cfg.OpenAICompatibility[0].Name != "other" || len(cfg.ClaudeKey) != 1 || cfg.ClaudeKey[0].APIKey != "unrelated" {
				t.Fatal("deleted incorrect configuration entries")
			}
			if len(h.zaiAccountGroups(manager.List())) != 0 {
				t.Fatal("runtime account survived deletion")
			}
			for _, member := range groups[0].members {
				if len(registry.GetGlobalRegistry().GetModelsForClient(member.ID)) != 0 {
					t.Fatal("deleted credentials still advertise models")
				}
			}
			if _, err = os.Stat(h.zaiStartPath("target")); !os.IsNotExist(err) {
				t.Fatal("saved session survived deletion")
			}
			loaded, err := config.LoadConfig(path)
			if err != nil || len(loaded.ClaudeKey) != 1 || len(loaded.OpenAICompatibility) != 1 {
				t.Fatal("deletion did not persist")
			}
			w = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("DELETE", "/auth-files?name="+groups[0].id, nil)
			h.DeleteAuthFile(c)
			if w.Code != 404 {
				t.Fatal("repeat delete should not affect another account")
			}
		})
	}
}
