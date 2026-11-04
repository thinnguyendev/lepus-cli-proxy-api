package executor

import (
	"net/http"
	"strings"
	"testing"
)

func TestIsOpenCodeFreeProvider(t *testing.T) {
	if !isOpenCodeFreeProvider("openai-compatibility-opencode-free") {
		t.Fatal("expected namespaced opencode-free provider")
	}
	if isOpenCodeFreeProvider("openrouter") {
		t.Fatal("openrouter must not match")
	}
}

func TestApplyOpenCodeFreeIdentityHeaders(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, "https://opencode.ai/zen/v1/chat/completions", nil)
	req.Header.Set("User-Agent", "cli-proxy-openai-compat")
	applyOpenCodeFreeIdentityHeaders(req, "openai-compatibility-opencode-free")
	if got := req.Header.Get("User-Agent"); got != "opencode" {
		t.Fatalf("User-Agent = %q, want opencode", got)
	}
	if got := req.Header.Get("x-opencode-client"); got != "desktop" {
		t.Fatalf("x-opencode-client = %q", got)
	}
	if !strings.HasPrefix(req.Header.Get("x-opencode-session"), "ses_") {
		t.Fatalf("session = %q", req.Header.Get("x-opencode-session"))
	}
	if !strings.HasPrefix(req.Header.Get("x-opencode-request"), "msg_") {
		t.Fatalf("request = %q", req.Header.Get("x-opencode-request"))
	}
}
