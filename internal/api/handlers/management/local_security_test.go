package management

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func securityContext(method, body string) (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, "http://example.com/auth/login", strings.NewReader(body))
	c.Request.RemoteAddr = "192.0.2.10:1234"
	return c, recorder
}
func TestLocalSecuritySecureRequest(t *testing.T) {
	cases := []struct {
		name, peer, proto string
		tls               *tls.ConnectionState
		trusted           []string
		want              bool
	}{
		{name: "plain"},
		{name: "synthetic TLS", tls: &tls.ConnectionState{}},
		{name: "real TLS", tls: &tls.ConnectionState{HandshakeComplete: true}, want: true},
		{name: "spoofed proto", proto: "https"},
		{name: "loopback not implicitly trusted", peer: "127.0.0.1:1234", proto: "https"},
		{name: "explicit loopback", peer: "127.0.0.1:1234", proto: "https", trusted: []string{"127.0.0.0/8"}, want: true},
		{name: "IPv6 loopback", peer: "[::1]:1234", proto: "https", trusted: []string{"::1/128"}, want: true},
		{name: "mapped IPv4", peer: "[::ffff:127.0.0.1]:1234", proto: "https", trusted: []string{"127.0.0.0/8"}, want: true},
		{name: "invalid CIDR", proto: "https", trusted: []string{"invalid"}},
		{name: "ambiguous proto", proto: "https,http", trusted: []string{"192.0.2.0/24"}},
		{name: "malformed peer", peer: "bad", proto: "https", trusted: []string{"0.0.0.0/0"}},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			c, _ := securityContext(http.MethodGet, "")
			if item.peer != "" {
				c.Request.RemoteAddr = item.peer
			}
			c.Request.TLS = item.tls
			c.Request.Header.Set("X-Forwarded-Proto", item.proto)
			if got := secureRequest(c, item.trusted); got != item.want {
				t.Fatalf("secure=%v want=%v", got, item.want)
			}
		})
	}
	c, _ := securityContext(http.MethodGet, "")
	c.Request.Header.Add("X-Forwarded-Proto", "https")
	c.Request.Header.Add("X-Forwarded-Proto", "https")
	if secureRequest(c, []string{"192.0.2.0/24"}) {
		t.Fatal("duplicate proto accepted")
	}
}
func TestLocalSecurityClientIP(t *testing.T) {
	for _, item := range []struct {
		peer, xff string
		trusted   []string
		want      string
	}{
		{"192.0.2.10:1", "127.0.0.1", nil, "192.0.2.10"},
		{"127.0.0.1:1", "198.51.100.5", []string{"127.0.0.0/8"}, "198.51.100.5"},
		{"127.0.0.1:1", "127.0.0.1, 198.51.100.5", []string{"127.0.0.0/8"}, "198.51.100.5"},
		{"127.0.0.1:1", "198.51.100.5, 192.0.2.10", []string{"127.0.0.0/8", "192.0.2.0/24"}, "198.51.100.5"},
		{"127.0.0.1:1", "bad, 198.51.100.5", []string{"127.0.0.0/8"}, "127.0.0.1"},
		{"127.0.0.1:1", strings.Repeat("1.1.1.1,", 33) + "1.1.1.1", []string{"127.0.0.0/8"}, "127.0.0.1"},
		{"bad", "127.0.0.1", []string{"127.0.0.0/8"}, "unknown"},
	} {
		c, _ := securityContext(http.MethodGet, "")
		c.Request.RemoteAddr = item.peer
		c.Request.Header.Set("X-Forwarded-For", item.xff)
		if got := localRequestIP(c, item.trusted); got != item.want {
			t.Fatalf("got %s want %s", got, item.want)
		}
	}
}
func TestLocalSecurityBoundCSRF(t *testing.T) {
	protection, err := newLocalCSRFProtection()
	if err != nil {
		t.Fatal(err)
	}
	prelogin, err := protection.Issue("")
	if err != nil {
		t.Fatal(err)
	}
	token, err := protection.Issue("session-one")
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := protection.Issue("session-two")
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 86 || token == rotated || protection.validToken(prelogin, "session-one") || protection.validToken(token, "session-two") || !protection.validToken(rotated, "session-two") {
		t.Fatal("CSRF session binding failed")
	}
	makeContext := func(token string) *gin.Context {
		c, _ := securityContext(http.MethodPost, "")
		c.Request.AddCookie(&http.Cookie{Name: localSecurityCSRFCookie, Value: token})
		c.Request.Header.Set("X-CSRF-Token", token)
		c.Request.Header.Set("Origin", "http://example.com")
		c.Request.TLS = &tls.ConnectionState{}
		return c
	}
	c := makeContext(token)
	if !protection.Valid(c, "session-one", nil) {
		t.Fatal("valid HTTP request rejected")
	}
	for _, origin := range []string{"https://example.com", "http://evil.example", "null", "http://example.com?", "http://example.com/", "http://user@example.com"} {
		c := makeContext(token)
		c.Request.Header.Set("Origin", origin)
		if protection.Valid(c, "session-one", nil) {
			t.Fatalf("accepted origin %s", origin)
		}
	}
	c = makeContext(token)
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	if !protection.Valid(c, "session-one", nil) {
		t.Fatal("untrusted forwarding changed origin")
	}
	c = makeContext(token)
	c.Request.Header.Set("X-CSRF-Token", rotated)
	if protection.Valid(c, "session-one", nil) {
		t.Fatal("mismatch accepted")
	}
	c = makeContext(token)
	c.Request.AddCookie(&http.Cookie{Name: localSecurityCSRFCookie, Value: token})
	if protection.Valid(c, "session-one", nil) {
		t.Fatal("duplicate cookie accepted")
	}
	c = makeContext(token)
	c.Request.Header.Add("X-CSRF-Token", token)
	if protection.Valid(c, "session-one", nil) {
		t.Fatal("duplicate header accepted")
	}
	c = makeContext(token)
	c.Request.Header.Add("Origin", "http://example.com")
	if protection.Valid(c, "session-one", nil) {
		t.Fatal("duplicate origin accepted")
	}
	changed := token[:10] + "!" + token[11:]
	if protection.validToken(changed, "session-one") {
		t.Fatal("tamper accepted")
	}
	other, err := newLocalCSRFProtection()
	if err != nil {
		t.Fatal(err)
	}
	if other.validToken(token, "session-one") {
		t.Fatal("different key accepted")
	}
}
func TestLocalSecurityBodyAndHeaders(t *testing.T) {
	for _, item := range []struct {
		body    string
		chunked bool
		want    int
	}{
		{`{"name":"ok"}`, false, 200},
		{`{"name":"ok"} `, true, 200},
		{`{"name":"ok"} {}`, false, 400},
		{`{"name":`, false, 400},
		{"", false, 400},
		{`{"name":"` + strings.Repeat("a", int(localAuthMaxBodyBytes)) + `"}`, false, 413},
		{`{"name":"` + strings.Repeat("a", int(localAuthMaxBodyBytes)) + `"}`, true, 413},
		{`{"name":"ok"}` + strings.Repeat(" ", int(localAuthMaxBodyBytes)), true, 413},
	} {
		c, recorder := securityContext(http.MethodPost, item.body)
		if item.chunked {
			c.Request.ContentLength = -1
		}
		var body struct {
			Name string `json:"name"`
		}
		got := localBindJSON(c, &body)
		if got != (item.want == 200) || recorder.Code != item.want {
			t.Fatalf("result=%v status=%d want=%d", got, recorder.Code, item.want)
		}
		if recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Pragma") != "no-cache" || recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing security headers")
		}
	}
}
func TestLocalSecurityLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLocalLoginLimiter()
	limiter.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		if ok, _ := limiter.Allow(fmt.Sprintf("ip-%d", i), " User@Example.COM "); !ok {
			t.Fatal("unexpected identity block")
		}
	}
	if ok, retry := limiter.Allow("another-ip", "user@example.com"); ok || retry != 15*time.Minute {
		t.Fatalf("identity budget: %v %v", ok, retry)
	}
	now = now.Add(15 * time.Minute)
	if ok, _ := limiter.Allow("another-ip", "USER@example.com"); !ok {
		t.Fatal("expired bucket did not reset")
	}
	limiter = newLocalLoginLimiter()
	limiter.now = func() time.Time { return now }
	for i := 0; i < 20; i++ {
		if ok, _ := limiter.Allow("same-ip", fmt.Sprintf("user-%d", i)); !ok {
			t.Fatal("unexpected IP block")
		}
	}
	if ok, _ := limiter.Allow("same-ip", "new-user"); ok {
		t.Fatal("IP budget bypassed")
	}
	limiter = newLocalLoginLimiter()
	limiter.now = func() time.Time { return now }
	limiter.capacity = 4
	for i := 0; i < 2; i++ {
		if ok, _ := limiter.Allow(fmt.Sprintf("ip-%d", i), fmt.Sprintf("user-%d", i)); !ok {
			t.Fatal("unexpected capacity rejection")
		}
	}
	if ok, _ := limiter.Allow("new-ip", "new-user"); ok || len(limiter.buckets) != 4 {
		t.Fatal("capacity not bounded")
	}
	now = now.Add(15 * time.Minute)
	if ok, _ := limiter.Allow("new-ip", "new-user"); !ok || len(limiter.buckets) != 2 {
		t.Fatal("expired capacity not reclaimed")
	}
	if ok, _ := limiter.Allow("ip", strings.Repeat("x", 255)); ok {
		t.Fatal("oversized identity accepted")
	}
}
func TestLocalSecurityConcurrentLimiter(t *testing.T) {
	limiter := newLocalLoginLimiter()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter.now = func() time.Time { return now }
	var wg sync.WaitGroup
	results := make(chan bool, 50)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			allowed, _ := limiter.Allow(fmt.Sprintf("ip-%d", i), "same@example.com")
			results <- allowed
		}(i)
	}
	wg.Wait()
	close(results)
	count := 0
	for ok := range results {
		if ok {
			count++
		}
	}
	if count != 5 {
		t.Fatalf("concurrent identity reservations=%d", count)
	}
}
