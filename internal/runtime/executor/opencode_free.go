package executor

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
)

const (
	openCodeFreeUserAgent = "opencode"
	openCodeFreeClient    = "desktop"
	openCodeFreeProject   = "global"
)

func isOpenCodeFreeProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return strings.Contains(p, "opencode-free")
}

func applyOpenCodeFreeIdentityHeaders(req *http.Request, provider string) {
	if req == nil || !isOpenCodeFreeProvider(provider) {
		return
	}
	if ua := req.Header.Get("User-Agent"); ua == "" || ua == "cli-proxy-openai-compat" {
		req.Header.Set("User-Agent", openCodeFreeUserAgent)
	}
	if req.Header.Get("x-opencode-client") == "" {
		req.Header.Set("x-opencode-client", openCodeFreeClient)
	}
	if req.Header.Get("x-opencode-project") == "" {
		req.Header.Set("x-opencode-project", openCodeFreeProject)
	}
	if req.Header.Get("x-opencode-session") == "" {
		req.Header.Set("x-opencode-session", "ses_"+compactUUID())
	}
	if req.Header.Get("x-opencode-request") == "" {
		req.Header.Set("x-opencode-request", "msg_"+compactUUID())
	}
}

func compactUUID() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}
