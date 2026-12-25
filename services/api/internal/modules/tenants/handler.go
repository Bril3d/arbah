package tenants

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/gin-gonic/gin"
)

type onboardRequest struct {
	TenantName   string `json:"tenant_name"`
	TenantSlug   string `json:"tenant_slug"`
	StoreName    string `json:"store_name"`
	StoreSlug    string `json:"store_slug"`
	CurrencyCode string `json:"currency_code"`
	TimeZone     string `json:"time_zone"`
}

// Handler exposes HTTP endpoints for tenant onboarding.
type Handler struct {
	svc            *Service
	authn          middleware.SessionAuthenticator
	csrf           *middleware.CSRFManager
	onboardLimiter *middleware.RateLimiter
	cookieName     string
}

// NewHandler constructs a tenants HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	csrf *middleware.CSRFManager,
	sessionCookieName string,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("tenants: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("tenants: authenticator must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("tenants: csrf manager must not be nil")
	}
	cookieName := strings.TrimSpace(sessionCookieName)
	if cookieName == "" {
		cookieName = "arbah_session"
	}

	return &Handler{
		svc:            svc,
		authn:          authn,
		csrf:           csrf,
		onboardLimiter: middleware.NewRateLimiter(10, 5),
		cookieName:     cookieName,
	}, nil
}

// RegisterRoutes attaches tenant onboarding routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	v1.POST(
		"/tenants",
		middleware.RequireAuth(h.authn, h.cookieName),
		h.csrf.RequireValidCSRF(),
		h.onboardLimiter.Middleware(),
		h.handleOnboard,
	)
}

func (h *Handler) handleOnboard(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok || principal.UserID == "" {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	var req onboardRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.Onboard(c.Request.Context(), principal.UserID, OnboardInput{
		TenantName:   req.TenantName,
		TenantSlug:   req.TenantSlug,
		StoreName:    req.StoreName,
		StoreSlug:    req.StoreSlug,
		CurrencyCode: req.CurrencyCode,
		TimeZone:     req.TimeZone,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			writeError(c, http.StatusBadRequest, "invalid_input", err.Error())
		case errors.Is(err, ErrConflict):
			writeError(c, http.StatusConflict, "conflict", err.Error())
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
		}
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"tenant":     res.Tenant,
		"store":      res.Store,
		"membership": res.Membership,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func writeError(c *gin.Context, status int, code, message string) {
	middleware.WriteError(c, status, code, message)
}
