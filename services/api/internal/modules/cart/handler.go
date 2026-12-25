package cart

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

type addItemRequest struct {
	ProductID string  `json:"product_id"`
	VariantID *string `json:"variant_id"`
	Quantity  int     `json:"quantity"`
}

type updateItemRequest struct {
	Quantity int `json:"quantity"`
}

type applyDiscountRequest struct {
	Code string `json:"code"`
}

type estimateShippingRequest struct {
	CountryCode      string  `json:"country_code"`
	RegionCode       string  `json:"region_code"`
	PostalCode       string  `json:"postal_code"`
	ShippingMethodID *string `json:"shipping_method_id"`
}

// HandlerConfig configures guest cart cookies, trusted proxy resolution, and rate limits.
type HandlerConfig struct {
	CartCookieName          string
	CartCookieSecure        bool
	CartTTL                 time.Duration
	TrustedProxies          []string
	CartRateLimitPerMinute  int
	CartRateLimitBurst      int
	DiscountRateLimitPerMin int
	DiscountRateLimitBurst  int
}

// Handler exposes public storefront shopping cart HTTP endpoints under /api/v1/public/cart.
type Handler struct {
	svc             *Service
	cookieName      string
	cookieSecure    bool
	cookieTTL       time.Duration
	trustedProxies  []*net.IPNet
	cartLimiter     *middleware.RateLimiter
	discountLimiter *middleware.RateLimiter
}

// NewHandler constructs a cart HTTP Handler.
func NewHandler(svc *Service, cfg HandlerConfig) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("cart: service must not be nil")
	}
	cookieName := strings.TrimSpace(cfg.CartCookieName)
	if cookieName == "" {
		cookieName = "arbah_cart"
	}
	cookieTTL := cfg.CartTTL
	if cookieTTL <= 0 {
		cookieTTL = defaultCartTTL
	}
	proxyNets, err := stores.ParseTrustedProxyNets(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	cartRPM, cartBurst := cfg.CartRateLimitPerMinute, cfg.CartRateLimitBurst
	if cartRPM <= 0 {
		cartRPM = 120
	}
	if cartBurst <= 0 {
		cartBurst = 40
	}
	discRPM, discBurst := cfg.DiscountRateLimitPerMin, cfg.DiscountRateLimitBurst
	if discRPM <= 0 {
		discRPM = 15
	}
	if discBurst <= 0 {
		discBurst = 5
	}

	return &Handler{
		svc:             svc,
		cookieName:      cookieName,
		cookieSecure:    cfg.CartCookieSecure,
		cookieTTL:       cookieTTL,
		trustedProxies:  proxyNets,
		cartLimiter:     middleware.NewRateLimiter(cartRPM, cartBurst),
		discountLimiter: middleware.NewRateLimiter(discRPM, discBurst),
	}, nil
}

// RegisterRoutes attaches public guest shopping cart routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	pub := v1.Group("/public/cart", h.cartLimiter.Middleware())
	{
		pub.GET("", h.handleGetCart)
		pub.POST("/items", h.handleAddItem)
		pub.PATCH("/items/:id", h.handleUpdateItem)
		pub.DELETE("/items/:id", h.handleRemoveItem)
		pub.DELETE("", h.handleClearCart)
		pub.POST("/discounts", h.discountLimiter.Middleware(), h.handleApplyDiscount)
		pub.DELETE("/discounts", h.handleRemoveDiscount)
		pub.POST("/shipping-estimate", h.handleEstimateShipping)
	}
}

func (h *Handler) handleGetCart(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}
	rawToken := h.readCartCookie(c)

	res, err := h.svc.GetCart(c.Request.Context(), host, rawToken)
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleAddItem(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	var req addItemRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.AddItem(c.Request.Context(), host, rawToken, AddItemInput{
		ProductID: req.ProductID,
		VariantID: req.VariantID,
		Quantity:  req.Quantity,
	})
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateItem(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	var req updateItemRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.UpdateItemQuantity(c.Request.Context(), host, rawToken, c.Param("id"), UpdateItemInput{
		Quantity: req.Quantity,
	})
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRemoveItem(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.RemoveItem(c.Request.Context(), host, rawToken, c.Param("id"))
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleClearCart(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.ClearCart(c.Request.Context(), host, rawToken)
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleApplyDiscount(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	var req applyDiscountRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.ApplyDiscount(c.Request.Context(), host, rawToken, ApplyDiscountInput{Code: req.Code})
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRemoveDiscount(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.RemoveDiscount(c.Request.Context(), host, rawToken)
	h.applyCookieDirective(c, res)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":       res.Cart,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleEstimateShipping(c *gin.Context) {
	host, ok := h.preparePublicCartRequest(c)
	if !ok {
		return
	}

	var req estimateShippingRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	rawToken := h.readCartCookie(c)
	res, err := h.svc.EstimateShipping(c.Request.Context(), host, rawToken, EstimateShippingInput{
		CountryCode:      req.CountryCode,
		RegionCode:       req.RegionCode,
		PostalCode:       req.PostalCode,
		ShippingMethodID: req.ShippingMethodID,
	})
	if res.ClearToken {
		h.applyCookieDirective(c, MutationResult{ClearToken: true})
	}
	if err != nil {
		handleError(c, err)
		return
	}

	var pubZone any
	if res.Zone != nil {
		pubZone = gin.H{"id": res.Zone.ID, "name": res.Zone.Name}
	}

	c.JSON(http.StatusOK, gin.H{
		"cart":             res.Cart,
		"zone":             pubZone,
		"shipping_methods": res.ShippingMethods,
		"request_id":       middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) preparePublicCartRequest(c *gin.Context) (string, bool) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host, Cookie")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return "", false
	}
	return host, true
}

func (h *Handler) readCartCookie(c *gin.Context) *string {
	val, err := c.Cookie(h.cookieName)
	if err != nil {
		return nil
	}
	return &val
}

func (h *Handler) applyCookieDirective(c *gin.Context, res MutationResult) {
	if res.SetToken && res.RawToken != "" {
		maxAge := int(time.Until(res.Cart.ExpiresAt).Seconds())
		if maxAge <= 0 {
			maxAge = int(h.cookieTTL.Seconds())
		}
		if maxAge <= 0 {
			maxAge = int(defaultCartTTL.Seconds())
		}
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(h.cookieName, res.RawToken, maxAge, "/", "", h.cookieSecure, true)
		return
	}
	if res.ClearToken {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(h.cookieName, "", -1, "/", "", h.cookieSecure, true)
	}
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrCartTokenInvalid):
		middleware.WriteError(c, http.StatusUnauthorized, "invalid_cart_token", "cart token is missing or invalid")
	case errors.Is(err, ErrCartExpired):
		middleware.WriteError(c, http.StatusGone, "cart_expired", "cart has expired")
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
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
