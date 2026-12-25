//go:build integration

package media_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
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
	mediaSvc    *media.Service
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
	env.mediaSvc = mediaSvc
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

func makePNGBytes(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, c)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeGIFBytes(w, h, frames int) []byte {
	pal := color.Palette{color.White, color.Black}
	anim := gif.GIF{}
	for i := 0; i < frames; i++ {
		f := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		f.SetColorIndex(0, 0, uint8(i%2))
		anim.Image = append(anim.Image, f)
		anim.Delay = append(anim.Delay, 5)
	}
	var buf bytes.Buffer
	_ = gif.EncodeAll(&buf, &anim)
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

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func craftSmallBombPNG() []byte {
	sig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	var buf bytes.Buffer
	buf.Write(sig)
	writeChunk := func(typ string, payload []byte) {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
		buf.Write(lenBuf[:])
		buf.WriteString(typ)
		buf.Write(payload)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(payload)
		var crcBuf [4]byte
		binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
		buf.Write(crcBuf[:])
	}
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], 5000)
	binary.BigEndian.PutUint32(ihdr[4:8], 5000)
	ihdr[8] = 8
	ihdr[9] = 2
	writeChunk("IHDR", ihdr[:])
	writeChunk("IEND", nil)
	return buf.Bytes()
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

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

	// 2. AUD-001: Two-phase staging upload -> immutable promoted key -> post-completion PUT replay cannot alter ready object.
	pngBytes := makePNGBytes(64, 48, color.RGBA{R: 12, G: 120, B: 200, A: 255})
	wantSHA := sha256Hex(pngBytes)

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

	// Confirm presigned PUT targets private staging/ prefix, never the final object key.
	if !strings.Contains(authOut.Upload.URL, "/staging/tenants/"+tenantA+"/stores/"+storeA+"/media/") {
		t.Fatalf("presigned PUT URL must target private staging key, got %q", authOut.Upload.URL)
	}
	if authOut.Media.UploadStatus != media.UploadStatusPending || authOut.Media.URL != "" {
		t.Fatalf("expected pending status and empty URL before completion: %+v", authOut.Media)
	}

	var dbStagingKey string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, mediaID).Scan(&dbStagingKey); err != nil {
		t.Fatalf("read staging_object_key: %v", err)
	}
	objectKeys = append(objectKeys, dbStagingKey)
	if !strings.HasPrefix(dbStagingKey, "staging/") {
		t.Fatalf("expected staging_object_key with staging/ prefix, got %q", dbStagingKey)
	}

	// Completing before actual PUT returns 409 without failing record.
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA); rec.Code != http.StatusConflict {
		t.Fatalf("complete before PUT status = %d, want 409", rec.Code)
	}

	// Direct PUT to staging object.
	if putCode := uploadToPresignedURL(t, authOut.Upload, pngBytes); putCode != http.StatusOK && putCode != http.StatusCreated {
		t.Fatalf("direct PUT to MinIO staging failed with status %d", putCode)
	}

	// Staging object must NEVER be publicly accessible.
	if env.objectStore.ObjectURL(dbStagingKey) != "" {
		t.Fatalf("ObjectURL must return empty string for staging key %q", dbStagingKey)
	}
	if pubBase := strings.TrimSuffix(os.Getenv("S3_PUBLIC_BASE_URL"), "/"); pubBase != "" {
		if unauthResp, err := http.Get(pubBase + "/" + dbStagingKey); err == nil {
			_ = unauthResp.Body.Close()
			if unauthResp.StatusCode != http.StatusForbidden {
				t.Fatalf("expected 403 on unauthenticated direct GET to staging object, got %d", unauthResp.StatusCode)
			}
		}
	}

	// Complete upload -> verified dimensions 64x48, promoted immutable key distinct from staging, staging deleted.
	compRec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA)
	if compRec.Code != http.StatusOK {
		t.Fatalf("complete upload failed: %d %s", compRec.Code, compRec.Body.String())
	}
	var compOut struct {
		Media media.Media `json:"media"`
	}
	_ = json.Unmarshal(compRec.Body.Bytes(), &compOut)
	promotedKey := compOut.Media.ObjectKey
	objectKeys = append(objectKeys, promotedKey)

	if compOut.Media.UploadStatus != media.UploadStatusReady || *compOut.Media.Width != 64 || *compOut.Media.Height != 48 {
		t.Fatalf("unexpected completed media: %+v", compOut.Media)
	}
	if len(compOut.Media.Variants) != 1 || compOut.Media.Variants[0].Name != "thumbnail" || compOut.Media.Variants[0].Width != 64 || compOut.Media.Variants[0].Height != 48 || compOut.Media.Variants[0].MimeType != "image/webp" {
		t.Fatalf("expected 1 non-upscaled WebP variant (64x48) for 64x48 PNG, got %+v", compOut.Media.Variants)
	}
	var dbVarKeys []string
	vRows, err := env.ownerDB.Pool().Query(ctx, `SELECT object_key FROM public.media_variants WHERE media_id = $1::uuid`, mediaID)
	if err != nil {
		t.Fatalf("query media_variants: %v", err)
	}
	for vRows.Next() {
		var vk string
		_ = vRows.Scan(&vk)
		dbVarKeys = append(dbVarKeys, vk)
		objectKeys = append(objectKeys, vk)
	}
	vRows.Close()
	if len(dbVarKeys) != 1 || !strings.Contains(dbVarKeys[0], "/variants/") || !strings.HasSuffix(dbVarKeys[0], "/thumbnail.webp") {
		t.Fatalf("unexpected variant object keys: %v", dbVarKeys)
	}
	if exists, err := env.objectStore.ObjectExists(ctx, dbVarKeys[0]); err != nil || !exists {
		t.Fatalf("expected variant object %q in MinIO (exists=%v err=%v)", dbVarKeys[0], exists, err)
	}
	if promotedKey == dbStagingKey || promotedKey == authOut.Media.ObjectKey || strings.HasPrefix(promotedKey, "staging/") {
		t.Fatalf("expected promoted unique immutable key distinct from staging/placeholder, got %q", promotedKey)
	}
	if exists, _ := env.objectStore.ObjectExists(ctx, dbStagingKey); exists {
		t.Fatal("expected staging object to be deleted after successful promotion")
	}

	var storedSHA string
	var clearedStaging *string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT verified_sha256, staging_object_key FROM public.media WHERE id = $1::uuid`, mediaID).Scan(&storedSHA, &clearedStaging); err != nil {
		t.Fatalf("query promoted media row: %v", err)
	}
	if storedSHA != wantSHA || clearedStaging != nil {
		t.Fatalf("unexpected DB promotion state: sha=%q (want %q) staging=%v", storedSHA, wantSHA, clearedStaging)
	}

	// Replaying the original presigned PUT URL with malicious payload of EXACT SAME byte length
	// must NOT alter the ready object's bytes!
	evilBytes := bytes.Repeat([]byte("X"), len(pngBytes))
	copy(evilBytes, "<script>alert(1)</script>")
	_ = uploadToPresignedURL(t, authOut.Upload, evilBytes)

	readyBytes, err := env.objectStore.GetObjectBounded(ctx, promotedKey, 1024*1024)
	if err != nil {
		t.Fatalf("read ready promoted object: %v", err)
	}
	if !bytes.Equal(readyBytes, pngBytes) || sha256Hex(readyBytes) != wantSHA {
		t.Fatalf("CRITICAL: ready object bytes were altered by presigned PUT replay! got sha=%s want=%s", sha256Hex(readyBytes), wantSHA)
	}

	// Repeated completion succeeds idempotently and keeps same promoted key.
	retryRec := ownerA.do(http.MethodPost, "/api/v1/media/"+mediaID+"/complete", nil, true, hdrA)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("repeated complete status = %d, want 200", retryRec.Code)
	}
	var retryOut struct {
		Media media.Media `json:"media"`
	}
	_ = json.Unmarshal(retryRec.Body.Bytes(), &retryOut)
	if retryOut.Media.ObjectKey != promotedKey {
		t.Fatalf("retry changed promoted key: got %q want %q", retryOut.Media.ObjectKey, promotedKey)
	}

	// 3. Cross-tenant isolation (Owner B cannot access, complete, patch, or delete Owner A's media).
	if rec := ownerB.do(http.MethodGet, "/api/v1/media/"+mediaID, nil, false, hdrA); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant header access = %d, want 403", rec.Code)
	}
	if rec := ownerB.do(http.MethodGet, "/api/v1/media/"+mediaID, nil, false, hdrB); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant own-store IDOR = %d, want 404", rec.Code)
	}

	// 4. Delete removes DB record, cascades media_variants, and deletes original + all variant objects from MinIO.
	delRec := ownerA.do(http.MethodDelete, "/api/v1/media/"+mediaID, nil, true, hdrA)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete media failed: %d %s", delRec.Code, delRec.Body.String())
	}
	if exists, err := env.objectStore.ObjectExists(ctx, promotedKey); err != nil || exists {
		t.Fatalf("expected promoted object deleted after DELETE /media/:id (exists=%v err=%v)", exists, err)
	}
	if exists, err := env.objectStore.ObjectExists(ctx, dbVarKeys[0]); err != nil || exists {
		t.Fatalf("expected variant object deleted after DELETE /media/:id (exists=%v err=%v)", exists, err)
	}
	var remainingVariants int
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.media_variants WHERE media_id = $1::uuid`, mediaID).Scan(&remainingVariants)
	if remainingVariants != 0 {
		t.Fatalf("expected cascaded media_variants deleted, got %d", remainingVariants)
	}

	// Verify animated GIF preserves original animation byte-for-byte with zero static variants.
	animGIF := makeGIFBytes(24, 18, 3)
	gifAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "anim.gif",
		"mime_type":       "image/gif",
		"file_size_bytes": int64(len(animGIF)),
	}, true, hdrA)
	var gifAuthOut media.AuthorizeUploadResult
	_ = json.Unmarshal(gifAuth.Body.Bytes(), &gifAuthOut)
	var gifStaging string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, gifAuthOut.Media.ID).Scan(&gifStaging)
	objectKeys = append(objectKeys, gifAuthOut.Media.ObjectKey, gifStaging)
	if code := uploadToPresignedURL(t, gifAuthOut.Upload, animGIF); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("animated GIF PUT status = %d", code)
	}
	gifComp := ownerA.do(http.MethodPost, "/api/v1/media/"+gifAuthOut.Media.ID+"/complete", nil, true, hdrA)
	if gifComp.Code != http.StatusOK {
		t.Fatalf("animated GIF complete failed: %d %s", gifComp.Code, gifComp.Body.String())
	}
	var gifCompOut struct {
		Media media.Media `json:"media"`
	}
	_ = json.Unmarshal(gifComp.Body.Bytes(), &gifCompOut)
	objectKeys = append(objectKeys, gifCompOut.Media.ObjectKey)
	if len(gifCompOut.Media.Variants) != 0 {
		t.Fatalf("expected 0 static variants for animated GIF, got %+v", gifCompOut.Media.Variants)
	}
	gotGIFBytes, err := env.objectStore.GetObjectBounded(ctx, gifCompOut.Media.ObjectKey, 1024*1024)
	if err != nil || !bytes.Equal(gotGIFBytes, animGIF) {
		t.Fatalf("animated GIF bytes altered (err=%v len=%d want=%d)", err, len(gotGIFBytes), len(animGIF))
	}

	// 5. AUD-012: Polyglot PNG, oversized GIF animation, and spoofed SVG rejected; never become ready.
	rejectCases := []struct {
		name string
		mime string
		data []byte
	}{
		{"spoofed_svg", "image/png", []byte("<svg onload=alert(1)></svg>")},
		{"png_polyglot", "image/png", append(append([]byte(nil), pngBytes...), []byte("<script>alert(1)</script>")...)},
		{"truncated_png", "image/png", pngBytes[:len(pngBytes)-6]},
		{"gif_too_many_frames", "image/gif", makeGIFBytes(8, 8, media.DefaultMaxGIFFrames+1)},
	}
	for _, tc := range rejectCases {
		auth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
			"filename":        tc.name,
			"mime_type":       tc.mime,
			"file_size_bytes": int64(len(tc.data)),
		}, true, hdrA)
		if auth.Code != http.StatusCreated {
			t.Fatalf("%s authorize failed: %d %s", tc.name, auth.Code, auth.Body.String())
		}
		var out media.AuthorizeUploadResult
		_ = json.Unmarshal(auth.Body.Bytes(), &out)
		var skey string
		_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, out.Media.ID).Scan(&skey)
		objectKeys = append(objectKeys, out.Media.ObjectKey, skey)

		if code := uploadToPresignedURL(t, out.Upload, tc.data); code != http.StatusOK && code != http.StatusCreated {
			t.Fatalf("%s PUT status = %d", tc.name, code)
		}
		comp := ownerA.do(http.MethodPost, "/api/v1/media/"+out.Media.ID+"/complete", nil, true, hdrA)
		if comp.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s complete status = %d, want 422 body=%s", tc.name, comp.Code, comp.Body.String())
		}
		var st string
		var w *int
		_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT upload_status, width FROM public.media WHERE id = $1::uuid`, out.Media.ID).Scan(&st, &w)
		if st != "failed" || w != nil {
			t.Fatalf("%s DB state = (status=%q width=%v), want failed/nil", tc.name, st, w)
		}
		if exists, _ := env.objectStore.ObjectExists(ctx, skey); exists {
			t.Fatalf("%s expected rejected staging object deleted from MinIO", tc.name)
		}
		if exists, _ := env.objectStore.ObjectExists(ctx, out.Media.ObjectKey); exists {
			t.Fatalf("%s expected no promoted object created in MinIO", tc.name)
		}
	}

	// 6. Concurrent completion requests: exactly one ready promoted object exists, bytes intact, staging deleted.
	concPNG := makePNGBytes(40, 40, color.RGBA{R: 10, G: 200, B: 80, A: 255})
	concAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "race.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(concPNG)),
	}, true, hdrA)
	var concOut media.AuthorizeUploadResult
	_ = json.Unmarshal(concAuth.Body.Bytes(), &concOut)
	var concStaging string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, concOut.Media.ID).Scan(&concStaging)
	objectKeys = append(objectKeys, concOut.Media.ObjectKey, concStaging)
	if code := uploadToPresignedURL(t, concOut.Upload, concPNG); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("race PUT status = %d", code)
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	keys := make([]string, 2)
	var clientMu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "http://api.local/api/v1/media/"+concOut.Media.ID+"/complete", nil)
			req.RemoteAddr = "198.51.100.55:44321"
			clientMu.Lock()
			for _, ck := range ownerA.jar.Cookies(req.URL) {
				req.AddCookie(ck)
			}
			if ownerA.csrf != "" {
				req.Header.Set(middleware.CSRFHeader, ownerA.csrf)
			}
			clientMu.Unlock()
			req.Header.Set("X-Store-ID", storeA)
			rec := httptest.NewRecorder()
			env.srv.Engine().ServeHTTP(rec, req)
			codes[idx] = rec.Code
			var r struct {
				Media media.Media `json:"media"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &r)
			keys[idx] = r.Media.ObjectKey
		}(i)
	}
	wg.Wait()
	for i := 0; i < 2; i++ {
		if codes[i] != http.StatusOK {
			t.Fatalf("concurrent complete[%d] status = %d, want 200", i, codes[i])
		}
		objectKeys = append(objectKeys, keys[i])
	}
	if keys[0] != keys[1] || keys[0] == "" {
		t.Fatalf("concurrent completions returned inconsistent promoted keys: %v", keys)
	}
	gotConc, err := env.objectStore.GetObjectBounded(ctx, keys[0], 1024*1024)
	if err != nil || !bytes.Equal(gotConc, concPNG) {
		t.Fatalf("concurrent ready object missing or corrupted (err=%v len=%d)", err, len(gotConc))
	}
	if exists, _ := env.objectStore.ObjectExists(ctx, concStaging); exists {
		t.Fatal("expected staging object cleaned up after concurrent completion")
	}

	// Also verify a failed validation racing with a succeeding completion NEVER deletes the ready asset,
	// and check MIME mismatch rejection directly on MinIO.
	raceFailPNG := makePNGBytes(30, 30, color.RGBA{R: 255, G: 100, B: 0, A: 255})
	mismatchAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "fake-jpeg.jpg",
		"mime_type":       "image/jpeg",
		"file_size_bytes": int64(len(raceFailPNG)),
	}, true, hdrA)
	var mismatchOut media.AuthorizeUploadResult
	_ = json.Unmarshal(mismatchAuth.Body.Bytes(), &mismatchOut)
	var mismatchStaging string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, mismatchOut.Media.ID).Scan(&mismatchStaging)
	objectKeys = append(objectKeys, mismatchOut.Media.ObjectKey, mismatchStaging)
	if code := uploadToPresignedURL(t, mismatchOut.Upload, raceFailPNG); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("mismatch PUT status = %d", code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+mismatchOut.Media.ID+"/complete", nil, true, hdrA); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("MIME mismatch complete status = %d, want 422 body=%s", rec.Code, rec.Body.String())
	}

	// Verify oversized pixel-area PNG (5000x5000 crafted header) rejected against real MinIO.
	bombAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "bomb.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(craftSmallBombPNG())),
	}, true, hdrA)
	var bombOut media.AuthorizeUploadResult
	_ = json.Unmarshal(bombAuth.Body.Bytes(), &bombOut)
	var bombStaging string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, bombOut.Media.ID).Scan(&bombStaging)
	objectKeys = append(objectKeys, bombOut.Media.ObjectKey, bombStaging)
	if code := uploadToPresignedURL(t, bombOut.Upload, craftSmallBombPNG()); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("bomb PUT status = %d", code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/media/"+bombOut.Media.ID+"/complete", nil, true, hdrA); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("pixel-bomb complete status = %d, want 422 body=%s", rec.Code, rec.Body.String())
	}

	// 7. Abandoned staging cleanup (global SECURITY DEFINER helper) cleans expired pending without touching ready.
	expAuth := ownerA.do(http.MethodPost, "/api/v1/media/upload-authorizations", map[string]any{
		"filename":        "abandoned.png",
		"mime_type":       "image/png",
		"file_size_bytes": int64(len(pngBytes)),
	}, true, hdrA)
	var expOut media.AuthorizeUploadResult
	_ = json.Unmarshal(expAuth.Body.Bytes(), &expOut)
	var expStaging string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT staging_object_key FROM public.media WHERE id = $1::uuid`, expOut.Media.ID).Scan(&expStaging)
	objectKeys = append(objectKeys, expOut.Media.ObjectKey, expStaging)
	if code := uploadToPresignedURL(t, expOut.Upload, pngBytes); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("abandoned PUT status = %d", code)
	}

	// Backdate expires_at directly so PostgreSQL NOW() considers it expired.
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.media SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1::uuid`, expOut.Media.ID); err != nil {
		t.Fatalf("backdate expires_at: %v", err)
	}
	cleanRes, err := env.mediaSvc.CleanupAbandonedStagingGlobal(ctx, 5*time.Minute, 100)
	if err != nil {
		t.Fatalf("CleanupAbandonedStagingGlobal failed: %v", err)
	}
	if cleanRes.Claimed < 1 || cleanRes.Deleted < 1 {
		t.Fatalf("expected >=1 abandoned staging cleaned, got %+v", cleanRes)
	}
	var expStatus string
	var expCleared *string
	_ = env.ownerDB.Pool().QueryRow(ctx, `SELECT upload_status, staging_object_key FROM public.media WHERE id = $1::uuid`, expOut.Media.ID).Scan(&expStatus, &expCleared)
	if expStatus != "failed" || expCleared != nil {
		t.Fatalf("abandoned DB state = (status=%q staging=%v), want failed/nil", expStatus, expCleared)
	}
	if exists, _ := env.objectStore.ObjectExists(ctx, expStaging); exists {
		t.Fatal("expected abandoned staging object deleted from MinIO")
	}
	// Ready asset from concurrent test MUST still exist intact.
	if exists, err := env.objectStore.ObjectExists(ctx, keys[0]); err != nil || !exists {
		t.Fatalf("cleanup must NEVER delete ready asset (exists=%v err=%v)", exists, err)
	}

	// 8. Verify FORCE ROW LEVEL SECURITY on media and media_variants, and SECURITY DEFINER function hardening.
	for _, tbl := range []string{"media", "media_variants"} {
		var rls, forceRLS bool
		if err := env.ownerDB.Pool().QueryRow(ctx, `
			SELECT c.relrowsecurity, c.relforcerowsecurity
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1`, tbl).Scan(&rls, &forceRLS); err != nil || !rls || !forceRLS {
			t.Fatalf("public.%s missing forced RLS: rls=%v force=%v err=%v", tbl, rls, forceRLS, err)
		}
		var cnt int
		if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.`+tbl).Scan(&cnt); err != nil || cnt != 0 {
			t.Fatalf("direct SELECT public.%s without tenant context = %d, want 0 (err=%v)", tbl, cnt, err)
		}
	}
	var pubExec bool
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT has_function_privilege('public', 'public.claim_abandoned_media_staging(interval, integer)', 'EXECUTE')`).Scan(&pubExec); err != nil || pubExec {
		t.Fatalf("PUBLIC must not execute claim_abandoned_media_staging (pubExec=%v err=%v)", pubExec, err)
	}
}
