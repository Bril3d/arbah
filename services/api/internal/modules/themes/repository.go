package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// DefaultConfigBuilder synthesizes a validated default ThemeConfigDocument JSON payload
// using the store's name and optional legacy public settings.
type DefaultConfigBuilder func(storeName string, legacyPublicSettings json.RawMessage) ([]byte, error)

// Repository defines persistence operations for store themes, preview sessions,
// and public published theme resolution.
type Repository interface {
	GetStoreThemeBundle(ctx context.Context, sc middleware.StoreContext) (StoreThemeBundle, error)
	SaveDraft(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, themeVersion string, expectedRevision int, draftJSON []byte) (StoredThemeConfig, error)
	PublishTheme(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, themeVersion string, expectedRevision *int, activate bool, buildDefault DefaultConfigBuilder) (StoredThemeConfig, StoredThemeSelection, error)
	UnpublishTheme(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, expectedRevision *int) (StoredThemeConfig, error)
	ResetDraftToPublished(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, themeVersion string, expectedRevision int, buildDefault DefaultConfigBuilder) (StoredThemeConfig, error)
	SwitchActiveTheme(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, themeVersion string, expectedSelectionRevision *int, buildDefault DefaultConfigBuilder) (StoredThemeSelection, StoredThemeConfig, error)

	CreatePreviewSession(ctx context.Context, sc middleware.StoreContext, themeKey ThemeKey, codeHash string, createdAt, codeExpiresAt, expiresAt time.Time) ([]string, error)
	ExchangePreviewCode(ctx context.Context, tenantID, storeID, codeHash, tokenHash string, now time.Time) (ThemeKey, time.Time, error)
	ResolvePreviewByToken(ctx context.Context, tenantID, storeID, tokenHash string, now time.Time) (ThemeKey, string, int, json.RawMessage, error)
	RevokePreviewToken(ctx context.Context, tenantID, storeID, tokenHash string, now time.Time) error

	ResolvePublishedThemeByDomain(ctx context.Context, normalizedDomain string) (PublishedThemeLookupRow, error)
}

// PostgresRepository implements Repository backed by PostgreSQL with transaction-local RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a PostgresRepository with a required database pool.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("themes: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// GetStoreThemeBundle loads store metadata, active theme selection, and persisted theme configs.
func (r *PostgresRepository) GetStoreThemeBundle(ctx context.Context, sc middleware.StoreContext) (StoreThemeBundle, error) {
	var bundle StoreThemeBundle
	bundle.Configs = make(map[ThemeKey]StoredThemeConfig)

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		storeName, legacySettings, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, false)
		if err != nil {
			return err
		}
		bundle.StoreName = storeName
		bundle.LegacyPublicSettings = legacySettings

		var sel StoredThemeSelection
		var activeKey string
		err = tx.QueryRow(ctx, `
			SELECT active_theme_key, revision, switched_at, updated_at
			FROM public.store_theme_selections
			WHERE store_id = $1::uuid`, sc.StoreID,
		).Scan(&activeKey, &sel.Revision, &sel.SwitchedAt, &sel.UpdatedAt)
		if err == nil {
			sel.ActiveThemeKey = ThemeKey(activeKey)
			bundle.Selection = &sel
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT id::text, theme_key, theme_version, draft_config, published_config,
			       revision, published_revision, published_at, updated_at
			FROM public.store_theme_configs
			WHERE store_id = $1::uuid
			ORDER BY theme_key ASC`, sc.StoreID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			cfg, err := scanStoredThemeConfig(rows)
			if err != nil {
				return err
			}
			bundle.Configs[cfg.ThemeKey] = cfg
		}
		if err := rows.Err(); err != nil {
			return err
		}

		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.store_theme_preview_sessions
				WHERE store_id = $1::uuid
			)`, sc.StoreID,
		).Scan(&bundle.HasPreviewed)
	})
	if err != nil {
		return StoreThemeBundle{}, fmt.Errorf("themes: get store theme bundle: %w", err)
	}
	return bundle, nil
}

// SaveDraft atomically updates or initializes draft_config with optimistic revision locking.
func (r *PostgresRepository) SaveDraft(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	themeVersion string,
	expectedRevision int,
	draftJSON []byte,
) (StoredThemeConfig, error) {
	var out StoredThemeConfig
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, _, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, true); err != nil {
			return err
		}

		current, found, err := lockThemeConfig(ctx, tx, sc.StoreID, themeKey)
		if err != nil {
			return err
		}
		if !found {
			if expectedRevision != 0 {
				return fmt.Errorf("%w: revision conflict (expected %d, current 0)", ErrConflict, expectedRevision)
			}
			created, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
				INSERT INTO public.store_theme_configs (
					tenant_id, store_id, theme_key, theme_version, draft_config, revision, updated_by
				)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, 1, $6::uuid)
				RETURNING id::text, theme_key, theme_version, draft_config, published_config,
				          revision, published_revision, published_at, updated_at`,
				sc.TenantID, sc.StoreID, string(themeKey), themeVersion, string(draftJSON), sc.UserID,
			))
			if err != nil {
				return err
			}
			out = created
			return nil
		}

		if current.Revision != expectedRevision {
			return fmt.Errorf("%w: revision conflict (expected %d, current %d)", ErrConflict, expectedRevision, current.Revision)
		}

		updated, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
			UPDATE public.store_theme_configs
			SET theme_version = $2,
			    draft_config = $3::jsonb,
			    revision = revision + 1,
			    updated_at = NOW(),
			    updated_by = $4::uuid
			WHERE id = $1::uuid
			RETURNING id::text, theme_key, theme_version, draft_config, published_config,
			          revision, published_revision, published_at, updated_at`,
			current.ID, themeVersion, string(draftJSON), sc.UserID,
		))
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return StoredThemeConfig{}, err
	}
	return out, nil
}

// PublishTheme atomically promotes draft_config to published_config (or initializes both
// from defaults if no draft row exists yet) and optionally activates the theme.
func (r *PostgresRepository) PublishTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	themeVersion string,
	expectedRevision *int,
	activate bool,
	buildDefault DefaultConfigBuilder,
) (StoredThemeConfig, StoredThemeSelection, error) {
	var outCfg StoredThemeConfig
	var outSel StoredThemeSelection

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		storeName, legacySettings, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, true)
		if err != nil {
			return err
		}

		current, found, err := lockThemeConfig(ctx, tx, sc.StoreID, themeKey)
		if err != nil {
			return err
		}

		if !found {
			if expectedRevision != nil && *expectedRevision != 0 {
				return fmt.Errorf("%w: revision conflict (expected %d, current 0)", ErrConflict, *expectedRevision)
			}
			defaultJSON, err := buildDefault(storeName, legacySettings)
			if err != nil {
				return err
			}
			created, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
				INSERT INTO public.store_theme_configs (
					tenant_id, store_id, theme_key, theme_version,
					draft_config, published_config, revision, published_revision,
					published_at, published_by, updated_by
				)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, $5::jsonb, 1, 1, NOW(), $6::uuid, $6::uuid)
				RETURNING id::text, theme_key, theme_version, draft_config, published_config,
				          revision, published_revision, published_at, updated_at`,
				sc.TenantID, sc.StoreID, string(themeKey), themeVersion, string(defaultJSON), sc.UserID,
			))
			if err != nil {
				return err
			}
			outCfg = created
		} else {
			if expectedRevision != nil && current.Revision != *expectedRevision {
				return fmt.Errorf("%w: revision conflict (expected %d, current %d)", ErrConflict, *expectedRevision, current.Revision)
			}
			updated, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
				UPDATE public.store_theme_configs
				SET published_config = draft_config,
				    revision = revision + 1,
				    published_revision = revision + 1,
				    published_at = NOW(),
				    published_by = $2::uuid,
				    updated_at = NOW(),
				    updated_by = $2::uuid
				WHERE id = $1::uuid
				RETURNING id::text, theme_key, theme_version, draft_config, published_config,
				          revision, published_revision, published_at, updated_at`,
				current.ID, sc.UserID,
			))
			if err != nil {
				return err
			}
			outCfg = updated
		}

		if activate {
			var activeKey string
			if err := tx.QueryRow(ctx, `
				INSERT INTO public.store_theme_selections (
					store_id, tenant_id, active_theme_key, revision, switched_at, updated_at, updated_by
				)
				VALUES ($1::uuid, $2::uuid, $3, 1, NOW(), NOW(), $4::uuid)
				ON CONFLICT (store_id) DO UPDATE
				SET active_theme_key = EXCLUDED.active_theme_key,
				    revision = public.store_theme_selections.revision + 1,
				    switched_at = CASE
				        WHEN public.store_theme_selections.active_theme_key <> EXCLUDED.active_theme_key THEN NOW()
				        ELSE public.store_theme_selections.switched_at
				    END,
				    updated_at = NOW(),
				    updated_by = EXCLUDED.updated_by
				RETURNING active_theme_key, revision, switched_at, updated_at`,
				sc.StoreID, sc.TenantID, string(themeKey), sc.UserID,
			).Scan(&activeKey, &outSel.Revision, &outSel.SwitchedAt, &outSel.UpdatedAt); err != nil {
				return err
			}
			outSel.ActiveThemeKey = ThemeKey(activeKey)
		} else {
			var activeKey string
			err := tx.QueryRow(ctx, `
				SELECT active_theme_key, revision, switched_at, updated_at
				FROM public.store_theme_selections
				WHERE store_id = $1::uuid`, sc.StoreID,
			).Scan(&activeKey, &outSel.Revision, &outSel.SwitchedAt, &outSel.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				outSel = StoredThemeSelection{ActiveThemeKey: ThemeKeyMoto, Revision: 0}
			} else if err != nil {
				return err
			} else {
				outSel.ActiveThemeKey = ThemeKey(activeKey)
			}
		}

		return nil
	})
	if err != nil {
		return StoredThemeConfig{}, StoredThemeSelection{}, err
	}
	return outCfg, outSel, nil
}

// UnpublishTheme clears published_config/published_revision/published_at while preserving
// draft_config, store products, orders, domains, and merchant admin access.
func (r *PostgresRepository) UnpublishTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	expectedRevision *int,
) (StoredThemeConfig, error) {
	var outCfg StoredThemeConfig
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, _, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, true); err != nil {
			return err
		}

		current, found, err := lockThemeConfig(ctx, tx, sc.StoreID, themeKey)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		if expectedRevision != nil && current.Revision != *expectedRevision {
			return fmt.Errorf("%w: revision conflict (expected %d, current %d)", ErrConflict, *expectedRevision, current.Revision)
		}

		updated, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
			UPDATE public.store_theme_configs
			SET published_config = NULL,
			    published_revision = NULL,
			    published_at = NULL,
			    published_by = NULL,
			    revision = revision + 1,
			    updated_at = NOW(),
			    updated_by = $2::uuid
			WHERE id = $1::uuid
			RETURNING id::text, theme_key, theme_version, draft_config, published_config,
			          revision, published_revision, published_at, updated_at`,
			current.ID, sc.UserID,
		))
		if err != nil {
			return err
		}
		outCfg = updated
		return nil
	})
	if err != nil {
		return StoredThemeConfig{}, err
	}
	return outCfg, nil
}

// ResetDraftToPublished restores draft_config from published_config (or theme defaults if unpublished).
func (r *PostgresRepository) ResetDraftToPublished(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	themeVersion string,
	expectedRevision int,
	buildDefault DefaultConfigBuilder,
) (StoredThemeConfig, error) {
	var out StoredThemeConfig
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		storeName, legacySettings, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, true)
		if err != nil {
			return err
		}

		current, found, err := lockThemeConfig(ctx, tx, sc.StoreID, themeKey)
		if err != nil {
			return err
		}

		if !found {
			if expectedRevision != 0 {
				return fmt.Errorf("%w: revision conflict (expected %d, current 0)", ErrConflict, expectedRevision)
			}
			defaultJSON, err := buildDefault(storeName, legacySettings)
			if err != nil {
				return err
			}
			created, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
				INSERT INTO public.store_theme_configs (
					tenant_id, store_id, theme_key, theme_version, draft_config, revision, updated_by
				)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, 1, $6::uuid)
				RETURNING id::text, theme_key, theme_version, draft_config, published_config,
				          revision, published_revision, published_at, updated_at`,
				sc.TenantID, sc.StoreID, string(themeKey), themeVersion, string(defaultJSON), sc.UserID,
			))
			if err != nil {
				return err
			}
			out = created
			return nil
		}

		if current.Revision != expectedRevision {
			return fmt.Errorf("%w: revision conflict (expected %d, current %d)", ErrConflict, expectedRevision, current.Revision)
		}

		targetJSON := current.PublishedConfigRaw
		if len(targetJSON) == 0 {
			targetJSON, err = buildDefault(storeName, legacySettings)
			if err != nil {
				return err
			}
		}

		updated, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
			UPDATE public.store_theme_configs
			SET theme_version = $2,
			    draft_config = $3::jsonb,
			    revision = revision + 1,
			    updated_at = NOW(),
			    updated_by = $4::uuid
			WHERE id = $1::uuid
			RETURNING id::text, theme_key, theme_version, draft_config, published_config,
			          revision, published_revision, published_at, updated_at`,
			current.ID, themeVersion, string(targetJSON), sc.UserID,
		))
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return StoredThemeConfig{}, err
	}
	return out, nil
}

// SwitchActiveTheme switches active_theme_key non-destructively while preserving all existing theme configs.
func (r *PostgresRepository) SwitchActiveTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	themeVersion string,
	expectedSelectionRevision *int,
	buildDefault DefaultConfigBuilder,
) (StoredThemeSelection, StoredThemeConfig, error) {
	var outSel StoredThemeSelection
	var outCfg StoredThemeConfig

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		storeName, legacySettings, err := loadStoreMetaAndLegacy(ctx, tx, sc.StoreID, true)
		if err != nil {
			return err
		}

		currentSelRev := 0
		var existingKey string
		err = tx.QueryRow(ctx, `
			SELECT active_theme_key, revision
			FROM public.store_theme_selections
			WHERE store_id = $1::uuid
			FOR UPDATE`, sc.StoreID,
		).Scan(&existingKey, &currentSelRev)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if expectedSelectionRevision != nil && *expectedSelectionRevision != currentSelRev {
			return fmt.Errorf("%w: selection revision conflict (expected %d, current %d)", ErrConflict, *expectedSelectionRevision, currentSelRev)
		}

		// Ensure a config row exists for themeKey without overwriting any previously saved config.
		existingCfg, found, err := lockThemeConfig(ctx, tx, sc.StoreID, themeKey)
		if err != nil {
			return err
		}
		if !found {
			defaultJSON, err := buildDefault(storeName, legacySettings)
			if err != nil {
				return err
			}
			outCfg, err = scanStoredThemeConfig(tx.QueryRow(ctx, `
				INSERT INTO public.store_theme_configs (
					tenant_id, store_id, theme_key, theme_version, draft_config, revision, updated_by
				)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, 1, $6::uuid)
				ON CONFLICT (store_id, theme_key) DO NOTHING
				RETURNING id::text, theme_key, theme_version, draft_config, published_config,
				          revision, published_revision, published_at, updated_at`,
				sc.TenantID, sc.StoreID, string(themeKey), themeVersion, string(defaultJSON), sc.UserID,
			))
			if err != nil {
				return err
			}
		} else {
			outCfg = existingCfg
		}

		var activeKey string
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_theme_selections (
				store_id, tenant_id, active_theme_key, revision, switched_at, updated_at, updated_by
			)
			VALUES ($1::uuid, $2::uuid, $3, 1, NOW(), NOW(), $4::uuid)
			ON CONFLICT (store_id) DO UPDATE
			SET active_theme_key = EXCLUDED.active_theme_key,
			    revision = public.store_theme_selections.revision + 1,
			    switched_at = NOW(),
			    updated_at = NOW(),
			    updated_by = EXCLUDED.updated_by
			RETURNING active_theme_key, revision, switched_at, updated_at`,
			sc.StoreID, sc.TenantID, string(themeKey), sc.UserID,
		).Scan(&activeKey, &outSel.Revision, &outSel.SwitchedAt, &outSel.UpdatedAt); err != nil {
			return err
		}
		outSel.ActiveThemeKey = ThemeKey(activeKey)
		return nil
	})
	if err != nil {
		return StoredThemeSelection{}, StoredThemeConfig{}, err
	}
	return outSel, outCfg, nil
}

// CreatePreviewSession creates a short-lived single-use draft preview code for an authorized member.
func (r *PostgresRepository) CreatePreviewSession(
	ctx context.Context,
	sc middleware.StoreContext,
	themeKey ThemeKey,
	codeHash string,
	createdAt, codeExpiresAt, expiresAt time.Time,
) ([]string, error) {
	var domains []string
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var isMember bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.store_memberships
				WHERE store_id = $1::uuid AND user_id = $2::uuid AND role IN ('owner', 'admin', 'staff')
			)`, sc.StoreID, sc.UserID).Scan(&isMember); err != nil {
			return err
		}
		if !isMember {
			return ErrForbidden
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_theme_preview_sessions (
				tenant_id, store_id, user_id, theme_key, exchange_code_hash, code_expires_at, expires_at, created_at
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8)`,
			sc.TenantID, sc.StoreID, sc.UserID, string(themeKey), codeHash, codeExpiresAt.UTC(), expiresAt.UTC(), createdAt.UTC(),
		); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT domain
			FROM public.store_domains
			WHERE store_id = $1::uuid AND verification_status = 'verified'
			ORDER BY is_primary DESC, created_at ASC`, sc.StoreID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				return err
			}
			domains = append(domains, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if domains == nil {
		domains = []string{}
	}
	return domains, nil
}

// ExchangePreviewCode atomically consumes a single-use exchange code and binds a preview token
// after re-verifying the creator still holds an active store membership.
func (r *PostgresRepository) ExchangePreviewCode(
	ctx context.Context,
	tenantID, storeID, codeHash, tokenHash string,
	now time.Time,
) (ThemeKey, time.Time, error) {
	var themeKey ThemeKey
	var expiresAt time.Time

	err := r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		StoreID:  storeID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		var userID, rawKey string
		err := tx.QueryRow(ctx, `
			UPDATE public.store_theme_preview_sessions
			SET consumed_at = $3,
			    preview_token_hash = $4
			WHERE store_id = $1::uuid
			  AND exchange_code_hash = $2
			  AND consumed_at IS NULL
			  AND revoked_at IS NULL
			  AND code_expires_at > $3
			  AND expires_at > $3
			RETURNING user_id::text, theme_key, expires_at`,
			storeID, codeHash, now.UTC(), tokenHash,
		).Scan(&userID, &rawKey, &expiresAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnauthorized
			}
			return err
		}

		var hasMembership bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.store_memberships
				WHERE store_id = $1::uuid AND user_id = $2::uuid AND role IN ('owner', 'admin', 'staff')
			)`, storeID, userID).Scan(&hasMembership); err != nil {
			return err
		}
		if !hasMembership {
			return ErrUnauthorized
		}

		themeKey = ThemeKey(rawKey)
		return nil
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return themeKey, expiresAt, nil
}

// ResolvePreviewByToken verifies an active preview session token + active store membership
// and returns the draft theme payload for the scoped store.
func (r *PostgresRepository) ResolvePreviewByToken(
	ctx context.Context,
	tenantID, storeID, tokenHash string,
	now time.Time,
) (ThemeKey, string, int, json.RawMessage, error) {
	var themeKey ThemeKey
	var themeVersion string
	var revision int
	var draftRaw json.RawMessage

	err := r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		StoreID:  storeID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		var rawKey string
		err := tx.QueryRow(ctx, `
			SELECT ps.theme_key,
			       COALESCE(stc.theme_version, '1.0.0') AS theme_version,
			       COALESCE(stc.revision, 0) AS revision,
			       stc.draft_config
			FROM public.store_theme_preview_sessions ps
			INNER JOIN public.store_memberships sm
			    ON sm.tenant_id = ps.tenant_id
			   AND sm.store_id = ps.store_id
			   AND sm.user_id = ps.user_id
			   AND sm.role IN ('owner', 'admin', 'staff')
			LEFT JOIN public.store_theme_configs stc
			    ON stc.tenant_id = ps.tenant_id
			   AND stc.store_id = ps.store_id
			   AND stc.theme_key = ps.theme_key
			WHERE ps.store_id = $1::uuid
			  AND ps.preview_token_hash = $2
			  AND ps.revoked_at IS NULL
			  AND ps.expires_at > $3
			LIMIT 1`,
			storeID, tokenHash, now.UTC(),
		).Scan(&rawKey, &themeVersion, &revision, &draftRaw)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnauthorized
			}
			return err
		}
		themeKey = ThemeKey(rawKey)
		return nil
	})
	if err != nil {
		return "", "", 0, nil, err
	}
	return themeKey, themeVersion, revision, draftRaw, nil
}

// RevokePreviewToken revokes an active preview session for storeID.
func (r *PostgresRepository) RevokePreviewToken(ctx context.Context, tenantID, storeID, tokenHash string, now time.Time) error {
	return r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		StoreID:  storeID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE public.store_theme_preview_sessions
			SET revoked_at = $3
			WHERE store_id = $1::uuid
			  AND preview_token_hash = $2
			  AND revoked_at IS NULL`,
			storeID, tokenHash, now.UTC(),
		)
		return err
	})
}

// ResolvePublishedThemeByDomain queries public.resolve_published_store_theme_by_domain inside a
// read-only transaction, projecting only published_config (never draft_config).
func (r *PostgresRepository) ResolvePublishedThemeByDomain(ctx context.Context, normalizedDomain string) (PublishedThemeLookupRow, error) {
	tx, err := r.db.Pool().BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return PublishedThemeLookupRow{}, fmt.Errorf("themes: begin public theme tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var row PublishedThemeLookupRow
	var rawThemeKey string
	err = tx.QueryRow(ctx, `
		SELECT store_id::text, tenant_id::text, store_name, store_slug, currency_code,
		       time_zone, domain, theme_key, theme_version, published_revision,
		       published_at, published_config, legacy_public_settings
		FROM public.resolve_published_store_theme_by_domain($1)`,
		normalizedDomain,
	).Scan(
		&row.StoreID,
		&row.TenantID,
		&row.StoreName,
		&row.StoreSlug,
		&row.CurrencyCode,
		&row.TimeZone,
		&row.Domain,
		&rawThemeKey,
		&row.ThemeVersion,
		&row.PublishedRevision,
		&row.PublishedAt,
		&row.PublishedConfigRaw,
		&row.LegacyPublicSettings,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublishedThemeLookupRow{}, ErrNotFound
		}
		return PublishedThemeLookupRow{}, fmt.Errorf("themes: resolve published theme: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PublishedThemeLookupRow{}, fmt.Errorf("themes: commit public theme tx: %w", err)
	}

	row.CurrencyCode = strings.TrimSpace(row.CurrencyCode)
	row.ThemeKey = ThemeKey(rawThemeKey)
	return row, nil
}

func loadStoreMetaAndLegacy(ctx context.Context, tx pgx.Tx, storeID string, forUpdate bool) (string, json.RawMessage, error) {
	query := `SELECT name FROM public.stores WHERE id = $1::uuid`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	var storeName string
	if err := tx.QueryRow(ctx, query, storeID).Scan(&storeName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, ErrNotFound
		}
		return "", nil, err
	}

	var legacy json.RawMessage
	err := tx.QueryRow(ctx, `
		SELECT CASE
			WHEN jsonb_typeof(settings -> 'public') = 'object' THEN settings -> 'public'
			ELSE '{}'::jsonb
		END
		FROM public.store_settings
		WHERE store_id = $1::uuid`, storeID).Scan(&legacy)
	if errors.Is(err, pgx.ErrNoRows) {
		legacy = json.RawMessage(`{}`)
	} else if err != nil {
		return "", nil, err
	}
	return storeName, legacy, nil
}

func lockThemeConfig(ctx context.Context, tx pgx.Tx, storeID string, themeKey ThemeKey) (StoredThemeConfig, bool, error) {
	cfg, err := scanStoredThemeConfig(tx.QueryRow(ctx, `
		SELECT id::text, theme_key, theme_version, draft_config, published_config,
		       revision, published_revision, published_at, updated_at
		FROM public.store_theme_configs
		WHERE store_id = $1::uuid AND theme_key = $2
		FOR UPDATE`, storeID, string(themeKey)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StoredThemeConfig{}, false, nil
		}
		return StoredThemeConfig{}, false, err
	}
	return cfg, true, nil
}

func scanStoredThemeConfig(row pgx.Row) (StoredThemeConfig, error) {
	var cfg StoredThemeConfig
	var keyStr string
	if err := row.Scan(
		&cfg.ID,
		&keyStr,
		&cfg.ThemeVersion,
		&cfg.DraftConfigRaw,
		&cfg.PublishedConfigRaw,
		&cfg.Revision,
		&cfg.PublishedRevision,
		&cfg.PublishedAt,
		&cfg.UpdatedAt,
	); err != nil {
		return StoredThemeConfig{}, err
	}
	cfg.ThemeKey = ThemeKey(keyStr)
	return cfg, nil
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}
