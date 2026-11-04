package config

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestLocalAuthTrustedProxiesConfiguration(t *testing.T) {
	for _, tc := range []struct {
		cidrs []string
		valid bool
	}{{nil, true}, {[]string{"127.0.0.1/32", "2001:db8::/32"}, true}, {[]string{"127.0.0.1"}, false}, {[]string{"not-a-cidr"}, false}, {[]string{"10.0.0.0/33"}, false}} {
		cfg := Config{RemoteManagement: RemoteManagement{LocalAuth: ManagementLocalAuth{Enabled: true, TrustedProxies: tc.cidrs}}}
		if (cfg.RemoteManagement.LocalAuth.Validate() == nil) != tc.valid {
			t.Fatalf("validation %v", tc.cidrs)
		}
		data, err := yaml.Marshal(map[string]any{"remote-management": map[string]any{"local-auth": cfg.RemoteManagement.LocalAuth}})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadConfig(path)
		if (err == nil) != tc.valid {
			t.Fatalf("load %v error=%v", tc.cidrs, err)
		}
		if tc.valid && len(loaded.RemoteManagement.LocalAuth.TrustedProxies) != len(tc.cidrs) {
			t.Fatal("proxy policy lost")
		}
	}
}

func TestCustomSettingsSurviveV8Migration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	raw := `remote-management:
  allow-remote: true
  owned-panel: true
  local-auth:
    enabled: true
    database-env: EXAMPLE_DATABASE
    trusted-proxies: ["127.0.0.1/32"]
  oidc:
    enabled: true
    issuer-url: https://example.test
model-access:
  disabled-providers: ["provider-disabled"]
  disabled-models: ["model-disabled"]
routing:
  strategy: round-robin
  rotation-batch-size: 2
  zai-start-concurrency: 3
openai-compatibility:
  - name: zai
    base-url: https://api.z.ai/api/coding/paas/v4
    api-key-entries:
      - api-key: example-test-key
        disabled: true
`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = SaveConfigPreserveComments(path, cfg, true); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.RemoteManagement.LocalAuth.Enabled || !loaded.RemoteManagement.OwnedPanel || !loaded.RemoteManagement.OIDC.Enabled || loaded.RemoteManagement.LocalAuth.DatabaseEnv != "EXAMPLE_DATABASE" || len(loaded.RemoteManagement.LocalAuth.TrustedProxies) != 1 {
		t.Fatal("management settings did not survive v8 migration")
	}
	if len(loaded.ModelAccess.DisabledProviders) != 1 || len(loaded.ModelAccess.DisabledModels) != 1 || loaded.Routing.RotationBatchSize != 2 || loaded.Routing.ZAIStartConcurrency != 3 {
		t.Fatal("model access or account rotation settings did not survive v8 migration")
	}
	if len(loaded.OpenAICompatibility) != 1 || len(loaded.OpenAICompatibility[0].APIKeyEntries) != 1 || !loaded.OpenAICompatibility[0].APIKeyEntries[0].Disabled {
		t.Fatal("disabled Z.ai account did not survive v8 migration")
	}
}
