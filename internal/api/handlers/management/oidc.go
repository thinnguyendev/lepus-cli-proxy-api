package management

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"github.com/MoeForge/moego/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	oidcSessionCookie  = "cpa_mgmt_session"
	oidcStateCookie    = "cpa_oidc_state"
	oidcNonceCookie    = "cpa_oidc_nonce"
	oidcVerifierCookie = "cpa_oidc_verifier"
	oidcSessionTTL     = 12 * time.Hour
	oidcCookieTTL      = 10 * time.Minute
	oidcSessionPrefix  = "cpaoidc1."
)

// ManagementOIDCConfig is the runtime OIDC settings for management SSO.
type ManagementOIDCConfig struct {
	Enabled       bool
	IssuerURL     string
	ClientID      string
	ClientSecret  string
	RedirectURL   string
	Scopes        string
	SessionSecret string
	LoginLabel    string
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

type oidcSessionClaims struct {
	Sub    string `json:"sub"`
	Email  string `json:"email,omitempty"`
	Name   string `json:"name,omitempty"`
	Exp    int64  `json:"exp"`
	Iat    int64  `json:"iat"`
	Issuer string `json:"iss,omitempty"`
}

var (
	oidcDiscoveryCache   *oidcDiscovery
	oidcDiscoveryFetched time.Time
	oidcDiscoveryMu      sync.Mutex
)

func (h *Handler) oidcConfig() *ManagementOIDCConfig {
	if h == nil || h.cfg == nil {
		return nil
	}
	rm := h.cfg.RemoteManagement
	if !rm.OIDC.Enabled {
		return nil
	}
	issuer := strings.TrimRight(strings.TrimSpace(rm.OIDC.IssuerURL), "/")
	clientID := strings.TrimSpace(rm.OIDC.ClientID)
	clientSecret := strings.TrimSpace(rm.OIDC.ClientSecret)
	redirect := strings.TrimSpace(rm.OIDC.RedirectURL)
	if issuer == "" || clientID == "" || clientSecret == "" || redirect == "" {
		return nil
	}
	scopes := strings.TrimSpace(rm.OIDC.Scopes)
	if scopes == "" {
		scopes = "openid profile email"
	}
	sessionSecret := strings.TrimSpace(rm.OIDC.SessionSecret)
	if sessionSecret == "" {
		// Derive from client secret so sessions survive restarts without extra config.
		sessionSecret = "cpa-oidc:" + clientSecret
	}
	label := strings.TrimSpace(rm.OIDC.LoginLabel)
	if label == "" {
		label = "Đăng nhập với Authentik"
	}
	return &ManagementOIDCConfig{
		Enabled:       true,
		IssuerURL:     issuer,
		ClientID:      clientID,
		ClientSecret:  clientSecret,
		RedirectURL:   redirect,
		Scopes:        scopes,
		SessionSecret: sessionSecret,
		LoginLabel:    label,
	}
}

// GetOIDCStatus reports whether management OIDC SSO is enabled.
func (h *Handler) GetOIDCStatus(c *gin.Context) {
	cfg := h.oidcConfig()
	if cfg == nil {
		c.JSON(http.StatusOK, gin.H{"enabled": false})
		return
	}
	sess, _ := h.sessionFromRequest(c)
	out := gin.H{
		"enabled":     true,
		"login_label": cfg.LoginLabel,
		"login_url":   "/auth/oidc/login",
		"logout_url":  "/auth/oidc/logout",
	}
	if sess != nil {
		out["authenticated"] = true
		out["email"] = sess.Email
		out["name"] = sess.Name
		out["sub"] = sess.Sub
	} else {
		out["authenticated"] = false
	}
	c.JSON(http.StatusOK, out)
}

// GetOIDCSession returns a bearer token for the SPA when an OIDC session cookie is valid.
func (h *Handler) GetOIDCSession(c *gin.Context) {
	cfg := h.oidcConfig()
	if cfg == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "oidc not configured"})
		return
	}
	sess, raw := h.sessionFromRequest(c)
	if sess == nil || raw == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token": raw,
		"email": sess.Email,
		"name":  sess.Name,
		"sub":   sess.Sub,
		"exp":   sess.Exp,
	})
}

// StartOIDCLogin redirects the browser to Authentik.
func (h *Handler) StartOIDCLogin(c *gin.Context) {
	cfg := h.oidcConfig()
	if cfg == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "oidc not configured"})
		return
	}
	discovery, err := h.fetchOIDCDiscovery(cfg.IssuerURL)
	if err != nil {
		log.WithError(err).Error("oidc discovery failed")
		c.JSON(http.StatusBadGateway, gin.H{"error": "oidc discovery failed"})
		return
	}
	state := randomURLToken(16)
	nonce := randomURLToken(16)
	verifier, challenge := pkcePair()

	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	setOIDCCookie(c, oidcStateCookie, state, oidcCookieTTL, secure)
	setOIDCCookie(c, oidcNonceCookie, nonce, oidcCookieTTL, secure)
	setOIDCCookie(c, oidcVerifierCookie, verifier, oidcCookieTTL, secure)

	authURL, err := url.Parse(discovery.AuthorizationEndpoint)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "invalid authorization endpoint"})
		return
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURL)
	q.Set("scope", cfg.Scopes)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	authURL.RawQuery = q.Encode()
	c.Redirect(http.StatusFound, authURL.String())
}

// OIDCCallback handles the Authentik redirect and establishes a management session.
func (h *Handler) OIDCCallback(c *gin.Context) {
	cfg := h.oidcConfig()
	if cfg == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "oidc not configured"})
		return
	}
	if errParam := c.Query("error"); errParam != "" {
		desc := c.Query("error_description")
		c.Redirect(http.StatusFound, "/management.html?oidc_error="+url.QueryEscape(errParam+": "+desc))
		return
	}
	code := c.Query("code")
	state := c.Query("state")
	storedState, _ := c.Cookie(oidcStateCookie)
	verifier, _ := c.Cookie(oidcVerifierCookie)
	if code == "" || state == "" || storedState == "" || verifier == "" || state != storedState {
		clearOIDCTempCookies(c)
		c.Redirect(http.StatusFound, "/management.html?oidc_error=invalid_state")
		return
	}

	discovery, err := h.fetchOIDCDiscovery(cfg.IssuerURL)
	if err != nil {
		clearOIDCTempCookies(c)
		c.Redirect(http.StatusFound, "/management.html?oidc_error=discovery_failed")
		return
	}

	tokenData, err := exchangeOIDCCode(context.Background(), discovery.TokenEndpoint, cfg.ClientID, cfg.ClientSecret, code, cfg.RedirectURL, verifier)
	if err != nil {
		log.WithError(err).Error("oidc token exchange failed")
		clearOIDCTempCookies(c)
		c.Redirect(http.StatusFound, "/management.html?oidc_error=token_exchange_failed")
		return
	}

	identity := map[string]any{}
	if idToken, _ := tokenData["id_token"].(string); idToken != "" {
		if claims := parseJWTPayloadUnverified(idToken); claims != nil {
			identity = claims
		}
	}
	if accessToken, _ := tokenData["access_token"].(string); accessToken != "" && discovery.UserinfoEndpoint != "" {
		if ui, errUI := fetchOIDCUserInfo(context.Background(), discovery.UserinfoEndpoint, accessToken); errUI == nil && ui != nil {
			for k, v := range ui {
				identity[k] = v
			}
		}
	}

	sub, _ := identity["sub"].(string)
	if strings.TrimSpace(sub) == "" {
		clearOIDCTempCookies(c)
		c.Redirect(http.StatusFound, "/management.html?oidc_error=missing_sub")
		return
	}
	email, _ := identity["email"].(string)
	name, _ := identity["name"].(string)
	if name == "" {
		if preferred, ok := identity["preferred_username"].(string); ok {
			name = preferred
		}
	}

	now := time.Now()
	claims := &oidcSessionClaims{
		Sub:    sub,
		Email:  email,
		Name:   name,
		Iat:    now.Unix(),
		Exp:    now.Add(oidcSessionTTL).Unix(),
		Issuer: cfg.IssuerURL,
	}
	token, err := signOIDCSession(cfg.SessionSecret, claims)
	if err != nil {
		clearOIDCTempCookies(c)
		c.Redirect(http.StatusFound, "/management.html?oidc_error=session_sign_failed")
		return
	}

	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	clearOIDCTempCookies(c)
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcSessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(oidcSessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	// Short-lived non-HttpOnly handoff cookie so the SPA can adopt the token
	// before React auto-login runs (avoids race with async /auth/oidc/session).
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "cpa_mgmt_handoff",
		Value:    token,
		Path:     "/",
		MaxAge:   120,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	c.Redirect(http.StatusFound, "/management.html?oidc=1")
}

// OIDCLogout clears the management OIDC session cookie.
func (h *Handler) OIDCLogout(c *gin.Context) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcSessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	// Clear non-HttpOnly handoff cookie as well
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "cpa_mgmt_handoff",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	// Hint the SPA bootstrap to wipe local auth storage on next load
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "cpa_force_logout",
		Value:    "1",
		Path:     "/",
		MaxAge:   120,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	clearOIDCTempCookies(c)
	if c.Query("redirect") == "0" {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
		return
	}
	// OIDC-only: never return to classic management-key login form.
	// Brief logged_out flag lets the SPA clear local storage, then UI redirects to Authentik.
	if c.Query("stay") == "1" {
		c.Redirect(http.StatusFound, "/management.html?logged_out=1")
		return
	}
	c.Redirect(http.StatusFound, "/management.html?logged_out=1")
}

func (h *Handler) sessionFromRequest(c *gin.Context) (*oidcSessionClaims, string) {
	cfg := h.oidcConfig()
	if cfg == nil {
		return nil, ""
	}
	// Prefer explicit bearer session token (SPA), then cookie.
	var raw string
	if ah := c.GetHeader("Authorization"); ah != "" {
		parts := strings.SplitN(ah, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
			raw = parts[1]
		}
	}
	if raw == "" {
		raw = c.GetHeader("X-Management-Key")
	}
	if raw == "" {
		if cookie, err := c.Cookie(oidcSessionCookie); err == nil {
			raw = cookie
		}
	}
	if raw == "" || !strings.HasPrefix(raw, oidcSessionPrefix) {
		return nil, ""
	}
	claims, err := verifyOIDCSession(cfg.SessionSecret, raw)
	if err != nil {
		return nil, ""
	}
	return claims, raw
}

// ValidateOIDCSessionToken returns true when provided is a valid OIDC management session token.
func (h *Handler) ValidateOIDCSessionToken(provided string) bool {
	cfg := h.oidcConfig()
	if cfg == nil || provided == "" {
		return false
	}
	if !strings.HasPrefix(provided, oidcSessionPrefix) {
		return false
	}
	_, err := verifyOIDCSession(cfg.SessionSecret, provided)
	return err == nil
}

func (h *Handler) fetchOIDCDiscovery(issuer string) (*oidcDiscovery, error) {
	oidcDiscoveryMu.Lock()
	defer oidcDiscoveryMu.Unlock()
	if oidcDiscoveryCache != nil && time.Since(oidcDiscoveryFetched) < 10*time.Minute {
		return oidcDiscoveryCache, nil
	}
	discoveryURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequest(http.MethodGet, discoveryURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("discovery status %d: %s", resp.StatusCode, summarizeOIDCBody(body))
	}
	var d oidcDiscovery
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, err
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" {
		return nil, fmt.Errorf("discovery missing endpoints")
	}
	oidcDiscoveryCache = &d
	oidcDiscoveryFetched = time.Now()
	return &d, nil
}

func exchangeOIDCCode(ctx context.Context, tokenEndpoint, clientID, clientSecret, code, redirectURI, codeVerifier string) (map[string]any, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", codeVerifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token endpoint %d: %s", resp.StatusCode, summarizeOIDCBody(body))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func fetchOIDCUserInfo(ctx context.Context, endpoint, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("userinfo %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func parseJWTPayloadUnverified(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// try padded
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return nil
		}
	}
	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil
	}
	return out
}

func signOIDCSession(secret string, claims *oidcSessionClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return oidcSessionPrefix + enc + "." + sig, nil
}

func verifyOIDCSession(secret, token string) (*oidcSessionClaims, error) {
	if !strings.HasPrefix(token, oidcSessionPrefix) {
		return nil, fmt.Errorf("not an oidc session")
	}
	raw := strings.TrimPrefix(token, oidcSessionPrefix)
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid session format")
	}
	enc, sig := parts[0], parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(enc))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return nil, fmt.Errorf("bad signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return nil, err
	}
	var claims oidcSessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	if claims.Exp > 0 && time.Now().Unix() > claims.Exp {
		return nil, fmt.Errorf("session expired")
	}
	if strings.TrimSpace(claims.Sub) == "" {
		return nil, fmt.Errorf("missing sub")
	}
	return &claims, nil
}

func pkcePair() (verifier, challenge string) {
	verifier = randomURLToken(32)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge
}

func randomURLToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func setOIDCCookie(c *gin.Context, name, value string, ttl time.Duration, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearOIDCTempCookies(c *gin.Context) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	for _, name := range []string{oidcStateCookie, oidcNonceCookie, oidcVerifierCookie} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func summarizeOIDCBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 240 {
		return s[:240] + "..."
	}
	return s
}
