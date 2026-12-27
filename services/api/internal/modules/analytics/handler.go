package analytics

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

// Handler exposes tenant-isolated merchant analytics routes under /api/v1/admin/analytics.
type Handler struct {
	svc           *Service
	authn         middleware.SessionAuthenticator
	authz         middleware.StoreAuthorizer
	sessionCookie string
}

// NewHandler constructs an analytics HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	sessionCookieName string,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("analytics: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("analytics: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("analytics: authorizer must not be nil")
	}
	cookie := strings.TrimSpace(sessionCookieName)
	if cookie == "" {
		cookie = "arbah_session"
	}
	return &Handler{
		svc:           svc,
		authn:         authn,
		authz:         authz,
		sessionCookie: cookie,
	}, nil
}

// RegisterRoutes mounts analytics routes requiring authentication and store:manage permission.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	authRequired := middleware.RequireAuth(h.authn, h.sessionCookie)
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	grp := v1.Group("/admin/analytics", authRequired, manageStore)
	{
		grp.GET("/overview", h.handleOverview)
		grp.GET("/revenue", h.handleRevenue)
		grp.GET("/cash-flow", h.handleCashFlow)
		grp.GET("/orders", h.handleOrders)
		grp.GET("/products", h.handleProducts)
		grp.GET("/inventory", h.handleInventory)
		grp.GET("/recent-activity", h.handleRecentActivity)
	}
}

func (h *Handler) handleOverview(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	compare := true
	if raw := strings.ToLower(strings.TrimSpace(c.Query("compare"))); raw == "false" || raw == "0" {
		compare = false
	}
	res, err := h.svc.GetOverview(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("from"), c.Query("to"), c.Query("low_stock_threshold"),
		compare,
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleRevenue(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetRevenueSeries(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("from"), c.Query("to"), c.Query("granularity"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleCashFlow(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetCashFlow(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("from"), c.Query("to"), c.Query("granularity"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleOrders(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetOrderAnalytics(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("from"), c.Query("to"), c.Query("granularity"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleProducts(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetProductPerformance(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("from"), c.Query("to"), c.Query("sort"), c.Query("page"), c.Query("limit"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleInventory(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetInventoryAnalytics(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("low_stock_threshold"), c.Query("filter"), c.Query("page"), c.Query("limit"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func (h *Handler) handleRecentActivity(c *gin.Context) {
	tenantID, userID, storeID, ok := extractStoreContext(c)
	if !ok {
		return
	}
	res, err := h.svc.GetRecentActivity(
		c.Request.Context(),
		tenantID, userID, storeID,
		c.Query("low_stock_threshold"), c.Query("limit"),
	)
	if err != nil {
		writeAnalyticsError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, res)
}

func extractStoreContext(c *gin.Context) (tenantID, userID, storeID string, ok bool) {
	user, uOk := middleware.AuthPrincipalFromGin(c)
	access, aOk := middleware.StoreContextFromGin(c)
	if !uOk || !aOk {
		writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication and store access required.")
		return "", "", "", false
	}
	return access.TenantID, user.UserID, access.StoreID, true
}

func writeAnalyticsError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		msg := strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
		msg = strings.ReplaceAll(msg, ErrInvalidInput.Error(), "")
		msg = strings.TrimSpace(msg)
		if msg == "" {
			msg = "Invalid analytics parameters."
		}
		writeError(c, http.StatusBadRequest, "invalid_input", msg)
	case errors.Is(err, ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "Store not found.")
	default:
		writeError(c, http.StatusInternalServerError, "internal_error", "Unable to compute analytics right now.")
	}
}

func writeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
		"request_id": middleware.RequestIDFromGin(c),
	})
}
