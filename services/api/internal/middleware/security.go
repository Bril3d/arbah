package middleware

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// CSRFHeader is the HTTP header carrying the CSRF token on state-changing cookie requests.
const CSRFHeader = "X-CSRF-Token"

// SecurityHeaders sets baseline HTTP hardening headers on responses.
func SecurityHeaders() gin.HandlerFunc {
	return SecurityHeadersWithOptions(false)
}

// SecurityHeadersWithOptions sets baseline HTTP hardening headers and optional HSTS for TLS deployments.
func SecurityHeadersWithOptions(enableHSTS bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if enableHSTS {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/auth/") {
			h.Set("Cache-Control", "no-store")
		}
		c.Next()
	}
}

// MaxBodyBytes bounds incoming request body size to mitigate large-payload abuse.
func MaxBodyBytes(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && limit > 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// IsMaxBytesError reports whether err was caused by exceeding MaxBodyBytes.
func IsMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// CORS configures explicit credentialed cross-origin resource sharing without wildcard origins.
func CORS(allowedOrigins []string) gin.HandlerFunc {
	cleaned := make([]string, 0, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimSuffix(strings.TrimSpace(o), "/")
		if trimmed == "" || strings.Contains(trimmed, "*") {
			continue
		}
		cleaned = append(cleaned, trimmed)
	}

	if len(cleaned) == 0 {
		return func(c *gin.Context) { c.Next() }
	}

	return cors.New(cors.Config{
		AllowOrigins:     cleaned,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", CSRFHeader, StoreIDHeader, "Idempotency-Key", "X-Order-Access-Token"},
		ExposeHeaders:    []string{RequestIDHeader},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}

// CSRFManager issues and validates HMAC-signed double-submit CSRF tokens alongside Origin verification.
type CSRFManager struct {
	cookieName     string
	secret         []byte
	cookieSecure   bool
	cookieTTL      time.Duration
	allowedOrigins map[string]struct{}
}

// NewCSRFManager constructs a CSRFManager using explicit origin allowlists and HMAC secret.
func NewCSRFManager(
	cookieName, secret string,
	cookieSecure bool,
	cookieTTL time.Duration,
	allowedOrigins []string,
) *CSRFManager {
	if cookieName == "" {
		cookieName = "arbah_csrf"
	}
	if cookieTTL <= 0 {
		cookieTTL = 24 * time.Hour
	}

	origins := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimSuffix(strings.TrimSpace(o), "/")
		if trimmed != "" {
			origins[trimmed] = struct{}{}
		}
	}

	return &CSRFManager{
		cookieName:     cookieName,
		secret:         []byte(secret),
		cookieSecure:   cookieSecure,
		cookieTTL:      cookieTTL,
		allowedOrigins: origins,
	}
}

// IssueToken generates a fresh signed CSRF token, stores it in the CSRF cookie, and returns it.
func (m *CSRFManager) IssueToken(c *gin.Context) (string, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	encodedNonce := base64.RawURLEncoding.EncodeToString(nonce)
	sig := m.sign(encodedNonce)
	token := encodedNonce + "." + sig

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(m.cookieName, token, int(m.cookieTTL.Seconds()), "/", "", m.cookieSecure, false)
	return token, nil
}

// ClearToken removes the CSRF cookie on logout.
func (m *CSRFManager) ClearToken(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(m.cookieName, "", -1, "/", "", m.cookieSecure, false)
}

// RequireValidCSRF rejects unsafe HTTP requests unless Origin (if sent) is allowed and the
// double-submit CSRF cookie and X-CSRF-Token header match and carry a valid HMAC signature.
func (m *CSRFManager) RequireValidCSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		if origin := strings.TrimSuffix(strings.TrimSpace(c.GetHeader("Origin")), "/"); origin != "" {
			if _, ok := m.allowedOrigins[origin]; !ok {
				abortError(c, http.StatusForbidden, "csrf_failed", "origin not allowed")
				return
			}
		} else if strings.EqualFold(strings.TrimSpace(c.GetHeader("Sec-Fetch-Site")), "cross-site") {
			abortError(c, http.StatusForbidden, "csrf_failed", "cross-site request rejected")
			return
		}

		cookieToken, err := c.Cookie(m.cookieName)
		headerToken := strings.TrimSpace(c.GetHeader(CSRFHeader))
		if err != nil || cookieToken == "" || headerToken == "" {
			abortError(c, http.StatusForbidden, "csrf_failed", "invalid or missing CSRF token")
			return
		}

		if len(cookieToken) != len(headerToken) || subtle.ConstantTimeCompare([]byte(cookieToken), []byte(headerToken)) != 1 {
			abortError(c, http.StatusForbidden, "csrf_failed", "invalid or missing CSRF token")
			return
		}

		if !m.verify(headerToken) {
			abortError(c, http.StatusForbidden, "csrf_failed", "invalid or missing CSRF token")
			return
		}

		c.Next()
	}
}

func (m *CSRFManager) sign(encodedNonce string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(encodedNonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *CSRFManager) verify(token string) bool {
	dot := strings.IndexByte(token, '.')
	if dot <= 0 || dot == len(token)-1 {
		return false
	}
	encodedNonce := token[:dot]
	providedSig := token[dot+1:]

	expectedSig := m.sign(encodedNonce)
	if len(providedSig) != len(expectedSig) {
		return false
	}
	return hmac.Equal([]byte(providedSig), []byte(expectedSig))
}

type ipRateEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter applies per-client-IP token-bucket rate limiting with bounded entry cleanup.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*ipRateEntry
	limit   rate.Limit
	burst   int
	now     func() time.Time
}

// NewRateLimiter creates a per-IP rate limiter allowing perMinute requests/minute with burst capacity.
func NewRateLimiter(perMinute, burst int) *RateLimiter {
	if perMinute < 1 {
		perMinute = 10
	}
	if burst < 1 {
		burst = 5
	}
	return &RateLimiter{
		entries: make(map[string]*ipRateEntry),
		limit:   rate.Every(time.Minute / time.Duration(perMinute)),
		burst:   burst,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// Middleware enforces the per-IP rate limit and responds with HTTP 429 when exceeded.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if ip == "" {
			ip = "unknown"
		}

		if !rl.allow(ip) {
			c.Header("Retry-After", "60")
			abortError(c, http.StatusTooManyRequests, "rate_limited", "too many requests, please try again later")
			return
		}

		c.Next()
	}
}

func (rl *RateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	if len(rl.entries) > 1024 {
		cutoff := now.Add(-15 * time.Minute)
		for k, entry := range rl.entries {
			if entry.lastSeen.Before(cutoff) {
				delete(rl.entries, k)
			}
		}
	}

	entry, ok := rl.entries[ip]
	if !ok {
		entry = &ipRateEntry{
			limiter: rate.NewLimiter(rl.limit, rl.burst),
		}
		rl.entries[ip] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

// KeyedRateLimiter enforces token-bucket rate limits keyed by SHA-256 digest of the input
// so sensitive identifiers (such as email addresses) are never held in plaintext memory keys.
type KeyedRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*ipRateEntry
	limit   rate.Limit
	burst   int
	now     func() time.Time
}

// NewKeyedRateLimiter creates a KeyedRateLimiter allowing perMinute requests/minute with burst capacity.
func NewKeyedRateLimiter(perMinute, burst int) *KeyedRateLimiter {
	if perMinute < 1 {
		perMinute = 5
	}
	if burst < 1 {
		burst = 3
	}
	return &KeyedRateLimiter{
		entries: make(map[string]*ipRateEntry),
		limit:   rate.Every(time.Minute / time.Duration(perMinute)),
		burst:   burst,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// Allow reports whether a request associated with rawKey is permitted.
// rawKey is hashed with SHA-256 before lookup or storage.
func (rl *KeyedRateLimiter) Allow(rawKey string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(rawKey))))
	key := base64.RawURLEncoding.EncodeToString(sum[:])

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	if len(rl.entries) > 2048 {
		cutoff := now.Add(-15 * time.Minute)
		for k, entry := range rl.entries {
			if entry.lastSeen.Before(cutoff) {
				delete(rl.entries, k)
			}
		}
	}

	entry, ok := rl.entries[key]
	if !ok {
		entry = &ipRateEntry{
			limiter: rate.NewLimiter(rl.limit, rl.burst),
		}
		rl.entries[key] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}
