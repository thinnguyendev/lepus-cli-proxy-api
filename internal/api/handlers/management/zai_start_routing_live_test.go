package management

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

// Explicit opt-in because this test provisions routing in the specified config.
func TestZAIStartRoutingProvisionLive(t *testing.T) {
	path := os.Getenv("ZAI_START_PROVISION_CONFIG")
	if path == "" {
		t.Skip("ZAI_START_PROVISION_CONFIG is not set")
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal("cannot load config")
	}
	h := &Handler{cfg: cfg, configFilePath: path}
	for _, p := range cfg.OpenAICompatibility {
		if !strings.EqualFold(p.Name, "zai") {
			continue
		}
		for _, key := range p.APIKeyEntries {
			if err = h.enableZAIStartRoute(context.Background(), key.APIKey, key.ProxyURL); err != nil {
				t.Fatal(err)
			}
			t.Log("Start Plan route provisioned from verified live quota")
			return
		}
	}
	t.Fatal("no Z.ai account configured")
}
