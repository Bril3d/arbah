package identity

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/gin-gonic/gin"
)

const authMaxBodyBytes int64 = 64 * 1024

var (
	_ middleware.SessionAuthenticator = (*Service)(nil)
	_ middleware.StoreAuthorizer      = (*Service)(nil)
)

// AuthenticateToken adapts Service.Authenticate for middleware.SessionAuthenticator.
func (s *Service) AuthenticateToken(ctx context.Context, rawToken string) (middleware.AuthPrincipal, error) {
	p, err := s.Authenticate(ctx, rawToken)
	if err != nil {
		return middleware.AuthPrincipal{}, err
	}
	return middleware.AuthPrincipal{
		UserID:          p.User.ID,
		Email:           p.User.Email,
		Name:            p.User.Name,
		SessionID:       p.Session.ID,
		EmailVerified:   p.User.EmailVerified,
		EmailVerifiedAt: p.User.EmailVerifiedAt,
	}, nil
}

// AuthorizeStoreAccess adapts Service.AuthorizeStore for middleware.StoreAuthorizer.
func (s *Service) AuthorizeStoreAccess(ctx context.Context, userID, storeID, permission string) (middleware.StoreContext, error) {
	authz, err := s.AuthorizeStore(ctx, userID, storeID, Permission(permission))
	if err != nil {
		return middleware.StoreContext{}, err
	}
	return middleware.StoreContext{
		TenantID: authz.TenantID,
		StoreID:  authz.StoreID,
		UserID:   authz.UserID,
		Role:     string(authz.Role),
	}, nil
}

// HandlerConfig configures cookie and security settings for auth HTTP endpoints.
type HandlerConfig struct {
	SessionCookieName   string
	SessionCookieSecure bool
	SessionTTL          time.Duration
}

// Handler exposes HTTP endpoints for registration, login, logout, email verification,
// password reset, CSRF token issuance, and identity inspection.
type Handler struct {
	svc          *Service
	cookieName   string
	cookieSecure bool
	sessionTTL   time.Duration
	csrf         *middleware.CSRFManager
	rateLimiter  *middleware.RateLimiter
	emailLimiter *middleware.KeyedRateLimiter
}

// NewHandler constructs an auth HTTP Handler.
func NewHandler(
	svc *Service,
	cfg HandlerConfig,
	csrf *middleware.CSRFManager,
	rateLimiter *middleware.RateLimiter,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("identity: service must not be nil")
	}
	if cfg.SessionCookieName == "" {
		cfg.SessionCookieName = "arbah_session"
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 24 * time.Hour
	}
	if csrf == nil {
		return nil, errors.New("identity: CSRF manager must not be nil")
	}
	if rateLimiter == nil {
		rateLimiter = middleware.NewRateLimiter(10, 5)
	}

	return &Handler{
		svc:          svc,
		cookieName:   cfg.SessionCookieName,
		cookieSecure: cfg.SessionCookieSecure,
		sessionTTL:   cfg.SessionTTL,
		csrf:         csrf,
		rateLimiter:  rateLimiter,
		emailLimiter: middleware.NewKeyedRateLimiter(5, 3),
	}, nil
}

// RegisterRoutes mounts `/api/v1/auth` public and protected endpoints on group.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	auth := v1.Group("/auth")
	auth.GET("/csrf", h.handleCSRF)
	auth.GET("/session", h.handleSession)

	limited := auth.Group("")
	limited.Use(middleware.MaxBodyBytes(authMaxBodyBytes), h.rateLimiter.Middleware())
	limited.POST("/register", h.handleRegister)
	limited.POST("/login", h.handleLogin)
	limited.POST("/email/verify", h.handleVerifyEmail)
	limited.POST("/password/forgot", h.handleForgotPassword)
	limited.POST("/password/validate", h.handleValidatePasswordReset)
	limited.POST("/password/reset", h.handleResetPassword)

	protected := auth.Group("")
	protected.Use(middleware.RequireAuth(h.svc, h.cookieName))
	protected.GET("/me", h.handleMe)
	protected.GET("/stores", h.handleListStores)
	protected.POST("/logout", h.csrf.RequireValidCSRF(), h.handleLogout)
	protected.POST("/email/resend", middleware.MaxBodyBytes(authMaxBodyBytes), h.rateLimiter.Middleware(), h.csrf.RequireValidCSRF(), h.handleResendVerification)
}

type registerRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Locale   string `json:"locale,omitempty"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenRequest struct {
	Token string `json:"token"`
}

type forgotPasswordRequest struct {
	Email  string `json:"email"`
	Locale string `json:"locale,omitempty"`
}

type resendVerificationRequest struct {
	Locale string `json:"locale,omitempty"`
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
	Locale      string `json:"locale,omitempty"`
}

func (h *Handler) handleCSRF(c *gin.Context) {
	token, err := h.csrf.IssueToken(c)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"csrf_token": token,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRegister(c *gin.Context) {
	var req registerRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	user, err := h.svc.Register(c.Request.Context(), RegisterInput{
		Email:    req.Email,
		Name:     req.Name,
		Password: req.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrPasswordHasherBusy):
			c.Header("Retry-After", "2")
			writeError(c, http.StatusServiceUnavailable, "service_busy", "authentication service temporarily busy; please retry")
		case errors.Is(err, ErrEmailAlreadyExists):
			writeError(c, http.StatusConflict, "email_exists", "email address is already registered")
		case errors.Is(err, ErrInvalidInput):
			writeError(c, http.StatusBadRequest, "invalid_input", err.Error())
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	h.svc.SendInitialVerificationEmail(c.Request.Context(), user, pickLocale(req.Locale, c.GetHeader("Accept-Language")))

	c.JSON(http.StatusCreated, gin.H{
		"user":       user,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleLogin(c *gin.Context) {
	var req loginRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	prevToken, _ := c.Cookie(h.cookieName)

	res, err := h.svc.Login(c.Request.Context(), LoginInput{
		Email:            req.Email,
		Password:         req.Password,
		PreviousRawToken: prevToken,
	})
	if err != nil {
		if errors.Is(err, ErrPasswordHasherBusy) {
			c.Header("Retry-After", "2")
			writeError(c, http.StatusServiceUnavailable, "service_busy", "authentication service temporarily busy; please retry")
			return
		}
		if errors.Is(err, ErrInvalidCredentials) {
			writeError(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	h.setSessionCookie(c, res.RawToken, int(h.sessionTTL.Seconds()))
	csrfToken, err := h.csrf.IssueToken(c)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user":       res.User,
		"csrf_token": csrfToken,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleLogout(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	if err := h.svc.Logout(c.Request.Context(), principal.SessionID); err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	h.setSessionCookie(c, "", -1)
	h.csrf.ClearToken(c)

	c.JSON(http.StatusOK, gin.H{
		"status":     "logged_out",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

// handleSession returns 200 with authenticated status so browser clients can bootstrap
// auth state without triggering noisy 401 console errors on unauthenticated visits.
// GET /api/v1/auth/me remains strictly 401 when unauthenticated.
func (h *Handler) handleSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	rawToken, err := c.Cookie(h.cookieName)
	if err != nil || rawToken == "" {
		c.JSON(http.StatusOK, gin.H{
			"authenticated": false,
			"user":          nil,
			"request_id":    middleware.RequestIDFromGin(c),
		})
		return
	}

	principal, err := h.svc.Authenticate(c.Request.Context(), rawToken)
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			h.setSessionCookie(c, "", -1)
			c.JSON(http.StatusOK, gin.H{
				"authenticated": false,
				"user":          nil,
				"request_id":    middleware.RequestIDFromGin(c),
			})
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"authenticated": true,
		"user": gin.H{
			"id":                principal.User.ID,
			"email":             principal.User.Email,
			"name":              principal.User.Name,
			"email_verified":    principal.User.EmailVerified,
			"email_verified_at": principal.User.EmailVerifiedAt,
		},
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleMe(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":                principal.UserID,
			"email":             principal.Email,
			"name":              principal.Name,
			"email_verified":    principal.EmailVerified,
			"email_verified_at": principal.EmailVerifiedAt,
		},
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleVerifyEmail(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req tokenRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	user, err := h.svc.VerifyEmail(c.Request.Context(), req.Token)
	if err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			writeError(c, http.StatusBadRequest, "invalid_token", "verification link is invalid or expired")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"verified":   true,
		"user":       user,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleResendVerification(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	var req resendVerificationRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if !decodeStrictJSON(c, &req) {
			return
		}
	}

	err := h.svc.RequestEmailVerification(c.Request.Context(), principal.UserID, pickLocale(req.Locale, c.GetHeader("Accept-Language")))
	if err != nil {
		switch {
		case errors.Is(err, ErrEmailAlreadyVerified):
			writeError(c, http.StatusConflict, "already_verified", "email address is already verified")
		case errors.Is(err, ErrCooldownActive):
			c.Header("Retry-After", "60")
			writeError(c, http.StatusTooManyRequests, "cooldown_active", "please wait before requesting another verification email")
		case errors.Is(err, ErrResendLimitExceeded):
			c.Header("Retry-After", "3600")
			writeError(c, http.StatusTooManyRequests, "rate_limited", "too many verification requests, please try again later")
		case errors.Is(err, ErrUnauthenticated):
			writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "sent",
		"message":    "Verification email sent if your account is still unverified.",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleForgotPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req forgotPasswordRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	normalized, err := NormalizeEmail(req.Email)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_input", "enter a valid email address")
		return
	}

	// Enforce per-hashed-email rate limit without exposing account existence.
	if !h.emailLimiter.Allow(normalized) {
		c.JSON(http.StatusOK, gin.H{
			"status":     "accepted",
			"message":    "If an account exists for that email address, we have sent password reset instructions.",
			"request_id": middleware.RequestIDFromGin(c),
		})
		return
	}

	if err := h.svc.RequestPasswordReset(c.Request.Context(), normalized, pickLocale(req.Locale, c.GetHeader("Accept-Language"))); err != nil {
		if errors.Is(err, ErrInvalidInput) {
			writeError(c, http.StatusBadRequest, "invalid_input", "enter a valid email address")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "accepted",
		"message":    "If an account exists for that email address, we have sent password reset instructions.",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleValidatePasswordReset(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req tokenRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	if err := h.svc.ValidatePasswordResetToken(c.Request.Context(), req.Token); err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			writeError(c, http.StatusBadRequest, "invalid_token", "password reset link is invalid or expired")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"valid":      true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleResetPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req resetPasswordRequest
	if !decodeStrictJSON(c, &req) {
		return
	}

	err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.NewPassword, pickLocale(req.Locale, c.GetHeader("Accept-Language")))
	if err != nil {
		switch {
		case errors.Is(err, ErrPasswordHasherBusy):
			c.Header("Retry-After", "2")
			writeError(c, http.StatusServiceUnavailable, "service_busy", "authentication service temporarily busy; please retry")
		case errors.Is(err, ErrInvalidInput):
			writeError(c, http.StatusBadRequest, "invalid_input", err.Error())
		case errors.Is(err, ErrTokenInvalid):
			writeError(c, http.StatusBadRequest, "invalid_token", "password reset link is invalid or expired")
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	// Clear any cookies held by the browser so it re-authenticates cleanly with the new password.
	h.setSessionCookie(c, "", -1)
	h.csrf.ClearToken(c)

	c.JSON(http.StatusOK, gin.H{
		"status":     "password_reset",
		"message":    "Your password has been updated. Please sign in with your new password.",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func pickLocale(explicit, acceptLanguage string) string {
	for _, candidate := range []string{explicit, acceptLanguage} {
		v := strings.ToLower(strings.TrimSpace(candidate))
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "fr") {
			return "fr"
		}
		if strings.HasPrefix(v, "ar") {
			return "ar"
		}
		if strings.HasPrefix(v, "en") {
			return "en"
		}
	}
	return "en"
}

func (h *Handler) handleListStores(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	stores, err := h.svc.ListUserStores(c.Request.Context(), principal.UserID)
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stores":     stores,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) setSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cookieName, value, maxAge, "/", "", h.cookieSecure, true)
}

func decodeStrictJSON(c *gin.Context, dst any) bool {
	if c.Request.Body == nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body is required")
		return false
	}

	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if middleware.IsMaxBytesError(err) {
			writeError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds size limit")
			return false
		}
		writeError(c, http.StatusBadRequest, "invalid_json", "invalid JSON request body")
		return false
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeError(c, http.StatusBadRequest, "invalid_json", "request body must contain a single JSON object")
		return false
	}

	return true
}

func writeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
		"request_id": middleware.RequestIDFromGin(c),
	})
}
