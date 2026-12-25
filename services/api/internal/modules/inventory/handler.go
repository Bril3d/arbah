package inventory

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

type adjustInventoryRequest struct {
	VariantID *string `json:"variant_id"`
	Delta     int     `json:"delta"`
	Reason    string  `json:"reason"`
}

type updateConfigRequest struct {
	VariantID      *string `json:"variant_id"`
	TrackInventory *bool   `json:"track_inventory"`
	AllowNegative  *bool   `json:"allow_negative"`
}

// Handler exposes HTTP endpoints for store-scoped inventory inspection and adjustments.
type Handler struct {
	svc        *Service
	authn      middleware.SessionAuthenticator
	authz      middleware.StoreAuthorizer
	csrf       *middleware.CSRFManager
	cookieName string
}

// NewHandler constructs an inventory HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	sessionCookieName string,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("inventory: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("inventory: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("inventory: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("inventory: csrf manager must not be nil")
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

// RegisterRoutes attaches inventory endpoints under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()

	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	operateStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreOperations))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	inv := v1.Group("/products/:id/inventory", authRequired)
	{
		inv.GET("", readStore, h.handleGetInventory)
		inv.PATCH("", csrfRequired, manageStore, h.handleUpdateConfig)
		inv.POST("/adjustments", csrfRequired, operateStore, h.handleAdjustInventory)
		inv.GET("/movements", readStore, h.handleListMovements)
	}
}

func (h *Handler) handleGetInventory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	items, err := h.svc.GetProductInventory(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items":      items,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateConfig(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateConfigRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	item, err := h.svc.UpdateConfig(c.Request.Context(), sc, c.Param("id"), UpdateConfigInput{
		VariantID:      req.VariantID,
		TrackInventory: req.TrackInventory,
		AllowNegative:  req.AllowNegative,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"item":       item,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleAdjustInventory(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req adjustInventoryRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.AdjustInventory(c.Request.Context(), sc, c.Param("id"), AdjustInventoryInput{
		VariantID: req.VariantID,
		Delta:     req.Delta,
		Reason:    req.Reason,
	})
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"item":       res.Item,
		"movement":   res.Movement,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListMovements(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	page, err := parseOptionalInt(c.Query("page"))
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be an integer")
		return
	}
	limit, err := parseOptionalInt(c.Query("limit"))
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be an integer")
		return
	}

	movements, meta, err := h.svc.ListMovements(c.Request.Context(), sc, c.Param("id"), c.Query("variant_id"), page, limit)
	if err != nil {
		handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"movements":  movements,
		"pagination": meta,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func parseOptionalInt(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	return strconv.Atoi(s)
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		middleware.WriteError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrNotFound):
		middleware.WriteError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrConflict):
		middleware.WriteError(c, http.StatusConflict, "conflict", err.Error())
	default:
		middleware.WriteError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}
