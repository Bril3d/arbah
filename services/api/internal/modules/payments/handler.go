package payments

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	Note           string `json:"note"`
	IdempotencyKey string `json:"idempotency_key"`
}

type refundPaymentRequest struct {
	Amount         string `json:"amount"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

type recordReversalRequest struct {
	RelatedTransactionID string     `json:"related_transaction_id"`
	Amount               string     `json:"amount"`
	Reason               string     `json:"reason"`
	ProviderReference    string     `json:"provider_reference"`
	IdempotencyKey       string     `json:"idempotency_key"`
	OccurredAt           *time.Time `json:"occurred_at"`
}

type recordFeeRequest struct {
	Amount            string     `json:"amount"`
	ProviderReference string     `json:"provider_reference"`
	IdempotencyKey    string     `json:"idempotency_key"`
	Note              string     `json:"note"`
	OccurredAt        *time.Time `json:"occurred_at"`
}

type recordAdjustmentRequest struct {
	Direction      string     `json:"direction"`
	Amount         string     `json:"amount"`
	Reason         string     `json:"reason"`
	IdempotencyKey string     `json:"idempotency_key"`
	OccurredAt     *time.Time `json:"occurred_at"`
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
		pays.POST("/:id/reversals", csrfRequired, manageStore, h.handleRecordReversal)
		pays.POST("/:id/fees", csrfRequired, manageStore, h.handleRecordFee)
		pays.POST("/:id/adjustments", csrfRequired, manageStore, h.handleRecordAdjustment)
	}

	adminPays := v1.Group("/admin/payments", authRequired)
	{
		adminPays.GET("/transactions", manageStore, h.handleListTransactions)
		adminPays.GET("/transactions/:id", manageStore, h.handleGetTransaction)
		adminPays.GET("/reconciliation", manageStore, h.handleReconcileStore)
		adminPays.POST("/:id/confirm-cod-collection", csrfRequired, operateStore, h.handleConfirmCOD)
		adminPays.POST("/:id/refunds", csrfRequired, manageStore, h.handleRefundPayment)
		adminPays.POST("/:id/reversals", csrfRequired, manageStore, h.handleRecordReversal)
		adminPays.POST("/:id/fees", csrfRequired, manageStore, h.handleRecordFee)
		adminPays.POST("/:id/adjustments", csrfRequired, manageStore, h.handleRecordAdjustment)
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

	idempKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempKey == "" {
		idempKey = req.IdempotencyKey
	}
	p, err := h.svc.ConfirmCODCollection(c.Request.Context(), sc, c.Param("id"), ConfirmCODInput{
		Note:           req.Note,
		IdempotencyKey: idempKey,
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

	idempKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempKey == "" {
		idempKey = req.IdempotencyKey
	}
	p, err := h.svc.RefundPayment(c.Request.Context(), sc, c.Param("id"), RefundPaymentInput{
		Amount:         req.Amount,
		Reason:         req.Reason,
		IdempotencyKey: idempKey,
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

func (h *Handler) handleListTransactions(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	filter, ok := parseTransactionFilterQuery(c)
	if !ok {
		return
	}

	items, meta, err := h.svc.ListTransactions(c.Request.Context(), sc, filter)
	if err != nil {
		handleError(c, err)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"transactions": items,
		"pagination":   meta,
		"request_id":   middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetTransaction(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	txRec, err := h.svc.GetTransaction(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"transaction": txRec,
		"request_id":  middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRecordReversal(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req recordReversalRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	idempKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempKey == "" {
		idempKey = req.IdempotencyKey
	}

	txRec, replayed, err := h.svc.RecordReversal(c.Request.Context(), sc, c.Param("id"), RecordReversalInput{
		RelatedTransactionID: req.RelatedTransactionID,
		Amount:               req.Amount,
		Reason:               req.Reason,
		ProviderReference:    req.ProviderReference,
		IdempotencyKey:       idempKey,
		OccurredAt:           req.OccurredAt,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{
		"transaction": txRec,
		"replayed":    replayed,
		"request_id":  middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRecordFee(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req recordFeeRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	idempKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempKey == "" {
		idempKey = req.IdempotencyKey
	}

	txRec, replayed, err := h.svc.RecordFee(c.Request.Context(), sc, c.Param("id"), RecordFeeInput{
		Amount:            req.Amount,
		ProviderReference: req.ProviderReference,
		IdempotencyKey:    idempKey,
		Note:              req.Note,
		OccurredAt:        req.OccurredAt,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{
		"transaction": txRec,
		"replayed":    replayed,
		"request_id":  middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRecordAdjustment(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req recordAdjustmentRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	idempKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempKey == "" {
		idempKey = req.IdempotencyKey
	}

	txRec, replayed, err := h.svc.RecordAdjustment(c.Request.Context(), sc, c.Param("id"), RecordAdjustmentInput{
		Direction:      req.Direction,
		Amount:         req.Amount,
		Reason:         req.Reason,
		IdempotencyKey: idempKey,
		OccurredAt:     req.OccurredAt,
	})
	if err != nil {
		handleError(c, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{
		"transaction": txRec,
		"replayed":    replayed,
		"request_id":  middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleReconcileStore(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	report, err := h.svc.ReconcileStore(c.Request.Context(), sc)
	if err != nil {
		handleError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"reconciliation": report,
		"request_id":     middleware.RequestIDFromGin(c),
	})
}

func parseTransactionFilterQuery(c *gin.Context) (TransactionFilter, bool) {
	var page, limit int
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "page must be a positive integer")
			return TransactionFilter{}, false
		}
		page = n
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return TransactionFilter{}, false
		}
		limit = n
	}
	var fromPtr, toPtr *time.Time
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "from must be a valid RFC3339 timestamp")
			return TransactionFilter{}, false
		}
		u := t.UTC()
		fromPtr = &u
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			middleware.WriteError(c, http.StatusBadRequest, "invalid_input", "to must be a valid RFC3339 timestamp")
			return TransactionFilter{}, false
		}
		u := t.UTC()
		toPtr = &u
	}
	return TransactionFilter{
		Page:            page,
		Limit:           limit,
		PaymentID:       c.Query("payment_id"),
		OrderID:         c.Query("order_id"),
		TransactionType: c.Query("transaction_type"),
		Status:          c.Query("status"),
		Provider:        c.Query("provider"),
		From:            fromPtr,
		To:              toPtr,
	}, true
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
