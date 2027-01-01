package themes

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

// PreviewTokenHeader carries the server-side preview token from the storefront BFF to the API.
const PreviewTokenHeader = "X-Theme-Preview-Token"

type saveDraftRequest struct {
	ExpectedRevision *int                 `json:"expected_revision"`
	Config           *ThemeConfigDocument `json:"config"`
}

type publishThemeRequest struct {
	ExpectedRevision *int  `json:"expected_revision"`
	Activate         *bool `json:"activate"`
}

type unpublishThemeRequest struct {
	ExpectedRevision *int `json:"expected_revision"`
}

type resetDraftRequest struct {
	ExpectedRevision *int `json:"expected_revision"`
}

type switchThemeRequest struct {
	ThemeKey                  string `json:"theme_key"`
	ExpectedSelectionRevision *int   `json:"expected_selection_revision"`
}

type createPreviewSessionRequest struct{}

type exchangePreviewCodeRequest struct {
	ExchangeCode string `json:"exchange_code"`
}

// HandlerConfig holds HTTP configuration for merchant and public theme endpoints.
type HandlerConfig struct {
	SessionCookieName string
	TrustedProxies    []string
}

// Handler exposes HTTP routes for store theme configuration, publishing, preview sessions,
// and public storefront theme resolution.
type Handler struct {
	svc            *Service
	authn          middleware.SessionAuthenticator
	authz          middleware.StoreAuthorizer
	csrf           *middleware.CSRFManager
	cookieName     string
	trustedProxies []*net.IPNet
}

// NewHandler constructs a themes HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("themes: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("themes: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("themes: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("themes: csrf manager must not be nil")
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

// RegisterRoutes attaches merchant and public storefront theme routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	themeBodyLimit := middleware.MaxBodyBytes(MaxThemeRequestBytes)

	pub := v1.Group("/public")
	{
		pub.GET("/theme", h.handlePublicGetTheme)
		pub.POST("/theme-preview/exchange", themeBodyLimit, h.handlePublicExchangePreviewCode)
		pub.GET("/theme-preview", h.handlePublicGetPreviewTheme)
		pub.POST("/theme-preview/exit", themeBodyLimit, h.handlePublicExitPreview)
	}

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	themesGroup := v1.Group("/stores/:storeID/themes", noStoreMiddleware(), authRequired)
	{
		themesGroup.GET("", readStore, h.handleListStoreThemes)
		themesGroup.POST("/switch", themeBodyLimit, csrfRequired, manageStore, h.handleSwitchTheme)
		themesGroup.GET("/:themeKey", readStore, h.handleGetStoreTheme)
		themesGroup.PUT("/:themeKey/draft", themeBodyLimit, csrfRequired, manageStore, h.handleSaveDraft)
		themesGroup.POST("/:themeKey/publish", themeBodyLimit, csrfRequired, manageStore, h.handlePublishTheme)
		themesGroup.POST("/:themeKey/unpublish", themeBodyLimit, csrfRequired, manageStore, h.handleUnpublishTheme)
		themesGroup.POST("/:themeKey/reset-draft", themeBodyLimit, csrfRequired, manageStore, h.handleResetDraft)
		themesGroup.GET("/:themeKey/preview", readStore, h.handleGetAdminDraftPreview)
		themesGroup.POST("/:themeKey/preview-sessions", themeBodyLimit, csrfRequired, readStore, h.handleCreatePreviewSession)
	}
}

func noStoreMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func (h *Handler) handleListStoreThemes(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	overview, err := h.svc.GetStoreThemes(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"active_theme_key":   overview.ActiveThemeKey,
		"selection_revision": overview.SelectionRevision,
		"has_previewed":      overview.HasPreviewed,
		"registry":           overview.Registry,
		"configs":            overview.Configs,
		"request_id":         middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetStoreTheme(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	themeCfg, err := h.svc.GetStoreTheme(c.Request.Context(), sc, c.Param("storeID"), c.Param("themeKey"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      themeCfg,
		"active":     themeCfg.Active,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleSaveDraft(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req saveDraftRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	if req.ExpectedRevision == nil || req.Config == nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "expected_revision and config are required")
		return
	}

	updated, err := h.svc.SaveDraft(
		c.Request.Context(),
		sc,
		c.Param("storeID"),
		c.Param("themeKey"),
		*req.ExpectedRevision,
		*req.Config,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      updated,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublishTheme(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req publishThemeRequest
	if c.Request.ContentLength != 0 {
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}

	activate := true
	if req.Activate != nil {
		activate = *req.Activate
	}

	published, activeKey, err := h.svc.PublishTheme(
		c.Request.Context(),
		sc,
		c.Param("storeID"),
		c.Param("themeKey"),
		req.ExpectedRevision,
		activate,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":            published,
		"active_theme_key": activeKey,
		"request_id":       middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUnpublishTheme(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req unpublishThemeRequest
	if c.Request.ContentLength != 0 {
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}

	unpublished, err := h.svc.UnpublishTheme(
		c.Request.Context(),
		sc,
		c.Param("storeID"),
		c.Param("themeKey"),
		req.ExpectedRevision,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      unpublished,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleResetDraft(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req resetDraftRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	if req.ExpectedRevision == nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "expected_revision is required")
		return
	}

	resetCfg, err := h.svc.ResetDraftToPublished(
		c.Request.Context(),
		sc,
		c.Param("storeID"),
		c.Param("themeKey"),
		*req.ExpectedRevision,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      resetCfg,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleSwitchTheme(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req switchThemeRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	activeKey, selRev, themeCfg, err := h.svc.SwitchActiveTheme(
		c.Request.Context(),
		sc,
		c.Param("storeID"),
		req.ThemeKey,
		req.ExpectedSelectionRevision,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"active_theme_key":   activeKey,
		"selection_revision": selRev,
		"theme":              themeCfg,
		"request_id":         middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetAdminDraftPreview(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	preview, err := h.svc.GetAdminDraftPreview(c.Request.Context(), sc, c.Param("storeID"), c.Param("themeKey"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"preview":    preview,
		"revision":   preview.Revision,
		"is_draft":   true,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreatePreviewSession(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	if c.Request.ContentLength != 0 {
		var req createPreviewSessionRequest
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}

	created, err := h.svc.CreatePreviewSession(c.Request.Context(), sc, c.Param("storeID"), c.Param("themeKey"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"exchange_code":   created.ExchangeCode,
		"expires_at":      created.ExpiresAt,
		"preview_domains": created.PreviewDomains,
		"request_id":      middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublicGetTheme(c *gin.Context) {
	c.Header("Vary", "Host, X-Forwarded-Host")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		c.Header("Cache-Control", "no-store")
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	res, etag, err := h.svc.ResolvePublicTheme(c.Request.Context(), host)
	if err != nil {
		c.Header("Cache-Control", "no-store")
		handlePublicError(c, err)
		return
	}

	c.Header("Cache-Control", "public, max-age=30, must-revalidate")
	c.Header("ETag", etag)
	if ETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      res,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublicExchangePreviewCode(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	var req exchangePreviewCodeRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.ExchangePreviewCode(c.Request.Context(), host, req.ExchangeCode)
	if err != nil {
		handlePublicError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"preview_token": res.PreviewToken,
		"theme_key":     res.ThemeKey,
		"expires_at":    res.ExpiresAt,
		"request_id":    middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublicGetPreviewTheme(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host, X-Theme-Preview-Token")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	token := c.GetHeader(PreviewTokenHeader)
	res, err := h.svc.ResolvePreviewByToken(c.Request.Context(), host, token)
	if err != nil {
		handlePublicError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"theme":      res,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublicExitPreview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host, X-Theme-Preview-Token")

	host, err := stores.ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	token := c.GetHeader(PreviewTokenHeader)
	if err := h.svc.RevokePreviewToken(c.Request.Context(), host, token); err != nil {
		handlePublicError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "exited",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrUnauthorized):
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired preview credentials")
	case errors.Is(err, ErrForbidden):
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "revision_conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}

func handlePublicError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
	case errors.Is(err, ErrUnauthorized):
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired preview credentials")
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "store_not_found", "storefront not found")
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
