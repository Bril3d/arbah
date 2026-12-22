package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/gin-gonic/gin"
)

type stubAuthenticator struct {
	principal middleware.AuthPrincipal
	err       error
	seenToken string
}

func (s *stubAuthenticator) AuthenticateToken(_ context.Context, rawToken string) (middleware.AuthPrincipal, error) {
	s.seenToken = rawToken
	if s.err != nil {
		return middleware.AuthPrincipal{}, s.err
	}
	return s.principal, nil
}

type stubAuthorizer struct {
	storeCtx middleware.StoreContext
	err      error
	seenUser string
	seenPerm string
}

func (s *stubAuthorizer) AuthorizeStoreAccess(_ context.Context, userID, storeID, permission string) (middleware.StoreContext, error) {
	s.seenUser = userID
	s.seenPerm = permission
	if s.err != nil {
		return middleware.StoreContext{}, s.err
	}
	res := s.storeCtx
	res.StoreID = storeID
	res.UserID = userID
	return res, nil
}

func TestRequireAuthMiddleware(t *testing.T) {
	const cookieName = "arbah_session"

	t.Run("missing cookie returns 401", func(t *testing.T) {
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(&stubAuthenticator{}, cookieName))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("invalid or expired session returns 401", func(t *testing.T) {
		authn := &stubAuthenticator{err: errors.New("expired")}
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, cookieName))
		r.GET("/me", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.AddCookie(&http.Cookie{Name: cookieName, Value: "bad-token"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("valid session attaches trusted principal and ignores spoofed headers", func(t *testing.T) {
		authn := &stubAuthenticator{
			principal: middleware.AuthPrincipal{
				UserID:    "11111111-1111-4111-8111-111111111111",
				Email:     "alice@example.test",
				Name:      "Alice",
				SessionID: "22222222-2222-4222-8222-222222222222",
			},
		}

		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, cookieName))
		var gotGin, gotCtx middleware.AuthPrincipal
		r.GET("/me", func(c *gin.Context) {
			var ok1, ok2 bool
			gotGin, ok1 = middleware.AuthPrincipalFromGin(c)
			gotCtx, ok2 = middleware.AuthPrincipalFromContext(c.Request.Context())
			if !ok1 || !ok2 {
				c.Status(http.StatusInternalServerError)
				return
			}
			c.JSON(http.StatusOK, gin.H{"user_id": gotGin.UserID})
		})

		req := httptest.NewRequest(http.MethodGet, "/me?user_id=99999999-9999-4999-8999-999999999999", nil)
		req.Header.Set("X-User-ID", "99999999-9999-4999-8999-999999999999")
		req.AddCookie(&http.Cookie{Name: cookieName, Value: "valid-opaque-token"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if authn.seenToken != "valid-opaque-token" {
			t.Errorf("seenToken = %q, want valid-opaque-token", authn.seenToken)
		}
		if gotGin.UserID != "11111111-1111-4111-8111-111111111111" || gotCtx.UserID != gotGin.UserID {
			t.Errorf("principal mismatch: gin=%+v ctx=%+v", gotGin, gotCtx)
		}
	})
}

func TestRequireStorePermissionMiddleware(t *testing.T) {
	authn := &stubAuthenticator{
		principal: middleware.AuthPrincipal{
			UserID:    "11111111-1111-4111-8111-111111111111",
			SessionID: "22222222-2222-4222-8222-222222222222",
		},
	}
	storeID := "33333333-3333-4333-8333-333333333333"
	tenantID := "44444444-4444-4444-8444-444444444444"

	t.Run("forbidden when authorizer denies", func(t *testing.T) {
		authz := &stubAuthorizer{err: errors.New("not member")}
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, "arbah_session"))
		r.GET("/stores/:store_id/probe", middleware.RequireStorePermission(authz, "store:manage"), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/stores/"+storeID+"/probe", nil)
		req.AddCookie(&http.Cookie{Name: "arbah_session", Value: "tok"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("invalid store_id returns 400", func(t *testing.T) {
		authz := &stubAuthorizer{}
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, "arbah_session"))
		r.GET("/stores/:store_id/probe", middleware.RequireStorePermission(authz, "store:read"), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/stores/not-a-uuid/probe", nil)
		req.AddCookie(&http.Cookie{Name: "arbah_session", Value: "tok"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("authorized store attaches server-resolved tenant context", func(t *testing.T) {
		authz := &stubAuthorizer{
			storeCtx: middleware.StoreContext{
				TenantID: tenantID,
				Role:     "admin",
			},
		}
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, "arbah_session"))
		r.GET("/stores/:store_id/probe", middleware.RequireStorePermission(authz, "store:manage"), func(c *gin.Context) {
			sc, ok := middleware.StoreContextFromGin(c)
			if !ok {
				c.Status(http.StatusInternalServerError)
				return
			}
			c.JSON(http.StatusOK, sc)
		})

		req := httptest.NewRequest(http.MethodGet, "/stores/"+storeID+"/probe", nil)
		req.Header.Set("X-Tenant-ID", "99999999-9999-4999-8999-999999999999")
		req.AddCookie(&http.Cookie{Name: "arbah_session", Value: "tok"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var sc middleware.StoreContext
		if err := json.Unmarshal(rec.Body.Bytes(), &sc); err != nil {
			t.Fatalf("unmarshal StoreContext failed: %v", err)
		}
		if sc.TenantID != tenantID || sc.StoreID != storeID || sc.Role != "admin" {
			t.Errorf("unexpected StoreContext: %+v", sc)
		}
		if authz.seenUser != authn.principal.UserID || authz.seenPerm != "store:manage" {
			t.Errorf("authorizer saw user=%q perm=%q", authz.seenUser, authz.seenPerm)
		}
	})

	t.Run("supports :storeID route param alias", func(t *testing.T) {
		authz := &stubAuthorizer{
			storeCtx: middleware.StoreContext{
				TenantID: tenantID,
				Role:     "owner",
			},
		}
		r := gin.New()
		r.Use(middleware.RequestID(), middleware.RequireAuth(authn, "arbah_session"))
		r.GET("/stores/:storeID/probe", middleware.RequireStorePermission(authz, "store:read"), func(c *gin.Context) {
			sc, ok := middleware.StoreContextFromGin(c)
			if !ok {
				c.Status(http.StatusInternalServerError)
				return
			}
			c.JSON(http.StatusOK, sc)
		})

		req := httptest.NewRequest(http.MethodGet, "/stores/"+storeID+"/probe", nil)
		req.AddCookie(&http.Cookie{Name: "arbah_session", Value: "tok"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}
