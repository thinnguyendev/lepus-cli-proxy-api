package management

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestModelAccessManagementPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("port: 8317\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Handler{cfg: &config.Config{}, configFilePath: path}
	reloaded := false
	h.SetConfigReloadHook(func(_ context.Context, cfg *config.Config) {
		reloaded = cfg.ModelAccess.ModelDisabled("blocked(high)") && cfg.ModelAccess.ProviderDisabled("xai")
	})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("PUT", "/model-access", strings.NewReader(`{"disabled-providers":[" xai ","XAI"],"disabled-models":["blocked"]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.PutModelAccess(c)
	if w.Code != 200 || !reloaded {
		t.Fatalf("save/reload failed: status=%d reloaded=%v body=%s", w.Code, reloaded, w.Body.String())
	}
	loaded, err := config.LoadConfig(path)
	if err != nil || !loaded.ModelAccess.ModelDisabled("blocked") || len(loaded.ModelAccess.DisabledProviders) != 1 {
		t.Fatalf("saved config mismatch: %v", err)
	}
	for _, body := range []string{`{}`, `{"disabled-providers":null,"disabled-models":[]}`, `{"disabled-providers":[],"disabled-models":"bad"}`} {
		w = httptest.NewRecorder()
		c, _ = gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/model-access", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		h.PutModelAccess(c)
		if w.Code != 400 || !h.cfg.ModelAccess.ModelDisabled("blocked") {
			t.Fatal("invalid request changed policy")
		}
	}
}
