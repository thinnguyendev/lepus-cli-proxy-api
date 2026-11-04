package management

import (
	"encoding/json"
	"strings"
	"testing"

	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestZAIConfigAuthFilesRemainManageableWithoutLeakingTokens(t *testing.T) {
	h := &Handler{}
	for _, tc := range []struct{ provider, base, compat, plan string }{
		{"claude", "http://127.0.0.1:8318/anthropic", "", "start"},
		{"openai-compatible-zai", "https://api.z.ai/api/coding/paas/v4", "zai", "coding"},
	} {
		a := &coreauth.Auth{ID: "zai-test", Provider: tc.provider, Attributes: map[string]string{"auth_kind": "api_key", "source": "config:claude[test]", "base_url": tc.base, "compat_name": tc.compat, "api_key": "NEVER_EXPOSE_THIS_SECRET", "excluded_models": "*"}}
		entry := h.buildAuthFileEntry(a, authFileQuotaContext{})
		if entry == nil || entry["type"] != "zai" || entry["plan"] != tc.plan || entry["config_backed"] != true || entry["disabled"] != true {
			t.Fatalf("incorrect Z.ai entry: %+v", entry)
		}
		data, _ := json.Marshal(entry)
		if strings.Contains(string(data), "NEVER_EXPOSE_THIS_SECRET") || entry["account"] != nil {
			t.Fatal("Z.ai account listing exposed a credential")
		}
	}
	if entry := h.buildAuthFileEntry(&coreauth.Auth{ID: "ordinary", Provider: "claude", Attributes: map[string]string{"auth_kind": "api_key", "source": "config:claude[test]", "base_url": "https://api.anthropic.com"}}, authFileQuotaContext{}); entry != nil {
		t.Fatal("ordinary config keys should retain existing visibility")
	}
}
