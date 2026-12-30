package onboarding

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

const onboardingMaxBodyBytes int64 = 64 * 1024

// HandlerConfig configures cookie behavior for merchant onboarding HTTP endpoints.
type HandlerConfig struct {
	SessionCookieName   string
	SessionCookieSecure bool
	SessionTTL          time.Duration
}

// Handler exposes public plan catalog and atomic merchant/store onboarding endpoints.
type Handler struct {
	svc          *Service
	authn        middleware.SessionAuthenticator
	cookieName   string
	cookieSecure bool
	sessionTTL   time.Duration
	csrf         *middleware.CSRFManager
	rateLimiter  *middleware.RateLimiter
}

// NewHandler constructs an onboarding HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	cfg HandlerConfig,
	csrf *middleware.CSRFManager,
	rateLimiter *middleware.RateLimiter,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("onboarding: service must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("onboarding: CSRF manager must not be nil")
	}
	if cfg.SessionCookieName == "" {
		cfg.SessionCookieName = "arbah_session"
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 24 * time.Hour
	}
	if rateLimiter == nil {
		rateLimiter = middleware.NewRateLimiter(10, 5)
	}
	return &Handler{
		svc:          svc,
		authn:        authn,
		cookieName:   cfg.SessionCookieName,
		cookieSecure: cfg.SessionCookieSecure,
		sessionTTL:   cfg.SessionTTL,
		csrf:         csrf,
		rateLimiter:  rateLimiter,
	}, nil
}

// RegisterRoutes mounts /api/v1/plans, /api/v1/onboarding/register, and authenticated /api/v1/onboarding/stores.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	v1.GET("/plans", h.handleListPlans)

	ob := v1.Group("/onboarding")
	ob.Use(middleware.MaxBodyBytes(onboardingMaxBodyBytes), h.rateLimiter.Middleware(), h.csrf.RequireValidCSRF())
	ob.POST("/register", h.handleRegisterMerchant)

	if h.authn != nil {
		obAuth := v1.Group("/onboarding")
		obAuth.Use(
			middleware.RequireAuth(h.authn, h.cookieName),
			middleware.MaxBodyBytes(onboardingMaxBodyBytes),
			h.rateLimiter.Middleware(),
			h.csrf.RequireValidCSRF(),
		)
		obAuth.POST("/stores", h.handleCreateAdditionalStore)
	}
}

func (h *Handler) handleListPlans(c *gin.Context) {
	plans, err := h.svc.ListPlans(c.Request.Context())
	if err != nil {
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{
		"plans":      plans,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

type registerMerchantRequest struct {
	FullName        string `json:"full_name"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	Phone           string `json:"phone"`
	StoreName       string `json:"store_name"`
	BusinessType    string `json:"business_type"`
	PlanID          string `json:"plan_id"`
	BillingInterval string `json:"billing_interval"`
	Locale          string `json:"locale,omitempty"`
}

func (h *Handler) handleRegisterMerchant(c *gin.Context) {
	var req registerMerchantRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	locale := strings.TrimSpace(req.Locale)
	if locale == "" {
		locale = c.GetHeader("Accept-Language")
	}

	res, err := h.svc.RegisterMerchant(c.Request.Context(), RegisterMerchantInput{
		FullName:        req.FullName,
		Email:           req.Email,
		Password:        req.Password,
		Phone:           req.Phone,
		StoreName:       req.StoreName,
		BusinessType:    req.BusinessType,
		PlanID:          req.PlanID,
		BillingInterval: req.BillingInterval,
		Locale:          locale,
	})
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrPasswordHasherBusy):
			c.Header("Retry-After", "2")
			middleware.WriteError(c, http.StatusServiceUnavailable, "service_busy", "authentication service temporarily busy; please retry")
		case errors.Is(err, ErrEmailExists):
			middleware.WriteError(c, http.StatusConflict, "email_exists", "an account with this email already exists")
		case errors.Is(err, ErrInvalidPlan):
			middleware.WriteError(c, http.StatusBadRequest, "invalid_plan", "selected plan is not available")
		case errors.Is(err, ErrInvalidInput):
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
		case errors.Is(err, ErrConflict):
			middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
		default:
			middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cookieName, res.RawToken, int(h.sessionTTL.Seconds()), "/", "", h.cookieSecure, true)

	csrfToken, err := h.csrf.IssueToken(c)
	if err != nil {
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{
		"user":          res.User,
		"tenant":        res.Tenant,
		"store":         res.Store,
		"subscription":  res.Subscription,
		"redirect_path": res.RedirectPath,
		"csrf_token":    csrfToken,
		"request_id":    middleware.RequestIDFromGin(c),
	})
}

type createAdditionalStoreRequest struct {
	StoreName       string `json:"store_name"`
	BusinessType    string `json:"business_type"`
	Phone           string `json:"phone"`
	PlanID          string `json:"plan_id"`
	BillingInterval string `json:"billing_interval"`
}

func (h *Handler) handleCreateAdditionalStore(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok || principal.UserID == "" {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	var req createAdditionalStoreRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.CreateAdditionalStore(c.Request.Context(), principal.UserID, CreateAdditionalStoreInput{
		StoreName:       req.StoreName,
		BusinessType:    req.BusinessType,
		Phone:           req.Phone,
		PlanID:          req.PlanID,
		BillingInterval: req.BillingInterval,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPlan):
			middleware.WriteError(c, http.StatusBadRequest, "invalid_plan", "selected plan is not available")
		case errors.Is(err, ErrInvalidInput):
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
		case errors.Is(err, ErrConflict):
			middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
		default:
			middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{
		"tenant":        res.Tenant,
		"store":         res.Store,
		"subscription":  res.Subscription,
		"redirect_path": res.RedirectPath,
		"request_id":    middleware.RequestIDFromGin(c),
	})
}
