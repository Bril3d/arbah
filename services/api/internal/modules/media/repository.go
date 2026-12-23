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

// Repository defines RLS-scoped persistence for store media records.
type Repository interface {
	CreatePending(ctx context.Context, sc middleware.StoreContext, mediaID, objectKey, filename, mimeType string, fileSize int64, altText string, expiresAt time.Time) (Media, error)
	GetByID(ctx context.Context, sc middleware.StoreContext, mediaID string) (Media, error)
	MarkReady(ctx context.Context, sc middleware.StoreContext, mediaID string, width, height int, verifiedSize int64) (Media, error)
	MarkFailed(ctx context.Context, sc middleware.StoreContext, mediaID string) error
	List(ctx context.Context, sc middleware.StoreContext, status *string, page, limit int) ([]Media, PageMeta, error)
	UpdateAltText(ctx context.Context, sc middleware.StoreContext, mediaID, altText string) (Media, error)
	DeleteWithCallback(ctx context.Context, sc middleware.StoreContext, mediaID string, deleteObjectFn func(ctx context.Context, objectKey string) error) error
}

// PostgresRepository implements Repository with transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a media PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("media: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// CreatePending inserts a pending media record with server-generated ID and object key.
func (r *PostgresRepository) CreatePending(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID, objectKey, filename, mimeType string,
	fileSize int64,
	altText string,
	expiresAt time.Time,
) (Media, error) {
	var created Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		m, err := scanMedia(tx.QueryRow(ctx, `
			INSERT INTO public.media (
				id, tenant_id, store_id, object_key, original_filename, mime_type,
				file_size_bytes, alt_text, upload_status, expires_at, created_by
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, 'pending', $9, $10::uuid)
			RETURNING id::text, tenant_id::text, store_id::text, object_key, original_filename,
			          mime_type, file_size_bytes, width, height, alt_text, upload_status,
			          expires_at, created_by::text, created_at, updated_at`,
			mediaID, sc.TenantID, sc.StoreID, objectKey, filename, mimeType,
			fileSize, altText, expiresAt.UTC(), sc.UserID,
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
			SELECT id::text, tenant_id::text, store_id::text, object_key, original_filename,
			       mime_type, file_size_bytes, width, height, alt_text, upload_status,
			       expires_at, created_by::text, created_at, updated_at
			FROM public.media
			WHERE id = $1::uuid`, mediaID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = m
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// MarkReady locks the media row and transitions a pending record to ready with verified dimensions.
// Repeated completion calls on an already-ready record return the ready record idempotently.
func (r *PostgresRepository) MarkReady(ctx context.Context, sc middleware.StoreContext, mediaID string, width, height int, verifiedSize int64) (Media, error) {
	var out Media
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanMedia(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, object_key, original_filename,
			       mime_type, file_size_bytes, width, height, alt_text, upload_status,
			       expires_at, created_by::text, created_at, updated_at
			FROM public.media
			WHERE id = $1::uuid
			FOR UPDATE`, mediaID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current.UploadStatus == UploadStatusReady {
			out = current
			return nil
		}
		if current.UploadStatus == UploadStatusFailed {
			return fmt.Errorf("%w: upload already marked failed", ErrConflict)
		}

		updated, err := scanMedia(tx.QueryRow(ctx, `
			UPDATE public.media
			SET upload_status = 'ready',
			    width = $2,
			    height = $3,
			    file_size_bytes = $4,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, object_key, original_filename,
			          mime_type, file_size_bytes, width, height, alt_text, upload_status,
			          expires_at, created_by::text, created_at, updated_at`,
			mediaID, width, height, verifiedSize,
		))
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// MarkFailed marks a pending media record as failed.
func (r *PostgresRepository) MarkFailed(ctx context.Context, sc middleware.StoreContext, mediaID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE public.media
			SET upload_status = 'failed', updated_at = NOW()
			WHERE id = $1::uuid AND upload_status = 'pending'`, mediaID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return nil
	})
}

// List returns paginated store-scoped media records optionally filtered by upload status.
func (r *PostgresRepository) List(ctx context.Context, sc middleware.StoreContext, status *string, page, limit int) ([]Media, PageMeta, error) {
	var items []Media
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.media
			WHERE ($1::text IS NULL OR upload_status = $1)`, status,
		).Scan(&total); err != nil {
			return err
		}

		offset := (page - 1) * limit
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, object_key, original_filename,
			       mime_type, file_size_bytes, width, height, alt_text, upload_status,
			       expires_at, created_by::text, created_at, updated_at
			FROM public.media
			WHERE ($1::text IS NULL OR upload_status = $1)
			ORDER BY created_at DESC, id DESC
			LIMIT $2 OFFSET $3`,
			status, limit, offset,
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
		return rows.Err()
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
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, object_key, original_filename,
			          mime_type, file_size_bytes, width, height, alt_text, upload_status,
			          expires_at, created_by::text, created_at, updated_at`,
			mediaID, altText,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = m
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return out, nil
}

// DeleteWithCallback locks and removes the media record, invokes deleteObjectFn before committing,
// and rolls back the database delete if object removal fails.
func (r *PostgresRepository) DeleteWithCallback(
	ctx context.Context,
	sc middleware.StoreContext,
	mediaID string,
	deleteObjectFn func(ctx context.Context, objectKey string) error,
) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var objectKey string
		if err := tx.QueryRow(ctx, `
			DELETE FROM public.media
			WHERE id = $1::uuid
			RETURNING object_key`, mediaID).Scan(&objectKey); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if deleteObjectFn != nil {
			if err := deleteObjectFn(ctx, objectKey); err != nil {
				return err
			}
		}
		return nil
	})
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
		&m.ID, &m.TenantID, &m.StoreID, &m.ObjectKey, &m.OriginalFilename,
		&m.MimeType, &m.FileSizeBytes, &m.Width, &m.Height, &m.AltText, &statusStr,
		&m.ExpiresAt, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return Media{}, err
	}
	m.UploadStatus = UploadStatus(statusStr)
	return m, nil
}
