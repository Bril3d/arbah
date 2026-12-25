package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

const mediaSelectCols = `
	id::text, tenant_id::text, store_id::text, object_key,
	COALESCE(staging_object_key, ''), COALESCE(verified_sha256, ''),
	original_filename, mime_type, file_size_bytes, width, height, alt_text,
	upload_status, expires_at, created_by::text, created_at, updated_at`

// Repository defines RLS-scoped persistence for store media records.
type Repository interface {
	CreatePending(ctx context.Context, sc middleware.StoreContext, input CreatePendingInput) (Media, error)
	GetByID(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error)
	MarkReady(ctx context.Context, sc middleware.StoreContext, input MarkReadyInput) (MarkReadyResult, error)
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
		out = m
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
		out = m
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
		&m.StagingObjectKey, &m.VerifiedSHA256,
		&m.OriginalFilename, &m.MimeType, &m.FileSizeBytes, &m.Width, &m.Height, &m.AltText,
		&statusStr, &m.ExpiresAt, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return Media{}, err
	}
	m.UploadStatus = UploadStatus(statusStr)
	return m, nil
}
