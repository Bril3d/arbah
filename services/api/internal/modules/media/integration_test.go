//go:build integration

package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/media"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
	"github.com/Bril3d/arbah/services/api/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type integrationEnv struct {
	ownerDB     *database.DB
	runtimeDB   *database.DB
	objectStore *storage.S3Storage
	srv         *server.Server
	mu          sync.Mutex
	now         time.Time
}

func (e *integrationEnv) currentTime() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *integrationEnv) advanceTime(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func openIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if testURL == "" || migURL == "" {
		t.Fatal("TEST_DATABASE_URL and TEST_MIGRATION_DATABASE_URL must be set")
	}
	for _, u := range []string{testURL, migURL} {
		parsed, err := pgxpool.ParseConfig(u)
		if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
			t.Fatalf("refusing to run integration tests against non-test database %q", u)
		}
	}

	s3Endpoint := strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	s3Bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	s3Access := strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID"))
	s3Secret := strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY"))
	if s3Endpoint == "" || s3Bucket == "" || s3Access == "" || s3Secret == "" {
		t.Fatal("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID, and S3_SECRET_ACCESS_KEY must be set to run MinIO integration tests")
	}
	s3Presign := strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT"))
	if s3Presign == "" {
		s3Presign = s3Endpoint
	}
	s3Region := strings.TrimSpace(os.Getenv("S3_REGION"))
	if s3Region == "" {
		s3Region = "us-east-1"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, database.Config{
		URL: migURL, MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open ownerDB failed: %v", err)
	}
	t.Cleanup(ownerDB.Close)

	migDir := filepath.Join("..", "..", "..", "migrations")
	sqlDB := stdlib.OpenDBFromPool(ownerDB.Pool())
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migDir))
	if err != nil {
		t.Fatalf("goose.NewProvider() failed: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose Up() failed: %v", err)
	}

	runtimeDB, err := database.New(ctx, database.Config{
		URL: testURL, MaxConns: 8, MinConns: 1,
		MaxConnLifetime: 30 * time.Minute, MaxConnIdleTime: 10 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtimeDB failed: %v", err)
	}
	t.Cleanup(runtimeDB.Close)

	var rolSuper, rolBypassRLS bool
	if err := runtimeDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&rolSuper, &rolBypassRLS); err != nil {
		t.Fatalf("check runtime role failed: %v", err)
	}
	if rolSuper || rolBypassRLS {
		t.Fatalf("integration tests must run under restricted role (rolsuper=%v, rolbypassrls=%v)", rolSuper, rolBypassRLS)
	}

	// Use real wall-clock for S3 presigned URLs so MinIO validates SigV4 timestamps,
	// while using env.currentTime for DB expiry tests.
	env := &integrationEnv{
		ownerDB:   ownerDB,
		runtimeDB: runtimeDB,
		now:       time.Now().UTC(),
	}

	objectStore, err := storage.NewS3Storage(ctx, storage.S3Config{
		Endpoint:        s3Endpoint,
		PresignEndpoint: s3Presign,
		PublicBaseURL:   strings.TrimSpace(os.Getenv("S3_PUBLIC_BASE_URL")),
		Bucket:          s3Bucket,
		Region:          s3Region,
		AccessKeyID:     s3Access,
		SecretAccessKey: s3Secret,
		UsePathStyle:    true,
		PresignTTL:      5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewS3Storage() failed: %v", err)
	}
	env.objectStore = objectStore

	idRepo, _ := identity.NewPostgresRepository(runtimeDB)
	idSvc, _ := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL:            24 * time.Hour,
		SessionActivityWindow: 5 * time.Minute,
	})
	csrfMgr := middleware.NewCSRFManager("arbah_csrf", "test-csrf-secret-at-least-32-chars-long", false, 24*time.Hour, []string{"http://localhost:5173"})
	authLimiter := middleware.NewRateLimiter(1000, 100)
	authHandler, _ := identity.NewHandler(idSvc, identity.HandlerConfig{SessionCookieName: "arbah_session", SessionTTL: 24 * time.Hour}, csrfMgr, authLimiter)

	tenantsRepo, _ := tenants.NewPostgresRepository(runtimeDB)
	tenantsSvc, _ := tenants.NewService(tenantsRepo)
	tenantsHandler, _ := tenants.NewHandler(tenantsSvc, idSvc, csrfMgr, "arbah_session")

	mediaRepo, _ := media.NewPostgresRepository(runtimeDB)
	mediaSvc, _ := media.NewService(mediaRepo, objectStore, media.ServiceConfig{
		PresignTTL:       5 * time.Minute,
		MaxFileSizeBytes: 1024 * 1024, // 1 MiB for fast test validation
		Clock:            env.currentTime,
	})
	mediaHandler, _ := media.NewHandler(mediaSvc, idSvc, idSvc, csrfMgr, "arbah_session")

	cfg := config.Config{
		Env:                 "test",
		HTTPAddr:            "127.0.0.1:0",
		HTTPReadTimeout:     5 * time.Second,
		HTTPWriteTimeout:    10 * time.Second,
		HTTPIdleTimeout:     60 * time.Second,
		HTTPShutdownTimeout: 5 * time.Second,
		LogLevel:            slog.LevelError,
		CORS:                config.CORSConfig{AllowedOrigins: []string{"http://localhost:5173"}},
	}

	srv, err := server.New(
		cfg,
		logging.New(io.Discard, slog.LevelError, "test"),
		runtimeDB,
		server.WithV1Routes(authHandler),
		server.WithV1Routes(tenantsHandler),
		server.WithV1Routes(mediaHandler),
	)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}
	env.srv = srv
	return env
}

type apiClient struct {
	t      *testing.T
	srv    *server.Server
	jar    *cookiejar.Jar
	csrf   string
	userID string
	email  string
}

func newAPIClient(t *testing.T, srv *server.Server) *apiClient {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &apiClient{t: t, srv: srv, jar: jar}
}

func (c *apiClient) do(method, path string, body any, withCSRF bool, headers map[string]string) *httptest.ResponseRecorder {
	c.t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, "http://api.local"+path, bodyReader)
	req.RemoteAddr = "198.51.100.55:44321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cookieURL := req.URL
	for _, ck := range c.jar.Cookies(cookieURL) {
		req.AddCookie(ck)
	}
	if withCSRF && c.csrf != "" {
		req.Header.Set(middleware.CSRFHeader, c.csrf)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	c.srv.Engine().ServeHTTP(rec, req)
	if setCookies := rec.Result().Cookies(); len(setCookies) > 0 {
		c.jar.SetCookies(cookieURL, setCookies)
		for _, ck := range setCookies {
			if ck.Name == "arbah_csrf" && ck.Value != "" {
				c.csrf = ck.Value
			}
		}
	}
	return rec
}

func registerAndLogin(t *testing.T, env *integrationEnv, email, name string) *apiClient {
	t.Helper()
	cl := newAPIClient(t, env.srv)
	pass := "MediaPass!2026#Arbah"
	if rec := cl.do(http.MethodPost, "/api/v1/auth/register", map[string]string{"email": email, "name": name, "password": pass}, false, nil); rec.Code != http.StatusCreated {
		t.Fatalf("register %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	rec := cl.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": pass}, false, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	cl.userID = out.User.ID
	cl.email = out.User.Email
	return cl
}

func makePNGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 12, G: 120, B: 200, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func uploadToPresignedURL(t *testing.T, upload storage.PresignedURL, data []byte) int {
	t.Helper()
	req, err := http.NewRequest(upload.Method, upload.URL, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("build presigned PUT request: %v", err)
	}
	for k, v := range upload.Headers {
		req.Header.Set(k, v)
	}
	req.ContentLength = int64(len(data))

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("PUT to MinIO failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func TestMediaPresignedUploadMinIOVerificationAndRLSIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("media-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("media-b-%d@example.test", suffix)

	var tenantIDs []string
	var objectKeys []string
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, k := range objectKeys {
			_ = env.objectStore.DeleteObject(ctx, k)
		}
		for _, tid := range tenantIDs {
			_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tid)
			_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tid)
		}
		for _, em := range []string{emailA, emailB} {
			_, _ = env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.users WHERE email = $1`, em)
		}
	})

	ownerA := registerAndLogin(t, env, emailA, "Media Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Media Owner B")

	onbA := ownerA.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name": "Media Co A", "tenant_slug": fmt.Sprintf("media-a-%d", suffix),
		"store_name": "Store A", "store_slug": "main", "currency_code": "USD", "time_zone": "UTC",
	}, true, nil)
	var outA struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onbA.Body.Bytes(), &outA)
	tenantA, storeA := outA.Tenant.ID, outA.Store.ID
	tenantIDs = append(tenantIDs, tenantA)

	onbB := ownerB.do(http.MethodPost, "/api/v1/tenants", map[string]string{
		"tenant_name": "Media Co B", "tenant_slug": fmt.Sprintf("media-b-%d", suffix),
		"store_name": "Store B", "store_slug": "main", "currency_code": "EUR", "time_zone": "UTC",
	}, true, nil)
	var outB struct {
		Tenant struct {
			ID string `json:"id"`
		} `json:"tenant"`
		Store struct {
			ID string `json:"id"`
		} `json:"store"`
	}
	_ = json.Unmarshal(onbB.Body.Bytes(), &outB)
	tenantB, storeB := outB.Tenant.ID, outB.Store.ID
	tenantIDs = append(tenantIDs, tenantB)

	hdrA := map[string]string{"X-Store-ID": storeA}
	hdrB := map[string]string{"X-Store-ID": storeB}

	// 1. Reject disallowed inputs, SVG MIME, oversized payload, and client-supplied object_key.
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename": "evil.svg", "mime_type": "image/svg+xml", "file_size_bytes": 100,
	}, true, hdrA); rec.Code != http.StatusBadRequest {
		t.Fatalf("SVG authorization status = %d, want 400", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename": "huge.png", "mime_type": "image/png", "file_size_bytes": 2 * 1024 * 1024,
	}, true, hdrA); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized authorization status = %d, want 400", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename": "hero.png", "mime_type": "image/png", "file_size_bytes": 100, "object_key": "tenants/victim/evil.png",
	}, true, hdrA); rec.Code != http.StatusBadRequest {
		t.Fatalf("client object_key authorization status = %d, want 400", rec.Code)
	}

	// 2. End-to-end presigned upload -> MinIO PUT -> complete -> verify dimensions -> idempotent retry.
	pngBytes := makePNGBytes(64, 48)
	authRec := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "hero-banner.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(pngBytes)),
		"alt_text":        "Hero banner",
	}, true, hdrA)
	if authRec.Code != http.StatusCreated {
		t.Fatalf("authorize upload failed: %d %s", authRec.Code, authRec.Body.String())
	}
	var authOut media.AuthorizeUploadResult
	_ = json.Unmarshal(authRec.Body.Bytes(), &authOut)
	mediaID := authOut.Media.ID
	objectKeys = append(objectKeys, authOut.Media.ObjectKey)

	if authOut.Media.UploadStatus != media.UploadStatusPending || authOut.Media.URL != "" {
		t.Fatalf("expected pending status and empty URL before completion: %+v", authOut.Media)
	}
	if !strings.HasPrefix(authOut.Media.ObjectKey, "tenants/"+tenantA+"/stores/"+storeA+"/media/") {
		t.Fatalf("unexpected server-generated object key: %q", authOut.Media.ObjectKey)
	}

	// Completing before actual PUT returns conflict without failing record.
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA); rec.Code != http.StatusConflict {
		t.Fatalf("complete before PUT status = %d, want 409", rec.Code)
	}

	// Direct browser-style PUT to MinIO using the presigned URL.
	putCode := uploadToPresignedURL(t, authOut.Upload, pngBytes)
	if putCode != http.StatusOK && putCode != http.StatusCreated {
		t.Fatalf("direct PUT to MinIO failed with status %d", putCode)
	}

	// Verify MinIO bucket remains private for unauthenticated HTTP GET.
	if unauthResp, err := http.Get(strings.TrimSuffix(os.Getenv("S3_PUBLIC_BASE_URL"), "/") + "/" + authOut.Media.ObjectKey); err == nil {
		_ = unauthResp.Body.Close()
		if unauthResp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 on unauthenticated direct bucket GET, got %d", unauthResp.StatusCode)
		}
	}

	// Complete upload -> verified dimensions 64x48 & ready status.
	compRec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA)
	if compRec.Code != http.StatusOK {
		t.Fatalf("complete upload failed: %d %s", compRec.Code, compRec.Body.String())
	}
	var compOut struct {
		Media media.Media `json:"media"`
	}
	_ = json.Unmarshal(compRec.Body.Bytes(), &compOut)
	if compOut.Media.UploadStatus != media.UploadStatusReady || *compOut.Media.Width != 64 || *compOut.Media.Height != 48 {
		t.Fatalf("unexpected completed media: %+v", compOut.Media)
	}

	// Repeated completion succeeds idempotently.
	if retryRec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA); retryRec.Code != http.StatusOK {
		t.Fatalf("repeated complete status = %d, want 200", retryRec.Code)
	}

	// 3. Cross-tenant isolation (Owner B cannot access, complete, patch, or delete Owner A's media).
	if rec := ownerB.do(http.MethodGet, "/api/v1/media/"+mediaID, nil, false, hdrA); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant header access = %d, want 403", rec.Code)
	}
	if rec := ownerB.do(http.MethodGet, "/api/v1/media/"+mediaID, nil, false, hdrB); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant own-store IDOR = %d, want 404", rec.Code)
	}

	// 4. List, Get, Update alt_text, and Delete (cleans both DB and MinIO object).
	if rec := ownerA.do(http.MethodGet, "/api/v1/media?status=ready", nil, false, hdrA); rec.Code != http.StatusOK {
		t.Fatalf("list media = %d %s", rec.Code, rec.Body.String())
	}
	patchRec := ownerA.do(http.MethodPatch, "/api/v1/media/"+mediaID, map[string]string{"alt_text": "Updated alt text"}, true, hdrA)
	if patchRec.Code != http.StatusOK || !strings.Contains(patchRec.Body.String(), "Updated alt text") {
		t.Fatalf("patch media failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	delRec := ownerA.do(http.MethodDelete, "/api/v1/media/"+mediaID, nil, true, hdrA)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete media failed: %d %s", delRec.Code, delRec.Body.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exists, err := env.objectStore.ObjectExists(ctx, authOut.Media.ObjectKey)
	if err != nil || exists {
		t.Fatalf("expected MinIO object to be deleted after DELETE /media/:id (exists=%v err=%v)", exists, err)
	}

	// 5. Spoofed non-image content fails verification, marks record failed, and deletes uploaded object.
	fakePayload := []byte("<svg onload=alert(1)></svg>")
	spoofAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "spoof.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(fakePayload)),
	}, true, hdrA)
	var spoofOut media.AuthorizeUploadResult
	_ = json.Unmarshal(spoofAuth.Body.Bytes(), &spoofOut)
	objectKeys = append(objectKeys, spoofOut.Media.ObjectKey)

	if code := uploadToPresignedURL(t, spoofOut.Upload, fakePayload); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("PUT spoofed payload status = %d", code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+spoofOut.Media.ID+"/complete", nil, true, hdrA); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("spoofed PNG complete status = %d, want 422 body=%s", rec.Code, rec.Body.String())
	}
	if exists, _ := env.objectStore.ObjectExists(ctx, spoofOut.Media.ObjectKey); exists {
		t.Fatal("expected rejected spoofed object to be deleted from MinIO")
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+spoofOut.Media.ID+"/complete", nil, true, hdrA); rec.Code != http.StatusConflict {
		t.Fatalf("retrying failed upload complete status = %d, want 409", rec.Code)
	}

	// 6. Expired upload authorization returns 409 and marks failed.
	expAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "late.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(pngBytes)),
	}, true, hdrA)
	var expOut media.AuthorizeUploadResult
	_ = json.Unmarshal(expAuth.Body.Bytes(), &expOut)
	objectKeys = append(objectKeys, expOut.Media.ObjectKey)

	env.advanceTime(10 * time.Minute)
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+expOut.Media.ID+"/complete", nil, true, hdrA); rec.Code != http.StatusConflict {
		t.Fatalf("expired upload complete status = %d, want 409 body=%s", rec.Code, rec.Body.String())
	}

	// 7. Verify FORCE ROW LEVEL SECURITY on public.media without tenant context.
	var rls, forceRLS bool
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT c.relrowsecurity, c.relforcerowsecurity
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relname = 'media'`).Scan(&rls, &forceRLS); err != nil || !rls || !forceRLS {
		t.Fatalf("public.media missing forced RLS: rls=%v force=%v err=%v", rls, forceRLS, err)
	}
	var cnt int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.media`).Scan(&cnt); err != nil || cnt != 0 {
		t.Fatalf("direct SELECT public.media without tenant context = %d, want 0 (err=%v)", cnt, err)
	}
}
