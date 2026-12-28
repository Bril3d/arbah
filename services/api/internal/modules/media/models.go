// Package media implements multi-tenant store-scoped product media authorization,
// server-side content verification, and lifecycle management backed by S3-compatible object storage.
package media

import (
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

var (
	// ErrInvalidInput indicates invalid filename, MIME type, file size, or ID input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the media record does not exist in the authorized store.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates an invalid state transition (e.g. completing a failed upload or concurrent mutation).
	ErrConflict = errors.New("conflict")
	// ErrUploadExpired indicates the presigned upload authorization window elapsed.
	ErrUploadExpired = errors.New("upload authorization expired")
	// ErrObjectMissing indicates no object has been uploaded yet to the authorized staging key.
	ErrObjectMissing = errors.New("uploaded object not found in storage")
	// ErrInvalidContent indicates the uploaded object failed size, MIME, container, or image decoding verification.
	ErrInvalidContent = errors.New("uploaded file failed content verification")
	// ErrBusy indicates verification concurrency capacity is temporarily saturated.
	ErrBusy = errors.New("media verification temporarily busy; please retry")
)

// UploadStatus tracks the verification and optimization state of a media asset.
type UploadStatus string

const (
	UploadStatusPending    UploadStatus = "pending"
	UploadStatusProcessing UploadStatus = "processing"
	UploadStatusReady      UploadStatus = "ready"
	UploadStatusFailed     UploadStatus = "failed"
)

// JobTypeMediaOptimize identifies the durable background job that generates responsive WebP variants.
const JobTypeMediaOptimize = "media.optimize"

// OptimizeJobPayload holds minimal immutable identifiers for asynchronous variant generation.
type OptimizeJobPayload struct {
	MediaID     string `json:"media_id"`
	PromotionID string `json:"promotion_id"`
}

// ProcessingMetricsObserver receives low-cardinality media processing telemetry.
type ProcessingMetricsObserver interface {
	ObserveMediaProcessing(outcome, failureReason string, variantsCount int, dur time.Duration)
}

// MediaVariant represents one server-generated responsive WebP variant of a ready Media asset.
type MediaVariant struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ObjectKey      string    `json:"-"`
	VerifiedSHA256 string    `json:"-"`
	MimeType       string    `json:"mime_type"`
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	FileSizeBytes  int64     `json:"file_size_bytes"`
	URL            string    `json:"url,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// Media represents a store-scoped image asset record (binaries live in S3/MinIO/R2, never PostgreSQL).
type Media struct {
	ID                  string         `json:"id"`
	TenantID            string         `json:"tenant_id"`
	StoreID             string         `json:"store_id"`
	ObjectKey           string         `json:"object_key"`
	StagingObjectKey    string         `json:"-"`
	PromotionID         string         `json:"-"`
	VerifiedSHA256      string         `json:"-"`
	OriginalFilename    string         `json:"original_filename"`
	MimeType            string         `json:"mime_type"`
	FileSizeBytes       int64          `json:"file_size_bytes"`
	Width               *int           `json:"width,omitempty"`
	Height              *int           `json:"height,omitempty"`
	AltText             string         `json:"alt_text"`
	UploadStatus        UploadStatus   `json:"upload_status"`
	ProcessingJobStatus string         `json:"processing_job_status,omitempty"`
	ProcessingError     string         `json:"processing_error,omitempty"`
	ProcessingAttempts  int            `json:"processing_attempts,omitempty"`
	ProcessedAt         *time.Time     `json:"processed_at,omitempty"`
	URL                 string         `json:"url,omitempty"`
	Variants            []MediaVariant `json:"variants,omitempty"`
	ExpiresAt           time.Time      `json:"expires_at"`
	CreatedBy           string         `json:"created_by"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// CreatePendingInput holds server-generated keys and validated upload metadata.
type CreatePendingInput struct {
	MediaID          string
	ObjectKey        string
	StagingObjectKey string
	Filename         string
	MimeType         string
	FileSizeBytes    int64
	AltText          string
	ExpiresAt        time.Time
}

// MarkReadyVariantInput holds metadata for one promoted immutable WebP variant.
type MarkReadyVariantInput struct {
	ID             string
	Name           string
	ObjectKey      string
	MimeType       string
	Width          int
	Height         int
	FileSizeBytes  int64
	VerifiedSHA256 string
}

// MarkReadyInput holds verified metadata, the promoted immutable final object key, and variants.
type MarkReadyInput struct {
	MediaID        string
	ObjectKey      string
	VerifiedSHA256 string
	Width          int
	Height         int
	VerifiedSize   int64
	Variants       []MarkReadyVariantInput
}

// MarkReadyResult reports whether this caller won the pending -> ready transition.
type MarkReadyResult struct {
	Media Media
	Won   bool
}

// MarkProcessingInput holds verified original metadata for asynchronous variant optimization.
type MarkProcessingInput struct {
	MediaID        string
	ObjectKey      string
	PromotionID    string
	VerifiedSHA256 string
	Width          int
	Height         int
	VerifiedSize   int64
}

// MarkProcessingResult reports whether this caller won the pending -> processing transition.
type MarkProcessingResult struct {
	Media Media
	Won   bool
}

// AbandonedStagingItem identifies one claimed private staging key pending object deletion.
type AbandonedStagingItem struct {
	MediaID          string
	StagingObjectKey string
}

// CleanupResult summarizes an abandoned staging cleanup pass.
type CleanupResult struct {
	Claimed int `json:"claimed"`
	Deleted int `json:"deleted"`
	Failed  int `json:"failed"`
}

// AuthorizeUploadInput holds client-declared metadata before issuing a presigned PUT URL.
type AuthorizeUploadInput struct {
	Filename      string
	MimeType      string
	FileSizeBytes int64
	AltText       string
}

// AuthorizeUploadResult returns the pending Media record and one-time presigned PUT details.
type AuthorizeUploadResult struct {
	Media  Media                `json:"media"`
	Upload storage.PresignedURL `json:"upload"`
}

// UpdateMediaInput holds editable media metadata.
type UpdateMediaInput struct {
	AltText *string
}

// PageMeta describes paginated media list metadata.
type PageMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// ResolvedPublicMedia holds immutable storage metadata for public delivery of a ready asset.
type ResolvedPublicMedia struct {
	ObjectKey      string
	MimeType       string
	VerifiedSHA256 string
	FileSizeBytes  int64
}

// PublicMediaContent holds verified object bytes and HTTP caching metadata for delivery.
type PublicMediaContent struct {
	Body        []byte
	MimeType    string
	ETag        string
	SizeBytes   int64
	NotModified bool
}
