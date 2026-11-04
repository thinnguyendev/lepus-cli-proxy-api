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
