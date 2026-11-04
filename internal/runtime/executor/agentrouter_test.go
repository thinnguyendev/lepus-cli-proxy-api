package executor

import (
	"net/http"
	"testing"
)

func TestIsAgentRouterProvider(t *testing.T) {
	if !isAgentRouterProvider("openai-compatible-agent router") {
		t.Fatal("expected spaced Agent Router name")
	}
	if !isAgentRouterProvider("agentrouter") {
		t.Fatal("expected agentrouter")
	}
	if isAgentRouterProvider("openrouter") {
		t.Fatal("openrouter must not match")
	}
}

func TestApplyAgentRouterIdentityHeaders(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://agentrouter.org/v1/models", nil)
	req.Header.Set("User-Agent", "cli-proxy-openai-compat")
	applyAgentRouterIdentityHeaders(req, "openai-compatible-agent router")
	if got := req.Header.Get("User-Agent"); got != agentRouterUserAgent {
		t.Fatalf("User-Agent = %q, want %q", got, agentRouterUserAgent)
	}

	req.Header.Set("User-Agent", "Cline/3.18.0")
	applyAgentRouterIdentityHeaders(req, "agentrouter")
	if got := req.Header.Get("User-Agent"); got != "Cline/3.18.0" {
		t.Fatalf("custom User-Agent overwritten: %q", got)
	}
}
