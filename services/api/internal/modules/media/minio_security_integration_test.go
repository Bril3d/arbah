//go:build integration

package media_test

import (
	"bytes"
	"context"
	"image/color"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

// TestMinIOPresignSecurityIntegration verifies MinIO rejects expired URLs, invalid signatures,
// mismatched Host headers (regression guard for Caddy reverse_proxy), unauthorized paths/methods,
// oversized bodies, and unauthenticated GET/LIST/DELETE against the private staging bucket.
func TestMinIOPresignSecurityIntegration(t *testing.T) {
	endpoint := strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID"))
	secretKey := strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY"))
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		t.Skip("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID, and S3_SECRET_ACCESS_KEY required")
	}
	presignEndpoint := strings.TrimSpace(os.Getenv("S3_PRESIGN_ENDPOINT"))
	if presignEndpoint == "" {
		presignEndpoint = endpoint
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	st, err := storage.NewS3Storage(ctx, storage.S3Config{
		Endpoint:        endpoint,
		PresignEndpoint: presignEndpoint,
		Bucket:          bucket,
		Region:          "us-east-1",
		AccessKeyID:     accessKey,
		SecretAccessKey: secretKey,
		UsePathStyle:    true,
		PresignTTL:      2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewS3Storage() failed: %v", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	payload := makePNGBytes(4, 4, color.RGBA{R: 30, G: 120, B: 200, A: 255})
	stagingKey := "staging/tenants/sec-test/stores/sec-store/media/" + t.Name() + ".png"
	t.Cleanup(func() {
		_ = st.DeleteObject(context.Background(), stagingKey)
	})

	// 1. Successful authorized presigned PUT upload.
	validPresign, err := st.PresignPutObject(ctx, storage.PresignPutInput{
		ObjectKey:     stagingKey,
		ContentType:   "image/png",
		ContentLength: int64(len(payload)),
		Expires:       2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("PresignPutObject() failed: %v", err)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, validPresign.URL, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "image/png")
	req.ContentLength = int64(len(payload))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("authorized PUT failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorized PUT status = %d, want 200", resp.StatusCode)
	}

	// 2. Unauthenticated GET, LIST, and DELETE must be rejected (403).
	baseURL := strings.TrimSuffix(endpoint, "/")
	for _, tc := range []struct {
		method string
		target string
	}{
		{http.MethodGet, baseURL + "/" + bucket + "/" + stagingKey},
		{http.MethodGet, baseURL + "/" + bucket + "/"},
		{http.MethodDelete, baseURL + "/" + bucket + "/" + stagingKey},
	} {
		r, _ := http.NewRequestWithContext(ctx, tc.method, tc.target, nil)
		out, err := client.Do(r)
		if err != nil {
			t.Fatalf("unauthenticated %s %s error: %v", tc.method, tc.target, err)
		}
		_ = out.Body.Close()
		if out.StatusCode != http.StatusForbidden {
			t.Errorf("unauthenticated %s %s status = %d, want 403", tc.method, tc.target, out.StatusCode)
		}
	}

	// 3. Tampered SigV4 signature must be rejected (403).
	badSigURL, _ := url.Parse(validPresign.URL)
	q := badSigURL.Query()
	sig := q.Get("X-Amz-Signature")
	if len(sig) > 1 {
		replacement := "0"
		if sig[0] == '0' {
			replacement = "1"
		}
		q.Set("X-Amz-Signature", replacement+sig[1:])
	}
	badSigURL.RawQuery = q.Encode()
	badSigReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, badSigURL.String(), bytes.NewReader(payload))
	badSigReq.Header.Set("Content-Type", "image/png")
	badSigReq.ContentLength = int64(len(payload))
	badSigResp, err := client.Do(badSigReq)
	if err != nil {
		t.Fatalf("tampered sig PUT error: %v", err)
	}
	_ = badSigResp.Body.Close()
	if badSigResp.StatusCode != http.StatusForbidden {
		t.Errorf("tampered sig PUT status = %d, want 403", badSigResp.StatusCode)
	}

	// 4. Mismatched Host header must be rejected (regression guard for Caddy Host overwrite bug).
	badHostReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, validPresign.URL, bytes.NewReader(payload))
	badHostReq.Host = "wrong-upstream.internal:9000"
	badHostReq.Header.Set("Content-Type", "image/png")
	badHostReq.ContentLength = int64(len(payload))
	badHostResp, err := client.Do(badHostReq)
	if err != nil {
		t.Fatalf("mismatched Host PUT error: %v", err)
	}
	_ = badHostResp.Body.Close()
	if badHostResp.StatusCode != http.StatusForbidden {
		t.Errorf("mismatched Host PUT status = %d, want 403", badHostResp.StatusCode)
	}

	// 5. Unauthorized path (swapping staging key to tenants/ final path) must be rejected (403).
	badPathURL, _ := url.Parse(validPresign.URL)
	badPathURL.Path = "/" + bucket + "/tenants/sec-test/stores/sec-store/media/hijack.png"
	badPathReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, badPathURL.String(), bytes.NewReader(payload))
	badPathReq.Header.Set("Content-Type", "image/png")
	badPathReq.ContentLength = int64(len(payload))
	badPathResp, err := client.Do(badPathReq)
	if err != nil {
		t.Fatalf("unauthorized path PUT error: %v", err)
	}
	_ = badPathResp.Body.Close()
	if badPathResp.StatusCode != http.StatusForbidden {
		t.Errorf("unauthorized path PUT status = %d, want 403", badPathResp.StatusCode)
	}

	// 6. Oversized upload (larger than signed Content-Length) must be rejected (403).
	big := append(append([]byte{}, payload...), bytes.Repeat([]byte{0}, 128)...)
	bigReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, validPresign.URL, bytes.NewReader(big))
	bigReq.Header.Set("Content-Type", "image/png")
	bigReq.ContentLength = int64(len(big))
	bigResp, err := client.Do(bigReq)
	if err != nil {
		t.Fatalf("oversized PUT error: %v", err)
	}
	_ = bigResp.Body.Close()
	if bigResp.StatusCode != http.StatusForbidden && bigResp.StatusCode != http.StatusBadRequest {
		t.Errorf("oversized PUT status = %d, want 403 or 400", bigResp.StatusCode)
	}

	// 7. Expired presigned URL (1s TTL) must be rejected (403).
	shortPresign, err := st.PresignPutObject(ctx, storage.PresignPutInput{
		ObjectKey:     stagingKey + ".exp",
		ContentType:   "image/png",
		ContentLength: int64(len(payload)),
		Expires:       1 * time.Second,
	})
	if err != nil {
		t.Fatalf("short PresignPutObject() failed: %v", err)
	}
	time.Sleep(2200 * time.Millisecond)
	expReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, shortPresign.URL, bytes.NewReader(payload))
	expReq.Header.Set("Content-Type", "image/png")
	expReq.ContentLength = int64(len(payload))
	expResp, err := client.Do(expReq)
	if err != nil {
		t.Fatalf("expired PUT error: %v", err)
	}
	_ = expResp.Body.Close()
	if expResp.StatusCode != http.StatusForbidden {
		t.Errorf("expired PUT status = %d, want 403", expResp.StatusCode)
	}
}
