package orders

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

const orderAccessTokenHeader = "X-Order-Access-Token"

type createPublicOrderRequest struct {
	CustomerName          string        `json:"customer_name"`
	CustomerEmail         string        `json:"customer_email"`
	CustomerPhone         string        `json:"customer_phone"`
	CustomerNote          string        `json:"customer_note"`
	PaymentMethod         string        `json:"payment_method"`
	ShippingMethodID      *string       `json:"shipping_method_id"`
	DiscountCode          *string       `json:"discount_code"`
	ShippingAddress       AddressInput  `json:"shipping_address"`
	BillingSameAsShipping bool          `json:"billing_same_as_shipping"`
	BillingAddress        *AddressInput `json:"billing_address"`
}

type lookupPublicOrderRequest struct {
	OrderNumber string `json:"order_number"`
	AccessToken string `json:"access_token"`
}

type updateOrderStatusRequest struct {
	OrderStatus       *string `json:"order_status"`
	FulfillmentStatus *string `json:"fulfillment_status"`
	TrackingNumber    *string `json:"tracking_number"`
	ClearTracking     bool    `json:"clear_tracking"`
	ShippingCarrier   *string `json:"shipping_carrier"`
	ClearCarrier      bool    `json:"clear_carrier"`
	FulfillmentNote   *string `json:"fulfillment_note"`
	Reason            string  `json:"reason"`
}

type cancelOrderRequest struct {
	Reason string `json:"reason"`
}

// HandlerConfig holds cookie, proxy, session, and rate-limit configuration for order endpoints.
type HandlerConfig struct {
	SessionCookieName        string
	CartCookieName           string
	CartCookieSecure         bool
	TrustedProxies           []string
	CreateRateLimitPerMinute int
	CreateRateLimitBurst     int
}

// Handler exposes public checkout/guest-lookup routes and authenticated store order routes.
type Handler struct {
	svc              *Service
	authn            middleware.SessionAuthenticator
	authz            middleware.StoreAuthorizer
	csrf             *middleware.CSRFManager
	lookupLimiter    *middleware.RateLimiter
	createLimiter    *middleware.RateLimiter
	sessionCookie    string
	cartCookieName   string
	cartCookieSecure bool
	trustedProxies   []*net.IPNet
}

// NewHandler constructs an orders HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	lookupLimiter *middleware.RateLimiter,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("orders: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("orders: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("orders: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("orders: csrf manager must not be nil")
	}
	if lookupLimiter == nil {
		lookupLimiter = middleware.NewRateLimiter(20, 10)
	}
	sessionCookie := strings.TrimSpace(cfg.SessionCookieName)
	if sessionCookie == "" {
		sessionCookie = "arbah_session"
	}
	cartCookie := strings.TrimSpace(cfg.CartCookieName)
	if cartCookie == "" {
		cartCookie = "arbah_cart"
	}
	proxyNets, err := stores.ParseTrustedProxyNets(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	createRPM, createBurst := cfg.CreateRateLimitPerMinute, cfg.CreateRateLimitBurst
	if createRPM <= 0 {
		createRPM = 15
	}
	if createBurst <= 0 {
		createBurst = 5
	}

	return &Handler{
		svc:              svc,
		authn:            authn,
		authz:            authz,
		csrf:             csrf,
		lookupLimiter:    lookupLimiter,
		createLimiter:    middleware.NewRateLimiter(createRPM, createBurst),
		sessionCookie:    sessionCookie,
		cartCookieName:   cartCookie,
		cartCookieSecure: cfg.CartCookieSecure,
		trustedProxies:   proxyNets,
	}, nil
}

// RegisterRoutes attaches public checkout/order-lookup routes and merchant order routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	pub := v1.Group("/public/orders")
	{
		pub.POST("", h.createLimiter.Middleware(), h.handleCreatePublicOrder)
		pub.POST("/lookup", h.lookupLimiter.Middleware(), h.handleLookupPublicOrder)
		pub.GET("/:orderNumber", h.lookupLimiter.Middleware(), h.handleGetPublicOrder)
		pub.GET("/:orderNumber/status", h.lookupLimiter.Middleware(), h.handleGetPublicOrderStatus)
	}

	authRequired := middleware.RequireAuth(h.authn, h.sessionCookie)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	operateStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreOperations))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	mgmt := v1.Group("/orders", authRequired)
	{
		mgmt.GET("", readStore, h.handleListOrders)
		mgmt.GET("/:id", readStore, h.handleGetOrder)
		mgmt.PATCH("/:id/status", csrfRequired, operateStore, h.handleUpdateOrderStatus)
		mgmt.GET("/:id/history", readStore, h.handleListOrderHistory)
		mgmt.POST("/:id/cancel", csrfRequired, manageStore, h.handleCancelOrder)
	}
}

func (h *Handler) handleCreatePublicOrder(c *gin.Context) {
	host, ok := h.preparePublicOrderRequest(c)
	if !ok {
		return
	}

	var req createPublicOrderRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	var rawCartPtr *string
	if val, err := c.Cookie(h.cartCookieName); err == nil {
		rawCartPtr = &val
	}

	res, err := h.svc.CreatePublicOrder(c.Request.Context(), host, rawCartPtr, CreatePublicOrderInput{
		CustomerName:          req.CustomerName,
		CustomerEmail:         req.CustomerEmail,
		CustomerPhone:         req.CustomerPhone,
		CustomerNote:          req.CustomerNote,
		PaymentMethod:         req.PaymentMethod,
		ShippingMethodID:      req.ShippingMethodID,
		DiscountCode:          req.DiscountCode,
		ShippingAddress:       req.ShippingAddress,
		BillingSameAsShipping: req.BillingSameAsShipping,
		BillingAddress:        req.BillingAddress,
		IdempotencyKey:        c.GetHeader("Idempotency-Key"),
	})
	if err != nil {
		if errors.Is(err, ErrCartRequired) {
			h.clearCartCookie(c)
		}
		handleError(c, err)
		return
	}

	h.clearCartCookie(c)

	if res.IdempotencyReplayed {
		c.JSON(http.StatusOK, gin.H{
			"order":                res.Order,
			"idempotency_replayed": true,
			"request_id":           middleware.RequestIDFromGin(c),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"order":              res.Order,
		"guest_access_token": res.GuestAccessToken,
		"request_id":         middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleLookupPublicOrder(c *gin.Context) {
	host, ok := h.preparePublicOrderRequest(c)
	if !ok {
		return
	}

	var req lookupPublicOrderRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	ord, err := h.svc.GetPublicOrder(c.Request.Context(), host, req.OrderNumber, req.AccessToken)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order":      ord,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetPublicOrder(c *gin.Context) {
	host, ok := h.preparePublicOrderRequest(c)
	if !ok {
		return
	}

	ord, err := h.svc.GetPublicOrder(c.Request.Context(), host, c.Param("orderNumber"), c.GetHeader(orderAccessTokenHeader))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order":      ord,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetPublicOrderStatus(c *gin.Context) {
	host, ok := h.preparePublicOrderRequest(c)
	if !ok {
		return
	}

	statusView, err := h.svc.GetPublicOrderStatus(c.Request.Context(), host, c.Param("orderNumber"), c.GetHeader(orderAccessTokenHeader))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     statusView,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListOrders(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	filter, ok := parseOrderFilterQuery(c)
	if !ok {
		return
	}

	items, meta, err := h.svc.ListOrders(c.Request.Context(), sc, filter)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"orders":     items,
		"pagination": meta,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetOrder(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	ord, err := h.svc.GetOrder(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order":      ord,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateOrderStatus(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateOrderStatusRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	ord, err := h.svc.UpdateOrderStatus(c.Request.Context(), sc, c.Param("id"), UpdateOrderStatusInput{
		OrderStatus:       req.OrderStatus,
		FulfillmentStatus: req.FulfillmentStatus,
		TrackingNumber:    req.TrackingNumber,
		ClearTracking:     req.ClearTracking,
		ShippingCarrier:   req.ShippingCarrier,
		ClearCarrier:      req.ClearCarrier,
		FulfillmentNote:   req.FulfillmentNote,
		Reason:            req.Reason,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order":      ord,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListOrderHistory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	history, err := h.svc.ListOrderHistory(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"history":    history,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCancelOrder(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req cancelOrderRequest
	if c.Request.ContentLength > 0 {
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}

	ord, err := h.svc.CancelOrder(c.Request.Context(), sc, c.Param("id"), CancelOrderInput{
		Reason: req.Reason,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order":      ord,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) preparePublicOrderRequest(c *gin.Context) (string, bool) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host, X-Order-Access-Token, Cookie")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return "", false
	}
	return host, true
}

func (h *Handler) clearCartCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cartCookieName, "", -1, "/", "", h.cartCookieSecure, true)
}

func parseOrderFilterQuery(c *gin.Context) (OrderFilter, bool) {
	var page, limit int
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be a positive integer")
			return OrderFilter{}, false
		}
		page = n
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return OrderFilter{}, false
		}
		limit = n
	}

	return OrderFilter{
		Page:              page,
		Limit:             limit,
		OrderStatus:       c.Query("order_status"),
		PaymentStatus:     c.Query("payment_status"),
		FulfillmentStatus: c.Query("fulfillment_status"),
		Search:            c.Query("q"),
	}, true
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrCartRequired):
		middleware.WriteError(c, http.StatusBadRequest, "cart_required", "valid active guest cart is required")
	case errors.Is(err, ErrEmptyCart):
		middleware.WriteError(c, http.StatusBadRequest, "empty_cart", "cannot create order from an empty cart")
	case errors.Is(err, ErrForbidden):
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrInsufficientStock):
		middleware.WriteError(c, http.StatusConflict, "insufficient_stock", err.Error())
	case errors.Is(err, ErrShippingUnavailable):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "shipping_unavailable", err.Error())
	case errors.Is(err, ErrMissingProductWeight):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "missing_product_weight", err.Error())
	case errors.Is(err, ErrDiscountInvalid):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "discount_invalid", err.Error())
	case errors.Is(err, ErrDiscountUsageExceeded):
		middleware.WriteError(c, http.StatusConflict, "discount_usage_exceeded", err.Error())
	case errors.Is(err, ErrInvalidTransition):
		middleware.WriteError(c, http.StatusConflict, "invalid_transition", err.Error())
	case errors.Is(err, ErrIdempotencyConflict):
		middleware.WriteError(c, http.StatusConflict, "idempotency_conflict", err.Error())
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
