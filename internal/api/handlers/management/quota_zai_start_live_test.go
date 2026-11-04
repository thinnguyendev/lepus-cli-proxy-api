package management

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

// Opt-in: this test queries live account balances and may migrate a legacy device ID.
func TestZAIStartQuotaLive(t *testing.T) {
	path := os.Getenv("ZAI_QUOTA_LIVE_CONFIG")
	if path == "" {
		t.Skip("ZAI_QUOTA_LIVE_CONFIG is not set")
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal("cannot load live quota configuration")
	}
	h := &Handler{cfg: cfg, configFilePath: path}
	for pi, p := range cfg.OpenAICompatibility {
		if !strings.EqualFold(p.Name, "zai") {
			continue
		}
		for ki, key := range p.APIKeyEntries {
			if key.APIKey == "" {
				continue
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/zai-quota?plan=start&id=%d:%d", pi, ki), nil)
			h.GetZAIQuota(c)
			if w.Code != http.StatusOK {
				t.Fatalf("live quota status %d: %s", w.Code, w.Body.String())
			}
			var data zaiStartData
			if err = json.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal("invalid live balance JSON")
			}
			t.Logf("Live Start Plan: %d subscriptions, %d balance buckets", len(data.Plans), len(data.Balances))
			for _, bucket := range data.Balances {
				t.Logf("%s: total=%s used=%s remaining=%s", bucket.ShowName, bucket.Total, bucket.Used, bucket.Remaining)
			}
			return
		}
	}
	t.Fatal("no Z.ai credential configured")
}
