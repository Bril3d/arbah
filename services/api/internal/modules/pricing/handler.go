package pricing

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

type updatePricingSettingsRequest struct {
	TaxInclusive        *bool   `json:"tax_inclusive"`
	MissingWeightPolicy *string `json:"missing_weight_policy"`
	DefaultWeightGrams  *int    `json:"default_weight_grams"`
}

type createShippingZoneRequest struct {
	Name           string   `json:"name"`
	Countries      []string `json:"countries"`
	Regions        []string `json:"regions"`
	PostalPatterns []string `json:"postal_patterns"`
	Priority       int      `json:"priority"`
	Enabled        *bool    `json:"enabled"`
}

type updateShippingZoneRequest struct {
	Name           *string  `json:"name"`
	Countries      []string `json:"countries"`
	Regions        []string `json:"regions"`
	PostalPatterns []string `json:"postal_patterns"`
	Priority       *int     `json:"priority"`
	Enabled        *bool    `json:"enabled"`
}

type createShippingMethodRequest struct {
	ZoneID      string             `json:"zone_id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	MethodType  string             `json:"method_type"`
	Price       string             `json:"price"`
	Conditions  ShippingConditions `json:"conditions"`
	SortOrder   int                `json:"sort_order"`
	Enabled     *bool              `json:"enabled"`
}

type updateShippingMethodRequest struct {
	Name        *string             `json:"name"`
	Description *string             `json:"description"`
	Price       *string             `json:"price"`
	Conditions  *ShippingConditions `json:"conditions"`
	SortOrder   *int                `json:"sort_order"`
	Enabled     *bool               `json:"enabled"`
}

type createTaxRuleRequest struct {
	Name            string   `json:"name"`
	RatePercent     string   `json:"rate_percent"`
	CountryCode     string   `json:"country_code"`
	RegionCode      string   `json:"region_code"`
	PostalPattern   string   `json:"postal_pattern"`
	AppliesTo       string   `json:"applies_to"`
	ProductIDs      []string `json:"product_ids"`
	CategoryIDs     []string `json:"category_ids"`
	ApplyToShipping bool     `json:"apply_to_shipping"`
	Priority        int      `json:"priority"`
	Enabled         *bool    `json:"enabled"`
}

type updateTaxRuleRequest struct {
	Name            *string  `json:"name"`
	RatePercent     *string  `json:"rate_percent"`
	CountryCode     *string  `json:"country_code"`
	RegionCode      *string  `json:"region_code"`
	PostalPattern   *string  `json:"postal_pattern"`
	AppliesTo       *string  `json:"applies_to"`
	ProductIDs      []string `json:"product_ids"`
	CategoryIDs     []string `json:"category_ids"`
	ApplyToShipping *bool    `json:"apply_to_shipping"`
	Priority        *int     `json:"priority"`
	Enabled         *bool    `json:"enabled"`
}

type createDiscountRequest struct {
	Code                *string    `json:"code"`
	IsAutomatic         bool       `json:"is_automatic"`
	Description         string     `json:"description"`
	DiscountType        string     `json:"discount_type"`
	Value               string     `json:"value"`
	MinOrderAmount      *string    `json:"min_order_amount"`
	MaxDiscountAmount   *string    `json:"max_discount_amount"`
	UsageLimit          *int       `json:"usage_limit"`
	PerCustomerLimit    *int       `json:"per_customer_limit"`
	Stackable           bool       `json:"stackable"`
	StartsAt            *time.Time `json:"starts_at"`
	ExpiresAt           *time.Time `json:"expires_at"`
	IsActive            *bool      `json:"is_active"`
	EligibleProductIDs  []string   `json:"eligible_product_ids"`
	EligibleCategoryIDs []string   `json:"eligible_category_ids"`
	ExcludedProductIDs  []string   `json:"excluded_product_ids"`
}

type updateDiscountRequest struct {
	Description         *string    `json:"description"`
	Value               *string    `json:"value"`
	MinOrderAmount      *string    `json:"min_order_amount"`
	ClearMinOrder       bool       `json:"clear_min_order_amount"`
	MaxDiscountAmount   *string    `json:"max_discount_amount"`
	ClearMaxDiscount    bool       `json:"clear_max_discount_amount"`
	UsageLimit          *int       `json:"usage_limit"`
	ClearUsageLimit     bool       `json:"clear_usage_limit"`
	PerCustomerLimit    *int       `json:"per_customer_limit"`
	ClearPerCustomer    bool       `json:"clear_per_customer_limit"`
	Stackable           *bool      `json:"stackable"`
	StartsAt            *time.Time `json:"starts_at"`
	ClearStartsAt       bool       `json:"clear_starts_at"`
	ExpiresAt           *time.Time `json:"expires_at"`
	ClearExpiresAt      bool       `json:"clear_expires_at"`
	IsActive            *bool      `json:"is_active"`
	EligibleProductIDs  []string   `json:"eligible_product_ids"`
	EligibleCategoryIDs []string   `json:"eligible_category_ids"`
	ExcludedProductIDs  []string   `json:"excluded_product_ids"`
}

// CartShippingMethodLookup optionally evaluates cart-aware shipping estimates if a guest cart cookie is present.
type CartShippingMethodLookup interface {
	ListCartAwareShippingMethods(ctx context.Context, host, rawCartToken string, dest Destination) (*ShippingZone, []PublicShippingMethod, error)
}

// HandlerConfig configures cookie names and trusted proxy networks for pricing routes.
type HandlerConfig struct {
	SessionCookieName string
	CartCookieName    string
	TrustedProxies    []string
}

// Handler exposes shipping, tax, discount management routes and public shipping method lookup.
type Handler struct {
	svc            *Service
	authn          middleware.SessionAuthenticator
	authz          middleware.StoreAuthorizer
	csrf           *middleware.CSRFManager
	cookieName     string
	cartCookieName string
	trustedProxies []*net.IPNet
	cartLookup     CartShippingMethodLookup
}

// NewHandler constructs a pricing HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("pricing: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("pricing: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("pricing: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("pricing: csrf manager must not be nil")
	}
	cookieName := strings.TrimSpace(cfg.SessionCookieName)
	if cookieName == "" {
		cookieName = "arbah_session"
	}
	cartCookieName := strings.TrimSpace(cfg.CartCookieName)
	if cartCookieName == "" {
		cartCookieName = "arbah_cart"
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
		cartCookieName: cartCookieName,
		trustedProxies: proxyNets,
	}, nil
}

// SetCartShippingMethodLookup injects an optional cart-aware rate estimator without creating a circular import.
func (h *Handler) SetCartShippingMethodLookup(lookup CartShippingMethodLookup) {
	h.cartLookup = lookup
}

// RegisterRoutes attaches shipping, tax, and discount management endpoints and public shipping discovery under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	v1.GET("/public/shipping-methods", h.handleListPublicShippingMethods)

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	shipping := v1.Group("/shipping", authRequired)
	{
		shipping.GET("/settings", readStore, h.handleGetSettings)
		shipping.PATCH("/settings", csrfRequired, manageStore, h.handleUpdateSettings)

		shipping.GET("/zones", readStore, h.handleListZones)
		shipping.POST("/zones", csrfRequired, manageStore, h.handleCreateZone)
		shipping.PATCH("/zones/:id", csrfRequired, manageStore, h.handleUpdateZone)
		shipping.DELETE("/zones/:id", csrfRequired, manageStore, h.handleDeleteZone)

		shipping.GET("/methods", readStore, h.handleListMethods)
		shipping.POST("/methods", csrfRequired, manageStore, h.handleCreateMethod)
		shipping.PATCH("/methods/:id", csrfRequired, manageStore, h.handleUpdateMethod)
		shipping.DELETE("/methods/:id", csrfRequired, manageStore, h.handleDeleteMethod)
	}

	tax := v1.Group("/tax", authRequired)
	{
		tax.GET("/settings", readStore, h.handleGetSettings)
		tax.PATCH("/settings", csrfRequired, manageStore, h.handleUpdateSettings)

		tax.GET("/rules", readStore, h.handleListTaxRules)
		tax.POST("/rules", csrfRequired, manageStore, h.handleCreateTaxRule)
		tax.PATCH("/rules/:id", csrfRequired, manageStore, h.handleUpdateTaxRule)
		tax.DELETE("/rules/:id", csrfRequired, manageStore, h.handleDeleteTaxRule)
	}

	discounts := v1.Group("/discounts", authRequired)
	{
		discounts.GET("", readStore, h.handleListDiscounts)
		discounts.POST("", csrfRequired, manageStore, h.handleCreateDiscount)
		discounts.PATCH("/:id", csrfRequired, manageStore, h.handleUpdateDiscount)
		discounts.DELETE("/:id", csrfRequired, manageStore, h.handleDeleteDiscount)
	}
}

func (h *Handler) handleListPublicShippingMethods(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	dest := Destination{
		CountryCode: c.Query("country_code"),
		RegionCode:  c.Query("region_code"),
		PostalCode:  c.Query("postal_code"),
	}

	var zone *ShippingZone
	var methods []PublicShippingMethod
	if h.cartLookup != nil {
		if rawCart, err := c.Cookie(h.cartCookieName); err == nil && strings.TrimSpace(rawCart) != "" {
			zone, methods, err = h.cartLookup.ListCartAwareShippingMethods(c.Request.Context(), host, rawCart, dest)
		} else {
			zone, methods, err = h.svc.ListPublicShippingMethods(c.Request.Context(), host, dest)
		}
	} else {
		zone, methods, err = h.svc.ListPublicShippingMethods(c.Request.Context(), host, dest)
	}
	if err != nil {
		handleError(c, err)
		return
	}

	var publicZone any
	if zone != nil {
		publicZone = gin.H{
			"id":   zone.ID,
			"name": zone.Name,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"zone":             publicZone,
		"shipping_methods": methods,
		"request_id":       middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetSettings(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	settings, err := h.svc.GetSettings(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"settings":   settings,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateSettings(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updatePricingSettingsRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	settings, err := h.svc.UpdateSettings(c.Request.Context(), sc, UpdatePricingSettingsInput{
		TaxInclusive:        req.TaxInclusive,
		MissingWeightPolicy: req.MissingWeightPolicy,
		DefaultWeightGrams:  req.DefaultWeightGrams,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"settings":   settings,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListZones(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	zones, err := h.svc.ListShippingZones(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"zones":      zones,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreateZone(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createShippingZoneRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	z, err := h.svc.CreateShippingZone(c.Request.Context(), sc, CreateShippingZoneInput{
		Name:           req.Name,
		Countries:      req.Countries,
		Regions:        req.Regions,
		PostalPatterns: req.PostalPatterns,
		Priority:       req.Priority,
		Enabled:        req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"zone":       z,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateZone(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateShippingZoneRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	z, err := h.svc.UpdateShippingZone(c.Request.Context(), sc, c.Param("id"), UpdateShippingZoneInput{
		Name:           req.Name,
		Countries:      req.Countries,
		Regions:        req.Regions,
		PostalPatterns: req.PostalPatterns,
		Priority:       req.Priority,
		Enabled:        req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"zone":       z,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleDeleteZone(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DeleteShippingZone(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"deleted":    true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListMethods(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var zoneID *string
	if raw := strings.TrimSpace(c.Query("zone_id")); raw != "" {
		zoneID = &raw
	}
	methods, err := h.svc.ListShippingMethods(c.Request.Context(), sc, zoneID)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"methods":    methods,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreateMethod(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createShippingMethodRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	m, err := h.svc.CreateShippingMethod(c.Request.Context(), sc, CreateShippingMethodInput{
		ZoneID:      req.ZoneID,
		Name:        req.Name,
		Description: req.Description,
		MethodType:  req.MethodType,
		Price:       req.Price,
		Conditions:  req.Conditions,
		SortOrder:   req.SortOrder,
		Enabled:     req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"method":     m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateMethod(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateShippingMethodRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	m, err := h.svc.UpdateShippingMethod(c.Request.Context(), sc, c.Param("id"), UpdateShippingMethodInput{
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Conditions:  req.Conditions,
		SortOrder:   req.SortOrder,
		Enabled:     req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"method":     m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleDeleteMethod(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DeleteShippingMethod(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"deleted":    true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListTaxRules(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	rules, err := h.svc.ListTaxRules(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"tax_rules":  rules,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreateTaxRule(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createTaxRuleRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	tr, err := h.svc.CreateTaxRule(c.Request.Context(), sc, CreateTaxRuleInput{
		Name:            req.Name,
		RatePercent:     req.RatePercent,
		CountryCode:     req.CountryCode,
		RegionCode:      req.RegionCode,
		PostalPattern:   req.PostalPattern,
		AppliesTo:       req.AppliesTo,
		ProductIDs:      req.ProductIDs,
		CategoryIDs:     req.CategoryIDs,
		ApplyToShipping: req.ApplyToShipping,
		Priority:        req.Priority,
		Enabled:         req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"tax_rule":   tr,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateTaxRule(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateTaxRuleRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	tr, err := h.svc.UpdateTaxRule(c.Request.Context(), sc, c.Param("id"), UpdateTaxRuleInput{
		Name:            req.Name,
		RatePercent:     req.RatePercent,
		CountryCode:     req.CountryCode,
		RegionCode:      req.RegionCode,
		PostalPattern:   req.PostalPattern,
		AppliesTo:       req.AppliesTo,
		ProductIDs:      req.ProductIDs,
		CategoryIDs:     req.CategoryIDs,
		ApplyToShipping: req.ApplyToShipping,
		Priority:        req.Priority,
		Enabled:         req.Enabled,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"tax_rule":   tr,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleDeleteTaxRule(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DeleteTaxRule(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"deleted":    true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListDiscounts(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	items, err := h.svc.ListDiscounts(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"discounts":  items,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreateDiscount(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createDiscountRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	d, err := h.svc.CreateDiscount(c.Request.Context(), sc, CreateDiscountInput{
		Code:                req.Code,
		IsAutomatic:         req.IsAutomatic,
		Description:         req.Description,
		DiscountType:        req.DiscountType,
		Value:               req.Value,
		MinOrderAmount:      req.MinOrderAmount,
		MaxDiscountAmount:   req.MaxDiscountAmount,
		UsageLimit:          req.UsageLimit,
		PerCustomerLimit:    req.PerCustomerLimit,
		Stackable:           req.Stackable,
		StartsAt:            req.StartsAt,
		ExpiresAt:           req.ExpiresAt,
		IsActive:            req.IsActive,
		EligibleProductIDs:  req.EligibleProductIDs,
		EligibleCategoryIDs: req.EligibleCategoryIDs,
		ExcludedProductIDs:  req.ExcludedProductIDs,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"discount":   d,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateDiscount(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateDiscountRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	d, err := h.svc.UpdateDiscount(c.Request.Context(), sc, c.Param("id"), UpdateDiscountInput{
		Description:         req.Description,
		Value:               req.Value,
		MinOrderAmount:      req.MinOrderAmount,
		ClearMinOrder:       req.ClearMinOrder,
		MaxDiscountAmount:   req.MaxDiscountAmount,
		ClearMaxDiscount:    req.ClearMaxDiscount,
		UsageLimit:          req.UsageLimit,
		ClearUsageLimit:     req.ClearUsageLimit,
		PerCustomerLimit:    req.PerCustomerLimit,
		ClearPerCustomer:    req.ClearPerCustomer,
		Stackable:           req.Stackable,
		StartsAt:            req.StartsAt,
		ClearStartsAt:       req.ClearStartsAt,
		ExpiresAt:           req.ExpiresAt,
		ClearExpiresAt:      req.ClearExpiresAt,
		IsActive:            req.IsActive,
		EligibleProductIDs:  req.EligibleProductIDs,
		ReplaceEligProducts: req.EligibleProductIDs != nil,
		EligibleCategoryIDs: req.EligibleCategoryIDs,
		ReplaceEligCats:     req.EligibleCategoryIDs != nil,
		ExcludedProductIDs:  req.ExcludedProductIDs,
		ReplaceExclProducts: req.ExcludedProductIDs != nil,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"discount":   d,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleDeleteDiscount(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DeleteDiscount(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"deleted":    true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrForbidden):
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrShippingUnavailable):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "shipping_unavailable", err.Error())
	case errors.Is(err, ErrMissingProductWeight):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "missing_product_weight", err.Error())
	case errors.Is(err, ErrDiscountInvalid):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "discount_invalid", err.Error())
	case errors.Is(err, ErrDiscountUsageExceeded):
		middleware.WriteError(c, http.StatusConflict, "discount_usage_exceeded", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
