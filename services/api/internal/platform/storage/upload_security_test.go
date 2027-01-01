package storage

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPresignedPutSecurityConstraints(t *testing.T) {
	fixedNow := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	st, err := NewS3Storage(context.Background(), S3Config{
		Endpoint:        "http://minio:9000",
		PresignEndpoint: "https://upload-staging.khaled.tn",
		Bucket:          "arbah-staging-media",
		Region:          "us-east-1",
		AccessKeyID:     "arbah_staging_app",
		SecretAccessKey: "staging-app-secret-never-leak-1234",
		UsePathStyle:    true,
		PresignTTL:      5 * time.Minute,
		Clock:           func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("NewS3Storage() unexpected error: %v", err)
	}

	t.Run("signs host, content-type, content-length, and expiry strictly to staging key", func(t *testing.T) {
		p, err := st.PresignPutObject(context.Background(), PresignPutInput{
			ObjectKey:     "staging/tenants/t1/stores/s1/media/m1.webp",
			ContentType:   "image/webp",
			ContentLength: 2048,
			Expires:       2 * time.Minute,
		})
		if err != nil {
			t.Fatalf("PresignPutObject() error: %v", err)
		}
		if p.Method != http.MethodPut {
			t.Fatalf("method = %q, want PUT", p.Method)
		}
		if !p.ExpiresAt.Equal(fixedNow.Add(2 * time.Minute)) {
			t.Fatalf("expiresAt = %v, want %v", p.ExpiresAt, fixedNow.Add(2*time.Minute))
		}
		if p.Headers["Content-Type"] != "image/webp" {
			t.Fatalf("signed Content-Type header = %q, want image/webp", p.Headers["Content-Type"])
		}
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatalf("parse URL: %v", err)
		}
		if u.Scheme != "https" || u.Host != "upload-staging.khaled.tn" {
			t.Fatalf("unexpected presign origin %s://%s", u.Scheme, u.Host)
		}
		if u.Path != "/arbah-staging-media/staging/tenants/t1/stores/s1/media/m1.webp" {
			t.Fatalf("unexpected path-style key path: %q", u.Path)
		}
		q := u.Query()
		if q.Get("X-Amz-Expires") != "120" {
			t.Errorf("X-Amz-Expires = %q, want 120", q.Get("X-Amz-Expires"))
		}
		if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
			t.Errorf("X-Amz-Algorithm = %q, want AWS4-HMAC-SHA256", q.Get("X-Amz-Algorithm"))
		}
		if q.Get("X-Amz-Signature") == "" {
			t.Error("X-Amz-Signature must not be empty")
		}
		signedHeaders := strings.ToLower(q.Get("X-Amz-SignedHeaders"))
		for _, required := range []string{"host", "content-type", "content-length"} {
			if !strings.Contains(signedHeaders, required) {
				t.Errorf("X-Amz-SignedHeaders %q missing %q", signedHeaders, required)
			}
		}
		if strings.Contains(p.URL, "staging-app-secret-never-leak-1234") {
			t.Fatal("presigned URL leaked secret access key")
		}
	})

	t.Run("rejects unsafe keys, missing content-type, and non-positive size", func(t *testing.T) {
		badCases := []PresignPutInput{
			{ObjectKey: "", ContentType: "image/png", ContentLength: 100},
			{ObjectKey: "/staging/foo.png", ContentType: "image/png", ContentLength: 100},
			{ObjectKey: "staging/../tenants/foo.png", ContentType: "image/png", ContentLength: 100},
			{ObjectKey: `staging\foo.png`, ContentType: "image/png", ContentLength: 100},
			{ObjectKey: "staging/foo.png", ContentType: "", ContentLength: 100},
			{ObjectKey: "staging/foo.png", ContentType: "image/png", ContentLength: 0},
			{ObjectKey: "staging/foo.png", ContentType: "image/png", ContentLength: -1},
		}
		for _, tc := range badCases {
			if _, err := st.PresignPutObject(context.Background(), tc); err == nil {
				t.Errorf("expected error for invalid input %+v", tc)
			}
		}
	})
}

func TestCaddyUploadProxyPolicyAndInitScript(t *testing.T) {
	caddyBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "infra", "caddy", "Caddyfile"))
	if err != nil {
		t.Fatalf("read Caddyfile: %v", err)
	}
	caddy := string(caddyBytes)

	if strings.Contains(caddy, "header_up Host {upstream_hostport}") {
		t.Fatal("Caddyfile must NOT overwrite Host with {upstream_hostport} (breaks AWS SigV4 signatures)")
	}
	for _, mustContain := range []string{
		"{$MEDIA_UPLOAD_DOMAIN}",
		"max_size 12MB",
		"path /{$S3_BUCKET}/staging/*",
		"header Origin https://{$ADMIN_DOMAIN}",
		`header_down -Access-Control-Allow-Origin`,
		`Access-Control-Allow-Origin "https://{$ADMIN_DOMAIN}"`,
		`respond "Forbidden" 403`,
	} {
		if !strings.Contains(caddy, mustContain) {
			t.Errorf("Caddyfile missing required security rule: %q", mustContain)
		}
	}

	initBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "infra", "minio", "init-minio.sh"))
	if err != nil {
		t.Fatalf("read init-minio.sh: %v", err)
	}
	initScript := string(initBytes)
	for _, mustContain := range []string{
		"anonymous set none",
		"ilm rule add --prefix staging/ --expire-days 1",
		"S3_ACCESS_KEY_ID must be distinct from MINIO_ROOT_USER",
		"arbah-app-policy",
		"s3:GetObject",
		"s3:PutObject",
		"s3:DeleteObject",
		"staging/*",
		"tenants/*",
	} {
		if !strings.Contains(initScript, mustContain) {
			t.Errorf("init-minio.sh missing required control: %q", mustContain)
		}
	}
	for _, forbidden := range []string{
		"s3:CreateBucket",
		"s3:DeleteBucket",
		"s3:PutBucketPolicy",
		"s3:ListAllMyBuckets",
		"admin:*",
		"anonymous set download",
		"anonymous set public",
	} {
		if strings.Contains(initScript, forbidden) {
			t.Errorf("init-minio.sh must NOT grant dangerous action: %q", forbidden)
		}
	}
	for _, backupControl := range []string{
		"arbah-backup-policy",
		`"tenants"`,
		`"tenants/*"`,
	} {
		if !strings.Contains(initScript, backupControl) {
			t.Errorf("init-minio.sh missing backup identity control: %q", backupControl)
		}
	}

	backupBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "infra", "backup", "backup-media.sh"))
	if err != nil {
		t.Fatalf("read backup-media.sh: %v", err)
	}
	backupScript := string(backupBytes)
	for _, mustContain := range []string{
		"MINIO_BACKUP_USER",
		"MINIO_BACKUP_PASSWORD",
		"invalid_backup_credentials",
		`arbahsrc/${S3_BUCKET}/tenants/`,
	} {
		if !strings.Contains(backupScript, mustContain) {
			t.Errorf("backup-media.sh missing dedicated backup identity rule: %q", mustContain)
		}
	}
}

func TestS3StoragePutAndGetRespectsIfMatchAndBounds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" {
				t.Errorf("expected If-None-Match: *, got %q", r.Header.Get("If-None-Match"))
			}
			w.Header().Set("ETag", `"abc123"`)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.Header.Get("If-Match") != `"abc123"` {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			w.Header().Set("ETag", `"abc123"`)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(bytes.Repeat([]byte{0x89}, 8))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	st, err := NewS3Storage(context.Background(), S3Config{
		Endpoint:        srv.URL,
		Bucket:          "arbah-staging-media",
		Region:          "us-east-1",
		AccessKeyID:     "app-key",
		SecretAccessKey: "app-secret",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatalf("NewS3Storage() error: %v", err)
	}

	meta, err := st.PutObject(context.Background(), PutObjectInput{
		ObjectKey:    "tenants/t1/stores/s1/media/m1.png",
		ContentType:  "image/png",
		Body:         []byte("pngdata"),
		OnlyIfAbsent: true,
	})
	if err != nil || meta.ETag != "abc123" {
		t.Fatalf("PutObject() = (%+v, %v)", meta, err)
	}

	data, getMeta, err := st.GetObjectBoundedIfMatch(context.Background(), "tenants/t1/stores/s1/media/m1.png", "abc123", 16)
	if err != nil || len(data) != 8 || getMeta.ETag != "abc123" {
		t.Fatalf("GetObjectBoundedIfMatch() = (len=%d, %+v, %v)", len(data), getMeta, err)
	}

	if _, _, err := st.GetObjectBoundedIfMatch(context.Background(), "tenants/t1/stores/s1/media/m1.png", "wrong-etag", 16); err != ErrPreconditionFailed {
		t.Fatalf("expected ErrPreconditionFailed on ETag mismatch, got %v", err)
	}
}
