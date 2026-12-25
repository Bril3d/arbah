package media

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

type authorizeUploadRequest struct {
	Filename      string `json:"filename"`
	MimeType      string `json:"mime_type"`
	FileSizeBytes int64  `json:"file_size_bytes"`
	AltText       string `json:"alt_text"`
}

type updateMediaRequest struct {
	AltText *string `json:"alt_text"`
}

// Handler exposes HTTP endpoints for store-scoped media authorization and management.
type Handler struct {
	svc        *Service
	authn      middleware.SessionAuthenticator
	authz      middleware.StoreAuthorizer
	csrf       *middleware.CSRFManager
	cookieName string
}

// NewHandler constructs a media HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	sessionCookieName string,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("media: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("media: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("media: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("media: csrf manager must not be nil")
	}
	cookieName := strings.TrimSpace(sessionCookieName)
	if cookieName == "" {
		cookieName = "arbah_session"
	}

	return &Handler{
		svc:        svc,
		authn:      authn,
		authz:      authz,
		csrf:       csrf,
		cookieName: cookieName,
	}, nil
}

// RegisterRoutes attaches public immutable media delivery and authenticated management routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	pub := v1.Group("/public")
	{
		pub.GET("/media/:id", h.handleGetPublicMedia)
		pub.HEAD("/media/:id", h.handleHeadPublicMedia)
	}

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	grp := v1.Group("/media", authRequired)
	{
		grp.POST("/upload-authorizations", csrfRequired, manageStore, h.handleAuthorizeUpload)
		grp.POST("/:id/complete", csrfRequired, manageStore, h.handleCompleteUpload)
		grp.POST("/:id/retry", csrfRequired, manageStore, h.handleRetryProcessing)
		grp.GET("", readStore, h.handleList)
		grp.GET("/:id", readStore, h.handleGet)
		grp.PATCH("/:id", csrfRequired, manageStore, h.handleUpdate)
		grp.DELETE("/:id", csrfRequired, manageStore, h.handleDelete)
	}
}

func (h *Handler) handleGetPublicMedia(c *gin.Context) {
	h.servePublicMedia(c, false)
}

func (h *Handler) handleHeadPublicMedia(c *gin.Context) {
	h.servePublicMedia(c, true)
}

func (h *Handler) servePublicMedia(c *gin.Context, headOnly bool) {
	content, err := h.svc.GetPublicMediaContent(
		c.Request.Context(),
		c.Param("id"),
		c.Query("variant"),
		c.GetHeader("If-None-Match"),
		headOnly,
	)
	if err != nil {
		handleError(c, err)
		return
	}

	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	if content.ETag != "" {
		c.Header("ETag", content.ETag)
	}
	if content.NotModified {
		c.Status(http.StatusNotModified)
		return
	}
	if content.SizeBytes > 0 {
		c.Header("Content-Length", strconv.FormatInt(content.SizeBytes, 10))
	}
	if headOnly {
		c.Header("Content-Type", content.MimeType)
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, content.MimeType, content.Body)
}

func (h *Handler) handleAuthorizeUpload(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req authorizeUploadRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.AuthorizeUpload(c.Request.Context(), sc, AuthorizeUploadInput{
		Filename:      req.Filename,
		MimeType:      req.MimeType,
		FileSizeBytes: req.FileSizeBytes,
		AltText:       req.AltText,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"media":      res.Media,
		"upload":     res.Upload,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCompleteUpload(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	m, err := h.svc.CompleteUpload(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	status := http.StatusOK
	if m.UploadStatus == UploadStatusProcessing {
		status = http.StatusAccepted
	}
	c.JSON(status, gin.H{
		"media":      m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRetryProcessing(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	m, err := h.svc.RetryProcessing(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"media":      m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleList(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var page, limit int
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be a positive integer")
			return
		}
		page = n
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return
		}
		limit = n
	}

	items, meta, err := h.svc.List(c.Request.Context(), sc, c.Query("status"), page, limit)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"media":      items,
		"pagination": meta,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGet(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	m, err := h.svc.GetByID(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"media":      m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdate(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateMediaRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	m, err := h.svc.UpdateMetadata(c.Request.Context(), sc, c.Param("id"), UpdateMediaInput{
		AltText: req.AltText,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"media":      m,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleDelete(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "deleted",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested media record not found")
	case errors.Is(err, ErrConflict), errors.Is(err, ErrUploadExpired), errors.Is(err, ErrObjectMissing):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrInvalidContent):
		middleware.WriteError(c, http.StatusUnprocessableEntity, "invalid_content", err.Error())
	case errors.Is(err, ErrBusy):
		c.Header("Retry-After", "2")
		middleware.WriteError(c, http.StatusServiceUnavailable, "service_busy", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
