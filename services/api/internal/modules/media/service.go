package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

const (
	defaultPage      = 1
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// ServiceConfig tunes presign expiration and file size bounds.
type ServiceConfig struct {
	PresignTTL       time.Duration
	MaxFileSizeBytes int64
	Clock            func() time.Time
}

// Service implements business rules and verification for store media uploads and assets.
type Service struct {
	repo         Repository
	store        storage.ObjectStorage
	presignTTL   time.Duration
	maxFileBytes int64
	now          func() time.Time
}

// NewService constructs a media Service with validated defaults.
func NewService(repo Repository, store storage.ObjectStorage, cfg ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("media: repository must not be nil")
	}
	if store == nil {
		return nil, errors.New("media: object storage must not be nil")
	}
	if cfg.PresignTTL <= 0 {
		cfg.PresignTTL = 5 * time.Minute
	}
	if cfg.MaxFileSizeBytes <= 0 {
		cfg.MaxFileSizeBytes = 10 * 1024 * 1024
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		repo:         repo,
		store:        store,
		presignTTL:   cfg.PresignTTL,
		maxFileBytes: cfg.MaxFileSizeBytes,
		now:          cfg.Clock,
	}, nil
}

// AuthorizeUpload validates requested file metadata, creates a pending media record with a
// server-generated ID and object key, and returns a short-lived presigned PUT URL.
func (s *Service) AuthorizeUpload(ctx context.Context, sc middleware.StoreContext, input AuthorizeUploadInput) (AuthorizeUploadResult, error) {
	filename, err := NormalizeFilename(input.Filename)
	if err != nil {
		return AuthorizeUploadResult{}, err
	}
	mimeType, ext, err := NormalizeMimeType(input.MimeType)
	if err != nil {
		return AuthorizeUploadResult{}, err
	}
	if input.FileSizeBytes <= 0 || input.FileSizeBytes > s.maxFileBytes {
		return AuthorizeUploadResult{}, fmt.Errorf("%w: file_size_bytes must be between 1 and %d", ErrInvalidInput, s.maxFileBytes)
	}
	altText, err := NormalizeAltText(input.AltText)
	if err != nil {
		return AuthorizeUploadResult{}, err
	}

	mediaID, err := stores.NewUUIDv4()
	if err != nil {
		return AuthorizeUploadResult{}, err
	}
	objectKey := BuildObjectKey(sc.TenantID, sc.StoreID, mediaID, ext)
	expiresAt := s.now().Add(s.presignTTL)

	presigned, err := s.store.PresignPutObject(ctx, storage.PresignPutInput{
		ObjectKey:     objectKey,
		ContentType:   mimeType,
		ContentLength: input.FileSizeBytes,
		Expires:       s.presignTTL,
	})
	if err != nil {
		return AuthorizeUploadResult{}, fmt.Errorf("media: generate upload URL: %w", err)
	}

	record, err := s.repo.CreatePending(ctx, sc, mediaID, objectKey, filename, mimeType, input.FileSizeBytes, altText, expiresAt)
	if err != nil {
		return AuthorizeUploadResult{}, err
	}

	return AuthorizeUploadResult{
		Media:  record,
		Upload: presigned,
	}, nil
}

// CompleteUpload verifies the uploaded object's existence, size, magic bytes, and raster image
// dimensions against the authorized DB record before transitioning the record to ready.
func (s *Service) CompleteUpload(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error) {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return Media{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}

	current, err := s.repo.GetByID(ctx, sc, normID)
	if err != nil {
		return Media{}, err
	}

	switch current.UploadStatus {
	case UploadStatusReady:
		return s.withURL(current), nil
	case UploadStatusFailed:
		return Media{}, fmt.Errorf("%w: upload authorization failed; request a new upload authorization", ErrConflict)
	}

	if !s.now().Before(current.ExpiresAt) {
		_ = s.repo.MarkFailed(ctx, sc, normID)
		_ = s.store.DeleteObject(ctx, current.ObjectKey)
		return Media{}, ErrUploadExpired
	}

	meta, err := s.store.HeadObject(ctx, current.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return Media{}, ErrObjectMissing
		}
		return Media{}, fmt.Errorf("media: inspect uploaded object: %w", err)
	}

	if meta.Size <= 0 || meta.Size > s.maxFileBytes || meta.Size != current.FileSizeBytes {
		_ = s.repo.MarkFailed(ctx, sc, normID)
		_ = s.store.DeleteObject(ctx, current.ObjectKey)
		return Media{}, fmt.Errorf("%w: uploaded file size (%d bytes) does not match authorized size (%d bytes)", ErrInvalidContent, meta.Size, current.FileSizeBytes)
	}

	body, err := s.store.GetObjectBounded(ctx, current.ObjectKey, s.maxFileBytes)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return Media{}, ErrObjectMissing
		}
		return Media{}, fmt.Errorf("media: read uploaded object: %w", err)
	}
	if int64(len(body)) != current.FileSizeBytes {
		_ = s.repo.MarkFailed(ctx, sc, normID)
		_ = s.store.DeleteObject(ctx, current.ObjectKey)
		return Media{}, fmt.Errorf("%w: object size mismatch during content verification", ErrInvalidContent)
	}

	width, height, err := InspectUploadedImage(body, current.MimeType)
	if err != nil {
		_ = s.repo.MarkFailed(ctx, sc, normID)
		_ = s.store.DeleteObject(ctx, current.ObjectKey)
		return Media{}, err
	}

	ready, err := s.repo.MarkReady(ctx, sc, normID, width, height, meta.Size)
	if err != nil {
		return Media{}, err
	}
	return s.withURL(ready), nil
}

// List returns paginated store-scoped media records.
func (s *Service) List(ctx context.Context, sc middleware.StoreContext, rawStatus string, page, limit int) ([]Media, PageMeta, error) {
	var statusPtr *string
	if rawStatus != "" {
		st, err := NormalizeUploadStatus(rawStatus)
		if err != nil {
			return nil, PageMeta{}, err
		}
		v := string(st)
		statusPtr = &v
	}
	if page <= 0 {
		page = defaultPage
	}
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		return nil, PageMeta{}, fmt.Errorf("%w: limit must not exceed %d", ErrInvalidInput, maxPageLimit)
	}

	items, meta, err := s.repo.List(ctx, sc, statusPtr, page, limit)
	if err != nil {
		return nil, PageMeta{}, err
	}
	for i := range items {
		items[i] = s.withURL(items[i])
	}
	return items, meta, nil
}

// GetByID fetches one store-scoped media record.
func (s *Service) GetByID(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error) {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return Media{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	m, err := s.repo.GetByID(ctx, sc, normID)
	if err != nil {
		return Media{}, err
	}
	return s.withURL(m), nil
}

// UpdateMetadata updates alt_text on a store-scoped media record.
func (s *Service) UpdateMetadata(ctx context.Context, sc middleware.StoreContext, mediaID string, input UpdateMediaInput) (Media, error) {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return Media{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	if input.AltText == nil {
		return Media{}, fmt.Errorf("%w: alt_text is required", ErrInvalidInput)
	}
	altText, err := NormalizeAltText(*input.AltText)
	if err != nil {
		return Media{}, err
	}
	m, err := s.repo.UpdateAltText(ctx, sc, normID, altText)
	if err != nil {
		return Media{}, err
	}
	return s.withURL(m), nil
}

// Delete removes both the database record and underlying object from S3-compatible storage.
func (s *Service) Delete(ctx context.Context, sc middleware.StoreContext, mediaID string) error {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	return s.repo.DeleteWithCallback(ctx, sc, normID, s.store.DeleteObject)
}

func (s *Service) withURL(m Media) Media {
	if m.UploadStatus == UploadStatusReady {
		m.URL = s.store.ObjectURL(m.ObjectKey)
	}
	return m
}
