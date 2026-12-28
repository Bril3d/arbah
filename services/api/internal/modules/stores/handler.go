package stores

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/gin-gonic/gin"
)

type createStoreRequest struct {
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	CurrencyCode string `json:"currency_code"`
	TimeZone     string `json:"time_zone"`
}

type updateStoreRequest struct {
	Name         *string `json:"name"`
	Slug         *string `json:"slug"`
	CurrencyCode *string `json:"currency_code"`
	TimeZone     *string `json:"time_zone"`
}

type addMemberRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type acceptInvitationRequest struct {
	Token string `json:"token"`
}

type updateMemberRequest struct {
	Role string `json:"role"`
}

type registerDomainRequest struct {
	Domain string `json:"domain"`
}

type updateDomainRequest struct {
	IsPrimary              *bool `json:"is_primary"`
	RegenerateVerification bool  `json:"regenerate_verification"`
}

// HandlerConfig holds HTTP configuration for store, domain, and public resolution endpoints.
type HandlerConfig struct {
	SessionCookieName              string
	TrustedProxies                 []string
	ResolutionRateLimitPerMinute   int
	ResolutionRateLimitBurst       int
	MemberRateLimitPerMinute       int
	MemberRateLimitBurst           int
	DomainCreateRateLimitPerMinute int
	DomainCreateRateLimitBurst     int
}

// Handler exposes HTTP handlers for store management, memberships, custom domains,
// and public storefront resolution.
type Handler struct {
	svc                 *Service
	authn               middleware.SessionAuthenticator
	authz               middleware.StoreAuthorizer
	csrf                *middleware.CSRFManager
	verifyLimiter       *middleware.RateLimiter
	resolutionLimiter   *middleware.RateLimiter
	memberLimiter       *middleware.RateLimiter
	domainCreateLimiter *middleware.RateLimiter
	cookieName          string
	trustedProxies      []*net.IPNet
}

// NewHandler constructs a stores HTTP Handler.
func NewHandler(
	svc *Service,
	authn middleware.SessionAuthenticator,
	authz middleware.StoreAuthorizer,
	csrf *middleware.CSRFManager,
	verifyLimiter *middleware.RateLimiter,
	cfg HandlerConfig,
) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("stores: service must not be nil")
	}
	if authn == nil {
		return nil, errors.New("stores: authenticator must not be nil")
	}
	if authz == nil {
		return nil, errors.New("stores: authorizer must not be nil")
	}
	if csrf == nil {
		return nil, errors.New("stores: csrf manager must not be nil")
	}
	if verifyLimiter == nil {
		verifyLimiter = middleware.NewRateLimiter(10, 5)
	}
	resRPM, resBurst := cfg.ResolutionRateLimitPerMinute, cfg.ResolutionRateLimitBurst
	if resRPM <= 0 {
		resRPM = 120
	}
	if resBurst <= 0 {
		resBurst = 40
	}
	memRPM, memBurst := cfg.MemberRateLimitPerMinute, cfg.MemberRateLimitBurst
	if memRPM <= 0 {
		memRPM = 20
	}
	if memBurst <= 0 {
		memBurst = 10
	}
	domRPM, domBurst := cfg.DomainCreateRateLimitPerMinute, cfg.DomainCreateRateLimitBurst
	if domRPM <= 0 {
		domRPM = 15
	}
	if domBurst <= 0 {
		domBurst = 8
	}
	cookieName := strings.TrimSpace(cfg.SessionCookieName)
	if cookieName == "" {
		cookieName = "arbah_session"
	}
	proxyNets, err := ParseTrustedProxyNets(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	return &Handler{
		svc:                 svc,
		authn:               authn,
		authz:               authz,
		csrf:                csrf,
		verifyLimiter:       verifyLimiter,
		resolutionLimiter:   middleware.NewRateLimiter(resRPM, resBurst),
		memberLimiter:       middleware.NewRateLimiter(memRPM, memBurst),
		domainCreateLimiter: middleware.NewRateLimiter(domRPM, domBurst),
		cookieName:          cookieName,
		trustedProxies:      proxyNets,
	}, nil
}

// RegisterRoutes attaches store, membership, domain, and public resolution routes under /api/v1.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	v1.GET("/public/store-resolution", h.resolutionLimiter.Middleware(), h.handlePublicStoreResolution)

	authRequired := middleware.RequireAuth(h.authn, h.cookieName)
	csrfRequired := h.csrf.RequireValidCSRF()

	tenants := v1.Group("/tenants/:tenantID", authRequired)
	{
		tenants.GET("/stores", h.handleListTenantStores)
		tenants.POST("/stores", csrfRequired, h.handleCreateStore)
	}

	v1.POST("/invitations/accept", authRequired, csrfRequired, h.memberLimiter.Middleware(), h.handleAcceptInvitation)

	readStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreRead))
	manageStore := middleware.RequireStorePermission(h.authz, string(identity.PermStoreManage))

	storesGroup := v1.Group("/stores/:storeID", authRequired)
	{
		storesGroup.GET("", readStore, h.handleGetStore)
		storesGroup.PATCH("", csrfRequired, manageStore, h.handleUpdateStore)

		storesGroup.GET("/settings/locale", readStore, h.handleGetLocaleSettings)
		storesGroup.PATCH("/settings/locale", csrfRequired, manageStore, h.handleUpdateLocaleSettings)

		storesGroup.GET("/members", manageStore, h.handleListMembers)
		storesGroup.POST("/members", csrfRequired, manageStore, h.memberLimiter.Middleware(), h.handleAddMember)
		storesGroup.PATCH("/members/:userID", csrfRequired, manageStore, h.handleUpdateMember)
		storesGroup.DELETE("/members/:userID", csrfRequired, manageStore, h.handleRemoveMember)

		storesGroup.GET("/invitations", manageStore, h.handleListInvitations)
		storesGroup.POST("/invitations", csrfRequired, manageStore, h.memberLimiter.Middleware(), h.handleAddMember)
		storesGroup.DELETE("/invitations/:invitationID", csrfRequired, manageStore, h.handleRevokeInvitation)

		storesGroup.GET("/domains", manageStore, h.handleListDomains)
		storesGroup.POST("/domains", csrfRequired, manageStore, h.domainCreateLimiter.Middleware(), h.handleRegisterDomain)
		storesGroup.PATCH("/domains/:domainID", csrfRequired, manageStore, h.handleUpdateDomain)
		storesGroup.DELETE("/domains/:domainID", csrfRequired, manageStore, h.handleDeleteDomain)
		storesGroup.POST("/domains/:domainID/verify", csrfRequired, manageStore, h.verifyLimiter.Middleware(), h.handleVerifyDomain)
	}
}

func (h *Handler) handleListTenantStores(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	storesList, err := h.svc.ListStoresByTenant(c.Request.Context(), c.Param("tenantID"), principal.UserID)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stores":     storesList,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleCreateStore(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	var req createStoreRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	created, err := h.svc.CreateStoreInTenant(c.Request.Context(), c.Param("tenantID"), principal.UserID, CreateStoreInput{
		Name:         req.Name,
		Slug:         req.Slug,
		CurrencyCode: req.CurrencyCode,
		TimeZone:     req.TimeZone,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"store":      created,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetStore(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	st, err := h.svc.GetStore(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"store":      st,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateStore(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateStoreRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	updated, err := h.svc.UpdateStore(c.Request.Context(), sc, c.Param("storeID"), UpdateStoreInput{
		Name:         req.Name,
		Slug:         req.Slug,
		CurrencyCode: req.CurrencyCode,
		TimeZone:     req.TimeZone,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"store":      updated,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleGetLocaleSettings(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	settings, err := h.svc.GetStoreLocaleSettings(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"locale":     settings,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateLocaleSettings(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req UpdateLocaleSettingsInput
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	updated, err := h.svc.UpdateStoreLocaleSettings(c.Request.Context(), sc, c.Param("storeID"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"locale":     updated,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListMembers(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	members, err := h.svc.ListMembers(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"members":    members,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleAddMember(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req addMemberRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.AddMember(c.Request.Context(), sc, c.Param("storeID"), AddMemberInput{
		Email: req.Email,
		Role:  req.Role,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	// Uniform 202 response avoids disclosing whether the invited email has an account (AUD-002).
	c.JSON(http.StatusAccepted, gin.H{
		"status":       "invitation_pending",
		"message":      "Invitation created. The recipient must accept using their matching account.",
		"invitation":   res.Invitation,
		"invite_token": res.InviteToken,
		"request_id":   middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListInvitations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	invitations, err := h.svc.ListInvitations(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"invitations": invitations,
		"request_id":  middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRevokeInvitation(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	if err := h.svc.RevokeInvitation(c.Request.Context(), sc, c.Param("storeID"), c.Param("invitationID")); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "revoked",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleAcceptInvitation(c *gin.Context) {
	principal, ok := middleware.AuthPrincipalFromGin(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}

	var req acceptInvitationRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.AcceptInvitation(c.Request.Context(), principal.UserID, req.Token)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"membership": res,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateMember(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateMemberRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	member, err := h.svc.UpdateMemberRole(c.Request.Context(), sc, c.Param("storeID"), c.Param("userID"), UpdateMemberInput{
		Role: req.Role,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"member":     member,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRemoveMember(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	if err := h.svc.RemoveMember(c.Request.Context(), sc, c.Param("storeID"), c.Param("userID")); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "removed",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleListDomains(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	domains, err := h.svc.ListDomains(c.Request.Context(), sc, c.Param("storeID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"domains":    domains,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleRegisterDomain(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req registerDomainRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	res, err := h.svc.RegisterDomain(c.Request.Context(), sc, c.Param("storeID"), RegisterDomainInput{
		Domain: req.Domain,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"domain":     res.Domain,
		"challenge":  res.Challenge,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleUpdateDomain(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	var req updateDomainRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}

	updated, challenge, err := h.svc.UpdateDomain(c.Request.Context(), sc, c.Param("storeID"), c.Param("domainID"), UpdateDomainInput{
		IsPrimary:              req.IsPrimary,
		RegenerateVerification: req.RegenerateVerification,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}

	resp := gin.H{
		"domain":     updated,
		"request_id": middleware.RequestIDFromGin(c),
	}
	if challenge != nil {
		resp["challenge"] = challenge
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) handleDeleteDomain(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	if err := h.svc.DeleteDomain(c.Request.Context(), sc, c.Param("storeID"), c.Param("domainID")); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "deleted",
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handleVerifyDomain(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}

	verified, err := h.svc.VerifyDomain(c.Request.Context(), sc, c.Param("storeID"), c.Param("domainID"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"domain":     verified,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func (h *Handler) handlePublicStoreResolution(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "Host, X-Forwarded-Host")

	host, err := ExtractHostFromRequest(c.Request, h.trustedProxies)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		return
	}

	res, err := h.svc.ResolvePublicStore(c.Request.Context(), host)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			writeError(c, http.StatusBadRequest, "invalid_host", "valid Host header is required")
		case errors.Is(err, ErrNotFound):
			writeError(c, http.StatusNotFound, "store_not_found", "storefront not found")
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"store":      res,
		"request_id": middleware.RequestIDFromGin(c),
	})
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(c, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "requested resource not found")
	case errors.Is(err, ErrConflict):
		writeError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrVerificationExpired):
		writeError(c, http.StatusConflict, "verification_expired", "domain verification challenge has expired; regenerate verification token")
	case errors.Is(err, ErrVerificationConflict):
		writeError(c, http.StatusConflict, "verification_conflict", "domain verification state changed; regenerate or retry verification")
	case errors.Is(err, ErrVerificationTransient):
		writeError(c, http.StatusServiceUnavailable, "dns_verification_unavailable", "DNS lookup temporarily failed; please retry shortly")
	case errors.Is(err, ErrVerificationFailed):
		writeError(c, http.StatusUnprocessableEntity, "dns_verification_failed", "expected DNS TXT verification record was not found")
	default:
		writeError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}

func writeError(c *gin.Context, status int, code, message string) {
	middleware.WriteError(c, status, code, message)
}
