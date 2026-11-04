package management

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

func TestAccountRoutingPersistsFullPoolSettingsAndRejectsInvalidLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("port: 8317\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Handler{cfg: &config.Config{}, configFilePath: path}
	data := map[string]any{"strategy": "round-robin", "batch_size": 1, "max_credentials": 0, "retry_rounds": 0, "cooldown_wait_seconds": 0, "zai_concurrency": 1, "session_affinity": false}
	for _, invalid := range []bool{false, true} {
		if invalid {
			data["batch_size"] = 0
		}
		body, _ := json.Marshal(data)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/account-routing", strings.NewReader(string(body)))
		c.Request.Header.Set("Content-Type", "application/json")
		h.PutAccountRouting(c)
		if invalid {
			if w.Code != 400 {
				t.Fatal(w.Code)
			}
			continue
		}
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		loaded, err := config.LoadConfig(path)
		if err != nil || loaded.Routing.RotationBatchSize != 1 || loaded.MaxRetryCredentials != 0 || loaded.Routing.ZAIStartConcurrency != 1 {
			t.Fatal("routing settings did not persist")
		}
	}
}
