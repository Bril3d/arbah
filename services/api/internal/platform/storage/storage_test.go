package storage

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewS3StorageValidation(t *testing.T) {
	if _, err := NewS3Storage(context.Background(), S3Config{}); err == nil {
		t.Fatal("expected error for empty S3Config")
	}
}

func TestS3StoragePresignPutAndObjectURL(t *testing.T) {
	fixedNow := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	st, err := NewS3Storage(context.Background(), S3Config{
		Endpoint:        "http://minio:9000",
		PresignEndpoint: "http://127.0.0.1:9000",
		PublicBaseURL:   "https://media.example.test/",
		Bucket:          "arbah-media",
		Region:          "us-east-1",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "super-secret-key-must-never-appear",
		UsePathStyle:    true,
		PresignTTL:      5 * time.Minute,
		Clock:           func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("NewS3Storage() unexpected error: %v", err)
	}

	presigned, err := st.PresignPutObject(context.Background(), PresignPutInput{
		ObjectKey:     "tenants/t1/stores/s1/media/m1.png",
		ContentType:   "image/png",
		ContentLength: 1024,
	})
	if err != nil {
		t.Fatalf("PresignPutObject() error: %v", err)
	}

	u, err := url.Parse(presigned.URL)
	if err != nil {
		t.Fatalf("parse presigned URL: %v", err)
	}
	if u.Host != "127.0.0.1:9000" {
		t.Errorf("presigned host = %q, want 127.0.0.1:9000", u.Host)
	}
	if !strings.HasPrefix(u.Path, "/arbah-media/tenants/t1/stores/s1/media/m1.png") {
		t.Errorf("unexpected path-style path: %q", u.Path)
	}
	if strings.Contains(presigned.URL, "super-secret-key-must-never-appear") {
		t.Fatal("presigned URL must never leak secret access key")
	}
	if presigned.Method != "PUT" || !presigned.ExpiresAt.Equal(fixedNow.Add(5*time.Minute)) {
		t.Errorf("unexpected presign metadata: %+v", presigned)
	}
	if got := st.ObjectURL("tenants/t1/stores/s1/media/m1.png"); got != "https://media.example.test/tenants/t1/stores/s1/media/m1.png" {
		t.Errorf("ObjectURL() = %q", got)
	}
	if got := st.ObjectURL("staging/tenants/t1/stores/s1/media/m1.png"); got != "" {
		t.Errorf("ObjectURL(staging) = %q, want empty string", got)
	}
	if _, err := st.PresignPutObject(context.Background(), PresignPutInput{ObjectKey: "../escape.png", ContentType: "image/png", ContentLength: 10}); err == nil {
		t.Fatal("expected error on path-traversal object key")
	}
}
