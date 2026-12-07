package management

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"github.com/MoeForge/moego/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/systemaccounts"
)

type localTestRepo struct{ tx *localTestTransaction }

func TestPersistentLocalCookieRenewal(t *testing.T) {
	svc, err := systemaccounts.NewService(&localTestRepo{}, systemaccounts.Options{PersistentSessions: true})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "https://example.com/auth/me", nil)
	c.Request.TLS = &tls.ConnectionState{HandshakeComplete: true}
	c.Request.AddCookie(&http.Cookie{Name: localSessionCookie, Value: "opaque-test-session"})
	renewLocalSessionCookie(c, svc)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing renewed session cookie")
	}
	cookie := cookies[0]
	if cookie.Value != "opaque-test-session" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge < 399*86400 || cookie.MaxAge > 400*86400 {
		t.Fatal("invalid persistent session cookie")
	}
}

func (r localTestRepo) Transaction(ctx context.Context, fn func(systemaccounts.Transaction) error) error {
	before := *r.tx
	if err := fn(r.tx); err != nil {
		*r.tx = before
		return err
	}
	return nil
}

type localTestTransaction struct {
	systemaccounts.Transaction
	account         systemaccounts.Credentials
	session         systemaccounts.Session
	loginLookups    int
	otherSessions   []systemaccounts.Session
	deletedSessions int
}

func (t *localTestTransaction) SessionByHash(_ context.Context, hash []byte) (systemaccounts.Session, error) {
	if string(hash) != string(t.session.Hash) {
		return systemaccounts.Session{}, systemaccounts.ErrNotFound
	}
	return t.session, nil
}
func (t *localTestTransaction) SaveSession(_ context.Context, session systemaccounts.Session) error {
	t.session = session
	return nil
}
func (t *localTestTransaction) Sessions(context.Context, string) ([]systemaccounts.Session, error) {
	return append([]systemaccounts.Session{t.session}, t.otherSessions...), nil
}
func (t *localTestTransaction) AccountByID(context.Context, string) (systemaccounts.Credentials, error) {
	return t.account, nil
}

func (t *localTestTransaction) AccountByEmail(_ context.Context, email string) (systemaccounts.Credentials, error) {
	t.loginLookups++
	if email != t.account.Account.Email {
		return systemaccounts.Credentials{}, systemaccounts.ErrNotFound
	}
	return t.account, nil
}
func (t *localTestTransaction) InsertSession(_ context.Context, session systemaccounts.Session) error {
	t.session = session
	return nil
}
func (t *localTestTransaction) AppendAudit(context.Context, systemaccounts.AuditEvent) error {
	return nil
}
func (t *localTestTransaction) Accounts(context.Context) ([]systemaccounts.Account, error) {
	return []systemaccounts.Account{t.account.Account}, nil
}

func (t *localTestTransaction) SaveAccount(_ context.Context, account systemaccounts.Credentials) error {
	t.account = account
	return nil
}
func (t *localTestTransaction) DeleteSessions(context.Context, string) error {
	t.deletedSessions++
	return nil
}
func (t *localTestTransaction) DeleteSession(_ context.Context, hash []byte) error {
	if string(hash) == string(t.session.Hash) {
		return errors.New("current session must survive")
	}
	t.deletedSessions++
	return nil
}

func TestLocalManagementRoleAndForcedChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	hash := sha256.Sum256([]byte(token))
	for _, tc := range []struct {
		name   string
		role   systemaccounts.Role
		forced bool
		status int
	}{{"admin", systemaccounts.RoleAdmin, false, 200}, {"user", systemaccounts.RoleUser, false, 403}, {"forced", systemaccounts.RoleAdmin, true, 403}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &localTestTransaction{account: systemaccounts.Credentials{Account: systemaccounts.Account{ID: "test", Role: tc.role, MustChangePassword: tc.forced}}, session: systemaccounts.Session{Hash: hash[:], AccountID: "test", ExpiresAt: time.Now().Add(time.Hour), IdleExpiresAt: time.Now().Add(time.Hour)}}
			svc, err := systemaccounts.NewService(localTestRepo{tx}, systemaccounts.Options{})
			if err != nil {
				t.Fatal(err)
			}
			h := &Handler{cfg: &config.Config{RemoteManagement: config.RemoteManagement{LocalAuth: config.ManagementLocalAuth{Enabled: true}}}, localAccounts: svc}
			engine := gin.New()
			engine.GET("/management", h.Middleware(), func(c *gin.Context) { c.Status(200) })
			req := httptest.NewRequest("GET", "/management", nil)
			req.RemoteAddr = "127.0.0.1:1234"
			req.AddCookie(&http.Cookie{Name: localSessionCookie, Value: token})
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
func TestLocalModeFailsClosedAndRejectsKeys(t *testing.T) {
	t.Setenv("MANAGEMENT_PASSWORD", "shared-secret")
	h := NewHandler(&config.Config{RemoteManagement: config.RemoteManagement{LocalAuth: config.ManagementLocalAuth{Enabled: true, DatabaseEnv: "TEST_ABSENT_ACCOUNT_DSN"}}}, "", nil)
	t.Cleanup(h.CloseLocalAccounts)
	if h.LocalAuthInitializationError() == nil {
		t.Fatal("expected initialization failure")
	}
	for _, key := range []string{"shared-secret", "cpaoidc1.token", ""} {
		allowed, code, _ := h.AuthenticateManagementKey("127.0.0.1", true, key)
		if allowed || code != 401 {
			t.Fatalf("key accepted: %q", key)
		}
	}
	engine := gin.New()
	h.RegisterLocalAccountRoutes(engine)
	req := httptest.NewRequest("GET", "/auth/me", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != 503 {
		t.Fatalf("status=%d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/auth/me", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("remote status=%d", rec.Code)
	}
}
func TestLocalCSRFAndOrigin(t *testing.T) {
	signer, err := newLocalCSRFProtection()
	if err != nil {
		t.Fatal(err)
	}
	token, err := signer.Issue("session")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, header string
		valid          bool
	}{{"http://example.com", token, true}, {"http://evil.example", token, false}, {"", token, false}, {"http://example.com", "bad", false}, {"http://example.com/path", token, false}, {"https://example.com", token, false}} {
		req := httptest.NewRequest("POST", "http://example.com/auth/password", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-CSRF-Token", tc.header)
		req.AddCookie(&http.Cookie{Name: localCSRFCookie, Value: token})
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = req
		if signer.Valid(c, "session", nil) != tc.valid {
			t.Fatalf("origin=%q header=%q", tc.origin, tc.header)
		}
	}
}
func TestLocalLoginSecurityIntegration(t *testing.T) {
	hash, err := systemaccounts.HashPassword("Valid-password-123!")
	if err != nil {
		t.Fatal(err)
	}
	tx := &localTestTransaction{account: systemaccounts.Credentials{Account: systemaccounts.Account{ID: "account", Email: "admin@example.com", Role: systemaccounts.RoleAdmin}, PasswordHash: hash}}
	svc, err := systemaccounts.NewService(localTestRepo{tx}, systemaccounts.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{cfg: &config.Config{RemoteManagement: config.RemoteManagement{LocalAuth: config.ManagementLocalAuth{Enabled: true}}}, localAccounts: svc}
	engine := gin.New()
	h.RegisterLocalAccountRoutes(engine)
	csrfReq := httptest.NewRequest("GET", "http://example.com/auth/csrf", nil)
	csrfReq.RemoteAddr = "127.0.0.1:1234"
	csrfRec := httptest.NewRecorder()
	engine.ServeHTTP(csrfRec, csrfReq)
	var initial struct {
		Token string `json:"csrf_token"`
	}
	if err := json.Unmarshal(csrfRec.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	if len(initial.Token) != 86 {
		t.Fatalf("csrf length=%d", len(initial.Token))
	}
	signer, limiter := h.localCSRF, h.localLoginLimiter
	request := func(body string, csrf string, session string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://example.com/auth/login", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("X-Forwarded-For", "192.0.2.9")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("User-Agent", "integration-test")
		req.AddCookie(&http.Cookie{Name: localCSRFCookie, Value: csrf})
		if session != "" {
			req.AddCookie(&http.Cookie{Name: localSessionCookie, Value: session})
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	bad := request(`{"email":"admin@example.com"} {}`, initial.Token, "")
	if bad.Code != 400 || tx.loginLookups != 0 {
		t.Fatalf("trailing JSON status=%d lookups=%d", bad.Code, tx.loginLookups)
	}
	oversized := request(strings.Repeat("x", int(localAuthMaxBodyBytes)+1), initial.Token, "")
	if oversized.Code != 413 {
		t.Fatalf("oversized=%d", oversized.Code)
	}
	rec := request(`{"email":"admin@example.com","password":"Valid-password-123!"}`, initial.Token, "")
	if rec.Code != 200 {
		t.Fatalf("login=%d %s", rec.Code, rec.Body.String())
	}
	session, csrf := "", ""
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Secure {
			t.Fatal("untrusted forwarded scheme accepted")
		}
		if cookie.Name == localSessionCookie {
			session = cookie.Value
			if !cookie.HttpOnly {
				t.Fatal("session not HttpOnly")
			}
		}
		if cookie.Name == localCSRFCookie {
			csrf = cookie.Value
		}
	}
	if session == "" || csrf == initial.Token || !signer.validToken(csrf, session) || signer.validToken(initial.Token, session) {
		t.Fatal("login did not rotate session-bound CSRF")
	}
	if tx.session.IP != "127.0.0.1" || tx.session.UserAgent != "integration-test" {
		t.Fatalf("metadata=%+v", tx.session)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing response security headers")
	}
	for i := 0; i < 4; i++ {
		if allowed, _ := limiter.Allow("127.0.0.1", "ADMIN@example.com"); !allowed {
			t.Fatal("early throttle")
		}
	}
	rec = request(`{"email":"admin@example.com","password":"wrong"}`, csrf, session)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || tx.loginLookups != 1 {
		t.Fatalf("throttle status=%d lookups=%d", rec.Code, tx.loginLookups)
	}
	for _, tc := range []struct {
		query                string
		status, total, count int
	}{{"?query=admin&limit=1&offset=0", 200, 1, 1}, {"?query=missing&limit=1", 200, 0, 0}, {"?query=admin&offset=1&limit=1", 200, 1, 0}, {"?limit=101", 400, 0, 0}, {"?offset=invalid", 400, 0, 0}} {
		req := httptest.NewRequest("GET", "http://example.com/v0/management/users"+tc.query, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		req.AddCookie(&http.Cookie{Name: localSessionCookie, Value: session})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("search %s status=%d body=%s", tc.query, rec.Code, rec.Body.String())
		}
		if tc.status == 200 {
			var page struct {
				Users []gin.H `json:"users"`
				Total int     `json:"total"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if page.Total != tc.total || len(page.Users) != tc.count {
				t.Fatalf("search %s page=%+v", tc.query, page)
			}
		}
	}
	h.configureLocalAccounts(nil)
	if h.localCSRF != signer || h.localLoginLimiter != limiter {
		t.Fatal("security helpers rotated on configuration change")
	}
}

func TestLocalAccessIgnoresProxyHeaders(t *testing.T) {
	h := &Handler{cfg: &config.Config{}}
	req := httptest.NewRequest("GET", "http://example.com/auth/me", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req.Header.Set("X-Forwarded-For", "127.0.0.1")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	if h.localAccess(c) || rec.Code != 403 {
		t.Fatal("forwarded loopback bypassed remote gate")
	}
}

func TestLocalExplicitProxyPolicy(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		trusted                []string
		peer, forwarded, proto string
		status                 int
		secure                 bool
	}{{"trusted", []string{"10.0.0.0/8"}, "10.1.1.1:1234", "127.0.0.1", "https", 200, true}, {"untrusted", []string{"10.0.0.0/8"}, "192.0.2.1:1234", "127.0.0.1", "https", 403, false}, {"ambiguous scheme", []string{"10.0.0.0/8"}, "10.1.1.1:1234", "127.0.0.1", "https,http", 403, false}, {"invalid policy", []string{"bad"}, "127.0.0.1:1234", "", "", 503, false}} {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{cfg: &config.Config{RemoteManagement: config.RemoteManagement{LocalAuth: config.ManagementLocalAuth{Enabled: true, TrustedProxies: tc.trusted}}}}
			if err := h.initializeLocalSecurity(); err != nil {
				t.Fatal(err)
			}
			csrf, err := h.localCSRF.Issue("")
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "http://example.com/auth/login", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Forwarded-For", tc.forwarded)
			req.Header.Set("X-Forwarded-Proto", tc.proto)
			req.Header.Set("Origin", "https://example.com")
			req.Header.Set("X-CSRF-Token", csrf)
			req.AddCookie(&http.Cookie{Name: localCSRFCookie, Value: csrf})
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = req
			allowed := h.localAccess(c)
			if allowed {
				localCookie(c, localSessionCookie, "session", time.Now().Add(time.Hour), true)
				if rec.Result().Cookies()[0].Secure != tc.secure {
					t.Fatal("secure cookie mismatch")
				}
				h.cfg.RemoteManagement.LocalAuth.TrustedProxies[0] = "192.0.2.0/24"
				if !secureRequest(c, localTrustedPolicy(c)) || localRequestIP(c, localTrustedPolicy(c)) != "127.0.0.1" {
					t.Fatal("request policy changed with config")
				}
			}
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if tc.name == "invalid policy" {
				h.configureLocalAccounts(h.cfg)
				if h.LocalAuthInitializationError() == nil {
					t.Fatal("invalid startup policy accepted")
				}
			}
		})
	}
}

func TestLocalAtomicPatchAndRevokeOthers(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	digest := sha256.Sum256([]byte(token))
	hash, err := systemaccounts.HashPassword("Valid-password-123!")
	if err != nil {
		t.Fatal(err)
	}
	tx := &localTestTransaction{account: systemaccounts.Credentials{Account: systemaccounts.Account{ID: "account", Email: "admin@example.com", DisplayName: "Original", Role: systemaccounts.RoleAdmin}, PasswordHash: hash}, session: systemaccounts.Session{Hash: digest[:], AccountID: "account", ExpiresAt: time.Now().Add(time.Hour), IdleExpiresAt: time.Now().Add(time.Hour)}, otherSessions: []systemaccounts.Session{{Hash: []byte("other"), AccountID: "account"}}}
	svc, err := systemaccounts.NewService(localTestRepo{tx}, systemaccounts.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{cfg: &config.Config{RemoteManagement: config.RemoteManagement{LocalAuth: config.ManagementLocalAuth{Enabled: true}}}, localAccounts: svc}
	if err := h.initializeLocalSecurity(); err != nil {
		t.Fatal(err)
	}
	csrf, err := h.localCSRF.Issue(token)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	h.RegisterLocalAccountRoutes(engine)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://example.com"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: localCSRFCookie, Value: csrf})
		req.AddCookie(&http.Cookie{Name: localSessionCookie, Value: token})
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	rec := request("PATCH", "/v0/management/users/account", `{"name":"Changed","email":"changed@example.com","role":"user","password":"Different-password-456!"}`)
	if rec.Code != 409 || tx.account.Account.DisplayName != "Original" || tx.account.Account.Email != "admin@example.com" || tx.account.PasswordHash != hash || tx.deletedSessions != 0 {
		t.Fatalf("partial final-admin mutation: status=%d account=%+v deleted=%d", rec.Code, tx.account.Account, tx.deletedSessions)
	}
	rec = request("PATCH", "/v0/management/users/account", `{"name":"Profile only"}`)
	if rec.Code != 200 || tx.account.Account.DisplayName != "Profile only" || tx.account.Account.Role != systemaccounts.RoleAdmin || tx.deletedSessions != 0 {
		t.Fatalf("profile patch=%d %s", rec.Code, rec.Body.String())
	}
	rec = request("PATCH", "/v0/management/users/account", `{}`)
	if rec.Code != 400 {
		t.Fatalf("empty patch=%d", rec.Code)
	}
	rec = request("POST", "/auth/sessions/revoke-others", "")
	if rec.Code != 204 || tx.deletedSessions != 1 || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("revoke others=%d deleted=%d", rec.Code, tx.deletedSessions)
	}
}

func TestLocalCookiesAndGenericErrors(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "https://example.com", nil)
	c.Request.TLS = &tls.ConnectionState{HandshakeComplete: true}
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	localCookie(c, localSessionCookie, "secret", time.Now().Add(time.Hour), true)
	cookie := rec.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unsafe cookie: %+v", cookie)
	}
	localError(c, errors.New("postgres://user:password@private-db"))
	if strings.Contains(rec.Body.String(), "password@") {
		t.Fatal("database error leaked")
	}
}
