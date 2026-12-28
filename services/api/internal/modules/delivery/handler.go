package delivery

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

const maxWebhookBodyBytes = 128 * 1024

// HandlerConfig configures auth cookie, trusted proxies, and webhook rate limiting.
type HandlerConfig struct {
	SessionCookieName string
	TrustedProxies    []string
}

// Handler exposes merchant delivery management APIs and fail-closed provider webhooks.
type Handler struct {
	svc            *Service
	auth           middleware.SessionAuthenticator
	authz          middleware.StoreAuthorizer
	csrf           *middleware.CSRFManager
	cookieName     string
	webhookLimiter *middleware.RateLimiter
}

// NewHandler constructs a delivery HTTP Handler.
func NewHandler(
	svc *Service,
	auth middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil || auth == nil || authz == nil || csrf == nil {
		return nil, errors.New("delivery: service, auth, authz, and csrf must not be nil")
	}
	cn := strings.TrimSpace(cfg.SessionCookieName)
	if cn == "" {
		cn = "arbah_session"
	}
	return &Handler{
		svc:            svc,
		auth:           auth,
		authz:          authz,
		csrf:           csrf,
		cookieName:     cn,
		webhookLimiter: middleware.NewRateLimiter(120, 60),
	}, nil
}

// RegisterRoutes attaches delivery endpoints onto /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	authRequired := middleware.RequireAuth(h.auth, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()
	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	operateStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreOperations))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	// Fail-closed signed webhook boundary (rejects unsupported providers & invalid signatures).
	v1.POST("/public/webhooks/delivery/:providerID/:integrationID", h.webhookLimiter.Middleware(), h.handleWebhook)

	grp := v1.Group("/delivery", authRequired)
	{
		grp.GET("/providers", readStore, h.handleListProviders)
		grp.GET("/providers/:providerID/localities", readStore, h.handleListLocalities)
		grp.GET("/providers/:providerID/localities/:localityID", readStore, h.handleGetLocality)
		grp.POST("/providers/:providerID/localities/refresh", csrfRequired, manageStore, h.handleRefreshLocalities)

		grp.GET("/integrations", readStore, h.handleListIntegrations)
		grp.POST("/integrations", csrfRequired, manageStore, h.handleCreateIntegration)
		grp.PATCH("/integrations/:id", csrfRequired, manageStore, h.handleUpdateIntegration)
		grp.POST("/integrations/:id/test", csrfRequired, manageStore, h.handleTestConnection)
		grp.POST("/integrations/:id/disconnect", csrfRequired, manageStore, h.handleDisconnectIntegration)
		grp.DELETE("/integrations/:id", csrfRequired, manageStore, h.handleDeleteIntegration)

		grp.GET("/shipments", readStore, h.handleListShipments)
		grp.GET("/shipments/:id", readStore, h.handleGetShipment)
		grp.POST("/orders/:orderID/shipments", csrfRequired, operateStore, h.handleCreateShipment)
		grp.POST("/shipments/:id/track", csrfRequired, operateStore, h.handleTrackShipment)
		grp.GET("/shipments/:id/label", readStore, h.handleGetLabel)
		grp.POST("/shipments/:id/cancel", csrfRequired, operateStore, h.handleCancelShipment)
		grp.POST("/shipments/:id/cod-reconcile", csrfRequired, manageStore, h.handleReconcileCOD)

		grp.GET("/pickups", readStore, h.handleListPickups)
		grp.POST("/pickups", csrfRequired, operateStore, h.handleCreatePickup)
		grp.POST("/pickups/:pickupID/print", csrfRequired, readStore, h.handlePrintPickup)
	}
}

func (h *Handler) handleListProviders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"providers": h.svc.ListProviders()})
}

func (h *Handler) handleListLocalities(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, syncedAt, err := h.svc.ListLocalities(c.Request.Context(), c.Param("providerID"), ListLocalitiesFilter{
		Query:       c.Query("q"),
		Governorate: c.Query("governorate"),
		Limit:       limit,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"localities": items, "synced_at": syncedAt})
}

func (h *Handler) handleGetLocality(c *gin.Context) {
	lid, err := strconv.Atoi(c.Param("localityID"))
	if err != nil || lid <= 0 {
		writeError(c, http.StatusBadRequest, "invalid_input", "localityID must be a positive integer")
		return
	}
	loc, err := h.svc.GetLocality(c.Request.Context(), c.Param("providerID"), lid)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"locality": loc})
}

func (h *Handler) handleRefreshLocalities(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req struct {
		IntegrationID string `json:"integration_id"`
	}
	if c.Request.ContentLength > 0 {
		if !middleware.DecodeStrictJSON(c, &req) {
			return
		}
	}
	count, syncedAt, err := h.svc.RefreshLocalities(c.Request.Context(), sc, c.Param("providerID"), req.IntegrationID)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"synced_count": count, "synced_at": syncedAt})
}

func (h *Handler) handleListPickups(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	items, err := h.svc.ListPickupBatches(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"pickups": items})
}

func (h *Handler) handleCreatePickup(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req CreatePickupInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	batch, err := h.svc.CreatePickupBatch(c.Request.Context(), sc, req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"pickup": batch})
}

func (h *Handler) handlePrintPickup(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	link, err := h.svc.PrintPickupBatch(c.Request.Context(), sc, c.Param("pickupID"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"receipt_url": link})
}

func (h *Handler) handleListIntegrations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	items, err := h.svc.ListIntegrations(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"integrations": items})
}

func (h *Handler) handleCreateIntegration(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req CreateIntegrationInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	di, err := h.svc.CreateIntegration(c.Request.Context(), sc, req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"integration": di})
}

func (h *Handler) handleUpdateIntegration(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req UpdateIntegrationInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	di, err := h.svc.UpdateIntegration(c.Request.Context(), sc, c.Param("id"), req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integration": di})
}

func (h *Handler) handleTestConnection(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	di, res, err := h.svc.TestConnection(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integration": di, "result": gin.H{"ok": res.OK, "message": res.Message}})
}

func (h *Handler) handleDisconnectIntegration(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	di, err := h.svc.DisconnectIntegration(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integration": di})
}

func (h *Handler) handleDeleteIntegration(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	if err := h.svc.DeleteIntegration(c.Request.Context(), sc, c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *Handler) handleListShipments(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	var fromPtr, toPtr *time.Time
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_input", "from must be RFC3339 timestamp")
			return
		}
		fromPtr = &t
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_input", "to must be RFC3339 timestamp")
			return
		}
		toPtr = &t
	}
	items, meta, err := h.svc.ListShipments(c.Request.Context(), sc, ListShipmentsFilter{
		Query:      c.Query("q"),
		ProviderID: c.Query("provider_id"),
		Status:     c.Query("status"),
		CODStatus:  c.Query("cod_status"),
		OrderID:    c.Query("order_id"),
		From:       fromPtr,
		To:         toPtr,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"shipments": items, "pagination": meta})
}

func (h *Handler) handleGetShipment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	sh, err := h.svc.GetShipment(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"shipment": sh})
}

func (h *Handler) handleCreateShipment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req CreateShipmentInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	}
	sh, created, err := h.svc.CreateShipment(c.Request.Context(), sc, c.Param("orderID"), req)
	if err != nil {
		if sh.ID != "" {
			c.JSON(mapStatus(err), gin.H{
				"error":    gin.H{"code": mapCode(err), "message": SanitizeError(err.Error())},
				"shipment": sh,
			})
			return
		}
		handleError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"shipment": sh})
}

func (h *Handler) handleTrackShipment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	sh, err := h.svc.TrackShipment(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shipment": sh})
}

func (h *Handler) handleGetLabel(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	res, err := h.svc.GetLabel(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"label": gin.H{"url": res.URL, "content_type": res.ContentType}})
}

func (h *Handler) handleCancelShipment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	sh, err := h.svc.CancelShipment(c.Request.Context(), sc, c.Param("id"), req.Reason)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shipment": sh})
}

func (h *Handler) handleReconcileCOD(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req CODReconciliationInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	sh, applied, err := h.svc.ReconcileShipmentCOD(c.Request.Context(), sc, c.Param("id"), req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shipment": sh, "applied": applied})
}

func (h *Handler) handleWebhook(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWebhookBodyBytes+1))
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_input", "failed to read webhook body")
		return
	}
	if len(body) > maxWebhookBodyBytes {
		writeError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "webhook body too large")
		return
	}
	headers := make(map[string]string, len(c.Request.Header))
	for k, vals := range c.Request.Header {
		if len(vals) > 0 {
			headers[strings.ToLower(k)] = vals[0]
		}
	}
	// Fail-closed: no unsigned generic webhook processing is allowed.
	applied, err := h.svc.ProcessWebhook(c.Request.Context(), c.Param("providerID"), c.Param("integrationID"), "", WebhookRequest{
		Body:    body,
		Headers: headers,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"received": true, "applied_events": applied})
}

func mapStatus(err error) int {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrOrderIneligible):
		return http.StatusBadRequest
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, ErrInvalidSignature):
		return http.StatusUnauthorized
	case errors.Is(err, ErrUnsupportedOp), errors.Is(err, ErrProviderUnavailable):
		return http.StatusNotImplemented
	case errors.Is(err, ErrEncryptionMissing):
		return http.StatusServiceUnavailable
	case errors.Is(err, ErrProviderTransient):
		return http.StatusBadGateway
	case errors.Is(err, ErrProviderPermanent):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func mapCode(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrInvalidInput):
		return "invalid_input"
	case errors.Is(err, ErrOrderIneligible):
		return "order_ineligible"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, ErrInvalidSignature):
		return "invalid_signature"
	case errors.Is(err, ErrUnsupportedOp):
		return "unsupported_operation"
	case errors.Is(err, ErrProviderUnavailable):
		return "provider_unavailable"
	case errors.Is(err, ErrEncryptionMissing):
		return "encryption_unavailable"
	case errors.Is(err, ErrProviderTransient):
		return "provider_transient_error"
	case errors.Is(err, ErrProviderPermanent):
		return "provider_rejected"
	default:
		return "internal_error"
	}
}

func handleError(c *gin.Context, err error) {
	status := mapStatus(err)
	if status == http.StatusInternalServerError {
		writeError(c, status, "internal_error", "internal delivery error")
		return
	}
	writeError(c, status, mapCode(err), SanitizeError(err.Error()))
}

func writeError(c *gin.Context, status int, code, msg string) {
	c.JSON(status, gin.H{
		"error":      gin.H{"code": code, "message": msg},
		"request_id": middleware.RequestIDFromGin(c),
	})
}
