package executor

import (
	"net/http"
	"strings"
)

// AgentRouter rejects generic HTTP clients with unauthorized_client_error.
// Official docs allow Claude Code / Codex / Cline-style clients.
// https://agentrouter.org/docs/index.html
const agentRouterUserAgent = "claude-cli/2.1.0 (external, cli)"

func isAgentRouterProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	p = strings.ReplaceAll(p, " ", "")
	p = strings.ReplaceAll(p, "-", "")
	p = strings.ReplaceAll(p, "_", "")
	return strings.Contains(p, "agentrouter")
}

func applyAgentRouterIdentityHeaders(req *http.Request, provider string) {
	if req == nil || !isAgentRouterProvider(provider) {
		return
	}
	ua := strings.TrimSpace(req.Header.Get("User-Agent"))
	if ua == "" || ua == "cli-proxy-openai-compat" || strings.HasPrefix(strings.ToLower(ua), "go-http-client") {
		req.Header.Set("User-Agent", agentRouterUserAgent)
	}
}
