package management

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/opencodego"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/misc"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
)

func (h *Handler) requestOpenCodeGoToken(c *gin.Context) {
	state, err := misc.GenerateRandomState()
	if err != nil {
		c.JSON(500, gin.H{"error": "cannot initialize OAuth session"})
		return
	}
	proxy := oauthSessionProxyURLFromContext(c)
	cfg := h.oauthConfigWithProxy(proxy)
	client := util.SetProxy(&cfg.SDKConfig, &http.Client{Timeout: 20 * time.Second})
	d, err := opencodego.Start(c.Request.Context(), client)
	if err != nil {
		c.JSON(502, gin.H{"error": "OpenCode device sign-in unavailable"})
		return
	}
	const provider = opencodego.Provider
	RegisterOAuthSessionWithProxy(state, provider, proxy)
	payload := gin.H{"status": "ok", "flow": "device_code", "url": d.Complete, "user_code": d.UserCode, "state": state, "expires_in": d.Expires}
	bindOAuthSessionTarget(c, state, payload)
	ctx := PopulateAuthContext(context.Background(), c)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, time.Duration(d.Expires)*time.Second)
		defer cancel()
		go watchOAuthSessionCancel(ctx, cancel, state, provider)
		record, errPoll := d.Poll(ctx, client)
		if !IsOAuthSessionPending(state, provider) {
			return
		}
		if errPoll != nil || ctx.Err() != nil {
			SetOAuthSessionError(state, "OpenCode Go login failed or expired")
			return
		}
		h.commitAndCompleteBuiltinOAuthSession(ctx, state, provider, proxy, record, "Failed to save OpenCode Go login", false)
	}()
	c.JSON(200, payload)
}
