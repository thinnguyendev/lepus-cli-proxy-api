package synthesizer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestFileSynthesizer_CommandCodeAuthGetsCompatAttributes(t *testing.T) {
	tempDir := t.TempDir()
	payload := []byte(`{
		"type": "commandcode",
		"api_key": "user_abc123",
		"prefix": "cmc"
	}`)
	if err := os.WriteFile(filepath.Join(tempDir, "commandcode.json"), payload, 0o600); err != nil {
		t.Fatalf("write auth file: %v", err)
	}

	ctx := &SynthesisContext{
		Config: &config.Config{
			OpenAICompatibility: []config.OpenAICompatibility{
				{
					Name:    "commandcode",
					Prefix:  "cmc",
					BaseURL: "https://api.commandcode.ai/provider/v1",
					Headers: map[string]string{"x-cli-environment": "production"},
					Models: []config.OpenAICompatibilityModel{
						{Name: "deepseek/deepseek-v4-pro", Alias: "deepseek/deepseek-v4-pro"},
					},
				},
			},
		},
		AuthDir:     tempDir,
		Now:         time.Date(2026, 8, 17, 0, 0, 0, 0, time.UTC),
		IDGenerator: NewStableIDGenerator(),
	}

	auths, err := NewFileSynthesizer().Synthesize(ctx)
	if err != nil {
		t.Fatalf("synthesize: %v", err)
	}
	if len(auths) != 1 {
		t.Fatalf("expected 1 auth, got %d", len(auths))
	}
	auth := auths[0]
	if auth.Provider != "commandcode" {
		t.Fatalf("provider = %q, want commandcode", auth.Provider)
	}
	if auth.Attributes["compat_name"] != "commandcode" {
		t.Fatalf("compat_name = %q", auth.Attributes["compat_name"])
	}
	if auth.Attributes["provider_key"] != "openai-compatible-commandcode" {
		t.Fatalf("provider_key = %q", auth.Attributes["provider_key"])
	}
	if auth.Attributes["api_key"] != "user_abc123" {
		t.Fatalf("api_key = %q", auth.Attributes["api_key"])
	}
	if auth.Attributes["base_url"] != "https://api.commandcode.ai/provider/v1" {
		t.Fatalf("base_url = %q", auth.Attributes["base_url"])
	}
	if auth.Prefix != "cmc" {
		t.Fatalf("prefix = %q", auth.Prefix)
	}
	if auth.Attributes["header:x-cli-environment"] != "production" {
		t.Fatalf("missing config header, attrs=%v", auth.Attributes)
	}
	if auth.Attributes[coreauth.AttributePath] == "" {
		t.Fatal("expected path attribute so Auth Files lists the credential")
	}
}

func TestConfigSynthesizer_SkipsFileManagedOpenAICompatKeys(t *testing.T) {
	ctx := &SynthesisContext{
		Config: &config.Config{
			OpenAICompatibility: []config.OpenAICompatibility{
				{
					Name:    "commandcode",
					BaseURL: "https://api.commandcode.ai/provider/v1",
					APIKeyEntries: []config.OpenAICompatibilityAPIKey{
						{APIKey: "user_should_not_synthesize"},
					},
				},
				{
					Name:    "opencode-free",
					BaseURL: "https://opencode.ai/zen/v1",
					APIKeyEntries: []config.OpenAICompatibilityAPIKey{
						{APIKey: "public"},
					},
				},
				{
					Name:    "kimi",
					BaseURL: "https://kimi.example/v1",
					APIKeyEntries: []config.OpenAICompatibilityAPIKey{
						{APIKey: "kimi-key"},
					},
				},
			},
		},
		Now:         time.Now(),
		IDGenerator: NewStableIDGenerator(),
	}

	auths, err := NewConfigSynthesizer().Synthesize(ctx)
	if err != nil {
		t.Fatalf("synthesize: %v", err)
	}
	if len(auths) != 1 {
		t.Fatalf("expected only kimi auth, got %d: %+v", len(auths), auths)
	}
	if auths[0].Attributes["compat_name"] != "kimi" {
		t.Fatalf("compat_name = %q, want kimi", auths[0].Attributes["compat_name"])
	}
}
