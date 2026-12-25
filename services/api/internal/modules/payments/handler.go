package payments

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

type createPaymentMethodRequest struct {
	Provider      string         `json:"provider"`
	MethodType    string         `json:"method_type"`
	DisplayName   string         `json:"display_name"`
	Enabled       bool           `json:"enabled"`
	Configuration map[string]any `json:"configuration"`
	SortOrder     int            `json:"sort_order"`
}

type updatePaymentMethodRequest struct {
	DisplayName   *string        `json:"display_name"`
	Enabled       *bool          `json:"enabled"`
	Configuration map[string]any `json:"configuration"`
	SortOrder     *int           `json:"sort_order"`
}

type confirmCODRequest struct {
	Note string `json:"note"`
}

type refundPaymentRequest struct {
	Amount string `json:"amount"`
	Reason string `json:"reason"`
}

// HandlerConfig holds HTTP session cookie and trusted proxy configuration for payment routes.
type HandlerConfig struct {
	SessionCookieName string
	TrustedProxies    []string
}

// Handler exposes public enabled payment-method discovery and authenticated store payment routes.
type Handler struct {
	svc            *Service
	authn          middleware.SessionAuthenticator
	authz          middleware.StoreAuthorizer
	csrf           *middleware.CSRFManager
	cookieName     string
	trustedProxies []*net.IPNet
}

// NewHandler constructs a payments HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("payments: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("payments: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("payments: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("payments: csrf manager must not be nil")
	}
	cookieName := strings.TrimSpace(cfg.SessionCookieName)
	if cookieName == "" {
		cookieName = "arbah_session"
	}
	proxyNets, err := stores.ParseTrustedProxyNets(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	return &Handler{
		svc:            svc,
		authn:          authn,
		authz:          authz,
		csrf:           csrf,
		cookieName:     cookieName,
		trustedProxies: proxyNets,
	}, nil
}

// RegisterRoutes attaches public enabled payment methods and authenticated store payment endpoints under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	v1.GET("/public/payment-methods", h.handleListPublicPaymentMethods)

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	operateStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreOperations))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	methods := v1.Group("/payment-methods", authRequired)
	{
		methods.GET("", readStore, h.handleListPaymentMethods)
		methods.POST("", csrfRequired, manageStore, h.handleCreatePaymentMethod)
		methods.PATCH("/:id", csrfRequired, manageStore, h.handleUpdatePaymentMethod)
	}

	pays := v1.Group("/payments", authRequired)
	{
		pays.GET("", readStore, h.handleListPayments)
		pays.GET("/:id", readStore, h.handleGetPayment)
		pays.POST("/:id/confirm-cod", csrfRequired, operateStore, h.handleConfirmCOD)
		pays.POST("/:id/refund", csrfRequired, manageStore, h.handleRefundPayment)
	}
}

func (h *Handler) handleListPublicPaymentMethods(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	items, err := h.svc.ListPublicPaymentMethods(c.Request.Context(), host)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment_methods": items,
		"request_id":      middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListPaymentMethods(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	items, err := h.svc.ListPaymentMethods(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment_methods": items,
		"request_id":      middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreatePaymentMethod(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req createPaymentMethodRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	pm, err := h.svc.CreatePaymentMethod(c.Request.Context(), sc, CreatePaymentMethodInput{
		Provider:      req.Provider,
		MethodType:    req.MethodType,
		DisplayName:   req.DisplayName,
		Enabled:       req.Enabled,
		Configuration: req.Configuration,
		SortOrder:     req.SortOrder,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"payment_method": pm,
		"request_id":     middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdatePaymentMethod(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updatePaymentMethodRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	pm, err := h.svc.UpdatePaymentMethod(c.Request.Context(), sc, c.Param("id"), UpdatePaymentMethodInput{
		DisplayName:   req.DisplayName,
		Enabled:       req.Enabled,
		Configuration: req.Configuration,
		SortOrder:     req.SortOrder,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment_method": pm,
		"request_id":     middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListPayments(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	filter, ok := parsePaymentFilterQuery(c)
	if !ok {
		return
	}

	items, meta, err := h.svc.ListPayments(c.Request.Context(), sc, filter)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payments":   items,
		"pagination": meta,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetPayment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	p, err := h.svc.GetPayment(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment":    p,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleConfirmCOD(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req confirmCODRequest
	if c.Request.ContentLength > 0 {
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}

	p, err := h.svc.ConfirmCODCollection(c.Request.Context(), sc, c.Param("id"), ConfirmCODInput{
		Note: req.Note,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment":    p,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRefundPayment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req refundPaymentRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	p, err := h.svc.RefundPayment(c.Request.Context(), sc, c.Param("id"), RefundPaymentInput{
		Amount: req.Amount,
		Reason: req.Reason,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payment":    p,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func parsePaymentFilterQuery(c *gin.Context) (PaymentFilter, bool) {
	var page, limit int
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be a positive integer")
			return PaymentFilter{}, false
		}
		page = n
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return PaymentFilter{}, false
		}
		limit = n
	}

	return PaymentFilter{
		Page:     page,
		Limit:    limit,
		Status:   c.Query("status"),
		Provider: c.Query("provider"),
		OrderID:  c.Query("order_id"),
	}, true
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrForbidden):
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrMethodUnavailable):
		middleware.WriteError(c, http.StatusConflict, "payment_method_unavailable", err.Error())
	case errors.Is(err, ErrInvalidTransition):
		middleware.WriteError(c, http.StatusConflict, "invalid_payment_transition", err.Error())
	case errors.Is(err, ErrInvalidSignature):
		middleware.WriteError(c, http.StatusUnauthorized, "invalid_signature", "webhook signature verification failed")
	case errors.Is(err, ErrUnsupportedProvider):
		middleware.WriteError(c, http.StatusBadRequest, "unsupported_provider", err.Error())
	case errors.Is(err, ErrAmountMismatch):
		middleware.WriteError(c, http.StatusConflict, "amount_mismatch", err.Error())
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
