package management

import (
	"net/url"
	"strings"

	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func zaiAuthPlan(auth *coreauth.Auth) string {
	if !coreauth.IsConfigAPIKeyAuth(auth) {
		return ""
	}
	base := strings.TrimRight(auth.Attributes["base_url"], "/")
	if strings.EqualFold(auth.Attributes["compat_name"], "zai") && base == "https://api.z.ai/api/coding/paas/v4" {
		return "coding"
	}
	if auth.Provider != "claude" {
		return ""
	}
	if isZAIStartBaseURL(base) {
		return "start"
	}
	return ""
}

func isZAIStartBaseURL(base string) bool {
	base = strings.TrimRight(base, "/")
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	return base == zaiStartInferenceURL || ((u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") && u.Path == "/anthropic")
}
