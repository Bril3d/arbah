package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	ginAuthPrincipalKey = "arbah.auth_principal"
	ginStoreContextKey  = "arbah.store_context"
	// StoreIDHeader is the optional header specifying the target store when not in a route parameter.
	StoreIDHeader = "X-Store-ID"
)

type authPrincipalContextKey struct{}
type storeContextKey struct{}

// AuthPrincipal represents the server-verified authenticated user and active session.
type AuthPrincipal struct {
	UserID          string
	Email           string
	Name            string
	SessionID       string
	EmailVerified   bool
	EmailVerifiedAt *time.Time
}

// SessionAuthenticator verifies an opaque session token and returns the associated principal.
type SessionAuthenticator interface {
	AuthenticateToken(ctx context.Context, rawToken string) (AuthPrincipal, error)
}

// StoreContext holds the server-verified tenant, store, user, and role authorization.
type StoreContext struct {
	TenantID string `json:"tenant_id"`
	StoreID  string `json:"store_id"`
	UserID   string `json:"user_id"`
	Role     string `json:"role"`
}

// StoreAuthorizer verifies store membership and role permission for userID and storeID.
type StoreAuthorizer interface {
	AuthorizeStoreAccess(ctx context.Context, userID, storeID, permission string) (StoreContext, error)
}

// RequireAuth validates the session cookie, loads the authenticated principal, and attaches it
// to both the Go request context and Gin context. Unauthenticated requests receive HTTP 401.
func RequireAuth(authn SessionAuthenticator, cookieName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn == nil {
			abortError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}

		rawToken, err := c.Cookie(cookieName)
		if err != nil || strings.TrimSpace(rawToken) == "" {
			abortError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}

		principal, err := authn.AuthenticateToken(c.Request.Context(), rawToken)
		if err != nil || principal.UserID == "" {
			abortError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}

		c.Set(ginAuthPrincipalKey, principal)
		ctx := context.WithValue(c.Request.Context(), authPrincipalContextKey{}, principal)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

// RequireStorePermission verifies the authenticated user's membership and role permission for
// the requested store (:store_id / :storeID route param or X-Store-ID header), attaching trusted StoreContext.
func RequireStorePermission(authz StoreAuthorizer, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := AuthPrincipalFromGin(c)
		if !ok || principal.UserID == "" {
			abortError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		if authz == nil {
			abortError(c, http.StatusForbidden, "forbidden", "access denied")
			return
		}

		rawStoreID := strings.TrimSpace(c.Param("store_id"))
		if rawStoreID == "" {
			rawStoreID = strings.TrimSpace(c.Param("storeID"))
		}
		if rawStoreID == "" {
			rawStoreID = strings.TrimSpace(c.GetHeader(StoreIDHeader))
		}
		storeID, valid := normalizeUUID(rawStoreID)
		if !valid {
			abortError(c, http.StatusBadRequest, "invalid_store_id", "valid store ID is required")
			return
		}

		sc, err := authz.AuthorizeStoreAccess(c.Request.Context(), principal.UserID, storeID, permission)
		if err != nil {
			abortError(c, http.StatusForbidden, "forbidden", "access denied")
			return
		}

		c.Set(ginStoreContextKey, sc)
		ctx := context.WithValue(c.Request.Context(), storeContextKey{}, sc)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

// AuthPrincipalFromContext retrieves the authenticated principal from ctx.
func AuthPrincipalFromContext(ctx context.Context) (AuthPrincipal, bool) {
	if ctx == nil {
		return AuthPrincipal{}, false
	}
	p, ok := ctx.Value(authPrincipalContextKey{}).(AuthPrincipal)
	return p, ok
}

// AuthPrincipalFromGin retrieves the authenticated principal from Gin's context.
func AuthPrincipalFromGin(c *gin.Context) (AuthPrincipal, bool) {
	if c == nil {
		return AuthPrincipal{}, false
	}
	if v, ok := c.Get(ginAuthPrincipalKey); ok {
		if p, ok := v.(AuthPrincipal); ok {
			return p, true
		}
	}
	return AuthPrincipalFromContext(c.Request.Context())
}

// StoreContextFromContext retrieves the verified store authorization context from ctx.
func StoreContextFromContext(ctx context.Context) (StoreContext, bool) {
	if ctx == nil {
		return StoreContext{}, false
	}
	sc, ok := ctx.Value(storeContextKey{}).(StoreContext)
	return sc, ok
}

// StoreContextFromGin retrieves the verified store authorization context from Gin's context.
func StoreContextFromGin(c *gin.Context) (StoreContext, bool) {
	if c == nil {
		return StoreContext{}, false
	}
	if v, ok := c.Get(ginStoreContextKey); ok {
		if sc, ok := v.(StoreContext); ok {
			return sc, true
		}
	}
	return StoreContextFromContext(c.Request.Context())
}

func abortError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
		"request_id": RequestIDFromGin(c),
	})
}

func normalizeUUID(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 36 || s == "00000000-0000-0000-0000-000000000000" {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
		default:
			isDigit := c >= '0' && c <= '9'
			isHex := c >= 'a' && c <= 'f'
			if !isDigit && !isHex {
				return "", false
			}
		}
	}
	return s, true
}
