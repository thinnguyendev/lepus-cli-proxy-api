package management

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
	log "github.com/sirupsen/logrus"
)

const (
	googleStateCookie      = "cpa_google_state"
	googleVerifierCookie   = "cpa_google_verifier"
	googleAuthEndpoint     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenEndpoint    = "https://oauth2.googleapis.com/token"
	googleUserInfoEndpoint = "https://openidconnect.googleapis.com/v1/userinfo"
	googleProviderName     = "google"
)

// GoogleOAuthConfig holds runtime settings sourced from the environment so the
// deployment can inject credentials without touching config.yaml.
type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

func (h *Handler) googleOAuthConfig() *GoogleOAuthConfig {
	clientID := strings.TrimSpace(os.Getenv("CPA_GOOGLE_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("CPA_GOOGLE_CLIENT_SECRET"))
	redirect := strings.TrimSpace(os.Getenv("CPA_GOOGLE_REDIRECT_URL"))
	if redirect == "" {
		redirect = "https://ai.thinnguyen.com/auth/google/callback"
	}
	if clientID == "" || clientSecret == "" {
		return nil
	}
	return &GoogleOAuthConfig{ClientID: clientID, ClientSecret: clientSecret, RedirectURL: redirect}
}

// GetGoogleAuthStatus reports whether Google sign-in is configured.
func (h *Handler) GetGoogleAuthStatus(c *gin.Context) {
	localAuthResponseSecurity(c)
	if !h.LocalAuthEnabled() {
		c.JSON(http.StatusOK, gin.H{"enabled": false})
		return
	}
	cfg := h.googleOAuthConfig()
	c.JSON(http.StatusOK, gin.H{"enabled": cfg != nil, "login_url": "/auth/google/login"})
}

// StartGoogleLogin redirects the browser to Google consent.
func (h *Handler) StartGoogleLogin(c *gin.Context) {
	cfg := h.googleOAuthConfig()
	if cfg == nil || !h.LocalAuthEnabled() {
		c.JSON(http.StatusNotFound, gin.H{"error": "google sign-in not configured"})
		return
	}
	state := randomURLToken(16)
	verifier, challenge := pkcePair()
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	setOIDCCookie(c, googleStateCookie, state, oidcCookieTTL, secure)
	setOIDCCookie(c, googleVerifierCookie, verifier, oidcCookieTTL, secure)

	authURL, err := url.Parse(googleAuthEndpoint)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "invalid authorization endpoint"})
		return
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURL)
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("access_type", "online")
	q.Set("prompt", "select_account")
	authURL.RawQuery = q.Encode()
	c.Redirect(http.StatusFound, authURL.String())
}

// GoogleCallback exchanges the authorization code and establishes a local session.
func (h *Handler) GoogleCallback(c *gin.Context) {
	cfg := h.googleOAuthConfig()
	if cfg == nil || !h.LocalAuthEnabled() {
		c.JSON(http.StatusNotFound, gin.H{"error": "google sign-in not configured"})
		return
	}
	if errInit := h.initializeLocalSecurity(); errInit != nil {
		localError(c, errInit)
		return
	}
	if errParam := c.Query("error"); errParam != "" {
		c.Redirect(http.StatusFound, "/management.html?google_error="+url.QueryEscape(errParam))
		return
	}
	code := c.Query("code")
	state := c.Query("state")
	storedState, _ := c.Cookie(googleStateCookie)
	verifier, _ := c.Cookie(googleVerifierCookie)
	if code == "" || state == "" || storedState == "" || verifier == "" || state != storedState {
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=invalid_state")
		return
	}

	tokenData, err := exchangeOIDCCode(context.Background(), googleTokenEndpoint, cfg.ClientID, cfg.ClientSecret, code, cfg.RedirectURL, verifier)
	if err != nil {
		log.WithError(err).Error("google token exchange failed")
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=token_exchange_failed")
		return
	}

	identity := map[string]any{}
	if idToken, _ := tokenData["id_token"].(string); idToken != "" {
		if claims := parseJWTPayloadUnverified(idToken); claims != nil {
			identity = claims
		}
	}
	if accessToken, _ := tokenData["access_token"].(string); accessToken != "" {
		if ui, errUI := fetchOIDCUserInfo(context.Background(), googleUserInfoEndpoint, accessToken); errUI == nil && ui != nil {
			for k, v := range ui {
				identity[k] = v
			}
		}
	}
	sub, _ := identity["sub"].(string)
	email, _ := identity["email"].(string)
	name, _ := identity["name"].(string)
	if verified, ok := identity["email_verified"].(bool); ok && !verified {
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=email_not_verified")
		return
	}
	if strings.TrimSpace(sub) == "" || strings.TrimSpace(email) == "" {
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=missing_identity")
		return
	}

	h.localAccountsMu.RLock()
	svc := h.localAccounts
	h.localAccountsMu.RUnlock()
	if svc == nil {
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=account_service_unavailable")
		return
	}
	result, err := svc.LoginOAuth(c.Request.Context(), googleProviderName, sub, email, name, systemaccounts.SessionMetadata{UserAgent: c.Request.UserAgent(), IP: localRequestIP(c, localTrustedPolicy(c))})
	if err != nil {
		log.WithError(err).Warn("google sign-in rejected")
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=access_denied")
		return
	}
	csrf, err := h.localCSRF.Issue(result.Token)
	if err != nil {
		_ = svc.Logout(c.Request.Context(), result.Token)
		clearGoogleCookies(c)
		c.Redirect(http.StatusFound, "/management.html?google_error=session_failed")
		return
	}
	clearGoogleCookies(c)
	localCookie(c, localSessionCookie, result.Token, result.ExpiresAt, true)
	localCookie(c, localCSRFCookie, csrf, result.ExpiresAt, false)
	c.Redirect(http.StatusFound, "/management.html?google=1")
}

func clearGoogleCookies(c *gin.Context) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	for _, name := range []string{googleStateCookie, googleVerifierCookie} {
		http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
	}
}
