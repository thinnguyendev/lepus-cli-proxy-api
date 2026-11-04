package management

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

// This opt-in test updates the specified configuration using verified live grants.
func TestZAIAccountSyncLive(t *testing.T) {
	path := os.Getenv("ZAI_ACCOUNT_SYNC_CONFIG")
	if path == "" {
		t.Skip("ZAI_ACCOUNT_SYNC_CONFIG is not set")
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal("cannot load live configuration")
	}
	h := &Handler{cfg: cfg, configFilePath: path}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/zai-start-routing/sync", nil)
	h.SyncZAIStartAccounts(c)
	if w.Code != 200 {
		t.Fatalf("sync status %d", w.Code)
	}
	var result struct {
		Total  int `json:"total"`
		Active int `json:"active"`
	}
	if json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("invalid sync result")
	}
	t.Logf("Synced %d accounts; %d have active Start grants", result.Total, result.Active)
	if os.Getenv("ZAI_ACCOUNT_ROTATION_DEFAULTS") == "true" {
		w = httptest.NewRecorder()
		c, _ = gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/account-routing", strings.NewReader(`{"strategy":"round-robin","batch_size":1,"max_credentials":0,"retry_rounds":0,"cooldown_wait_seconds":0,"zai_concurrency":1,"session_affinity":false}`))
		c.Request.Header.Set("Content-Type", "application/json")
		h.PutAccountRouting(c)
		if w.Code != 200 {
			t.Fatalf("routing defaults status %d", w.Code)
		}
		t.Log("Applied full-pool rotation: batch=1, max credentials=0, per-account concurrency=1")
	}
}
