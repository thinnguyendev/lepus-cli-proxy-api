package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

// Optional check: the supplied config is mounted read-only and is never logged.
func TestCustomLiveConfigCompatibility(t *testing.T) {
	path := os.Getenv("CPA_UPGRADE_TEST_CONFIG")
	if path == "" {
		t.Skip("CPA_UPGRADE_TEST_CONFIG is not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read configuration copy")
	}
	var original Config
	if err = yaml.Unmarshal(data, &original); err != nil {
		t.Fatal("cannot parse original configuration")
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal("v8 cannot load read-only configuration copy")
	}
	compare := func(actual *Config) {
		t.Helper()
		if actual.RemoteManagement.LocalAuth.Enabled != original.RemoteManagement.LocalAuth.Enabled || actual.RemoteManagement.OwnedPanel != original.RemoteManagement.OwnedPanel || !reflect.DeepEqual(actual.RemoteManagement.LocalAuth.TrustedProxies, original.RemoteManagement.LocalAuth.TrustedProxies) || actual.RemoteManagement.LocalAuth.DatabaseEnv != original.RemoteManagement.LocalAuth.DatabaseEnv {
			t.Fatal("local authentication settings changed")
		}
		if !reflect.DeepEqual(actual.ModelAccess, original.ModelAccess) || actual.Routing.RotationBatchSize != original.Routing.RotationBatchSize || actual.Routing.ZAIStartConcurrency != original.Routing.ZAIStartConcurrency || actual.MaxRetryCredentials != original.MaxRetryCredentials {
			t.Fatal("model access or rotation settings changed")
		}
		if len(actual.OpenAICompatibility) != len(original.OpenAICompatibility) || len(actual.ClaudeKey) != len(original.ClaudeKey) {
			t.Fatal("provider counts changed")
		}
		for i := range original.OpenAICompatibility {
			left, right := original.OpenAICompatibility[i], actual.OpenAICompatibility[i]
			if left.Name != right.Name || left.Disabled != right.Disabled || len(left.APIKeyEntries) != len(right.APIKeyEntries) {
				t.Fatal("compatibility provider settings changed")
			}
			for j := range left.APIKeyEntries {
				if left.APIKeyEntries[j].APIKey != right.APIKeyEntries[j].APIKey || left.APIKeyEntries[j].Disabled != right.APIKeyEntries[j].Disabled {
					t.Fatal("credential settings changed")
				}
			}
		}
	}
	compare(loaded)
	copyPath := filepath.Join(t.TempDir(), "config.yaml")
	if err = os.WriteFile(copyPath, data, 0600); err != nil {
		t.Fatal("cannot stage config")
	}
	if err = SaveConfigPreserveComments(copyPath, loaded); err != nil {
		t.Fatal("legacy config save failed")
	}
	saved, err := LoadConfig(copyPath)
	if err != nil {
		t.Fatal("saved legacy config cannot be loaded")
	}
	compare(saved)
	t.Logf("Configuration preserved: %d compatibility providers, %d Claude credentials, %d disabled models", len(saved.OpenAICompatibility), len(saved.ClaudeKey), len(saved.ModelAccess.DisabledModels))
}
