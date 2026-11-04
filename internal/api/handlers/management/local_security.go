package management

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"github.com/MoeForge/moego/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const localAuthMaxBodyBytes int64 = 16 * 1024
const localSecurityCSRFCookie = "cpa_local_csrf"

// Forwarded headers are ignored unless the immediate peer belongs to an explicit CIDR.
// A nil trustedCIDRs list trusts no proxies; loopback must also be explicitly listed.
func localTrustedPeer(ip netip.Addr, trustedCIDRs []string) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	for _, cidr := range trustedCIDRs {
		prefix, err := netip.ParsePrefix(cidr)
		if err == nil && prefix.Contains(ip) {
			return true
		}
	}
	return false
}
func localPeerIP(c *gin.Context) netip.Addr {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return netip.Addr{}
	}
	return ip.Unmap()
}

// secureRequest does not treat net/http's empty synthetic TLS state as HTTPS.
func secureRequest(c *gin.Context, trustedCIDRs []string) bool {
	if c.Request.TLS != nil && c.Request.TLS.HandshakeComplete {
		return true
	}
	if !localTrustedPeer(localPeerIP(c), trustedCIDRs) {
		return false
	}
	values := c.Request.Header.Values("X-Forwarded-Proto")
	return len(values) == 1 && strings.EqualFold(strings.TrimSpace(values[0]), "https")
}

// localRequestIP walks a trusted proxy chain from the peer toward the client.
// Invalid, excessive, or ambiguous forwarded headers fall back to the socket peer.
func localRequestIP(c *gin.Context, trustedCIDRs []string) string {
	peer := localPeerIP(c)
	if !peer.IsValid() {
		return "unknown"
	}
	fallback := peer.String()
	if !localTrustedPeer(peer, trustedCIDRs) {
		return fallback
	}
	values := c.Request.Header.Values("X-Forwarded-For")
	if len(values) != 1 || len(values[0]) > 2048 {
		return fallback
	}
	parts := strings.Split(values[0], ",")
	if len(parts) > 32 {
		return fallback
	}
	ips := make([]netip.Addr, len(parts))
	for i, part := range parts {
		ip, err := netip.ParseAddr(strings.TrimSpace(part))
		if err != nil || ip.Zone() != "" {
			return fallback
		}
		ips[i] = ip.Unmap()
	}
	current := peer
	for i := len(ips) - 1; i >= 0; i-- {
		if !localTrustedPeer(current, trustedCIDRs) {
			break
		}
		current = ips[i]
	}
	return current.String()
}
func localRequestOriginValid(c *gin.Context, trustedCIDRs []string) bool {
	values := c.Request.Header.Values("Origin")
	if len(values) != 1 || len(values[0]) > 2048 {
		return false
	}
	origin, err := url.Parse(values[0])
	scheme := "http"
	if secureRequest(c, trustedCIDRs) {
		scheme = "https"
	}
	return err == nil && origin.Scheme == scheme && strings.EqualFold(origin.Host, c.Request.Host) && origin.Host != "" && origin.User == nil && origin.RawQuery == "" && !origin.ForceQuery && origin.Fragment == "" && origin.Path == "" && origin.Opaque == ""
}

// localAuthResponseSecurity applies to success and error responses, including middleware rejections.
func localAuthResponseSecurity(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
}

// localBindJSON limits chunked and fixed-length requests before decoding and rejects trailing JSON.
// It writes the error response itself; callers must return immediately when it returns false.
func localBindJSON(c *gin.Context, target any) bool {
	localAuthResponseSecurity(c)
	if c.Request.ContentLength > localAuthMaxBodyBytes {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
		return false
	}
	if c.Request.Body == nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, localAuthMaxBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	err := decoder.Decode(target)
	if err == nil {
		var extra any
		err = decoder.Decode(&extra)
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
	} else {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
	}
	return false
}

// localCSRFProtection signs random tokens bound to the current opaque session token.
// Keep one instance for the handler lifetime; rotating it invalidates all existing CSRF tokens.
type localCSRFProtection struct{ key [32]byte }

func newLocalCSRFProtection() (*localCSRFProtection, error) {
	protection := &localCSRFProtection{}
	if _, err := rand.Read(protection.key[:]); err != nil {
		return nil, err
	}
	return protection, nil
}
func (p *localCSRFProtection) signature(session string, nonce []byte) []byte {
	mac := hmac.New(sha256.New, p.key[:])
	_, _ = mac.Write([]byte("local-auth-csrf-v1\x00"))
	digest := sha256.Sum256([]byte(session))
	_, _ = mac.Write(digest[:])
	_, _ = mac.Write(nonce)
	return mac.Sum(nil)
}

// Issue must be called with the new session after login, never the pre-login session.
func (p *localCSRFProtection) Issue(session string) (string, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	raw := append(nonce, p.signature(session, nonce)...)
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
func (p *localCSRFProtection) validToken(token, session string) bool {
	if len(token) != 86 || len(session) > 1024 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 64 || base64.RawURLEncoding.EncodeToString(raw) != token {
		return false
	}
	return hmac.Equal(raw[32:], p.signature(session, raw[:32]))
}

// Valid additionally requires matching cookie/header values and the exact request origin.
func (p *localCSRFProtection) Valid(c *gin.Context, session string, trustedCIDRs []string) bool {
	cookies := c.Request.Cookies()
	token := ""
	count := 0
	for _, cookie := range cookies {
		if cookie.Name == localSecurityCSRFCookie {
			token = cookie.Value
			count++
		}
	}
	headers := c.Request.Header.Values("X-CSRF-Token")
	return count == 1 && len(headers) == 1 && len(token) == 86 && len(headers[0]) == 86 && subtle.ConstantTimeCompare([]byte(token), []byte(headers[0])) == 1 && p.validToken(token, session) && localRequestOriginValid(c, trustedCIDRs)
}

type localLoginBucket struct {
	count   int
	expires time.Time
}

// localLoginLimiter bounds memory and reserves both IP and normalized identity budgets
// before password verification. Successful logins do not reset either budget.
type localLoginLimiter struct {
	mu            sync.Mutex
	buckets       map[[32]byte]localLoginBucket
	capacity      int
	ipLimit       int
	identityLimit int
	window        time.Duration
	now           func() time.Time
}

func newLocalLoginLimiter() *localLoginLimiter {
	return &localLoginLimiter{buckets: make(map[[32]byte]localLoginBucket), capacity: 4096, ipLimit: 20, identityLimit: 5, window: 15 * time.Minute, now: time.Now}
}

// Allow accepts username or email as identity; case and surrounding whitespace share a budget.
// It fails closed on capacity exhaustion rather than evicting active throttles.
func (l *localLoginLimiter) Allow(ip, identity string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, bucket := range l.buckets {
		if !now.Before(bucket.expires) {
			delete(l.buckets, key)
		}
	}
	if len(ip) > 128 || len(identity) > 254 {
		return false, l.window
	}
	identity = strings.ToLower(strings.TrimSpace(identity))
	if identity == "" {
		identity = "<empty>"
	}
	keys := [][32]byte{sha256.Sum256([]byte("ip\x00" + ip)), sha256.Sum256([]byte("identity\x00" + identity))}
	limits := []int{l.ipLimit, l.identityLimit}
	missing := 0
	retry := time.Duration(0)
	for i, key := range keys {
		bucket, ok := l.buckets[key]
		if !ok {
			missing++
			continue
		}
		if bucket.count >= limits[i] && bucket.expires.Sub(now) > retry {
			retry = bucket.expires.Sub(now)
		}
	}
	if retry > 0 {
		return false, retry
	}
	if len(l.buckets)+missing > l.capacity {
		return false, l.window
	}
	for _, key := range keys {
		bucket, ok := l.buckets[key]
		if !ok {
			bucket.expires = now.Add(l.window)
		}
		bucket.count++
		l.buckets[key] = bucket
	}
	return true, 0
}
