package management

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

func TestZAIStartRoutingModelsAndRefresh(t *testing.T) {
	var data zaiStartData
	if err := json.Unmarshal([]byte(`{"plans":[{"user_plan_id":"active","plan_id":"same","status":"active","ends_at":2000000000},{"user_plan_id":"expired","plan_id":"same","status":"expired"}],"balances":[{"user_plan_id":"active","plan_id":"same","show_name":"GLM-5.3","capabilities":["model:GLM-5.3"],"available_units":"3000000","expires_at":2000000000},{"user_plan_id":"active","plan_id":"same","show_name":"GLM-5.3","available_units":1},{"user_plan_id":"expired","plan_id":"same","show_name":"UNAUTHORIZED","available_units":100},{"user_plan_id":"active","show_name":"EXHAUSTED","available_units":0},{"user_plan_id":"active","show_name":"OLD","available_units":10,"expires_at":1}]}`), &data); err != nil {
		t.Fatal(err)
	}
	models := zaiStartModels(data, time.Unix(1900000000, 0))
	if len(models) != 2 || models[0].Alias != "glm-5.3" || models[1].Alias != "start/glm-5.3" || models[0].Name != "GLM-5.3" {
		t.Fatalf("incorrect grant models: %+v", models)
	}
	cfg := &config.Config{}
	credential := zaiStartCredential{Token: "zcode-session", Device: "a4f98c14-d53f-4bac-9465-c0f92014d6dd"}
	if err := upsertZAIStartRoute(cfg, credential, data, "http://proxy.invalid"); err != nil {
		t.Fatal(err)
	}
	credential.Token = "rotated-session"
	if err := upsertZAIStartRoute(cfg, credential, data, "http://proxy.invalid"); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ClaudeKey) != 1 {
		t.Fatal("re-login duplicated route")
	}
	route := cfg.ClaudeKey[0]
	if route.APIKey != credential.Token || route.Headers["X-Device-Mid"] != credential.Device || route.Priority <= 0 || route.BaseURL != zaiStartInferenceURL || route.ProxyURL != "http://proxy.invalid" {
		t.Fatal("incorrect Start Plan routing/authentication")
	}
	if len(cfg.OpenAICompatibility) != 0 {
		t.Fatal("Start Plan must not be sent to paid Coding endpoint")
	}
}

func TestZAIStartRoutingLocalRuntimeBridge(t *testing.T) {
	t.Setenv("ZAI_START_BRIDGE_URL", "http://127.0.0.1:8318/anthropic/")
	var data zaiStartData
	if err := json.Unmarshal([]byte(`{"plans":[{"user_plan_id":"active","status":"active"}],"balances":[{"user_plan_id":"active","show_name":"GLM-5.3","available_units":100}]}`), &data); err != nil {
		t.Fatal(err)
	}
	credential := zaiStartCredential{Token: "test-token", Device: "test-device"}
	cfg := &config.Config{ClaudeKey: []config.ClaudeKey{{BaseURL: zaiStartInferenceURL, Headers: map[string]string{"X-Device-Mid": credential.Device}}}}
	if err := upsertZAIStartRoute(cfg, credential, data, "http://remote-proxy.invalid"); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ClaudeKey) != 1 || cfg.ClaudeKey[0].BaseURL != "http://127.0.0.1:8318/anthropic" || cfg.ClaudeKey[0].ProxyURL != "direct" {
		t.Fatal("bridge must replace the direct route and bypass outbound proxies")
	}
	t.Setenv("ZAI_START_BRIDGE_URL", "https://remote.invalid")
	if err := upsertZAIStartRoute(cfg, credential, data, ""); err == nil {
		t.Fatal("remote bridge URL accepted")
	}
}

func TestZAIStartRefreshPreservesAccountControls(t *testing.T) {
	t.Setenv("ZAI_START_BRIDGE_URL", "http://127.0.0.1:8318/anthropic")
	var data zaiStartData
	if err := json.Unmarshal([]byte(`{"plans":[{"user_plan_id":"active","status":"active"}],"balances":[{"user_plan_id":"active","show_name":"GLM-5.3","available_units":100}]}`), &data); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	credential := zaiStartCredential{Token: "fake", Device: "test-device"}
	if err := upsertZAIStartRoute(cfg, credential, data, ""); err != nil {
		t.Fatal(err)
	}
	cfg.ClaudeKey[0].ExcludedModels = []string{"*"}
	cfg.ClaudeKey[0].Priority = 7
	cfg.ClaudeKey[0].Headers["X-Custom"] = "preserved"
	if err := upsertZAIStartRoute(cfg, credential, data, ""); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ClaudeKey[0].ExcludedModels) != 1 || cfg.ClaudeKey[0].ExcludedModels[0] != "*" || cfg.ClaudeKey[0].Priority != 7 || cfg.ClaudeKey[0].Headers["X-Custom"] != "preserved" {
		t.Fatal("grant refresh must not reset account controls")
	}
}
