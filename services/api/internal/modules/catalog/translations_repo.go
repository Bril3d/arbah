package catalog

import (
	"context"
	"errors"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/jackc/pgx/v5"
)

// GetCategoryTranslations reads only the localized translations JSONB for one store-scoped category.
func (r *PostgresRepository) GetCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string) (map[string]CategoryTranslation, error) {
	var out map[string]CategoryTranslation
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `
			SELECT translations
			FROM public.categories
			WHERE id = $1::uuid AND store_id = $2::uuid`,
			categoryID, sc.StoreID,
		).Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = DecodeCategoryTranslations(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]CategoryTranslation{}
	}
	return out, nil
}

// UpdateCategoryTranslations replaces only the translations column of a store-scoped category,
// never modifying slug, parent, image, sort order, or active status.
func (r *PostgresRepository) UpdateCategoryTranslations(
	ctx context.Context,
	sc middleware.StoreContext,
	categoryID string,
	translations map[string]CategoryTranslation,
) (map[string]CategoryTranslation, error) {
	payload, err := MarshalCategoryTranslations(translations)
	if err != nil {
		return nil, err
	}
	var out map[string]CategoryTranslation
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `
			UPDATE public.categories
			SET translations = $3::jsonb,
			    updated_at = NOW()
			WHERE id = $1::uuid AND store_id = $2::uuid
			RETURNING translations`,
			categoryID, sc.StoreID, string(payload),
		).Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = DecodeCategoryTranslations(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]CategoryTranslation{}
	}
	return out, nil
}

// GetProductTranslations reads only the localized translations JSONB for one store-scoped product.
func (r *PostgresRepository) GetProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string) (map[string]ProductTranslation, error) {
	var out map[string]ProductTranslation
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `
			SELECT translations
			FROM public.products
			WHERE id = $1::uuid AND store_id = $2::uuid`,
			productID, sc.StoreID,
		).Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = DecodeProductTranslations(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]ProductTranslation{}
	}
	return out, nil
}

// UpdateProductTranslations replaces only the translations column of a store-scoped product,
// never modifying SKU, price, stock, status, media, variants, or category links.
func (r *PostgresRepository) UpdateProductTranslations(
	ctx context.Context,
	sc middleware.StoreContext,
	productID string,
	translations map[string]ProductTranslation,
) (map[string]ProductTranslation, error) {
	payload, err := MarshalProductTranslations(translations)
	if err != nil {
		return nil, err
	}
	var out map[string]ProductTranslation
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `
			UPDATE public.products
			SET translations = $3::jsonb,
			    updated_at = NOW()
			WHERE id = $1::uuid AND store_id = $2::uuid
			RETURNING translations`,
			productID, sc.StoreID, string(payload),
		).Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = DecodeProductTranslations(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]ProductTranslation{}
	}
	return out, nil
}

func loadCategoryTranslationsMap(ctx context.Context, tx pgx.Tx, ids []string) (map[string]map[string]CategoryTranslation, error) {
	res := make(map[string]map[string]CategoryTranslation)
	if len(ids) == 0 {
		return res, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, translations
		FROM public.categories
		WHERE id = ANY($1::uuid[]) AND translations <> '{}'::jsonb`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if decoded := DecodeCategoryTranslations(raw); len(decoded) > 0 {
			res[id] = decoded
		}
	}
	return res, rows.Err()
}

func loadProductTranslationsMap(ctx context.Context, tx pgx.Tx, ids []string) (map[string]map[string]ProductTranslation, error) {
	res := make(map[string]map[string]ProductTranslation)
	if len(ids) == 0 {
		return res, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, translations
		FROM public.products
		WHERE id = ANY($1::uuid[]) AND translations <> '{}'::jsonb`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if decoded := DecodeProductTranslations(raw); len(decoded) > 0 {
			res[id] = decoded
		}
	}
	return res, rows.Err()
}
