package management

import (
	"context"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestFilterOpenCodeZenModelsBody(t *testing.T) {
	in := []byte(`{"object":"list","data":[{"id":"gpt-5.5"},{"id":"big-pickle"},{"id":"hy3-free"}]}`)
	out := string(filterOpenCodeZenModelsBody(in))
	if !strings.Contains(out, `"big-pickle"`) || !strings.Contains(out, `"hy3-free"`) {
		t.Fatalf("filtered=%s", out)
	}
	if strings.Contains(out, `"gpt-5.5"`) {
		t.Fatalf("paid model leaked: %s", out)
	}
}

func TestIsOfficialOpenCodeFreeModelID(t *testing.T) {
	if !isOfficialOpenCodeFreeModelID("big-pickle") || !isOfficialOpenCodeFreeModelID("hy3-free") {
		t.Fatal("expected free ids")
	}
	if isOfficialOpenCodeFreeModelID("gpt-5.5") {
		t.Fatal("gpt-5.5 is not free")
	}
}

func TestFileManagedCompatCredentials(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	_, err := manager.Register(context.Background(), &coreauth.Auth{
		ID:       "opencode-free.json",
		Provider: "opencode-free",
		Attributes: map[string]string{
			"compat_name":       "opencode-free",
			"api_key":           "public",
			"base_url":          "https://opencode.ai/zen/v1",
			"header:User-Agent": "opencode",
		},
	})
	if err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &Handler{authManager: manager}
	key, headers, base := h.fileManagedCompatCredentials(config.OpenAICompatibility{Name: "opencode-free"})
	if key != "public" || base != "https://opencode.ai/zen/v1" {
		t.Fatalf("credentials = key %q, headers %#v, base %q", key, headers, base)
	}
	if headers["User-Agent"] != "opencode" {
		t.Fatalf("headers = %#v", headers)
	}
}
