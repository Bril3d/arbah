// Package storage provides a provider-independent object storage abstraction
// supporting S3-compatible providers such as MinIO (local dev) and Cloudflare R2 (production).
package storage

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrInvalidInput indicates invalid storage configuration or object key parameters.
	ErrInvalidInput = errors.New("storage: invalid input")
	// ErrNotFound indicates the target object does not exist in the configured bucket.
	ErrNotFound = errors.New("storage: object not found")
	// ErrPreconditionFailed indicates a conditional S3 read/write failed (e.g. ETag mismatch or existing object).
	ErrPreconditionFailed = errors.New("storage: precondition failed")
)

// PutObjectInput defines a server-side object upload using already-validated bytes.
type PutObjectInput struct {
	ObjectKey    string
	ContentType  string
	Body         []byte
	CacheControl string
	OnlyIfAbsent bool
}

// PresignPutInput defines server-validated constraints bound to a presigned PUT URL.
type PresignPutInput struct {
	ObjectKey     string
	ContentType   string
	ContentLength int64
	Expires       time.Duration
}

// PresignedURL represents a short-lived signed upload or read URL and required headers.
type PresignedURL struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	ExpiresAt time.Time         `json:"expires_at"`
	Headers   map[string]string `json:"headers,omitempty"`
}

// ObjectMetadata represents verified server-side object attributes retrieved from object storage.
type ObjectMetadata struct {
	Size        int64
	ContentType string
	ETag        string
}

// ObjectStorage defines provider-independent object-storage operations so domain logic
// never depends directly on MinIO or Cloudflare R2 SDK types.
type ObjectStorage interface {
	PresignPutObject(ctx context.Context, input PresignPutInput) (PresignedURL, error)
	PresignGetObject(ctx context.Context, objectKey string, expires time.Duration) (PresignedURL, error)
	PutObject(ctx context.Context, input PutObjectInput) (ObjectMetadata, error)
	HeadObject(ctx context.Context, objectKey string) (ObjectMetadata, error)
	GetObjectBounded(ctx context.Context, objectKey string, maxBytes int64) ([]byte, error)
	GetObjectBoundedIfMatch(ctx context.Context, objectKey, ifMatchETag string, maxBytes int64) ([]byte, ObjectMetadata, error)
	DeleteObject(ctx context.Context, objectKey string) error
	ObjectExists(ctx context.Context, objectKey string) (bool, error)
	ObjectURL(objectKey string) string
}
