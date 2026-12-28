package catalog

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

type createCategoryRequest struct {
	ParentID    *string `json:"parent_id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description string  `json:"description"`
	ImageURL    *string `json:"image_url"`
	SortOrder   int     `json:"sort_order"`
	IsActive    *bool   `json:"is_active"`
}

type updateCategoryRequest struct {
	ParentID    *string `json:"parent_id"`
	ClearParent bool    `json:"clear_parent"`
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	ImageURL    *string `json:"image_url"`
	ClearImage  bool    `json:"clear_image"`
	SortOrder   *int    `json:"sort_order"`
	IsActive    *bool   `json:"is_active"`
}

type createProductRequest struct {
	Name             string   `json:"name"`
	Slug             string   `json:"slug"`
	Description      string   `json:"description"`
	ShortDescription string   `json:"short_description"`
	Status           string   `json:"status"`
	ProductType      string   `json:"product_type"`
	Brand            *string  `json:"brand"`
	SKU              *string  `json:"sku"`
	Price            *string  `json:"price"`
	CompareAtPrice   *string  `json:"compare_at_price"`
	WeightGrams      *int     `json:"weight_grams"`
	SEOTitle         string   `json:"seo_title"`
	SEODescription   string   `json:"seo_description"`
	CategoryIDs      []string `json:"category_ids"`
	InitialStock     int      `json:"initial_stock"`
	TrackInventory   *bool    `json:"track_inventory"`
	AllowNegative    *bool    `json:"allow_negative"`
}

type updateProductRequest struct {
	Name                *string  `json:"name"`
	Slug                *string  `json:"slug"`
	Description         *string  `json:"description"`
	ShortDescription    *string  `json:"short_description"`
	Status              *string  `json:"status"`
	Brand               *string  `json:"brand"`
	ClearBrand          bool     `json:"clear_brand"`
	SKU                 *string  `json:"sku"`
	Price               *string  `json:"price"`
	CompareAtPrice      *string  `json:"compare_at_price"`
	ClearCompareAtPrice bool     `json:"clear_compare_at_price"`
	WeightGrams         *int     `json:"weight_grams"`
	ClearWeight         bool     `json:"clear_weight"`
	SEOTitle            *string  `json:"seo_title"`
	SEODescription      *string  `json:"seo_description"`
	CategoryIDs         []string `json:"category_ids"`
	ReplaceCategories   bool     `json:"replace_categories"`
}

type createVariantRequest struct {
	SKU            string            `json:"sku"`
	Price          string            `json:"price"`
	CompareAtPrice *string           `json:"compare_at_price"`
	WeightGrams    *int              `json:"weight_grams"`
	Status         string            `json:"status"`
	Options        map[string]string `json:"options"`
	InitialStock   int               `json:"initial_stock"`
	TrackInventory *bool             `json:"track_inventory"`
	AllowNegative  *bool             `json:"allow_negative"`
}

type updateVariantRequest struct {
	SKU                 *string           `json:"sku"`
	Price               *string           `json:"price"`
	CompareAtPrice      *string           `json:"compare_at_price"`
	ClearCompareAtPrice bool              `json:"clear_compare_at_price"`
	WeightGrams         *int              `json:"weight_grams"`
	ClearWeight         bool              `json:"clear_weight"`
	Status              *string           `json:"status"`
	Options             map[string]string `json:"options"`
}

type attachProductMediaRequest struct {
	MediaID   string `json:"media_id"`
	Position  *int   `json:"position"`
	IsPrimary *bool  `json:"is_primary"`
}

type updateProductMediaRequest struct {
	Position  *int  `json:"position"`
	IsPrimary *bool `json:"is_primary"`
}

// HandlerConfig holds HTTP configuration for catalog and public storefront endpoints.
type HandlerConfig struct {
	SessionCookieName string
	TrustedProxies    []string
}

// Handler exposes HTTP endpoints for authenticated catalog management and public storefront catalog.
type Handler struct {
	svc            *Service
	authn          middleware.SessionAuthenticator
	authz          middleware.StoreAuthorizer
	csrf           *middleware.CSRFManager
	cookieName     string
	trustedProxies []*net.IPNet
}

// NewHandler constructs a catalog HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("catalog: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("catalog: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("catalog: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("catalog: csrf manager must not be nil")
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

// RegisterRoutes attaches public storefront catalog routes and authenticated management routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	pub := v1.Group("/public")
	{
		pub.GET("/products", h.handlePublicListProducts)
		pub.GET("/products/:slug", h.handlePublicGetProduct)
		pub.GET("/categories", h.handlePublicListCategories)
		pub.GET("/categories/:slug/products", h.handlePublicListCategoryProducts)
	}

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	cats := v1.Group("/categories", authRequired)
	{
		cats.POST("", csrfRequired, manageStore, h.handleCreateCategory)
		cats.GET("", readStore, h.handleListCategories)
		cats.GET("/:id", readStore, h.handleGetCategory)
		cats.PATCH("/:id", csrfRequired, manageStore, h.handleUpdateCategory)
		cats.GET("/:id/translations", readStore, h.handleGetCategoryTranslations)
		cats.PATCH("/:id/translations", csrfRequired, manageStore, h.handleUpdateCategoryTranslations)
		cats.DELETE("/:id", csrfRequired, manageStore, h.handleDeleteCategory)
	}

	prods := v1.Group("/products", authRequired)
	{
		prods.POST("", csrfRequired, manageStore, h.handleCreateProduct)
		prods.GET("", readStore, h.handleListProducts)
		prods.GET("/:id", readStore, h.handleGetProduct)
		prods.PATCH("/:id", csrfRequired, manageStore, h.handleUpdateProduct)
		prods.GET("/:id/translations", readStore, h.handleGetProductTranslations)
		prods.PATCH("/:id/translations", csrfRequired, manageStore, h.handleUpdateProductTranslations)
		prods.DELETE("/:id", csrfRequired, manageStore, h.handleDeleteProduct)

		prods.POST("/:id/variants", csrfRequired, manageStore, h.handleCreateVariant)
		prods.GET("/:id/variants", readStore, h.handleListVariants)
		prods.GET("/:id/variants/:variantID", readStore, h.handleGetVariant)
		prods.PATCH("/:id/variants/:variantID", csrfRequired, manageStore, h.handleUpdateVariant)
		prods.DELETE("/:id/variants/:variantID", csrfRequired, manageStore, h.handleDeleteVariant)

		prods.GET("/:id/media", readStore, h.handleListProductMedia)
		prods.POST("/:id/media", csrfRequired, manageStore, h.handleAttachProductMedia)
		prods.PATCH("/:id/media/:mediaID", csrfRequired, manageStore, h.handleUpdateProductMedia)
		prods.DELETE("/:id/media/:mediaID", csrfRequired, manageStore, h.handleDetachProductMedia)
	}
}

func (h *Handler) handleCreateCategory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createCategoryRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	cat, err := h.svc.CreateCategory(c.Request.Context(), sc, CreateCategoryInput{
		ParentID:    req.ParentID,
		Name:        req.Name,
		Slug:        req.Slug,
		Description: req.Description,
		ImageURL:    req.ImageURL,
		SortOrder:   req.SortOrder,
		IsActive:    req.IsActive,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"category": cat, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleListCategories(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var activeOnly *bool
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "is_active must be a boolean")
			return
		}
		activeOnly = &b
	}
	cats, err := h.svc.ListCategories(c.Request.Context(), sc, activeOnly)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": cats, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleGetCategory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	cat, err := h.svc.GetCategory(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"category": cat, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateCategory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateCategoryRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	cat, err := h.svc.UpdateCategory(c.Request.Context(), sc, c.Param("id"), UpdateCategoryInput{
		ParentID:    req.ParentID,
		ClearParent: req.ClearParent,
		Name:        req.Name,
		Slug:        req.Slug,
		Description: req.Description,
		ImageURL:    req.ImageURL,
		ClearImage:  req.ClearImage,
		SortOrder:   req.SortOrder,
		IsActive:    req.IsActive,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"category": cat, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleDeleteCategory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.ArchiveCategory(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "archived", "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleCreateProduct(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createProductRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	p, err := h.svc.CreateProduct(c.Request.Context(), sc, CreateProductInput{
		Name:             req.Name,
		Slug:             req.Slug,
		Description:      req.Description,
		ShortDescription: req.ShortDescription,
		Status:           req.Status,
		ProductType:      req.ProductType,
		Brand:            req.Brand,
		SKU:              req.SKU,
		Price:            req.Price,
		CompareAtPrice:   req.CompareAtPrice,
		WeightGrams:      req.WeightGrams,
		SEOTitle:         req.SEOTitle,
		SEODescription:   req.SEODescription,
		CategoryIDs:      req.CategoryIDs,
		InitialStock:     req.InitialStock,
		TrackInventory:   req.TrackInventory,
		AllowNegative:    req.AllowNegative,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"product": p, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleListProducts(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	filter, ok := parseProductFilterQuery(c, true)
	if !ok {
		return
	}
	items, meta, err := h.svc.ListProducts(c.Request.Context(), sc, filter)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"products": items, "pagination": meta, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleGetProduct(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	p, err := h.svc.GetProduct(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"product": p, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateProduct(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateProductRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	p, err := h.svc.UpdateProduct(c.Request.Context(), sc, c.Param("id"), UpdateProductInput{
		Name:                req.Name,
		Slug:                req.Slug,
		Description:         req.Description,
		ShortDescription:    req.ShortDescription,
		Status:              req.Status,
		Brand:               req.Brand,
		ClearBrand:          req.ClearBrand,
		SKU:                 req.SKU,
		Price:               req.Price,
		CompareAtPrice:      req.CompareAtPrice,
		ClearCompareAtPrice: req.ClearCompareAtPrice,
		WeightGrams:         req.WeightGrams,
		ClearWeight:         req.ClearWeight,
		SEOTitle:            req.SEOTitle,
		SEODescription:      req.SEODescription,
		CategoryIDs:         req.CategoryIDs,
		ReplaceCategories:   req.ReplaceCategories,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"product": p, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleDeleteProduct(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.ArchiveProduct(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "archived", "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleCreateVariant(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req createVariantRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	v, err := h.svc.CreateVariant(c.Request.Context(), sc, c.Param("id"), CreateVariantInput{
		SKU:            req.SKU,
		Price:          req.Price,
		CompareAtPrice: req.CompareAtPrice,
		WeightGrams:    req.WeightGrams,
		Status:         req.Status,
		Options:        req.Options,
		InitialStock:   req.InitialStock,
		TrackInventory: req.TrackInventory,
		AllowNegative:  req.AllowNegative,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"variant": v, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleListVariants(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	variants, err := h.svc.ListVariants(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"variants": variants, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleGetVariant(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	v, err := h.svc.GetVariant(c.Request.Context(), sc, c.Param("id"), c.Param("variantID"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"variant": v, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateVariant(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateVariantRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	v, err := h.svc.UpdateVariant(c.Request.Context(), sc, c.Param("id"), c.Param("variantID"), UpdateVariantInput{
		SKU:                 req.SKU,
		Price:               req.Price,
		CompareAtPrice:      req.CompareAtPrice,
		ClearCompareAtPrice: req.ClearCompareAtPrice,
		WeightGrams:         req.WeightGrams,
		ClearWeight:         req.ClearWeight,
		Status:              req.Status,
		Options:             req.Options,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"variant": v, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleDeleteVariant(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.ArchiveVariant(c.Request.Context(), sc, c.Param("id"), c.Param("variantID")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "archived", "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleListProductMedia(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	items, err := h.svc.ListProductMedia(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"media": items, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleAttachProductMedia(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req attachProductMediaRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	pm, err := h.svc.AttachProductMedia(c.Request.Context(), sc, c.Param("id"), AttachProductMediaInput{
		MediaID:   req.MediaID,
		Position:  req.Position,
		IsPrimary: req.IsPrimary,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"media": pm, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateProductMedia(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateProductMediaRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	pm, err := h.svc.UpdateProductMedia(c.Request.Context(), sc, c.Param("id"), c.Param("mediaID"), UpdateProductMediaInput{
		Position:  req.Position,
		IsPrimary: req.IsPrimary,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"media": pm, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleDetachProductMedia(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DetachProductMedia(c.Request.Context(), sc, c.Param("id"), c.Param("mediaID")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "detached", "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handlePublicListProducts(c *gin.Context) {
	c.Header("Vary", "Host, X-Forwarded-Host")
	host, ok := h.extractHost(c)
	if !ok {
		return
	}
	filter, ok := parseProductFilterQuery(c, false)
	if !ok {
		return
	}
	items, meta, err := h.svc.ListPublicProducts(c.Request.Context(), host, filter)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"products": items, "pagination": meta, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handlePublicGetProduct(c *gin.Context) {
	c.Header("Vary", "Host, X-Forwarded-Host")
	host, ok := h.extractHost(c)
	if !ok {
		return
	}
	item, err := h.svc.GetPublicProductBySlug(c.Request.Context(), host, c.Param("slug"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"product": item, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handlePublicListCategories(c *gin.Context) {
	c.Header("Vary", "Host, X-Forwarded-Host")
	host, ok := h.extractHost(c)
	if !ok {
		return
	}
	cats, err := h.svc.ListPublicCategories(c.Request.Context(), host)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": cats, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handlePublicListCategoryProducts(c *gin.Context) {
	c.Header("Vary", "Host, X-Forwarded-Host")
	host, ok := h.extractHost(c)
	if !ok {
		return
	}
	filter, ok := parseProductFilterQuery(c, false)
	if !ok {
		return
	}
	items, meta, err := h.svc.ListPublicCategoryProducts(c.Request.Context(), host, c.Param("slug"), filter)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"products": items, "pagination": meta, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) extractHost(c *gin.Context) (string, bool) {
	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return "", false
	}
	return host, true
}

func parseProductFilterQuery(c *gin.Context, allowStatus bool) (ProductFilter, bool) {
	var page, limit int
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be a positive integer")
			return ProductFilter{}, false
		}
		page = n
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return ProductFilter{}, false
		}
		limit = n
	}

	var minPtr, maxPtr *string
	if raw := strings.TrimSpace(c.Query("min_price")); raw != "" {
		minPtr = &raw
	}
	if raw := strings.TrimSpace(c.Query("max_price")); raw != "" {
		maxPtr = &raw
	}

	status := ""
	if allowStatus {
		status = c.Query("status")
	}

	return ProductFilter{
		Page:         page,
		Limit:        limit,
		Search:       c.Query("q"),
		CategorySlug: c.Query("category"),
		Status:       status,
		Sort:         c.Query("sort"),
		MinPrice:     minPtr,
		MaxPrice:     maxPtr,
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
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
