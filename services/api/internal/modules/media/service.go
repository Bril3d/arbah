package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

const (
	defaultPage                     = 1
	defaultPageLimit                = 20
	maxPageLimit                    = 100
	defaultMaxConcurrentVerify      = 2
	defaultVerifyAcquireTimeout     = 5 * time.Second
	defaultCleanupTimeout           = 5 * time.Second
	immutableReadyCacheControlValue = "private, max-age=31536000, immutable"
)

// ServiceConfig tunes presign expiration, size bounds, validation caps, optimization, and concurrency limits.
type ServiceConfig struct {
	PresignTTL                time.Duration
	MaxFileSizeBytes          int64
	MaxConcurrentVerification int
	VerifyAcquireTimeout      time.Duration
	ValidationLimits          ImageValidationLimits
	Optimization              *OptimizationOptions
	PublicMediaBaseURL        string
	Clock                     func() time.Time
}

// Service implements two-phase staging upload authorization, bounded content verification,
// responsive WebP variant generation, immutable promotion, and race-safe cleanup for store media assets.
type Service struct {
	repo                 Repository
	store                storage.ObjectStorage
	presignTTL           time.Duration
	maxFileBytes         int64
	verifySem            chan struct{}
	verifyAcquireTimeout time.Duration
	limits               ImageValidationLimits
	optOpts              OptimizationOptions
	publicMediaBaseURL   string
	jobEnqueuer          JobEnqueuer
	asyncOptEnabled      bool
	cacheHelper          *cache.Helper
	metricsObs           ProcessingMetricsObserver
	now                  func() time.Time
}

// SetJobEnqueuer attaches a transactional background job enqueuer and enables async media processing.
func (s *Service) SetJobEnqueuer(enq JobEnqueuer, asyncEnabled bool) {
	s.jobEnqueuer = enq
	s.asyncOptEnabled = asyncEnabled && enq != nil
}

// SetCache attaches an optional Redis-backed cache helper for post-commit catalog cache invalidation.
func (s *Service) SetCache(helper *cache.Helper) {
	s.cacheHelper = helper
}

// SetMetricsObserver attaches a low-cardinality media processing metrics observer.
func (s *Service) SetMetricsObserver(obs ProcessingMetricsObserver) {
	s.metricsObs = obs
}

func (s *Service) invalidateCatalogCache(ctx context.Context, storeID string) {
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, "product_list", storeID, "catalog")
	}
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
	maxConc := cfg.MaxConcurrentVerification
	if maxConc <= 0 {
		maxConc = defaultMaxConcurrentVerify
	}
	acquireTimeout := cfg.VerifyAcquireTimeout
	if acquireTimeout <= 0 {
		acquireTimeout = defaultVerifyAcquireTimeout
	}
	optOpts := DefaultOptimizationOptions()
	if cfg.Optimization != nil {
		optOpts = cfg.Optimization.normalized()
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		repo:                 repo,
		store:                store,
		presignTTL:           cfg.PresignTTL,
		maxFileBytes:         cfg.MaxFileSizeBytes,
		verifySem:            make(chan struct{}, maxConc),
		verifyAcquireTimeout: acquireTimeout,
		limits:               cfg.ValidationLimits.normalized(),
		optOpts:              optOpts,
		publicMediaBaseURL:   strings.TrimSuffix(strings.TrimSpace(cfg.PublicMediaBaseURL), "/"),
		now:                  cfg.Clock,
	}, nil
}

// AuthorizeUpload validates requested file metadata, creates a pending media record with a
// server-generated ID, final placeholder key, and private staging key, and returns a short-lived
// presigned PUT URL targeting ONLY the private staging key.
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
	finalObjectKey := BuildObjectKey(sc.TenantID, sc.StoreID, mediaID, ext)
	stagingObjectKey := BuildStagingObjectKey(sc.TenantID, sc.StoreID, mediaID, ext)
	expiresAt := s.now().Add(s.presignTTL)

	// Presigned PUT strictly targets stagingObjectKey — never the final immutable object key.
	presigned, err := s.store.PresignPutObject(ctx, storage.PresignPutInput{
		ObjectKey:     stagingObjectKey,
		ContentType:   mimeType,
		ContentLength: input.FileSizeBytes,
		Expires:       s.presignTTL,
	})
	if err != nil {
		return AuthorizeUploadResult{}, fmt.Errorf("media: generate upload URL: %w", err)
	}

	record, err := s.repo.CreatePending(ctx, sc, CreatePendingInput{
		MediaID:          mediaID,
		ObjectKey:        finalObjectKey,
		StagingObjectKey: stagingObjectKey,
		Filename:         filename,
		MimeType:         mimeType,
		FileSizeBytes:    input.FileSizeBytes,
		AltText:          altText,
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		return AuthorizeUploadResult{}, err
	}

	return AuthorizeUploadResult{
		Media:  record,
		Upload: presigned,
	}, nil
}

// CompleteUpload executes the two-phase verification and immutable promotion lifecycle:
//  1. Verify pending status and non-expired authorization window.
//  2. Read staging object with ETag consistency (HEAD + conditional If-Match GET).
//  3. Validate size, Content-Type header, magic bytes, container structure, pixel/GIF limits, and full decode.
//  4. Promote the exact verified bytes to a new server-controlled immutable final key.
//  5. Atomically transition pending -> ready in PostgreSQL; losers clean up only their own promoted key.
//  6. Delete the private staging object only after ownership is established.
//
// No PostgreSQL transaction is held open across S3 network calls.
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
	case UploadStatusProcessing:
		return current, nil
	case UploadStatusFailed:
		return Media{}, fmt.Errorf("%w: upload authorization failed; request a new upload authorization", ErrConflict)
	}

	if current.StagingObjectKey == "" || !strings.HasPrefix(current.StagingObjectKey, StagingKeyPrefix) {
		return Media{}, fmt.Errorf("%w: media record lacks valid staging key; request a new upload authorization", ErrConflict)
	}

	if !s.now().Before(current.ExpiresAt) {
		marked, markErr := s.repo.MarkFailed(ctx, sc, normID)
		if markErr != nil {
			return Media{}, markErr
		}
		if !marked {
			if latest, getErr := s.repo.GetByID(ctx, sc, normID); getErr == nil && latest.UploadStatus == UploadStatusReady {
				return s.withURL(latest), nil
			}
			return Media{}, ErrUploadExpired
		}
		s.deleteStagingAndClear(ctx, sc, normID, current.StagingObjectKey)
		return Media{}, ErrUploadExpired
	}

	release, err := s.acquireVerifySlot(ctx)
	if err != nil {
		return Media{}, err
	}
	defer release()

	headMeta, err := s.store.HeadObject(ctx, current.StagingObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			if latest, getErr := s.repo.GetByID(ctx, sc, normID); getErr == nil && latest.UploadStatus == UploadStatusReady {
				return s.withURL(latest), nil
			}
			return Media{}, ErrObjectMissing
		}
		return Media{}, fmt.Errorf("media: inspect staged object: %w", err)
	}

	if headMeta.Size <= 0 || headMeta.Size > s.maxFileBytes || headMeta.Size != current.FileSizeBytes {
		return s.failIfOwner(ctx, sc, normID, current.StagingObjectKey,
			fmt.Errorf("%w: uploaded file size (%d bytes) does not match authorized size (%d bytes)", ErrInvalidContent, headMeta.Size, current.FileSizeBytes))
	}
	if ct := NormalizeContentTypeHeader(headMeta.ContentType); ct != "" && ct != current.MimeType {
		return s.failIfOwner(ctx, sc, normID, current.StagingObjectKey,
			fmt.Errorf("%w: uploaded Content-Type %q does not match authorized type %q", ErrInvalidContent, ct, current.MimeType))
	}

	// Read exact bytes bound to the HEAD ETag to reject TOCTOU swaps between HEAD and GET.
	body, getMeta, err := s.store.GetObjectBoundedIfMatch(ctx, current.StagingObjectKey, headMeta.ETag, s.maxFileBytes)
	if err != nil {
		if errors.Is(err, storage.ErrPreconditionFailed) {
			return Media{}, fmt.Errorf("%w: staged object changed during verification; retry completion", ErrConflict)
		}
		if errors.Is(err, storage.ErrNotFound) {
			if latest, getErr := s.repo.GetByID(ctx, sc, normID); getErr == nil && latest.UploadStatus == UploadStatusReady {
				return s.withURL(latest), nil
			}
			return Media{}, ErrObjectMissing
		}
		return Media{}, fmt.Errorf("media: read staged object: %w", err)
	}

	if headMeta.ETag != "" && getMeta.ETag != "" && !strings.EqualFold(headMeta.ETag, getMeta.ETag) {
		return Media{}, fmt.Errorf("%w: staged object ETag mismatch during verification; retry completion", ErrConflict)
	}
	if int64(len(body)) != current.FileSizeBytes || (getMeta.Size > 0 && getMeta.Size != current.FileSizeBytes) {
		return s.failIfOwner(ctx, sc, normID, current.StagingObjectKey,
			fmt.Errorf("%w: object size mismatch during content verification", ErrInvalidContent))
	}
	if ct := NormalizeContentTypeHeader(getMeta.ContentType); ct != "" && ct != current.MimeType {
		return s.failIfOwner(ctx, sc, normID, current.StagingObjectKey,
			fmt.Errorf("%w: staged object Content-Type %q does not match authorized type %q", ErrInvalidContent, ct, current.MimeType))
	}

	width, height, err := InspectUploadedImageWithLimits(body, current.MimeType, s.limits)
	if err != nil {
		return s.failIfOwner(ctx, sc, normID, current.StagingObjectKey, err)
	}

	// Re-check expiry after verification before promoting into final storage.
	if !s.now().Before(current.ExpiresAt) {
		marked, markErr := s.repo.MarkFailed(ctx, sc, normID)
		if markErr != nil {
			return Media{}, markErr
		}
		if !marked {
			if latest, getErr := s.repo.GetByID(ctx, sc, normID); getErr == nil && latest.UploadStatus == UploadStatusReady {
				return s.withURL(latest), nil
			}
			return Media{}, ErrUploadExpired
		}
		s.deleteStagingAndClear(ctx, sc, normID, current.StagingObjectKey)
		return Media{}, ErrUploadExpired
	}

	_, ext, err := NormalizeMimeType(current.MimeType)
	if err != nil {
		return Media{}, err
	}
	promotionID, err := stores.NewUUIDv4()
	if err != nil {
		return Media{}, err
	}
	promotedKey := BuildPromotedObjectKey(current.TenantID, current.StoreID, normID, promotionID, ext)
	sum := sha256.Sum256(body)
	digestHex := hex.EncodeToString(sum[:])

	// Fast asynchronous path: when background jobs are enabled and the image requires WebP
	// variants (animated GIFs & disabled optimization finish immediately with zero variants),
	// promote ONLY the verified original, enqueue media.optimize transactionally, and return
	// upload_status="processing" without blocking the HTTP request on WebP encoding.
	if s.asyncOptEnabled && s.jobEnqueuer != nil && s.optOpts.Enabled && current.MimeType != "image/gif" {
		if _, err := s.store.PutObject(ctx, storage.PutObjectInput{
			ObjectKey:    promotedKey,
			ContentType:  current.MimeType,
			Body:         body,
			CacheControl: immutableReadyCacheControlValue,
		}); err != nil {
			return Media{}, fmt.Errorf("media: promote verified object: %w", err)
		}

		procRes, err := s.repo.MarkProcessingAndEnqueue(ctx, sc, MarkProcessingInput{
			MediaID:        normID,
			ObjectKey:      promotedKey,
			PromotionID:    promotionID,
			VerifiedSHA256: digestHex,
			Width:          width,
			Height:         height,
			VerifiedSize:   int64(len(body)),
		}, s.jobEnqueuer)
		if err != nil {
			s.deleteObjectsBestEffort(ctx, []string{promotedKey})
			return Media{}, err
		}
		if !procRes.Won {
			s.deleteObjectsBestEffort(ctx, []string{promotedKey})
			return s.withURL(procRes.Media), nil
		}

		s.deleteStagingAndClear(ctx, sc, normID, current.StagingObjectKey)
		return procRes.Media, nil
	}

	// Synchronous path (used for animated GIFs, disabled optimization, or standalone sync tests).
	generatedVariants, err := GenerateResponsiveVariants(body, current.MimeType, s.optOpts)
	if err != nil {
		return Media{}, fmt.Errorf("media: optimize image variants: %w", err)
	}

	// Track every object uploaded by THIS promotion attempt so errors or lost races clean up
	// strictly our own unreferenced keys and never touch winning ready objects.
	uploadedKeys := make([]string, 0, 1+len(generatedVariants))

	// Promote the EXACT verified original bytes from memory to a fresh server-controlled immutable key.
	// Clients only ever possess a presigned PUT URL for staging_object_key, never promotedKey.
	if _, err := s.store.PutObject(ctx, storage.PutObjectInput{
		ObjectKey:    promotedKey,
		ContentType:  current.MimeType,
		Body:         body,
		CacheControl: immutableReadyCacheControlValue,
	}); err != nil {
		return Media{}, fmt.Errorf("media: promote verified object: %w", err)
	}
	uploadedKeys = append(uploadedKeys, promotedKey)

	variantInputs := make([]MarkReadyVariantInput, 0, len(generatedVariants))
	for _, gv := range generatedVariants {
		vid, idErr := stores.NewUUIDv4()
		if idErr != nil {
			s.deleteObjectsBestEffort(ctx, uploadedKeys)
			return Media{}, idErr
		}
		vKey := BuildVariantObjectKey(current.TenantID, current.StoreID, normID, promotionID, gv.Name)
		if _, putErr := s.store.PutObject(ctx, storage.PutObjectInput{
			ObjectKey:    vKey,
			ContentType:  gv.MimeType,
			Body:         gv.Data,
			CacheControl: immutableReadyCacheControlValue,
		}); putErr != nil {
			s.deleteObjectsBestEffort(ctx, uploadedKeys)
			return Media{}, fmt.Errorf("media: upload %s variant: %w", gv.Name, putErr)
		}
		uploadedKeys = append(uploadedKeys, vKey)
		variantInputs = append(variantInputs, MarkReadyVariantInput{
			ID:             vid,
			Name:           gv.Name,
			ObjectKey:      vKey,
			MimeType:       gv.MimeType,
			Width:          gv.Width,
			Height:         gv.Height,
			FileSizeBytes:  int64(len(gv.Data)),
			VerifiedSHA256: gv.VerifiedSHA256,
		})
	}

	markRes, err := s.repo.MarkReady(ctx, sc, MarkReadyInput{
		MediaID:        normID,
		ObjectKey:      promotedKey,
		VerifiedSHA256: digestHex,
		Width:          width,
		Height:         height,
		VerifiedSize:   int64(len(body)),
		Variants:       variantInputs,
	})
	if err != nil {
		// DB rejected or failed transition: delete ONLY our newly written promoted original + variant keys.
		s.deleteObjectsBestEffort(ctx, uploadedKeys)
		return Media{}, err
	}
	if !markRes.Won {
		// Lost race to another completion that already moved this record to ready.
		// Delete ONLY our unreferenced promoted original + variant keys; NEVER touch the winner's assets.
		s.deleteObjectsBestEffort(ctx, uploadedKeys)
		return s.withURL(markRes.Media), nil
	}

	// Winner owns clearing the staging object. If deletion fails transiently, staging_object_key
	// remains populated so the abandoned-staging cleanup worker retries safely.
	s.deleteStagingAndClear(ctx, sc, normID, current.StagingObjectKey)
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return s.withURL(markRes.Media), nil
}

// RetryProcessing re-enqueues variant optimization for a failed post-promotion media record.
func (s *Service) RetryProcessing(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error) {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return Media{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	if s.jobEnqueuer == nil {
		return Media{}, fmt.Errorf("%w: background media processing is not configured", ErrConflict)
	}
	m, err := s.repo.RetryProcessingAndEnqueue(ctx, sc, normID, s.jobEnqueuer)
	if err != nil {
		return Media{}, err
	}
	return s.withURL(m), nil
}

// ProcessMediaOptimizeJob executes one idempotent background media.optimize job inside
// the claimed job's (tenant_id, store_id) RLS context.
func (s *Service) ProcessMediaOptimizeJob(ctx context.Context, job jobs.Job) error {
	start := time.Now()
	var payload OptimizeJobPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		s.observeProc("failed", "permanent", 0, time.Since(start))
		return jobs.Permanent(fmt.Errorf("invalid media.optimize payload: %w", err))
	}
	mediaID, ok := stores.NormalizeUUID(payload.MediaID)
	if !ok {
		s.observeProc("failed", "permanent", 0, time.Since(start))
		return jobs.Permanent(errors.New("invalid media_id in job payload"))
	}
	promotionID, ok := stores.NormalizeUUID(payload.PromotionID)
	if !ok {
		s.observeProc("failed", "permanent", 0, time.Since(start))
		return jobs.Permanent(errors.New("invalid promotion_id in job payload"))
	}

	sc := middleware.StoreContext{
		TenantID: job.TenantID,
		StoreID:  job.StoreID,
	}

	current, err := s.repo.GetByID(ctx, sc, mediaID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Media was deleted before the worker ran; treat as clean no-op.
			s.observeProc("completed", "deleted", 0, time.Since(start))
			return nil
		}
		return err
	}
	if current.UploadStatus == UploadStatusReady {
		// Idempotent replay after prior completion.
		return nil
	}
	if current.UploadStatus != UploadStatusProcessing {
		return nil
	}
	if current.ObjectKey == "" || strings.HasPrefix(current.ObjectKey, StagingKeyPrefix) {
		msg := "promoted object key is invalid or still in staging"
		s.recordProcessingFailureDetached(ctx, sc, mediaID, msg, true)
		s.observeProc("failed", "permanent", 0, time.Since(start))
		return jobs.Permanent(errors.New(msg))
	}

	// Acquire bounded local semaphore so even high worker concurrency cannot exhaust RAM.
	release, err := s.acquireVerifySlot(ctx)
	if err != nil {
		return err
	}
	defer release()

	body, err := s.store.GetObjectBounded(ctx, current.ObjectKey, s.maxFileBytes)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			msg := "verified original object not found in storage"
			s.recordProcessingFailureDetached(ctx, sc, mediaID, msg, true)
			s.observeProc("failed", "permanent", 0, time.Since(start))
			return jobs.Permanent(errors.New(msg))
		}
		s.recordJobAttemptFailure(ctx, sc, mediaID, job, "transient storage read failure")
		s.observeProc("failed", "transient", 0, time.Since(start))
		return fmt.Errorf("media: read promoted object: %w", err)
	}

	// Re-verify integrity digest when recorded so corrupt/tampered storage objects fail safely.
	if current.VerifiedSHA256 != "" {
		sum := sha256.Sum256(body)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), current.VerifiedSHA256) {
			msg := "promoted object checksum mismatch"
			s.recordProcessingFailureDetached(ctx, sc, mediaID, msg, true)
			s.observeProc("failed", "permanent", 0, time.Since(start))
			return jobs.Permanent(errors.New(msg))
		}
	}

	generatedVariants, err := GenerateResponsiveVariants(body, current.MimeType, s.optOpts)
	if err != nil {
		if errors.Is(err, ErrInvalidContent) {
			s.recordProcessingFailureDetached(ctx, sc, mediaID, "image decode failed during optimization", true)
			s.observeProc("failed", "permanent", 0, time.Since(start))
			return jobs.Permanent(err)
		}
		s.recordJobAttemptFailure(ctx, sc, mediaID, job, "image optimization failed")
		s.observeProc("failed", "transient", 0, time.Since(start))
		return err
	}
	if s.optOpts.Enabled && current.MimeType != "image/gif" && len(generatedVariants) == 0 {
		msg := "no responsive variants generated for static image"
		s.recordProcessingFailureDetached(ctx, sc, mediaID, msg, true)
		s.observeProc("failed", "permanent", 0, time.Since(start))
		return jobs.Permanent(errors.New(msg))
	}

	newlyUploadedVariantKeys := make([]string, 0, len(generatedVariants))
	variantInputs := make([]MarkReadyVariantInput, 0, len(generatedVariants))
	for _, gv := range generatedVariants {
		vid, idErr := stores.NewUUIDv4()
		if idErr != nil {
			return idErr
		}
		vKey := BuildVariantObjectKey(current.TenantID, current.StoreID, mediaID, promotionID, gv.Name)

		// Reuse an already-uploaded valid variant at the deterministic key on retry.
		expectedSize := int64(len(gv.Data))
		existingMeta, headErr := s.store.HeadObject(ctx, vKey)
		reusable := headErr == nil &&
			existingMeta.Size == expectedSize &&
			NormalizeContentTypeHeader(existingMeta.ContentType) == gv.MimeType

		if !reusable {
			if _, putErr := s.store.PutObject(ctx, storage.PutObjectInput{
				ObjectKey:    vKey,
				ContentType:  gv.MimeType,
				Body:         gv.Data,
				CacheControl: immutableReadyCacheControlValue,
			}); putErr != nil {
				s.recordJobAttemptFailure(ctx, sc, mediaID, job, "failed to upload optimized variant")
				s.observeProc("failed", "transient", 0, time.Since(start))
				return fmt.Errorf("media: upload %s variant: %w", gv.Name, putErr)
			}
			newlyUploadedVariantKeys = append(newlyUploadedVariantKeys, vKey)

			// Verify uploaded variant exists with exact expected size before finalizing ready.
			verifiedMeta, verifyErr := s.store.HeadObject(ctx, vKey)
			if verifyErr != nil || verifiedMeta.Size != expectedSize {
				s.recordJobAttemptFailure(ctx, sc, mediaID, job, "failed to verify uploaded optimized variant")
				s.observeProc("failed", "transient", 0, time.Since(start))
				if verifyErr != nil {
					return fmt.Errorf("media: verify %s variant: %w", gv.Name, verifyErr)
				}
				return fmt.Errorf("media: verify %s variant size mismatch: got %d want %d", gv.Name, verifiedMeta.Size, expectedSize)
			}
		}

		variantInputs = append(variantInputs, MarkReadyVariantInput{
			ID:             vid,
			Name:           gv.Name,
			ObjectKey:      vKey,
			MimeType:       gv.MimeType,
			Width:          gv.Width,
			Height:         gv.Height,
			FileSizeBytes:  expectedSize,
			VerifiedSHA256: gv.VerifiedSHA256,
		})
	}

	res, err := s.repo.CompleteProcessing(ctx, sc, mediaID, variantInputs)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Media was deleted while we generated/uploaded variants: clean up orphan keys!
			s.deleteObjectsBestEffort(ctx, newlyUploadedVariantKeys)
			s.observeProc("completed", "deleted", 0, time.Since(start))
			return nil
		}
		if errors.Is(err, ErrConflict) {
			s.deleteObjectsBestEffort(ctx, newlyUploadedVariantKeys)
			return nil
		}
		s.recordJobAttemptFailure(ctx, sc, mediaID, job, "failed to finalize processed media")
		s.observeProc("failed", "transient", 0, time.Since(start))
		return err
	}

	if res.Won {
		s.invalidateCatalogCache(ctx, sc.StoreID)
		s.observeProc("completed", "", len(variantInputs), time.Since(start))
	}
	return nil
}

func (s *Service) recordProcessingFailureDetached(ctx context.Context, sc middleware.StoreContext, mediaID, safeMsg string, markFailed bool) {
	failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultCleanupTimeout)
	defer cancel()
	_ = s.repo.RecordProcessingFailure(failCtx, sc, mediaID, safeMsg, markFailed)
}

func (s *Service) recordJobAttemptFailure(ctx context.Context, sc middleware.StoreContext, mediaID string, job jobs.Job, safeMsg string) {
	exhausted := job.MaxAttempts > 0 && job.AttemptCount >= job.MaxAttempts
	s.recordProcessingFailureDetached(ctx, sc, mediaID, safeMsg, exhausted)
}

func (s *Service) observeProc(outcome, failureReason string, variants int, dur time.Duration) {
	if s.metricsObs != nil {
		s.metricsObs.ObserveMediaProcessing(outcome, failureReason, variants, dur)
	}
}

func (s *Service) failIfOwner(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID, stagingObjectKey string,
	reason error,
) (Media, error) {
	marked, markErr := s.repo.MarkFailed(ctx, sc, mediaID)
	if markErr != nil {
		return Media{}, markErr
	}
	if !marked {
		// Record was already transitioned concurrently (e.g. to ready or failed).
		// We do NOT own cleanup and MUST NOT delete any object.
		if latest, getErr := s.repo.GetByID(ctx, sc, mediaID); getErr == nil && latest.UploadStatus == UploadStatusReady {
			return s.withURL(latest), nil
		}
		return Media{}, fmt.Errorf("%w: upload state changed concurrently", ErrConflict)
	}
	s.deleteStagingAndClear(ctx, sc, mediaID, stagingObjectKey)
	return Media{}, reason
}

func (s *Service) deleteStagingAndClear(ctx context.Context, sc middleware.StoreContext, mediaID, stagingObjectKey string) {
	if stagingObjectKey == "" || !strings.HasPrefix(stagingObjectKey, StagingKeyPrefix) {
		return
	}
	delCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultCleanupTimeout)
	defer cancel()
	if err := s.store.DeleteObject(delCtx, stagingObjectKey); err == nil {
		_ = s.repo.ClearStagingKey(delCtx, sc, mediaID, stagingObjectKey)
	}
}

func (s *Service) deleteObjectsBestEffort(ctx context.Context, objectKeys []string) {
	for _, key := range objectKeys {
		if key == "" {
			continue
		}
		delCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultCleanupTimeout)
		_ = s.store.DeleteObject(delCtx, key)
		cancel()
	}
}

func (s *Service) acquireVerifySlot(ctx context.Context) (func(), error) {
	timer := time.NewTimer(s.verifyAcquireTimeout)
	defer timer.Stop()
	select {
	case s.verifySem <- struct{}{}:
		return func() { <-s.verifySem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrBusy
	}
}

// CleanupAbandonedStagingForStore removes expired/abandoned staging objects for one store.
// Final ready objects are never touched.
func (s *Service) CleanupAbandonedStagingForStore(ctx context.Context, sc middleware.StoreContext, grace time.Duration, limit int) (CleanupResult, error) {
	items, err := s.repo.ClaimAbandonedStagingForStore(ctx, sc, grace, limit)
	if err != nil {
		return CleanupResult{}, err
	}
	res := CleanupResult{Claimed: len(items)}
	for _, it := range items {
		if !strings.HasPrefix(it.StagingObjectKey, StagingKeyPrefix) {
			res.Failed++
			continue
		}
		if err := s.store.DeleteObject(ctx, it.StagingObjectKey); err != nil {
			res.Failed++
			continue
		}
		if err := s.repo.ClearStagingKey(ctx, sc, it.MediaID, it.StagingObjectKey); err != nil {
			res.Failed++
			continue
		}
		res.Deleted++
	}
	return res, nil
}

// CleanupAbandonedStagingGlobal removes expired/abandoned staging objects across all tenants
// via the narrow claim_abandoned_media_staging SECURITY DEFINER helper.
// Final ready objects are never touched.
func (s *Service) CleanupAbandonedStagingGlobal(ctx context.Context, grace time.Duration, limit int) (CleanupResult, error) {
	items, err := s.repo.ClaimAbandonedStagingGlobal(ctx, grace, limit)
	if err != nil {
		return CleanupResult{}, err
	}
	res := CleanupResult{Claimed: len(items)}
	for _, it := range items {
		if !strings.HasPrefix(it.StagingObjectKey, StagingKeyPrefix) {
			res.Failed++
			continue
		}
		if err := s.store.DeleteObject(ctx, it.StagingObjectKey); err != nil {
			res.Failed++
			continue
		}
		if err := s.repo.ClearAbandonedStagingKeyGlobal(ctx, it.MediaID, it.StagingObjectKey); err != nil {
			res.Failed++
			continue
		}
		res.Deleted++
	}
	return res, nil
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

// Delete removes the database record (cascading media_variants) inside a short transaction and then
// deletes final, variant, and any leftover staging objects outside PostgreSQL transactions.
func (s *Service) Delete(ctx context.Context, sc middleware.StoreContext, mediaID string) error {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	finalKey, stagingKey, variantKeys, err := s.repo.DeleteWithKeys(ctx, sc, normID)
	if err != nil {
		return err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	var delErr error
	if finalKey != "" {
		if err := s.store.DeleteObject(ctx, finalKey); err != nil {
			delErr = err
		}
	}
	for _, vk := range variantKeys {
		if vk != "" {
			if err := s.store.DeleteObject(ctx, vk); err != nil && delErr == nil {
				delErr = err
			}
		}
	}
	if stagingKey != "" {
		if err := s.store.DeleteObject(ctx, stagingKey); err != nil && delErr == nil {
			delErr = err
		}
	}
	return delErr
}

// BuildPublicMediaURL returns the permanent API delivery URL for a ready media asset or variant.
func BuildPublicMediaURL(baseURL, mediaID, variantName string) string {
	base := strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
	path := "/api/v1/public/media/" + url.PathEscape(strings.TrimSpace(mediaID))
	if v := strings.ToLower(strings.TrimSpace(variantName)); v != "" {
		path += "?variant=" + url.QueryEscape(v)
	}
	return base + path
}

var allowedVariantNames = map[string]struct{}{
	"thumbnail": {},
	"small":     {},
	"medium":    {},
	"large":     {},
	"xlarge":    {},
}

// GetPublicMediaContent resolves a ready non-staging media asset (or named WebP variant)
// for public storefront and admin delivery without exposing private object storage buckets.
func (s *Service) GetPublicMediaContent(
	ctx context.Context,
	mediaID, variantName, ifNoneMatch string,
	headOnly bool,
) (PublicMediaContent, error) {
	normID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return PublicMediaContent{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	variant := strings.ToLower(strings.TrimSpace(variantName))
	if variant != "" {
		if _, valid := allowedVariantNames[variant]; !valid {
			return PublicMediaContent{}, fmt.Errorf("%w: invalid variant name", ErrInvalidInput)
		}
	}

	resolved, err := s.repo.ResolveReadyMedia(ctx, normID, variant)
	if err != nil {
		return PublicMediaContent{}, err
	}
	if resolved.ObjectKey == "" || strings.HasPrefix(resolved.ObjectKey, StagingKeyPrefix) {
		return PublicMediaContent{}, ErrNotFound
	}

	etag := ""
	if resolved.VerifiedSHA256 != "" {
		etag = `"` + resolved.VerifiedSHA256 + `"`
	}
	if etag != "" && matchesIfNoneMatch(ifNoneMatch, etag) {
		return PublicMediaContent{
			MimeType:    resolved.MimeType,
			ETag:        etag,
			SizeBytes:   resolved.FileSizeBytes,
			NotModified: true,
		}, nil
	}

	if headOnly {
		return PublicMediaContent{
			MimeType:  resolved.MimeType,
			ETag:      etag,
			SizeBytes: resolved.FileSizeBytes,
		}, nil
	}

	body, err := s.store.GetObjectBounded(ctx, resolved.ObjectKey, s.maxFileBytes)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return PublicMediaContent{}, ErrNotFound
		}
		return PublicMediaContent{}, fmt.Errorf("media: fetch ready object: %w", err)
	}

	return PublicMediaContent{
		Body:      body,
		MimeType:  resolved.MimeType,
		ETag:      etag,
		SizeBytes: int64(len(body)),
	}, nil
}

func matchesIfNoneMatch(headerVal, etag string) bool {
	if strings.TrimSpace(headerVal) == "" {
		return false
	}
	target := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if cand == "*" || cand == target {
			return true
		}
	}
	return false
}

func (s *Service) withURL(m Media) Media {
	if m.UploadStatus == UploadStatusReady && !strings.HasPrefix(m.ObjectKey, StagingKeyPrefix) {
		m.URL = BuildPublicMediaURL(s.publicMediaBaseURL, m.ID, "")
		for i := range m.Variants {
			if !strings.HasPrefix(m.Variants[i].ObjectKey, StagingKeyPrefix) {
				m.Variants[i].URL = BuildPublicMediaURL(s.publicMediaBaseURL, m.ID, m.Variants[i].Name)
			}
		}
	}
	return m
}
