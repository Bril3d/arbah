package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/jackc/pgx/v5"
)

const mediaSelectCols = `
	id::text, tenant_id::text, store_id::text, object_key,
	COALESCE(staging_object_key, ''), COALESCE(promotion_id::text, ''), COALESCE(verified_sha256, ''),
	original_filename, mime_type, file_size_bytes, width, height, alt_text,
	upload_status, COALESCE(processing_error, ''), processing_attempts, processed_at,
	expires_at, created_by::text, created_at, updated_at`

// JobEnqueuer inserts durable jobs inside an active tenant-scoped transaction.
type JobEnqueuer interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, input jobs.EnqueueInput) (jobID string, inserted bool, err error)
}

// Repository defines RLS-scoped persistence for store media records.
type Repository interface {
	CreatePending(ctx context.Context, sc middleware.StoreContext, input CreatePendingInput) (Media, error)
	GetByID(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error)
	MarkReady(ctx context.Context, sc middleware.StoreContext, input MarkReadyInput) (MarkReadyResult, error)
	MarkProcessingAndEnqueue(ctx context.Context, sc middleware.StoreContext, input MarkProcessingInput, enq JobEnqueuer) (MarkProcessingResult, error)
	CompleteProcessing(ctx context.Context, sc middleware.StoreContext, mediaID string, variants []MarkReadyVariantInput) (MarkReadyResult, error)
	RecordProcessingFailure(ctx context.Context, sc middleware.StoreContext, mediaID, errMsg string, markFailed bool) error
	RetryProcessingAndEnqueue(ctx context.Context, sc middleware.StoreContext, mediaID string, enq JobEnqueuer) (Media, error)
	MarkFailed(ctx context.Context, sc middleware.StoreContext, mediaID string) (marked bool, err error)
	ClearStagingKey(ctx context.Context, sc middleware.StoreContext, mediaID, stagingObjectKey string) error
	ClaimAbandonedStagingForStore(ctx context.Context, sc middleware.StoreContext, grace time.Duration, limit int) ([]AbandonedStagingItem, error)
	ClaimAbandonedStagingGlobal(ctx context.Context, grace time.Duration, limit int) ([]AbandonedStagingItem, error)
	ClearAbandonedStagingKeyGlobal(ctx context.Context, mediaID, stagingObjectKey string) error
	List(ctx context.Context, sc middleware.StoreContext, status *string, page, limit int) ([]Media, PageMeta, error)
	UpdateAltText(ctx context.Context, sc middleware.StoreContext, mediaID, altText string) (Media, error)
	DeleteWithKeys(ctx context.Context, sc middleware.StoreContext, mediaID string) (finalObjectKey, stagingObjectKey string, variantObjectKeys []string, err error)
	ResolveReadyMedia(ctx context.Context, mediaID, variantName string) (ResolvedPublicMedia, error)
}

// PostgresRepository implements Repository with transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a media PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil || db.Pool() == nil {
		return nil, errors.New("media: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// CreatePending inserts a pending media record with server-generated final and private staging keys.
func (r *PostgresRepository) CreatePending(ctx context.Context, sc middleware.StoreContext, input CreatePendingInput) (Media, error) {
	var created Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		m, err := scanMedia(tx.QueryRow(ctx, `
			INSERT INTO public.media (
				id, tenant_id, store_id, object_key, staging_object_key, original_filename,
				mime_type, file_size_bytes, alt_text, upload_status, expires_at, created_by
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, 'pending', $10, $11::uuid)
			RETURNING `+mediaSelectCols,
			input.MediaID, sc.TenantID, sc.StoreID, input.ObjectKey, input.StagingObjectKey,
			input.Filename, input.MimeType, input.FileSizeBytes, input.AltText,
			input.ExpiresAt.UTC(), sc.UserID,
		))
		if err != nil {
			return err
		}
		created = m
		return nil
	})
	if err != nil {
		return Media{}, fmt.Errorf("media: create pending record: %w", err)
	}
	return created, nil
}

// GetByID fetches one media record inside the authorized store RLS context.
func (r *PostgresRepository) GetByID(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error) {
	var out Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		m, err := scanMedia(tx.QueryRow(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			mediaID, sc.TenantID, sc.StoreID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		variants, err := loadVariantsByMediaIDs(ctx, tx, sc, []string{m.ID})
		if err != nil {
			return err
		}
		m.Variants = variants[m.ID]
		one := []Media{m}
		if err := attachProcessingJobStates(ctx, tx, sc, one); err != nil {
			return err
		}
		out = one[0]
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// MarkReady locks the media row and atomically transitions pending -> ready with the promoted
// immutable final object key, SHA-256 digest, verified dimensions, and generated WebP variants.
// When already ready, Won is false and the existing winning Media record (with variants) is returned unchanged.
func (r *PostgresRepository) MarkReady(ctx context.Context, sc middleware.StoreContext, input MarkReadyInput) (MarkReadyResult, error) {
	var res MarkReadyResult
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanMedia(tx.QueryRow(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			FOR UPDATE`, mediaIDOrEmpty(input.MediaID), sc.TenantID, sc.StoreID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current.UploadStatus == UploadStatusReady {
			variants, vErr := loadVariantsByMediaIDs(ctx, tx, sc, []string{current.ID})
			if vErr != nil {
				return vErr
			}
			current.Variants = variants[current.ID]
			res = MarkReadyResult{Media: current, Won: false}
			return nil
		}
		if current.UploadStatus == UploadStatusFailed {
			return fmt.Errorf("%w: upload already marked failed", ErrConflict)
		}

		updated, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET upload_status = 'ready',
			    object_key = $2,
			    verified_sha256 = $3,
			    width = $4,
			    height = $5,
			    file_size_bytes = $6,
			    updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $7::uuid
			  AND store_id = $8::uuid
			  AND upload_status = 'pending'
			RETURNING `+mediaSelectCols,
			input.MediaID, input.ObjectKey, input.VerifiedSHA256,
			input.Width, input.Height, input.VerifiedSize,
			sc.TenantID, sc.StoreID,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: upload state changed concurrently", ErrConflict)
			}
			return err
		}

		if len(input.Variants) > 0 {
			inserted := make([]MediaVariant, 0, len(input.Variants))
			for _, v := range input.Variants {
				var mv MediaVariant
				if err := tx.QueryRow(ctx, `
					INSERT INTO public.media_variants (
						id, tenant_id, store_id, media_id, variant_name, object_key,
						mime_type, width, height, file_size_bytes, verified_sha256
					)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11)
					RETURNING id::text, variant_name, object_key, verified_sha256,
					          mime_type, width, height, file_size_bytes, created_at`,
					v.ID, sc.TenantID, sc.StoreID, updated.ID, v.Name, v.ObjectKey,
					v.MimeType, v.Width, v.Height, v.FileSizeBytes, v.VerifiedSHA256,
				).Scan(&mv.ID, &mv.Name, &mv.ObjectKey, &mv.VerifiedSHA256,
					&mv.MimeType, &mv.Width, &mv.Height, &mv.FileSizeBytes, &mv.CreatedAt); err != nil {
					return err
				}
				inserted = append(inserted, mv)
			}
			updated.Variants = inserted
		}

		res = MarkReadyResult{Media: updated, Won: true}
		return nil
	})
	if err != nil {
		return MarkReadyResult{}, err
	}
	return res, nil
}

// MarkProcessingAndEnqueue atomically transitions pending -> processing with the promoted
// immutable final original key AND enqueues the media.optimize background job in the same tx.
func (r *PostgresRepository) MarkProcessingAndEnqueue(
	ctx context.Context,
	sc middleware.StoreContext,
	input MarkProcessingInput,
	enq JobEnqueuer,
) (MarkProcessingResult, error) {
	if enq == nil {
		return MarkProcessingResult{}, errors.New("media: job enqueuer must not be nil")
	}
	var res MarkProcessingResult
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanMedia(tx.QueryRow(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			FOR UPDATE`, input.MediaID, sc.TenantID, sc.StoreID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current.UploadStatus == UploadStatusReady || current.UploadStatus == UploadStatusProcessing {
			if current.UploadStatus == UploadStatusReady {
				variants, vErr := loadVariantsByMediaIDs(ctx, tx, sc, []string{current.ID})
				if vErr != nil {
					return vErr
				}
				current.Variants = variants[current.ID]
			}
			res = MarkProcessingResult{Media: current, Won: false}
			return nil
		}
		if current.UploadStatus == UploadStatusFailed {
			return fmt.Errorf("%w: upload already marked failed", ErrConflict)
		}

		updated, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET upload_status = 'processing',
			    object_key = $2,
			    promotion_id = $3::uuid,
			    verified_sha256 = $4,
			    width = $5,
			    height = $6,
			    file_size_bytes = $7,
			    processing_error = NULL,
			    updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $8::uuid
			  AND store_id = $9::uuid
			  AND upload_status = 'pending'
			RETURNING `+mediaSelectCols,
			input.MediaID, input.ObjectKey, input.PromotionID, input.VerifiedSHA256,
			input.Width, input.Height, input.VerifiedSize,
			sc.TenantID, sc.StoreID,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: upload state changed concurrently", ErrConflict)
			}
			return err
		}

		if _, _, err := enq.EnqueueTx(ctx, tx, jobs.EnqueueInput{
			TenantID: sc.TenantID,
			StoreID:  sc.StoreID,
			Type:     JobTypeMediaOptimize,
			Payload: OptimizeJobPayload{
				MediaID:     updated.ID,
				PromotionID: input.PromotionID,
			},
			IdempotencyKey: fmt.Sprintf("media:%s:%s", updated.ID, input.PromotionID),
		}); err != nil {
			return err
		}

		res = MarkProcessingResult{Media: updated, Won: true}
		return nil
	})
	if err != nil {
		return MarkProcessingResult{}, err
	}
	return res, nil
}

// CompleteProcessing locks the media row, inserts generated variants idempotently, and
// transitions processing -> ready. Returns ErrNotFound if the asset was deleted while processing.
func (r *PostgresRepository) CompleteProcessing(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID string,
	variants []MarkReadyVariantInput,
) (MarkReadyResult, error) {
	var res MarkReadyResult
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanMedia(tx.QueryRow(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			FOR UPDATE`, mediaID, sc.TenantID, sc.StoreID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current.UploadStatus == UploadStatusReady {
			existing, vErr := loadVariantsByMediaIDs(ctx, tx, sc, []string{current.ID})
			if vErr != nil {
				return vErr
			}
			current.Variants = existing[current.ID]
			res = MarkReadyResult{Media: current, Won: false}
			return nil
		}
		if current.UploadStatus != UploadStatusProcessing {
			return fmt.Errorf("%w: media is not in processing state", ErrConflict)
		}

		for _, v := range variants {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.media_variants (
					id, tenant_id, store_id, media_id, variant_name, object_key,
					mime_type, width, height, file_size_bytes, verified_sha256
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11)
				ON CONFLICT (media_id, variant_name) DO NOTHING`,
				v.ID, sc.TenantID, sc.StoreID, current.ID, v.Name, v.ObjectKey,
				v.MimeType, v.Width, v.Height, v.FileSizeBytes, v.VerifiedSHA256,
			); err != nil {
				return err
			}
		}

		updated, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET upload_status = 'ready',
			    processing_error = NULL,
			    processed_at = NOW(),
			    updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $2::uuid
			  AND store_id = $3::uuid
			  AND upload_status = 'processing'
			RETURNING `+mediaSelectCols,
			mediaID, sc.TenantID, sc.StoreID,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: media state changed concurrently", ErrConflict)
			}
			return err
		}
		loaded, err := loadVariantsByMediaIDs(ctx, tx, sc, []string{updated.ID})
		if err != nil {
			return err
		}
		updated.Variants = loaded[updated.ID]
		res = MarkReadyResult{Media: updated, Won: true}
		return nil
	})
	if err != nil {
		return MarkReadyResult{}, err
	}
	return res, nil
}

// RecordProcessingFailure persists a bounded diagnostic message and increments processing_attempts.
// When markFailed is true, a processing row transitions to failed so merchants can retry explicitly.
func (r *PostgresRepository) RecordProcessingFailure(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID, errMsg string,
	markFailed bool,
) error {
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if markFailed {
			_, err := tx.Exec(ctx, `
				UPDATE public.media
				SET upload_status = 'failed',
				    processing_error = $4,
				    processing_attempts = processing_attempts + 1,
				    updated_at = NOW()
				WHERE id = $1::uuid
				  AND tenant_id = $2::uuid
				  AND store_id = $3::uuid
				  AND upload_status = 'processing'`,
				mediaID, sc.TenantID, sc.StoreID, errMsg,
			)
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE public.media
			SET processing_error = $4,
			    processing_attempts = processing_attempts + 1,
			    updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $2::uuid
			  AND store_id = $3::uuid
			  AND upload_status = 'processing'`,
			mediaID, sc.TenantID, sc.StoreID, errMsg,
		)
		return err
	})
}

// RetryProcessingAndEnqueue transitions a failed post-promotion media record back to processing
// and enqueues a new media.optimize job atomically. Pre-promotion failures (missing promotion_id
// or staging object_key) are rejected so AUD-001/AUD-012 verification cannot be bypassed.
func (r *PostgresRepository) RetryProcessingAndEnqueue(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID string,
	enq JobEnqueuer,
) (Media, error) {
	if enq == nil {
		return Media{}, errors.New("media: job enqueuer must not be nil")
	}
	var out Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanMedia(tx.QueryRow(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			FOR UPDATE`, mediaID, sc.TenantID, sc.StoreID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current.UploadStatus == UploadStatusReady {
			loaded, vErr := loadVariantsByMediaIDs(ctx, tx, sc, []string{current.ID})
			if vErr != nil {
				return vErr
			}
			current.Variants = loaded[current.ID]
			out = current
			return nil
		}
		if current.UploadStatus == UploadStatusProcessing {
			one := []Media{current}
			if jErr := attachProcessingJobStates(ctx, tx, sc, one); jErr != nil {
				return jErr
			}
			current = one[0]
			switch current.ProcessingJobStatus {
			case jobs.StatusFailed, jobs.StatusDeadLetter, jobs.StatusCancelled, "missing":
				// Recoverable stuck-processing state: allow explicit retry below.
			default:
				out = current
				return nil
			}
		} else if current.UploadStatus != UploadStatusFailed {
			return fmt.Errorf("%w: upload must be re-uploaded before processing can run", ErrConflict)
		}
		if current.PromotionID == "" || len(current.ObjectKey) == 0 ||
			(len(current.ObjectKey) >= len(StagingKeyPrefix) && current.ObjectKey[:len(StagingKeyPrefix)] == StagingKeyPrefix) {
			return fmt.Errorf("%w: upload must be re-uploaded before processing can run", ErrConflict)
		}

		// Never enqueue a duplicate active job for the same media asset.
		var hasActiveJob bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM public.background_jobs
				WHERE tenant_id = $1::uuid
				  AND store_id = $2::uuid
				  AND job_type = $3
				  AND payload->>'media_id' = $4
				  AND status IN ('pending', 'processing')
			)`,
			sc.TenantID, sc.StoreID, JobTypeMediaOptimize, current.ID,
		).Scan(&hasActiveJob); err != nil {
			return err
		}
		if hasActiveJob {
			current.ProcessingJobStatus = jobs.StatusPending
			out = current
			return nil
		}

		var priorJobs int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.background_jobs
			WHERE tenant_id = $1::uuid
			  AND store_id = $2::uuid
			  AND job_type = $3
			  AND payload->>'media_id' = $4`,
			sc.TenantID, sc.StoreID, JobTypeMediaOptimize, current.ID,
		).Scan(&priorJobs); err != nil {
			return err
		}

		updated, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET upload_status = 'processing',
			    processing_error = NULL,
			    updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $2::uuid
			  AND store_id = $3::uuid
			  AND upload_status IN ('failed', 'processing')
			RETURNING `+mediaSelectCols,
			mediaID, sc.TenantID, sc.StoreID,
		))
		if err != nil {
			return err
		}

		if _, _, err := enq.EnqueueTx(ctx, tx, jobs.EnqueueInput{
			TenantID: sc.TenantID,
			StoreID:  sc.StoreID,
			Type:     JobTypeMediaOptimize,
			Payload: OptimizeJobPayload{
				MediaID:     updated.ID,
				PromotionID: updated.PromotionID,
			},
			IdempotencyKey: fmt.Sprintf("media:%s:%s:retry:%d", updated.ID, updated.PromotionID, priorJobs+1),
		}); err != nil {
			return err
		}
		updated.ProcessingJobStatus = jobs.StatusPending

		out = updated
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// MarkFailed conditionally transitions a pending media record to failed.
// It returns marked=true ONLY when this call actually changed the row from pending -> failed,
// ensuring losing concurrent callers never delete objects owned by another transition.
func (r *PostgresRepository) MarkFailed(ctx context.Context, sc middleware.StoreContext, mediaID string) (bool, error) {
	var marked bool
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE public.media
			SET upload_status = 'failed', updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $2::uuid
			  AND store_id = $3::uuid
			  AND upload_status = 'pending'`,
			mediaID, sc.TenantID, sc.StoreID)
		if err != nil {
			return err
		}
		marked = tag.RowsAffected() == 1
		return nil
	})
	if err != nil {
		return false, err
	}
	return marked, nil
}

// ClearStagingKey clears staging_object_key only when it matches the exact deleted key.
func (r *PostgresRepository) ClearStagingKey(ctx context.Context, sc middleware.StoreContext, mediaID, stagingObjectKey string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE public.media
			SET staging_object_key = NULL, updated_at = NOW()
			WHERE id = $1::uuid
			  AND tenant_id = $2::uuid
			  AND store_id = $3::uuid
			  AND staging_object_key = $4`,
			mediaID, sc.TenantID, sc.StoreID, stagingObjectKey)
		return err
	})
}

// ClaimAbandonedStagingForStore marks expired pending rows as failed and claims abandoned staging
// keys strictly inside the authorized store RLS context.
func (r *PostgresRepository) ClaimAbandonedStagingForStore(
	ctx context.Context,
	sc middleware.StoreContext,
	grace time.Duration,
	limit int,
) ([]AbandonedStagingItem, error) {
	if grace < 0 {
		grace = 0
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	var items []AbandonedStagingItem
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH candidates AS (
				SELECT id
				FROM public.media
				WHERE tenant_id = $1::uuid
				  AND store_id = $2::uuid
				  AND staging_object_key IS NOT NULL
				  AND staging_object_key LIKE 'staging/%'
				  AND (
				      (upload_status = 'pending' AND expires_at <= NOW() - $3::interval)
				      OR (upload_status = 'failed' AND updated_at <= NOW() - $3::interval)
				      OR (upload_status = 'ready' AND updated_at <= NOW() - $3::interval)
				  )
				ORDER BY expires_at ASC, id ASC
				LIMIT $4
				FOR UPDATE SKIP LOCKED
			)
			UPDATE public.media m
			SET upload_status = CASE WHEN m.upload_status = 'pending' THEN 'failed' ELSE m.upload_status END,
			    updated_at = NOW()
			FROM candidates c
			WHERE m.id = c.id
			RETURNING m.id::text, m.staging_object_key`,
			sc.TenantID, sc.StoreID, formatInterval(grace), limit,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var it AbandonedStagingItem
			if err := rows.Scan(&it.MediaID, &it.StagingObjectKey); err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("media: claim store abandoned staging: %w", err)
	}
	return items, nil
}

// ClaimAbandonedStagingGlobal invokes the narrow SECURITY DEFINER cleanup claimer across tenants
// for the maintenance CLI, returning only (media_id, staging_object_key).
func (r *PostgresRepository) ClaimAbandonedStagingGlobal(ctx context.Context, grace time.Duration, limit int) ([]AbandonedStagingItem, error) {
	if grace < 0 {
		grace = 0
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	rows, err := r.db.Pool().Query(ctx, `
		SELECT media_id::text, staging_object_key
		FROM public.claim_abandoned_media_staging($1::interval, $2)`,
		formatInterval(grace), limit,
	)
	if err != nil {
		return nil, fmt.Errorf("media: claim global abandoned staging: %w", err)
	}
	defer rows.Close()

	var items []AbandonedStagingItem
	for rows.Next() {
		var it AbandonedStagingItem
		if err := rows.Scan(&it.MediaID, &it.StagingObjectKey); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// ClearAbandonedStagingKeyGlobal clears a deleted staging key via the narrow SECURITY DEFINER helper.
func (r *PostgresRepository) ClearAbandonedStagingKeyGlobal(ctx context.Context, mediaID, stagingObjectKey string) error {
	_, err := r.db.Pool().Exec(ctx, `
		SELECT public.clear_media_staging_key($1::uuid, $2)`,
		mediaID, stagingObjectKey,
	)
	if err != nil {
		return fmt.Errorf("media: clear global staging key: %w", err)
	}
	return nil
}

// List returns paginated store-scoped media records optionally filtered by upload status.
func (r *PostgresRepository) List(ctx context.Context, sc middleware.StoreContext, status *string, page, limit int) ([]Media, PageMeta, error) {
	var items []Media
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.media
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid
			  AND ($3::text IS NULL OR upload_status = $3)`,
			sc.TenantID, sc.StoreID, status,
		).Scan(&total); err != nil {
			return err
		}

		offset := (page - 1) * limit
		rows, err := tx.Query(ctx, `
			SELECT `+mediaSelectCols+`
			FROM public.media
			WHERE tenant_id = $1::uuid AND store_id = $2::uuid
			  AND ($3::text IS NULL OR upload_status = $3)
			ORDER BY created_at DESC, id DESC
			LIMIT $4 OFFSET $5`,
			sc.TenantID, sc.StoreID, status, limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			m, err := scanMedia(rows)
			if err != nil {
				return err
			}
			items = append(items, m)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		if len(items) > 0 {
			ids := make([]string, len(items))
			for i := range items {
				ids[i] = items[i].ID
			}
			byMedia, err := loadVariantsByMediaIDs(ctx, tx, sc, ids)
			if err != nil {
				return err
			}
			for i := range items {
				items[i].Variants = byMedia[items[i].ID]
			}
			if err := attachProcessingJobStates(ctx, tx, sc, items); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("media: list records: %w", err)
	}
	if items == nil {
		items = []Media{}
	}
	return items, PageMeta{Page: page, Limit: limit, Total: total}, nil
}

// UpdateAltText updates editable metadata on an authorized store media record.
func (r *PostgresRepository) UpdateAltText(ctx context.Context, sc middleware.StoreContext, mediaID, altText string) (Media, error) {
	var out Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		m, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET alt_text = $2, updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $3::uuid AND store_id = $4::uuid
			RETURNING `+mediaSelectCols,
			mediaID, altText, sc.TenantID, sc.StoreID,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		variants, err := loadVariantsByMediaIDs(ctx, tx, sc, []string{m.ID})
		if err != nil {
			return err
		}
		m.Variants = variants[m.ID]
		one := []Media{m}
		if err := attachProcessingJobStates(ctx, tx, sc, one); err != nil {
			return err
		}
		out = one[0]
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// DeleteWithKeys removes the media record (cascading media_variants) in a short transaction and
// returns final, staging, and variant object keys so S3 deletions execute outside PostgreSQL transactions.
func (r *PostgresRepository) DeleteWithKeys(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID string,
) (finalObjectKey, stagingObjectKey string, variantObjectKeys []string, err error) {
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		vRows, qErr := tx.Query(ctx, `
			SELECT object_key
			FROM public.media_variants
			WHERE media_id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid`,
			mediaID, sc.TenantID, sc.StoreID,
		)
		if qErr != nil {
			return qErr
		}
		defer vRows.Close()
		for vRows.Next() {
			var vk string
			if sErr := vRows.Scan(&vk); sErr != nil {
				return sErr
			}
			variantObjectKeys = append(variantObjectKeys, vk)
		}
		if rErr := vRows.Err(); rErr != nil {
			return rErr
		}

		if qErr := tx.QueryRow(ctx, `
			DELETE FROM public.media
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid
			RETURNING object_key, COALESCE(staging_object_key, '')`,
			mediaID, sc.TenantID, sc.StoreID,
		).Scan(&finalObjectKey, &stagingObjectKey); qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return qErr
		}
		return nil
	})
	if err != nil {
		return "", "", nil, err
	}
	return finalObjectKey, stagingObjectKey, variantObjectKeys, nil
}

// ResolveReadyMedia looks up a verified, non-staging ready media asset (or named WebP variant)
// belonging to an active store and tenant using public.resolve_ready_media.
func (r *PostgresRepository) ResolveReadyMedia(ctx context.Context, mediaID, variantName string) (ResolvedPublicMedia, error) {
	var out ResolvedPublicMedia
	var variantArg *string
	if variantName != "" {
		variantArg = &variantName
	}
	err := r.db.Pool().QueryRow(ctx, `
		SELECT object_key, mime_type, COALESCE(verified_sha256, ''), file_size_bytes
		FROM public.resolve_ready_media($1::uuid, $2)`,
		mediaID, variantArg,
	).Scan(&out.ObjectKey, &out.MimeType, &out.VerifiedSHA256, &out.FileSizeBytes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolvedPublicMedia{}, ErrNotFound
		}
		return ResolvedPublicMedia{}, fmt.Errorf("media: resolve ready media: %w", err)
	}
	return out, nil
}

func loadVariantsByMediaIDs(
	ctx context.Context,
	tx pgx.Tx,
	sc middleware.StoreContext,
	mediaIDs []string,
) (map[string][]MediaVariant, error) {
	out := make(map[string][]MediaVariant, len(mediaIDs))
	if len(mediaIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT media_id::text, id::text, variant_name, object_key, verified_sha256,
		       mime_type, width, height, file_size_bytes, created_at
		FROM public.media_variants
		WHERE tenant_id = $1::uuid
		  AND store_id = $2::uuid
		  AND media_id = ANY($3::uuid[])
		ORDER BY width ASC, variant_name ASC`,
		sc.TenantID, sc.StoreID, mediaIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var mediaID string
		var mv MediaVariant
		if err := rows.Scan(
			&mediaID, &mv.ID, &mv.Name, &mv.ObjectKey, &mv.VerifiedSHA256,
			&mv.MimeType, &mv.Width, &mv.Height, &mv.FileSizeBytes, &mv.CreatedAt,
		); err != nil {
			return nil, err
		}
		out[mediaID] = append(out[mediaID], mv)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func attachProcessingJobStates(
	ctx context.Context,
	tx pgx.Tx,
	sc middleware.StoreContext,
	items []Media,
) error {
	var procIDs []string
	for i := range items {
		if items[i].UploadStatus == UploadStatusProcessing {
			procIDs = append(procIDs, items[i].ID)
		}
	}
	if len(procIDs) == 0 {
		return nil
	}

	type jobState struct {
		status    string
		lastError string
	}
	byMedia := make(map[string]jobState, len(procIDs))
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (payload->>'media_id')
		       payload->>'media_id',
		       status,
		       COALESCE(last_error, '')
		FROM public.background_jobs
		WHERE tenant_id = $1::uuid
		  AND store_id = $2::uuid
		  AND job_type = $3
		  AND payload->>'media_id' = ANY($4::text[])
		ORDER BY payload->>'media_id', created_at DESC, id DESC`,
		sc.TenantID, sc.StoreID, JobTypeMediaOptimize, procIDs,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var mediaID string
		var js jobState
		if err := rows.Scan(&mediaID, &js.status, &js.lastError); err != nil {
			return err
		}
		byMedia[mediaID] = js
	}
	if err := rows.Err(); err != nil {
		return err
	}

	const missingJobGrace = 30 * time.Second
	now := time.Now().UTC()
	for i := range items {
		if items[i].UploadStatus != UploadStatusProcessing {
			continue
		}
		js, ok := byMedia[items[i].ID]
		if !ok {
			if now.Sub(items[i].UpdatedAt) >= missingJobGrace {
				items[i].ProcessingJobStatus = "missing"
				if items[i].ProcessingError == "" {
					items[i].ProcessingError = "background processing job is missing; retry to requeue"
				}
			}
			continue
		}
		items[i].ProcessingJobStatus = js.status
		if items[i].ProcessingError == "" {
			switch js.status {
			case jobs.StatusFailed, jobs.StatusDeadLetter, jobs.StatusCancelled:
				if js.lastError != "" {
					items[i].ProcessingError = js.lastError
				} else {
					items[i].ProcessingError = "background media processing failed"
				}
			}
		}
	}
	return nil
}

func formatInterval(d time.Duration) string {
	secs := int64(d / time.Second)
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("%d seconds", secs)
}

func mediaIDOrEmpty(id string) string {
	return id
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func scanMedia(row pgx.Row) (Media, error) {
	var m Media
	var statusStr string
	err := row.Scan(
		&m.ID, &m.TenantID, &m.StoreID, &m.ObjectKey,
		&m.StagingObjectKey, &m.PromotionID, &m.VerifiedSHA256,
		&m.OriginalFilename, &m.MimeType, &m.FileSizeBytes, &m.Width, &m.Height, &m.AltText,
		&statusStr, &m.ProcessingError, &m.ProcessingAttempts, &m.ProcessedAt,
		&m.ExpiresAt, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return Media{}, err
	}
	m.UploadStatus = UploadStatus(statusStr)
	return m, nil
}
