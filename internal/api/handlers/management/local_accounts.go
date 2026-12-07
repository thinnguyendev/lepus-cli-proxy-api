package management

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/access/userkeys"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
	sdkhandlers "github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
	log "github.com/sirupsen/logrus"
)

const localSessionCookie = "cpa_local_session"
const localCSRFCookie = "cpa_local_csrf"

func localIdentity(account systemaccounts.Account) gin.H {
	return gin.H{"id": account.ID, "username": account.Username, "email": account.Email, "name": account.DisplayName, "role": account.Role, "status": account.Status, "group": account.Group, "disabled": account.Disabled, "must_change_password": account.MustChangePassword}
}

func (h *Handler) LocalAuthEnabled() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cfg != nil && h.cfg.RemoteManagement.LocalAuth.Enabled
}

func (h *Handler) initializeLocalSecurity() error {
	h.localSecurityOnce.Do(func() {
		h.localCSRF, h.localSecurityErr = newLocalCSRFProtection()
		h.localLoginLimiter = newLocalLoginLimiter()
	})
	return h.localSecurityErr
}

func (h *Handler) configureLocalAccounts(cfg *config.Config) {
	h.localAccountsMu.Lock()
	defer h.localAccountsMu.Unlock()
	enabled := cfg != nil && cfg.RemoteManagement.LocalAuth.Enabled
	env := ""
	if enabled {
		env = strings.TrimSpace(cfg.RemoteManagement.LocalAuth.DatabaseEnv)
		if env == "" {
			env = systemaccounts.DSNEnvironment
		}
	}
	if enabled && cfg.RemoteManagement.LocalAuth.Validate() != nil {
		if h.localRepository != nil {
			h.localRepository.Close()
		}
		h.localRepository, h.localAccounts = nil, nil
		h.localInitFailed = true
		userkeys.Register(nil)
		sdkhandlers.SetAccessPolicyEnforcer(nil)
		log.Error("local account authentication initialization failed")
		return
	}
	if enabled && h.localAccounts != nil && h.localDatabaseEnv == env {
		return
	}
	if h.localRepository != nil {
		h.localRepository.Close()
	}
	h.localRepository, h.localAccounts = nil, nil
	h.localDatabaseEnv, h.localInitFailed = env, false
	if !enabled {
		userkeys.Register(nil)
		sdkhandlers.SetAccessPolicyEnforcer(nil)
		return
	}
	if h.initializeLocalSecurity() != nil {
		h.localInitFailed = true
		log.Error("local account authentication initialization failed")
		return
	}
	// Initialization failures must not fall back to shared keys or OIDC.
	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repo, err := systemaccounts.OpenPostgres(connectCtx, os.Getenv(env))
	if err == nil {
		err = repo.Migrate(context.Background())
	}
	if err == nil {
		h.localAccounts, err = systemaccounts.NewService(repo, systemaccounts.Options{PersistentSessions: true})
	}
	if err != nil {
		if repo != nil {
			repo.Close()
		}
		h.localInitFailed = true
		userkeys.Register(nil)
		sdkhandlers.SetAccessPolicyEnforcer(nil)
		log.Error("local account authentication initialization failed")
		return
	}
	h.localRepository = repo
	userkeys.Register(repo)
	sdkhandlers.SetAccessPolicyEnforcer(systemaccounts.NewAccessEnforcer(repo))
}

func (h *Handler) LocalAuthInitializationError() error {
	h.localAccountsMu.RLock()
	defer h.localAccountsMu.RUnlock()
	if h.localInitFailed {
		return errors.New("local account authentication unavailable")
	}
	return nil
}

func (h *Handler) CloseLocalAccounts() {
	h.localAccountsMu.Lock()
	defer h.localAccountsMu.Unlock()
	if h.localRepository != nil {
		h.localRepository.Close()
	}
	h.localRepository, h.localAccounts = nil, nil
}

func localError(c *gin.Context, err error) {
	status, message := http.StatusServiceUnavailable, "account service unavailable"
	switch {
	case errors.Is(err, systemaccounts.ErrInvalidCredentials), errors.Is(err, systemaccounts.ErrUnauthenticated):
		status, message = http.StatusUnauthorized, "authentication failed"
	case errors.Is(err, systemaccounts.ErrPasswordChangeRequired):
		status, message = http.StatusForbidden, "password change required"
	case errors.Is(err, systemaccounts.ErrForbidden):
		status, message = http.StatusForbidden, "access denied"
	case errors.Is(err, systemaccounts.ErrInvalidInput):
		status, message = http.StatusBadRequest, "invalid request"
	case errors.Is(err, systemaccounts.ErrNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, systemaccounts.ErrConflict), errors.Is(err, systemaccounts.ErrFinalAdmin):
		status, message = http.StatusConflict, "account operation conflicts with current state"
	}
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

const localTrustedPolicyContext = "local_auth_trusted_proxies"

func localTrustedPolicy(c *gin.Context) []string {
	value, _ := c.Get(localTrustedPolicyContext)
	trusted, _ := value.([]string)
	return trusted
}

func localCookie(c *gin.Context, name, value string, expires time.Time, httpOnly bool) {
	// Browsers cap persistent cookies at 400 days; authenticated activity renews them.
	if limit := time.Now().Add(400 * 24 * time.Hour); expires.After(limit) {
		expires = limit
	}
	maxAge := int(time.Until(expires).Seconds())
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, Path: "/", Expires: expires, MaxAge: maxAge, HttpOnly: httpOnly, Secure: secureRequest(c, localTrustedPolicy(c)), SameSite: http.SameSiteStrictMode})
}
func clearLocalCookies(c *gin.Context) {
	localCookie(c, localSessionCookie, "", time.Unix(1, 0), true)
	localCookie(c, localCSRFCookie, "", time.Unix(1, 0), false)
}
func localToken(c *gin.Context) string { token, _ := c.Cookie(localSessionCookie); return token }

func renewLocalSessionCookie(c *gin.Context, svc *systemaccounts.Service) {
	if svc.PersistentSessions() {
		localCookie(c, localSessionCookie, localToken(c), time.Now().Add(400*24*time.Hour), true)
	}
}
func (h *Handler) localAccess(c *gin.Context) bool {
	localAuthResponseSecurity(c)
	if err := h.initializeLocalSecurity(); err != nil {
		localError(c, err)
		return false
	}
	h.mu.Lock()
	allow := h.cfg != nil && h.cfg.RemoteManagement.AllowRemote
	var settings config.ManagementLocalAuth
	if h.cfg != nil {
		settings = h.cfg.RemoteManagement.LocalAuth
		settings.TrustedProxies = append([]string(nil), settings.TrustedProxies...)
	}
	h.mu.Unlock()
	if settings.Validate() != nil {
		localError(c, errors.New("invalid proxy policy"))
		return false
	}
	if _, exists := c.Get(localTrustedPolicyContext); !exists {
		c.Set(localTrustedPolicyContext, settings.TrustedProxies)
	}
	ip := localRequestIP(c, localTrustedPolicy(c))
	if !allow && ip != "127.0.0.1" && ip != "::1" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "remote management disabled"})
		return false
	}
	if c.GetHeader("Authorization") != "" || c.GetHeader("X-Management-Key") != "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "local session required"})
		return false
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && !h.localCSRF.Valid(c, localToken(c), localTrustedPolicy(c)) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid request origin or CSRF token"})
		return false
	}
	return true
}
func (h *Handler) localManagementMiddleware(c *gin.Context) {
	if !h.localAccess(c) {
		return
	}
	h.localAccountsMu.RLock()
	if h.localAccounts == nil {
		h.localAccountsMu.RUnlock()
		localError(c, errors.New("unavailable"))
		return
	}
	account, err := h.localAccounts.Authenticate(c.Request.Context(), localToken(c))
	if err == nil {
		renewLocalSessionCookie(c, h.localAccounts)
	}
	h.localAccountsMu.RUnlock()
	if err != nil {
		localError(c, err)
		return
	}
	// Existing management APIs expose provider credentials and global configuration.
	if account.Role != systemaccounts.RoleAdmin {
		localError(c, systemaccounts.ErrForbidden)
		return
	}
	c.Set("local_account", account)
	c.Next()
}
func (h *Handler) localEndpoint(fn func(*gin.Context, *systemaccounts.Service)) gin.HandlerFunc {
	return func(c *gin.Context) {
		localAuthResponseSecurity(c)
		if !h.LocalAuthEnabled() {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		if !h.localAccess(c) {
			return
		}
		h.localAccountsMu.RLock()
		defer h.localAccountsMu.RUnlock()
		if h.localAccounts == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		fn(c, h.localAccounts)
	}
}

func (h *Handler) RegisterLocalAccountRoutes(engine *gin.Engine) {
	engine.GET("/auth/google/status", h.GetGoogleAuthStatus)
	engine.GET("/auth/google/login", h.StartGoogleLogin)
	engine.GET("/auth/google/callback", h.GoogleCallback)
	engine.GET("/auth/status", func(c *gin.Context) {
		localAuthResponseSecurity(c)
		if h.LocalAuthEnabled() {
			c.JSON(http.StatusOK, gin.H{"enabled": true, "mode": "local"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"enabled": false})
	})
	engine.GET("/auth/csrf", h.localEndpoint(func(c *gin.Context, _ *systemaccounts.Service) {
		token, err := h.localCSRF.Issue(localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		localCookie(c, localCSRFCookie, token, time.Now().Add(24*time.Hour), false)
		c.JSON(http.StatusOK, gin.H{"csrf_token": token})
	}))
	engine.POST("/auth/login", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if h.googleOAuthConfig() != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "password login disabled; use Google sign-in"})
			return
		}
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		ip := localRequestIP(c, localTrustedPolicy(c))
		if allowed, retry := h.localLoginLimiter.Allow(ip, body.Email); !allowed {
			seconds := int64((retry + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.FormatInt(seconds, 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "authentication failed"})
			return
		}
		result, err := svc.LoginWithMetadata(c.Request.Context(), body.Email, body.Password, systemaccounts.SessionMetadata{UserAgent: c.Request.UserAgent(), IP: localRequestIP(c, localTrustedPolicy(c))})
		if err != nil {
			localError(c, err)
			return
		}
		csrf, err := h.localCSRF.Issue(result.Token)
		if err != nil {
			_ = svc.Logout(c.Request.Context(), result.Token)
			localError(c, err)
			return
		}
		localCookie(c, localSessionCookie, result.Token, result.ExpiresAt, true)
		localCookie(c, localCSRFCookie, csrf, result.ExpiresAt, false)
		c.JSON(http.StatusOK, gin.H{"account": result.Account, "expires_at": result.ExpiresAt})
	}))
	me := h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		account, err := svc.Profile(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		renewLocalSessionCookie(c, svc)
		c.JSON(http.StatusOK, gin.H{"account": account, "user": localIdentity(account)})
	})
	engine.GET("/auth/me", me)
	engine.GET("/auth/profile", me)
	engine.PATCH("/auth/profile", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			Name        string  `json:"name"`
			DisplayName string  `json:"display_name"`
			Email       *string `json:"email"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		current, err := svc.Profile(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		email := current.Email
		if body.Email != nil {
			email = *body.Email
		}
		name := body.DisplayName
		if name == "" {
			name = body.Name
		}
		account, err := svc.UpdateProfile(c.Request.Context(), localToken(c), systemaccounts.Profile{DisplayName: name, Email: email})
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"account": account, "user": localIdentity(account)})
	}))
	engine.POST("/auth/password", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			Current string `json:"current_password"`
			New     string `json:"new_password"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		if err := svc.ChangePassword(c.Request.Context(), localToken(c), body.Current, body.New); err != nil {
			localError(c, err)
			return
		}
		clearLocalCookies(c)
		c.Status(http.StatusNoContent)
	}))
	engine.POST("/auth/logout", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if err := svc.Logout(c.Request.Context(), localToken(c)); err != nil {
			localError(c, err)
			return
		}
		clearLocalCookies(c)
		c.Status(http.StatusNoContent)
	}))
	engine.POST("/auth/sessions/revoke-others", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if err := svc.RevokeOtherSessions(c.Request.Context(), localToken(c)); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	engine.GET("/auth/sessions", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		sessions, err := svc.ListSessions(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"sessions": sessions})
	}))
	engine.DELETE("/auth/sessions/:id", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		sessions, err := svc.ListSessions(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		current := false
		for _, session := range sessions {
			if session.ID == c.Param("id") {
				current = session.Current
			}
		}
		if err := svc.RevokeSession(c.Request.Context(), localToken(c), c.Param("id")); err != nil {
			localError(c, err)
			return
		}
		if current {
			clearLocalCookies(c)
		}
		c.Status(http.StatusNoContent)
	}))
	engine.DELETE("/auth/sessions", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		account, err := svc.Profile(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		if err = svc.RevokeSessions(c.Request.Context(), localToken(c), account.ID); err != nil {
			localError(c, err)
			return
		}
		clearLocalCookies(c)
		c.Status(http.StatusNoContent)
	}))
	users := engine.Group("/v0/management/users")
	users.Use(h.Middleware())
	users.GET("", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
		if err != nil {
			localError(c, systemaccounts.ErrInvalidInput)
			return
		}
		limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
		if err != nil {
			localError(c, systemaccounts.ErrInvalidInput)
			return
		}
		page, err := svc.SearchAccounts(c.Request.Context(), localToken(c), c.Query("query"), offset, limit)
		if err != nil {
			localError(c, err)
			return
		}
		users := make([]gin.H, 0, len(page.Accounts))
		for _, account := range page.Accounts {
			users = append(users, localIdentity(account))
		}
		c.JSON(http.StatusOK, gin.H{"users": users, "total": page.Total})
	}))
	users.POST("", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			Username    string              `json:"username"`
			Password    string              `json:"password"`
			DisplayName string              `json:"display_name"`
			Name        string              `json:"name"`
			Email       string              `json:"email"`
			Role        systemaccounts.Role `json:"role"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		if body.DisplayName == "" {
			body.DisplayName = body.Name
		}
		account, err := svc.CreateAccount(c.Request.Context(), localToken(c), systemaccounts.CreateAccountInput{Username: body.Username, Password: body.Password, Profile: systemaccounts.Profile{DisplayName: body.DisplayName, Email: body.Email}, Role: body.Role, MustChangePassword: true})
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"account": account, "user": localIdentity(account)})
	}))
	users.PATCH("/:id", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			systemaccounts.UpdateAccountInput
			Name *string `json:"name"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		if body.DisplayName == nil {
			body.DisplayName = body.Name
		}
		account, err := svc.UpdateAccount(c.Request.Context(), localToken(c), c.Param("id"), body.UpdateAccountInput)
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"account": account, "user": localIdentity(account)})
	}))
	users.DELETE("/:id", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		accounts, err := svc.ListAccounts(c.Request.Context(), localToken(c))
		if err != nil {
			localError(c, err)
			return
		}
		for _, account := range accounts {
			if account.ID != c.Param("id") {
				continue
			}
			if err := svc.SetAccess(c.Request.Context(), localToken(c), account.ID, account.Role, true); err != nil {
				localError(c, err)
				return
			}
			c.Status(http.StatusNoContent)
			return
		}
		localError(c, systemaccounts.ErrNotFound)
	}))
	users.POST("/:id/password", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			Password string `json:"temporary_password"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		if err := svc.ResetPassword(c.Request.Context(), localToken(c), c.Param("id"), body.Password); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	users.DELETE("/:id/sessions", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if err := svc.RevokeSessions(c.Request.Context(), localToken(c), c.Param("id")); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	// Approval status and permission group management (admin only via group middleware).
	users.POST("/:id/access", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			Status string `json:"status"`
			Group  string `json:"group"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		status := systemaccounts.AccountStatus(strings.ToLower(strings.TrimSpace(body.Status)))
		if status != systemaccounts.StatusPending && status != systemaccounts.StatusActive {
			localError(c, systemaccounts.ErrInvalidInput)
			return
		}
		if _, err := h.requireAdminAccount(c, svc); err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		if err := h.localRepository.SetAccountStatus(c.Request.Context(), c.Param("id"), status, body.Group); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	// Per-account proxy key inspection and revocation (admin only).
	users.GET("/:id/keys", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if _, err := h.requireAdminAccount(c, svc); err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		keys, err := h.localRepository.ListUserKeys(c.Request.Context(), c.Param("id"))
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"keys": keys})
	}))
	users.DELETE("/:id/keys/:keyId", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if _, err := h.requireAdminAccount(c, svc); err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		if err := h.localRepository.DeleteUserKey(c.Request.Context(), c.Param("id"), c.Param("keyId"), true); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	// Provider/model access policies for accounts or permission groups.
	access := engine.Group("/v0/management/access")
	access.Use(h.Middleware())
	access.GET("/policies", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if _, err := h.requireAdminAccount(c, svc); err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		policies, err := h.localRepository.ListAllAccessPolicies(c.Request.Context())
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"policies": policies})
	}))
	access.PUT("/policies", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		var body struct {
			SubjectType      string   `json:"subject_type"`
			SubjectID        string   `json:"subject_id"`
			AllowedProviders []string `json:"allowed_providers"`
			AllowedModels    []string `json:"allowed_models"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		actor, err := h.requireAdminAccount(c, svc)
		if err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		policy, err := h.localRepository.UpsertAccessPolicy(c.Request.Context(), body.SubjectType, body.SubjectID, body.AllowedProviders, body.AllowedModels, actor.ID)
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"policy": policy})
	}))
	access.DELETE("/policies", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		if _, err := h.requireAdminAccount(c, svc); err != nil {
			localError(c, err)
			return
		}
		if h.localRepository == nil {
			localError(c, errors.New("unavailable"))
			return
		}
		if err := h.localRepository.DeleteAccessPolicy(c.Request.Context(), c.Query("subject_type"), c.Query("subject_id")); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	// Self-service proxy keys for the signed-in account (any active role).
	engine.GET("/auth/keys", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		account, err := h.activeAccount(c, svc)
		if err != nil {
			localError(c, err)
			return
		}
		keys, err := h.localRepository.ListUserKeys(c.Request.Context(), account.ID)
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"keys": keys})
	}))
	engine.POST("/auth/keys", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		account, err := h.activeAccount(c, svc)
		if err != nil {
			localError(c, err)
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		if !localBindJSON(c, &body) {
			return
		}
		key, token, err := h.localRepository.CreateUserKey(c.Request.Context(), account.ID, body.Name, account.ID)
		if err != nil {
			localError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"key": key, "token": token})
	}))
	engine.DELETE("/auth/keys/:id", h.localEndpoint(func(c *gin.Context, svc *systemaccounts.Service) {
		account, err := h.activeAccount(c, svc)
		if err != nil {
			localError(c, err)
			return
		}
		if err := h.localRepository.DeleteUserKey(c.Request.Context(), account.ID, c.Param("id"), account.Role == systemaccounts.RoleAdmin); err != nil {
			localError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}))
}

// requireAdminAccount verifies the session belongs to an admin and returns it.
func (h *Handler) requireAdminAccount(c *gin.Context, svc *systemaccounts.Service) (systemaccounts.Account, error) {
	account, err := svc.Profile(c.Request.Context(), localToken(c))
	if err != nil {
		return systemaccounts.Account{}, err
	}
	if account.Role != systemaccounts.RoleAdmin {
		return systemaccounts.Account{}, systemaccounts.ErrForbidden
	}
	return account, nil
}

// activeAccount returns the session account when it is approved and not disabled.
func (h *Handler) activeAccount(c *gin.Context, svc *systemaccounts.Service) (systemaccounts.Account, error) {
	account, err := svc.Profile(c.Request.Context(), localToken(c))
	if err != nil {
		return systemaccounts.Account{}, err
	}
	if account.Status != systemaccounts.StatusActive || account.Disabled {
		return systemaccounts.Account{}, systemaccounts.ErrForbidden
	}
	return account, nil
}
