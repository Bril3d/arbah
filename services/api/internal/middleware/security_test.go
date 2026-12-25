package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestCSRFProtection(t *testing.T) {
	csrf := middleware.NewCSRFManager(
		"arbah_csrf",
		"12345678901234567890123456789012",
		false,
		24*time.Hour,
		[]string{"http://localhost:5173"},
	)

	r := gin.New()
	r.Use(middleware.RequestID())
	r.GET("/csrf", func(c *gin.Context) {
		tok, err := csrf.IssueToken(c)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"csrf_token": tok})
	})
	r.POST("/protected", csrf.RequireValidCSRF(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// 1. Issue token.
	issueRec := httptest.NewRecorder()
	r.ServeHTTP(issueRec, httptest.NewRequest(http.MethodGet, "/csrf", nil))
	if issueRec.Code != http.StatusOK {
		t.Fatalf("GET /csrf status = %d, want 200", issueRec.Code)
	}
	var csrfCookie *http.Cookie
	for _, c := range issueRec.Result().Cookies() {
		if c.Name == "arbah_csrf" {
			csrfCookie = c
			break
		}
	}
	if csrfCookie == nil || csrfCookie.Value == "" {
		t.Fatal("expected non-empty arbah_csrf cookie")
	}

	// 2. Missing header -> 403.
	reqNoHeader := httptest.NewRequest(http.MethodPost, "/protected", nil)
	reqNoHeader.AddCookie(csrfCookie)
	recNoHeader := httptest.NewRecorder()
	r.ServeHTTP(recNoHeader, reqNoHeader)
	if recNoHeader.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF header status = %d, want 403", recNoHeader.Code)
	}

	// 3. Mismatched or forged token -> 403.
	reqForged := httptest.NewRequest(http.MethodPost, "/protected", nil)
	reqForged.AddCookie(&http.Cookie{Name: "arbah_csrf", Value: "forged.token"})
	reqForged.Header.Set(middleware.CSRFHeader, "forged.token")
	recForged := httptest.NewRecorder()
	r.ServeHTTP(recForged, reqForged)
	if recForged.Code != http.StatusForbidden {
		t.Fatalf("forged CSRF token status = %d, want 403", recForged.Code)
	}

	// 4. Disallowed Origin -> 403.
	reqBadOrigin := httptest.NewRequest(http.MethodPost, "/protected", nil)
	reqBadOrigin.AddCookie(csrfCookie)
	reqBadOrigin.Header.Set(middleware.CSRFHeader, csrfCookie.Value)
	reqBadOrigin.Header.Set("Origin", "https://evil.example.com")
	recBadOrigin := httptest.NewRecorder()
	r.ServeHTTP(recBadOrigin, reqBadOrigin)
	if recBadOrigin.Code != http.StatusForbidden {
		t.Fatalf("disallowed Origin status = %d, want 403", recBadOrigin.Code)
	}

	// 5. Matching signed cookie + header + allowed Origin -> 200.
	reqValid := httptest.NewRequest(http.MethodPost, "/protected", nil)
	reqValid.AddCookie(csrfCookie)
	reqValid.Header.Set(middleware.CSRFHeader, csrfCookie.Value)
	reqValid.Header.Set("Origin", "http://localhost:5173")
	recValid := httptest.NewRecorder()
	r.ServeHTTP(recValid, reqValid)
	if recValid.Code != http.StatusOK {
		t.Fatalf("valid CSRF request status = %d, want 200", recValid.Code)
	}
}

func TestCORSAllowlist(t *testing.T) {
	r := gin.New()
	r.Use(middleware.CORS([]string{"http://localhost:5173"}))
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	// Allowed origin gets explicit Allow-Origin + Allow-Credentials: true.
	reqAllowed := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqAllowed.Header.Set("Origin", "http://localhost:5173")
	recAllowed := httptest.NewRecorder()
	r.ServeHTTP(recAllowed, reqAllowed)
	if got := recAllowed.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("allowed Allow-Origin = %q, want http://localhost:5173", got)
	}
	if got := recAllowed.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}

	// Unauthorized origin gets no Allow-Origin header.
	reqDenied := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqDenied.Header.Set("Origin", "https://attacker.example.com")
	recDenied := httptest.NewRecorder()
	r.ServeHTTP(recDenied, reqDenied)
	if got := recDenied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("unauthorized origin unexpectedly received Allow-Origin = %q", got)
	}
}

func TestAuthRateLimiterAndBodySizeLimit(t *testing.T) {
	limiter := middleware.NewRateLimiter(1, 2)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.MaxBodyBytes(32))
	r.POST("/login", limiter.Middleware(), func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			var maxErr *http.MaxBytesError
			if ok := middleware.IsMaxBytesError(err); ok {
				c.Status(http.StatusRequestEntityTooLarge)
				return
			}
			_ = maxErr
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusOK)
	})

	// Oversized body returns 413.
	reqBig := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(strings.Repeat("x", 64)))
	reqBig.RemoteAddr = "198.51.100.1:1234"
	recBig := httptest.NewRecorder()
	r.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", recBig.Code)
	}

	// Burst of 2 allowed, 3rd from same IP returns 429.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("ok"))
		req.RemoteAddr = "198.51.100.2:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, rec.Code)
		}
	}

	reqLimited := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("ok"))
	reqLimited.RemoteAddr = "198.51.100.2:1234"
	recLimited := httptest.NewRecorder()
	r.ServeHTTP(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd request status = %d, want 429", recLimited.Code)
	}
}
