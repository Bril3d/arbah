package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository defines RLS-scoped catalog persistence for admin and public storefront views.
type Repository interface {
	CreateCategory(ctx context.Context, sc middleware.StoreContext, input CreateCategoryInput) (Category, error)
	ListCategories(ctx context.Context, sc middleware.StoreContext, activeOnly *bool) ([]Category, error)
	GetCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) (Category, error)
	UpdateCategory(ctx context.Context, sc middleware.StoreContext, categoryID string, input UpdateCategoryInput) (Category, error)
	ArchiveCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) error
	GetCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string) (map[string]CategoryTranslation, error)
	UpdateCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string, translations map[string]CategoryTranslation) (map[string]CategoryTranslation, error)

	CreateProduct(ctx context.Context, sc middleware.StoreContext, input CreateProductInput) (Product, error)
	ListProducts(ctx context.Context, sc middleware.StoreContext, filter ProductFilter) ([]Product, PageMeta, error)
	GetProduct(ctx context.Context, sc middleware.StoreContext, productID string) (Product, error)
	UpdateProduct(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateProductInput) (Product, error)
	ArchiveProduct(ctx context.Context, sc middleware.StoreContext, productID string) error
	GetProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string) (map[string]ProductTranslation, error)
	UpdateProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string, translations map[string]ProductTranslation) (map[string]ProductTranslation, error)

	CreateVariant(ctx context.Context, sc middleware.StoreContext, productID string, input CreateVariantInput, optionsJSON []byte, optionSig string) (ProductVariant, error)
	ListVariants(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductVariant, error)
	GetVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) (ProductVariant, error)
	UpdateVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string, input UpdateVariantInput, optionsJSON []byte, optionSig string) (ProductVariant, error)
	ArchiveVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) error

	ListProductMedia(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductMedia, error)
	AttachProductMedia(ctx context.Context, sc middleware.StoreContext, productID string, input AttachProductMediaInput) (ProductMedia, error)
	UpdateProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string, input UpdateProductMediaInput) (ProductMedia, error)
	DetachProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string) error

	ListPublicProducts(ctx context.Context, tc database.TenantContext, filter ProductFilter) ([]PublicProduct, PageMeta, error)
	GetPublicProductBySlug(ctx context.Context, tc database.TenantContext, slug string) (PublicProduct, error)
	ListPublicCategories(ctx context.Context, tc database.TenantContext) ([]PublicCategory, error)
	ListPublicCategoryProducts(ctx context.Context, tc database.TenantContext, categorySlug string, filter ProductFilter) ([]PublicProduct, PageMeta, error)
}

// PostgresRepository implements Repository using transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a catalog PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("catalog: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// CreateCategory inserts a store-scoped category, verifying any parent belongs to the same store.
func (r *PostgresRepository) CreateCategory(ctx context.Context, sc middleware.StoreContext, input CreateCategoryInput) (Category, error) {
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	var created Category
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if input.ParentID != nil {
			if err := ensureCategoryExists(ctx, tx, *input.ParentID); err != nil {
				return err
			}
		}

		cat, err := scanCategory(tx.QueryRow(ctx, `
			INSERT INTO public.categories (tenant_id, store_id, parent_id, name, slug, description, image_url, sort_order, is_active)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9)
			RETURNING id::text, tenant_id::text, store_id::text, parent_id::text, name, slug, description, image_url, sort_order, is_active, created_at, updated_at`,
			sc.TenantID, sc.StoreID, input.ParentID, input.Name, input.Slug, input.Description, input.ImageURL, input.SortOrder, isActive,
		))
		if err != nil {
			if isUniqueViolation(err, "categories_store_slug_unique") {
				return fmt.Errorf("%w: category slug already exists in store", ErrConflict)
			}
			return err
		}
		created = cat
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return created, nil
}

// ListCategories returns all store categories optionally filtered by active status.
func (r *PostgresRepository) ListCategories(ctx context.Context, sc middleware.StoreContext, activeOnly *bool) ([]Category, error) {
	var cats []Category
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, parent_id::text, name, slug, description, image_url, sort_order, is_active, created_at, updated_at
			FROM public.categories
			WHERE ($1::boolean IS NULL OR is_active = $1)
			ORDER BY sort_order ASC, name ASC, id ASC`,
			activeOnly,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			c, err := scanCategory(rows)
			if err != nil {
				return err
			}
			cats = append(cats, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: list categories: %w", err)
	}
	if cats == nil {
		cats = []Category{}
	}
	return cats, nil
}

// GetCategory returns a single store-scoped category by ID.
func (r *PostgresRepository) GetCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) (Category, error) {
	var cat Category
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		c, err := scanCategory(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, parent_id::text, name, slug, description, image_url, sort_order, is_active, created_at, updated_at
			FROM public.categories
			WHERE id = $1::uuid`, categoryID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		cat = c
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return cat, nil
}

// UpdateCategory updates category fields while preventing cross-store and circular parent links.
func (r *PostgresRepository) UpdateCategory(ctx context.Context, sc middleware.StoreContext, categoryID string, input UpdateCategoryInput) (Category, error) {
	var updated Category
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockStoreCurrency(ctx, tx, sc.StoreID); err != nil {
			return err
		}

		current, err := scanCategory(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, parent_id::text, name, slug, description, image_url, sort_order, is_active, created_at, updated_at
			FROM public.categories
			WHERE id = $1::uuid
			FOR UPDATE`, categoryID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		parentID := current.ParentID
		if input.ClearParent {
			parentID = nil
		} else if input.ParentID != nil {
			if *input.ParentID == categoryID {
				return fmt.Errorf("%w: category cannot be its own parent", ErrConflict)
			}
			if err := ensureCategoryExists(ctx, tx, *input.ParentID); err != nil {
				return err
			}
			var createsCycle bool
			if err := tx.QueryRow(ctx, `
				WITH RECURSIVE ancestors AS (
					SELECT id, parent_id
					FROM public.categories
					WHERE id = $1::uuid
					UNION ALL
					SELECT c.id, c.parent_id
					FROM public.categories c
					INNER JOIN ancestors a ON c.id = a.parent_id
				)
				SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = $2::uuid)`,
				*input.ParentID, categoryID,
			).Scan(&createsCycle); err != nil {
				return err
			}
			if createsCycle {
				return fmt.Errorf("%w: circular category parent relationship is not allowed", ErrConflict)
			}
			parentID = input.ParentID
		}

		name := current.Name
		if input.Name != nil {
			name = *input.Name
		}
		slug := current.Slug
		if input.Slug != nil {
			slug = *input.Slug
		}
		desc := current.Description
		if input.Description != nil {
			desc = *input.Description
		}
		img := current.ImageURL
		if input.ClearImage {
			img = nil
		} else if input.ImageURL != nil {
			img = input.ImageURL
		}
		sortOrder := current.SortOrder
		if input.SortOrder != nil {
			sortOrder = *input.SortOrder
		}
		isActive := current.IsActive
		if input.IsActive != nil {
			isActive = *input.IsActive
		}

		c, err := scanCategory(tx.QueryRow(ctx, `
			UPDATE public.categories
			SET parent_id = $2::uuid,
			    name = $3,
			    slug = $4,
			    description = $5,
			    image_url = $6,
			    sort_order = $7,
			    is_active = $8,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, parent_id::text, name, slug, description, image_url, sort_order, is_active, created_at, updated_at`,
			categoryID, parentID, name, slug, desc, img, sortOrder, isActive,
		))
		if err != nil {
			if isUniqueViolation(err, "categories_store_slug_unique") {
				return fmt.Errorf("%w: category slug already exists in store", ErrConflict)
			}
			return err
		}
		updated = c
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return updated, nil
}

// ArchiveCategory safely marks a category inactive rather than deleting referenced rows.
func (r *PostgresRepository) ArchiveCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE public.categories
			SET is_active = FALSE, updated_at = NOW()
			WHERE id = $1::uuid`, categoryID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// CreateProduct atomically creates a product, category associations, and (for simple products)
// its initial inventory item and optional opening stock movement.
func (r *PostgresRepository) CreateProduct(ctx context.Context, sc middleware.StoreContext, input CreateProductInput) (Product, error) {
	trackInventory := true
	if input.TrackInventory != nil {
		trackInventory = *input.TrackInventory
	}
	allowNegative := false
	if input.AllowNegative != nil {
		allowNegative = *input.AllowNegative
	}

	var created Product
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		currencyCode, err := lockStoreCurrency(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}

		if input.SKU != nil {
			if err := ensureSKUAvailable(ctx, tx, sc.StoreID, *input.SKU, nil, nil); err != nil {
				return err
			}
		}

		p, err := scanProduct(tx.QueryRow(ctx, `
			INSERT INTO public.products (
				tenant_id, store_id, name, slug, description, short_description,
				status, product_type, brand, sku, price, compare_at_price,
				currency_code, weight_grams, seo_title, seo_description
			)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11::numeric(12,2), $12::numeric(12,2), $13, $14, $15, $16)
			RETURNING id::text, tenant_id::text, store_id::text, name, slug, description, short_description,
			          status, product_type, brand, sku, price::text, compare_at_price::text,
			          currency_code, weight_grams, seo_title, seo_description, created_at, updated_at`,
			sc.TenantID, sc.StoreID, input.Name, input.Slug, input.Description, input.ShortDescription,
			input.Status, input.ProductType, input.Brand, input.SKU, input.Price, input.CompareAtPrice,
			currencyCode, input.WeightGrams, input.SEOTitle, input.SEODescription,
		))
		if err != nil {
			return mapProductPGError(err)
		}

		if len(input.CategoryIDs) > 0 {
			if err := setProductCategories(ctx, tx, sc.TenantID, sc.StoreID, p.ID, input.CategoryIDs); err != nil {
				return err
			}
		}

		if p.ProductType == ProductTypeSimple {
			var invID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO public.inventory_items (
					tenant_id, store_id, product_id, variant_id, stock_quantity, reserved_quantity, track_inventory, allow_negative
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, NULL, $4, 0, $5, $6)
				RETURNING id::text`,
				sc.TenantID, sc.StoreID, p.ID, input.InitialStock, trackInventory, allowNegative,
			).Scan(&invID); err != nil {
				return err
			}

			if input.InitialStock != 0 {
				if _, err := tx.Exec(ctx, `
					INSERT INTO public.inventory_movements (
						tenant_id, store_id, inventory_item_id, product_id, variant_id, delta, quantity_before, quantity_after, reason, performed_by
					)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, NULL, $5, 0, $5, 'initial_stock', $6::uuid)`,
					sc.TenantID, sc.StoreID, invID, p.ID, input.InitialStock, sc.UserID,
				); err != nil {
					return err
				}
			}
		}

		cats, err := fetchCategoriesForProduct(ctx, tx, p.ID, false)
		if err != nil {
			return err
		}
		p.Categories = cats
		created = p
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return created, nil
}

// ListProducts returns paginated store-scoped products matching admin filter criteria.
func (r *PostgresRepository) ListProducts(ctx context.Context, sc middleware.StoreContext, filter ProductFilter) ([]Product, PageMeta, error) {
	var items []Product
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		searchPattern := likeSearchPattern(filter.Search)
		var catArg, statusArg, minArg, maxArg *string
		if filter.CategorySlug != "" {
			catArg = &filter.CategorySlug
		}
		if filter.Status != "" {
			statusArg = &filter.Status
		}
		minArg = filter.MinPrice
		maxArg = filter.MaxPrice

		if err := tx.QueryRow(ctx, `
			WITH product_pricing AS (
				SELECT
					p.id,
					COALESCE(p.price, MIN(v.price) FILTER (WHERE v.status = 'active')) AS effective_min_price
				FROM public.products p
				LEFT JOIN public.product_variants v ON v.product_id = p.id
				GROUP BY p.id, p.price
			)
			SELECT COUNT(DISTINCT p.id)
			FROM public.products p
			INNER JOIN product_pricing pp ON pp.id = p.id
			WHERE ($1::text IS NULL OR p.status = $1)
			  AND ($2::text = '' OR p.name ILIKE $2 ESCAPE '\' OR p.short_description ILIKE $2 ESCAPE '\' OR COALESCE(p.brand, '') ILIKE $2 ESCAPE '\' OR COALESCE(p.sku, '') ILIKE $2 ESCAPE '\')
			  AND ($3::text IS NULL OR EXISTS (
					SELECT 1 FROM public.product_categories pc
					INNER JOIN public.categories c ON c.id = pc.category_id
					WHERE pc.product_id = p.id AND c.slug = $3
			  ))
			  AND ($4::numeric(12,2) IS NULL OR pp.effective_min_price >= $4::numeric(12,2))
			  AND ($5::numeric(12,2) IS NULL OR pp.effective_min_price <= $5::numeric(12,2))`,
			statusArg, searchPattern, catArg, minArg, maxArg,
		).Scan(&total); err != nil {
			return err
		}

		orderClause := productOrderClause(filter.Sort)
		offset := (filter.Page - 1) * filter.Limit

		rows, err := tx.Query(ctx, `
			WITH product_pricing AS (
				SELECT
					p.id,
					COALESCE(p.price, MIN(v.price) FILTER (WHERE v.status = 'active')) AS effective_min_price
				FROM public.products p
				LEFT JOIN public.product_variants v ON v.product_id = p.id
				GROUP BY p.id, p.price
			)
			SELECT p.id::text, p.tenant_id::text, p.store_id::text, p.name, p.slug, p.description, p.short_description,
			       p.status, p.product_type, p.brand, p.sku, p.price::text, p.compare_at_price::text,
			       p.currency_code, p.weight_grams, p.seo_title, p.seo_description, p.created_at, p.updated_at
			FROM public.products p
			INNER JOIN product_pricing pp ON pp.id = p.id
			WHERE ($1::text IS NULL OR p.status = $1)
			  AND ($2::text = '' OR p.name ILIKE $2 ESCAPE '\' OR p.short_description ILIKE $2 ESCAPE '\' OR COALESCE(p.brand, '') ILIKE $2 ESCAPE '\' OR COALESCE(p.sku, '') ILIKE $2 ESCAPE '\')
			  AND ($3::text IS NULL OR EXISTS (
					SELECT 1 FROM public.product_categories pc
					INNER JOIN public.categories c ON c.id = pc.category_id
					WHERE pc.product_id = p.id AND c.slug = $3
			  ))
			  AND ($4::numeric(12,2) IS NULL OR pp.effective_min_price >= $4::numeric(12,2))
			  AND ($5::numeric(12,2) IS NULL OR pp.effective_min_price <= $5::numeric(12,2))
			ORDER BY `+orderClause+`
			LIMIT $6 OFFSET $7`,
			statusArg, searchPattern, catArg, minArg, maxArg, filter.Limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			p, err := scanProduct(rows)
			if err != nil {
				return err
			}
			items = append(items, p)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) > 0 {
			ids := make([]string, len(items))
			for i := range items {
				ids[i] = items[i].ID
			}
			trMap, err := loadProductTranslationsMap(ctx, tx, ids)
			if err != nil {
				return err
			}
			for i := range items {
				if tr, ok := trMap[items[i].ID]; ok {
					items[i].Translations = tr
				}
			}
			for i := range items {
				ids[i] = items[i].ID
			}
			byProd, err := loadProductMediaByProductIDs(ctx, tx, ids)
			if err != nil {
				return err
			}
			for i := range items {
				items[i].Images = byProd[items[i].ID]
			}
		}
		return nil
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("catalog: list products: %w", err)
	}
	if items == nil {
		items = []Product{}
	}
	return items, PageMeta{Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// GetProduct returns a single product with assigned categories and variants.
func (r *PostgresRepository) GetProduct(ctx context.Context, sc middleware.StoreContext, productID string) (Product, error) {
	var out Product
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		p, err := scanProduct(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, name, slug, description, short_description,
			       status, product_type, brand, sku, price::text, compare_at_price::text,
			       currency_code, weight_grams, seo_title, seo_description, created_at, updated_at
			FROM public.products
			WHERE id = $1::uuid`, productID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		p.Categories, err = fetchCategoriesForProduct(ctx, tx, p.ID, false)
		if err != nil {
			return err
		}
		if p.ProductType == ProductTypeVariable {
			p.Variants, err = fetchVariantsForProduct(ctx, tx, p.ID, false)
			if err != nil {
				return err
			}
		}
		byProd, err := loadProductMediaByProductIDs(ctx, tx, []string{p.ID})
		if err != nil {
			return err
		}
		p.Images = byProd[p.ID]
		out = p
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return out, nil
}

// UpdateProduct validates and applies partial updates to a store-scoped product.
func (r *PostgresRepository) UpdateProduct(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateProductInput) (Product, error) {
	var out Product
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockStoreCurrency(ctx, tx, sc.StoreID); err != nil {
			return err
		}

		current, err := scanProduct(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, name, slug, description, short_description,
			       status, product_type, brand, sku, price::text, compare_at_price::text,
			       currency_code, weight_grams, seo_title, seo_description, created_at, updated_at
			FROM public.products
			WHERE id = $1::uuid
			FOR UPDATE`, productID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if current.ProductType == ProductTypeVariable && (input.SKU != nil || input.Price != nil || input.CompareAtPrice != nil || input.ClearCompareAtPrice) {
			return fmt.Errorf("%w: variable product pricing and SKU must be managed through variants", ErrConflict)
		}

		name := current.Name
		if input.Name != nil {
			name = *input.Name
		}
		slug := current.Slug
		if input.Slug != nil {
			slug = *input.Slug
		}
		desc := current.Description
		if input.Description != nil {
			desc = *input.Description
		}
		shortDesc := current.ShortDescription
		if input.ShortDescription != nil {
			shortDesc = *input.ShortDescription
		}
		status := string(current.Status)
		if input.Status != nil {
			status = *input.Status
		}
		brand := current.Brand
		if input.ClearBrand {
			brand = nil
		} else if input.Brand != nil {
			brand = input.Brand
		}
		sku := current.SKU
		if input.SKU != nil {
			if err := ensureSKUAvailable(ctx, tx, sc.StoreID, *input.SKU, &current.ID, nil); err != nil {
				return err
			}
			sku = input.SKU
		}
		price := current.Price
		if input.Price != nil {
			price = input.Price
		}
		compareAt := current.CompareAtPrice
		if input.ClearCompareAtPrice {
			compareAt = nil
		} else if input.CompareAtPrice != nil {
			compareAt = input.CompareAtPrice
		}

		if current.ProductType == ProductTypeSimple && compareAt != nil {
			if _, err := ValidateCompareAtPrice(*price, *compareAt); err != nil {
				return err
			}
		}

		weightGrams := current.WeightGrams
		if input.ClearWeight {
			weightGrams = nil
		} else if input.WeightGrams != nil {
			if current.ProductType == ProductTypeVariable {
				return fmt.Errorf("%w: variable product weight must be managed through variants", ErrConflict)
			}
			weightGrams = input.WeightGrams
		}

		seoTitle := current.SEOTitle
		if input.SEOTitle != nil {
			seoTitle = *input.SEOTitle
		}
		seoDesc := current.SEODescription
		if input.SEODescription != nil {
			seoDesc = *input.SEODescription
		}

		p, err := scanProduct(tx.QueryRow(ctx, `
			UPDATE public.products
			SET name = $2,
			    slug = $3,
			    description = $4,
			    short_description = $5,
			    status = $6,
			    brand = $7,
			    sku = $8,
			    price = $9::numeric(12,2),
			    compare_at_price = $10::numeric(12,2),
			    weight_grams = $11,
			    seo_title = $12,
			    seo_description = $13,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, name, slug, description, short_description,
			          status, product_type, brand, sku, price::text, compare_at_price::text,
			          currency_code, weight_grams, seo_title, seo_description, created_at, updated_at`,
			productID, name, slug, desc, shortDesc, status, brand, sku, price, compareAt, weightGrams, seoTitle, seoDesc,
		))
		if err != nil {
			return mapProductPGError(err)
		}

		if input.ReplaceCategories {
			if err := setProductCategories(ctx, tx, sc.TenantID, sc.StoreID, p.ID, input.CategoryIDs); err != nil {
				return err
			}
		}

		p.Categories, err = fetchCategoriesForProduct(ctx, tx, p.ID, false)
		if err != nil {
			return err
		}
		if p.ProductType == ProductTypeVariable {
			p.Variants, err = fetchVariantsForProduct(ctx, tx, p.ID, false)
			if err != nil {
				return err
			}
		}
		out = p
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return out, nil
}

// ArchiveProduct safely transitions a product to archived status without deleting history.
func (r *PostgresRepository) ArchiveProduct(ctx context.Context, sc middleware.StoreContext, productID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE public.products
			SET status = 'archived', updated_at = NOW()
			WHERE id = $1::uuid`, productID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// CreateVariant adds a variant and its initial inventory item to a variable product atomically.
func (r *PostgresRepository) CreateVariant(
	ctx context.Context,
	sc middleware.StoreContext,
	productID string,
	input CreateVariantInput,
	optionsJSON []byte,
	optionSig string,
) (ProductVariant, error) {
	trackInventory := true
	if input.TrackInventory != nil {
		trackInventory = *input.TrackInventory
	}
	allowNegative := false
	if input.AllowNegative != nil {
		allowNegative = *input.AllowNegative
	}

	var created ProductVariant
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		currencyCode, err := lockStoreCurrency(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}

		var productType string
		if err := tx.QueryRow(ctx, `SELECT product_type FROM public.products WHERE id = $1::uuid FOR UPDATE`, productID).Scan(&productType); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if productType != string(ProductTypeVariable) {
			return fmt.Errorf("%w: simple products cannot have variants", ErrConflict)
		}

		if err := ensureSKUAvailable(ctx, tx, sc.StoreID, input.SKU, nil, nil); err != nil {
			return err
		}

		v, err := scanVariant(tx.QueryRow(ctx, `
			INSERT INTO public.product_variants (
				tenant_id, store_id, product_id, sku, price, compare_at_price, currency_code,
				weight_grams, status, options, option_signature
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::numeric(12,2), $6::numeric(12,2), $7, $8, $9, $10::jsonb, $11)
			RETURNING id::text, tenant_id::text, store_id::text, product_id::text, sku, price::text,
			          compare_at_price::text, currency_code, weight_grams, status, options, created_at, updated_at`,
			sc.TenantID, sc.StoreID, productID, input.SKU, input.Price, input.CompareAtPrice, currencyCode,
			input.WeightGrams, input.Status, string(optionsJSON), optionSig,
		))
		if err != nil {
			return mapVariantPGError(err)
		}

		var invID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.inventory_items (
				tenant_id, store_id, product_id, variant_id, stock_quantity, reserved_quantity, track_inventory, allow_negative
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 0, $6, $7)
			RETURNING id::text`,
			sc.TenantID, sc.StoreID, productID, v.ID, input.InitialStock, trackInventory, allowNegative,
		).Scan(&invID); err != nil {
			return err
		}

		if input.InitialStock != 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.inventory_movements (
					tenant_id, store_id, inventory_item_id, product_id, variant_id, delta, quantity_before, quantity_after, reason, performed_by
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, 0, $6, 'initial_stock', $7::uuid)`,
				sc.TenantID, sc.StoreID, invID, productID, v.ID, input.InitialStock, sc.UserID,
			); err != nil {
				return err
			}
		}

		created = v
		return nil
	})
	if err != nil {
		return ProductVariant{}, err
	}
	return created, nil
}

// ListVariants returns all variants for a variable product.
func (r *PostgresRepository) ListVariants(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductVariant, error) {
	var out []ProductVariant
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var productType string
		if err := tx.QueryRow(ctx, `SELECT product_type FROM public.products WHERE id = $1::uuid`, productID).Scan(&productType); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if productType != string(ProductTypeVariable) {
			return fmt.Errorf("%w: simple products do not have variants", ErrConflict)
		}
		var err error
		out, err = fetchVariantsForProduct(ctx, tx, productID, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GetVariant returns a single variant belonging to productID.
func (r *PostgresRepository) GetVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) (ProductVariant, error) {
	var out ProductVariant
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		v, err := scanVariant(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, product_id::text, sku, price::text,
			       compare_at_price::text, currency_code, weight_grams, status, options, created_at, updated_at
			FROM public.product_variants
			WHERE product_id = $1::uuid AND id = $2::uuid`, productID, variantID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		out = v
		return nil
	})
	if err != nil {
		return ProductVariant{}, err
	}
	return out, nil
}

// UpdateVariant validates and updates one variant of productID.
func (r *PostgresRepository) UpdateVariant(
	ctx context.Context,
	sc middleware.StoreContext,
	productID, variantID string,
	input UpdateVariantInput,
	optionsJSON []byte,
	optionSig string,
) (ProductVariant, error) {
	var out ProductVariant
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockStoreCurrency(ctx, tx, sc.StoreID); err != nil {
			return err
		}

		var current ProductVariant
		var currentSig string
		var rawOpts []byte
		var statusStr string
		if err := tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, product_id::text, sku, price::text,
			       compare_at_price::text, currency_code, weight_grams, status, options, option_signature, created_at, updated_at
			FROM public.product_variants
			WHERE product_id = $1::uuid AND id = $2::uuid
			FOR UPDATE`, productID, variantID,
		).Scan(
			&current.ID, &current.TenantID, &current.StoreID, &current.ProductID, &current.SKU, &current.Price,
			&current.CompareAtPrice, &current.CurrencyCode, &current.WeightGrams, &statusStr, &rawOpts, &currentSig, &current.CreatedAt, &current.UpdatedAt,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		current.Status = VariantStatus(statusStr)
		current.CurrencyCode = strings.TrimSpace(current.CurrencyCode)

		sku := current.SKU
		if input.SKU != nil {
			if err := ensureSKUAvailable(ctx, tx, sc.StoreID, *input.SKU, nil, &variantID); err != nil {
				return err
			}
			sku = *input.SKU
		}
		price := current.Price
		if input.Price != nil {
			price = *input.Price
		}
		compareAt := current.CompareAtPrice
		if input.ClearCompareAtPrice {
			compareAt = nil
		} else if input.CompareAtPrice != nil {
			compareAt = input.CompareAtPrice
		}
		if compareAt != nil {
			if _, err := ValidateCompareAtPrice(price, *compareAt); err != nil {
				return err
			}
		}

		weight := current.WeightGrams
		if input.ClearWeight {
			weight = nil
		} else if input.WeightGrams != nil {
			weight = input.WeightGrams
		}
		status := string(current.Status)
		if input.Status != nil {
			status = *input.Status
		}
		optsPayload := string(rawOpts)
		sig := currentSig
		if len(optionsJSON) > 0 && optionSig != "" {
			optsPayload = string(optionsJSON)
			sig = optionSig
		}

		v, err := scanVariant(tx.QueryRow(ctx, `
			UPDATE public.product_variants
			SET sku = $3,
			    price = $4::numeric(12,2),
			    compare_at_price = $5::numeric(12,2),
			    weight_grams = $6,
			    status = $7,
			    options = $8::jsonb,
			    option_signature = $9,
			    updated_at = NOW()
			WHERE product_id = $1::uuid AND id = $2::uuid
			RETURNING id::text, tenant_id::text, store_id::text, product_id::text, sku, price::text,
			          compare_at_price::text, currency_code, weight_grams, status, options, created_at, updated_at`,
			productID, variantID, sku, price, compareAt, weight, status, optsPayload, sig,
		))
		if err != nil {
			return mapVariantPGError(err)
		}
		out = v
		return nil
	})
	if err != nil {
		return ProductVariant{}, err
	}
	return out, nil
}

// ArchiveVariant safely transitions a variant to archived status.
func (r *PostgresRepository) ArchiveVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE public.product_variants
			SET status = 'archived', updated_at = NOW()
			WHERE product_id = $1::uuid AND id = $2::uuid`, productID, variantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListPublicProducts returns active products with public-only fields inside the verified store RLS context.
func (r *PostgresRepository) ListPublicProducts(ctx context.Context, tc database.TenantContext, filter ProductFilter) ([]PublicProduct, PageMeta, error) {
	var items []PublicProduct
	var total int

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		searchPattern := likeSearchPattern(filter.Search)
		var catArg *string
		if filter.CategorySlug != "" {
			catArg = &filter.CategorySlug
		}

		if err := tx.QueryRow(ctx, `
			WITH product_pricing AS (
				SELECT
					p.id,
					COALESCE(p.price, MIN(v.price) FILTER (WHERE v.status = 'active')) AS effective_min_price
				FROM public.products p
				LEFT JOIN public.product_variants v ON v.product_id = p.id
				WHERE p.status = 'active'
				GROUP BY p.id, p.price
			)
			SELECT COUNT(DISTINCT p.id)
			FROM public.products p
			INNER JOIN product_pricing pp ON pp.id = p.id
			WHERE p.status = 'active'
			  AND (
					$1::text = ''
					OR p.name ILIKE $1 ESCAPE '\'
					OR p.short_description ILIKE $1 ESCAPE '\'
					OR COALESCE(p.brand, '') ILIKE $1 ESCAPE '\'
					OR COALESCE(p.sku, '') ILIKE $1 ESCAPE '\'
					OR EXISTS (
						SELECT 1 FROM public.product_variants pv
						WHERE pv.product_id = p.id AND pv.status = 'active' AND pv.sku ILIKE $1 ESCAPE '\'
					)
			  )
			  AND ($2::text IS NULL OR EXISTS (
					SELECT 1 FROM public.product_categories pc
					INNER JOIN public.categories c ON c.id = pc.category_id
					WHERE pc.product_id = p.id AND c.slug = $2 AND c.is_active = TRUE
			  ))
			  AND ($3::numeric(12,2) IS NULL OR pp.effective_min_price >= $3::numeric(12,2))
			  AND ($4::numeric(12,2) IS NULL OR pp.effective_min_price <= $4::numeric(12,2))`,
			searchPattern, catArg, filter.MinPrice, filter.MaxPrice,
		).Scan(&total); err != nil {
			return err
		}

		orderClause := productOrderClause(filter.Sort)
		offset := (filter.Page - 1) * filter.Limit

		rows, err := tx.Query(ctx, `
			WITH product_pricing AS (
				SELECT
					p.id,
					COALESCE(p.price, MIN(v.price) FILTER (WHERE v.status = 'active')) AS effective_min_price,
					COALESCE(p.price, MAX(v.price) FILTER (WHERE v.status = 'active')) AS effective_max_price
				FROM public.products p
				LEFT JOIN public.product_variants v ON v.product_id = p.id
				WHERE p.status = 'active'
				GROUP BY p.id, p.price
			)
			SELECT p.id::text, p.store_id::text, p.name, p.slug, p.description, p.short_description,
			       p.product_type, p.brand, p.sku, p.price::text, p.compare_at_price::text,
			       pp.effective_min_price::text, pp.effective_max_price::text,
			       p.currency_code, p.weight_grams, p.seo_title, p.seo_description
			FROM public.products p
			INNER JOIN product_pricing pp ON pp.id = p.id
			WHERE p.status = 'active'
			  AND (
					$1::text = ''
					OR p.name ILIKE $1 ESCAPE '\'
					OR p.short_description ILIKE $1 ESCAPE '\'
					OR COALESCE(p.brand, '') ILIKE $1 ESCAPE '\'
					OR COALESCE(p.sku, '') ILIKE $1 ESCAPE '\'
					OR EXISTS (
						SELECT 1 FROM public.product_variants pv
						WHERE pv.product_id = p.id AND pv.status = 'active' AND pv.sku ILIKE $1 ESCAPE '\'
					)
			  )
			  AND ($2::text IS NULL OR EXISTS (
					SELECT 1 FROM public.product_categories pc
					INNER JOIN public.categories c ON c.id = pc.category_id
					WHERE pc.product_id = p.id AND c.slug = $2 AND c.is_active = TRUE
			  ))
			  AND ($3::numeric(12,2) IS NULL OR pp.effective_min_price >= $3::numeric(12,2))
			  AND ($4::numeric(12,2) IS NULL OR pp.effective_min_price <= $4::numeric(12,2))
			ORDER BY `+orderClause+`
			LIMIT $5 OFFSET $6`,
			searchPattern, catArg, filter.MinPrice, filter.MaxPrice, filter.Limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var p PublicProduct
			var pType string
			if err := rows.Scan(
				&p.ID, &p.StoreID, &p.Name, &p.Slug, &p.Description, &p.ShortDescription,
				&pType, &p.Brand, &p.SKU, &p.Price, &p.CompareAtPrice,
				&p.MinPrice, &p.MaxPrice, &p.CurrencyCode, &p.WeightGrams, &p.SEOTitle, &p.SEODescription,
			); err != nil {
				return err
			}
			p.ProductType = ProductType(pType)
			p.CurrencyCode = strings.TrimSpace(p.CurrencyCode)
			items = append(items, p)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		for i := range items {
			if err := populatePublicProductAvailability(ctx, tx, &items[i], false); err != nil {
				return err
			}
		}
		if len(items) > 0 {
			ids := make([]string, len(items))
			for i := range items {
				ids[i] = items[i].ID
			}
			trMap, err := loadProductTranslationsMap(ctx, tx, ids)
			if err != nil {
				return err
			}
			for i := range items {
				if tr, ok := trMap[items[i].ID]; ok {
					items[i].Translations = tr
				}
			}
			for i := range items {
				ids[i] = items[i].ID
			}
			byProd, err := loadProductMediaByProductIDs(ctx, tx, ids)
			if err != nil {
				return err
			}
			for i := range items {
				applyPublicProductMedia(&items[i], byProd[items[i].ID])
			}
		}
		return nil
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("catalog: list public products: %w", err)
	}
	if items == nil {
		items = []PublicProduct{}
	}
	return items, PageMeta{Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// GetPublicProductBySlug returns one active storefront product by slug with active categories and active variants.
func (r *PostgresRepository) GetPublicProductBySlug(ctx context.Context, tc database.TenantContext, slug string) (PublicProduct, error) {
	var out PublicProduct
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		var p PublicProduct
		var pType string
		if err := tx.QueryRow(ctx, `
			WITH product_pricing AS (
				SELECT
					p.id,
					COALESCE(p.price, MIN(v.price) FILTER (WHERE v.status = 'active')) AS effective_min_price,
					COALESCE(p.price, MAX(v.price) FILTER (WHERE v.status = 'active')) AS effective_max_price
				FROM public.products p
				LEFT JOIN public.product_variants v ON v.product_id = p.id
				WHERE p.status = 'active' AND p.slug = $1
				GROUP BY p.id, p.price
			)
			SELECT p.id::text, p.store_id::text, p.name, p.slug, p.description, p.short_description,
			       p.product_type, p.brand, p.sku, p.price::text, p.compare_at_price::text,
			       pp.effective_min_price::text, pp.effective_max_price::text,
			       p.currency_code, p.weight_grams, p.seo_title, p.seo_description
			FROM public.products p
			INNER JOIN product_pricing pp ON pp.id = p.id
			WHERE p.status = 'active' AND p.slug = $1`, slug,
		).Scan(
			&p.ID, &p.StoreID, &p.Name, &p.Slug, &p.Description, &p.ShortDescription,
			&pType, &p.Brand, &p.SKU, &p.Price, &p.CompareAtPrice,
			&p.MinPrice, &p.MaxPrice, &p.CurrencyCode, &p.WeightGrams, &p.SEOTitle, &p.SEODescription,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		p.ProductType = ProductType(pType)
		p.CurrencyCode = strings.TrimSpace(p.CurrencyCode)

		cats, err := fetchCategoriesForProduct(ctx, tx, p.ID, true)
		if err != nil {
			return err
		}
		p.Categories = make([]PublicCategory, 0, len(cats))
		for _, c := range cats {
			p.Categories = append(p.Categories, toPublicCategory(c))
		}

		if err := populatePublicProductAvailability(ctx, tx, &p, true); err != nil {
			return err
		}
		byProd, err := loadProductMediaByProductIDs(ctx, tx, []string{p.ID})
		if err != nil {
			return err
		}
		applyPublicProductMedia(&p, byProd[p.ID])
		if trMap, err := loadProductTranslationsMap(ctx, tx, []string{p.ID}); err == nil {
			if tr, ok := trMap[p.ID]; ok {
				p.Translations = tr
			}
		}
		out = p
		return nil
	})
	if err != nil {
		return PublicProduct{}, err
	}
	return out, nil
}

// ListPublicCategories returns all active categories for the verified storefront.
func (r *PostgresRepository) ListPublicCategories(ctx context.Context, tc database.TenantContext) ([]PublicCategory, error) {
	var cats []PublicCategory
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, parent_id::text, name, slug, description, image_url, sort_order
			FROM public.categories
			WHERE is_active = TRUE
			ORDER BY sort_order ASC, name ASC, id ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var c PublicCategory
			if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Slug, &c.Description, &c.ImageURL, &c.SortOrder); err != nil {
				return err
			}
			cats = append(cats, c)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(cats) > 0 {
			ids := make([]string, len(cats))
			for i := range cats {
				ids[i] = cats[i].ID
			}
			trMap, err := loadCategoryTranslationsMap(ctx, tx, ids)
			if err != nil {
				return err
			}
			for i := range cats {
				if tr, ok := trMap[cats[i].ID]; ok {
					cats[i].Translations = tr
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: list public categories: %w", err)
	}
	if cats == nil {
		cats = []PublicCategory{}
	}
	return cats, nil
}

// ListPublicCategoryProducts verifies categorySlug exists and is active, then lists active products in it.
func (r *PostgresRepository) ListPublicCategoryProducts(ctx context.Context, tc database.TenantContext, categorySlug string, filter ProductFilter) ([]PublicProduct, PageMeta, error) {
	var exists bool
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.categories
				WHERE slug = $1 AND is_active = TRUE
			)`, categorySlug).Scan(&exists)
	})
	if err != nil {
		return nil, PageMeta{}, err
	}
	if !exists {
		return nil, PageMeta{}, ErrNotFound
	}
	filter.CategorySlug = categorySlug
	return r.ListPublicProducts(ctx, tc, filter)
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func lockStoreCurrency(ctx context.Context, tx pgx.Tx, storeID string) (string, error) {
	var currency string
	if err := tx.QueryRow(ctx, `
		SELECT currency_code
		FROM public.stores
		WHERE id = $1::uuid
		FOR UPDATE`, storeID).Scan(&currency); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return strings.TrimSpace(currency), nil
}

func ensureCategoryExists(ctx context.Context, tx pgx.Tx, categoryID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.categories WHERE id = $1::uuid)`, categoryID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: parent category not found in store", ErrNotFound)
	}
	return nil
}

func ensureSKUAvailable(ctx context.Context, tx pgx.Tx, storeID, sku string, excludeProductID, excludeVariantID *string) error {
	var taken bool
	if err := tx.QueryRow(ctx, `
		SELECT
			EXISTS (
				SELECT 1 FROM public.products
				WHERE store_id = $1::uuid AND lower(sku) = lower($2) AND ($3::uuid IS NULL OR id <> $3::uuid)
			)
			OR EXISTS (
				SELECT 1 FROM public.product_variants
				WHERE store_id = $1::uuid AND lower(sku) = lower($2) AND ($4::uuid IS NULL OR id <> $4::uuid)
			)`, storeID, sku, excludeProductID, excludeVariantID,
	).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("%w: sku already exists in store", ErrConflict)
	}
	return nil
}

func setProductCategories(ctx context.Context, tx pgx.Tx, tenantID, storeID, productID string, categoryIDs []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM public.product_categories WHERE product_id = $1::uuid`, productID); err != nil {
		return err
	}
	if len(categoryIDs) == 0 {
		return nil
	}

	var matched int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM public.categories
		WHERE id = ANY($1::uuid[])`, categoryIDs).Scan(&matched); err != nil {
		return err
	}
	if matched != len(categoryIDs) {
		return fmt.Errorf("%w: one or more categories do not exist in this store", ErrNotFound)
	}

	for _, cid := range categoryIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.product_categories (tenant_id, store_id, product_id, category_id)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`,
			tenantID, storeID, productID, cid,
		); err != nil {
			return err
		}
	}
	return nil
}

func fetchCategoriesForProduct(ctx context.Context, tx pgx.Tx, productID string, activeOnly bool) ([]Category, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id::text, c.tenant_id::text, c.store_id::text, c.parent_id::text, c.name, c.slug,
		       c.description, c.image_url, c.sort_order, c.is_active, c.created_at, c.updated_at
		FROM public.categories c
		INNER JOIN public.product_categories pc ON pc.category_id = c.id
		WHERE pc.product_id = $1::uuid
		  AND ($2 = FALSE OR c.is_active = TRUE)
		ORDER BY c.sort_order ASC, c.name ASC, c.id ASC`,
		productID, activeOnly,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cats []Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		cats = append(cats, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if cats == nil {
		cats = []Category{}
	}
	return cats, nil
}

func fetchVariantsForProduct(ctx context.Context, tx pgx.Tx, productID string, activeOnly bool) ([]ProductVariant, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, product_id::text, sku, price::text,
		       compare_at_price::text, currency_code, weight_grams, status, options, created_at, updated_at
		FROM public.product_variants
		WHERE product_id = $1::uuid
		  AND ($2 = FALSE OR status = 'active')
		ORDER BY created_at ASC, id ASC`,
		productID, activeOnly,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var variants []ProductVariant
	for rows.Next() {
		v, err := scanVariant(rows)
		if err != nil {
			return nil, err
		}
		variants = append(variants, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if variants == nil {
		variants = []ProductVariant{}
	}
	return variants, nil
}

func populatePublicProductAvailability(ctx context.Context, tx pgx.Tx, p *PublicProduct, includeVariants bool) error {
	if p.ProductType == ProductTypeSimple {
		var track bool
		var avail int
		err := tx.QueryRow(ctx, `
			SELECT track_inventory, available_quantity
			FROM public.inventory_items
			WHERE product_id = $1::uuid AND variant_id IS NULL`, p.ID).Scan(&track, &avail)
		if errors.Is(err, pgx.ErrNoRows) {
			p.InStock = false
			return nil
		}
		if err != nil {
			return err
		}
		if !track {
			p.InStock = true
			return nil
		}
		p.InStock = avail > 0
		p.AvailableQuantity = &avail
		return nil
	}

	rows, err := tx.Query(ctx, `
		SELECT v.id::text, v.sku, v.price::text, v.compare_at_price::text, v.currency_code, v.weight_grams,
		       v.options, COALESCE(ii.track_inventory, TRUE), COALESCE(ii.available_quantity, 0)
		FROM public.product_variants v
		LEFT JOIN public.inventory_items ii ON ii.variant_id = v.id
		WHERE v.product_id = $1::uuid AND v.status = 'active'
		ORDER BY v.created_at ASC, v.id ASC`, p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	var pubVars []PublicVariant
	anyInStock := false
	for rows.Next() {
		var pv PublicVariant
		var rawOpts []byte
		var track bool
		var avail int
		if err := rows.Scan(
			&pv.ID, &pv.SKU, &pv.Price, &pv.CompareAtPrice, &pv.CurrencyCode,
			&pv.WeightGrams, &rawOpts, &track, &avail,
		); err != nil {
			return err
		}
		pv.CurrencyCode = strings.TrimSpace(pv.CurrencyCode)
		if err := json.Unmarshal(rawOpts, &pv.Options); err != nil {
			return err
		}
		if !track {
			pv.InStock = true
		} else {
			pv.InStock = avail > 0
			availCopy := avail
			pv.AvailableQuantity = &availCopy
		}
		if pv.InStock {
			anyInStock = true
		}
		pubVars = append(pubVars, pv)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	p.InStock = anyInStock
	if includeVariants {
		if pubVars == nil {
			pubVars = []PublicVariant{}
		}
		p.Variants = pubVars
	}
	return nil
}

func scanCategory(row pgx.Row) (Category, error) {
	var c Category
	err := row.Scan(
		&c.ID, &c.TenantID, &c.StoreID, &c.ParentID, &c.Name, &c.Slug,
		&c.Description, &c.ImageURL, &c.SortOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return Category{}, err
	}
	return c, nil
}

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	var statusStr, typeStr string
	err := row.Scan(
		&p.ID, &p.TenantID, &p.StoreID, &p.Name, &p.Slug, &p.Description, &p.ShortDescription,
		&statusStr, &typeStr, &p.Brand, &p.SKU, &p.Price, &p.CompareAtPrice,
		&p.CurrencyCode, &p.WeightGrams, &p.SEOTitle, &p.SEODescription, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return Product{}, err
	}
	p.Status = ProductStatus(statusStr)
	p.ProductType = ProductType(typeStr)
	p.CurrencyCode = strings.TrimSpace(p.CurrencyCode)
	return p, nil
}

func scanVariant(row pgx.Row) (ProductVariant, error) {
	var v ProductVariant
	var statusStr string
	var rawOpts []byte
	err := row.Scan(
		&v.ID, &v.TenantID, &v.StoreID, &v.ProductID, &v.SKU, &v.Price,
		&v.CompareAtPrice, &v.CurrencyCode, &v.WeightGrams, &statusStr, &rawOpts, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return ProductVariant{}, err
	}
	v.Status = VariantStatus(statusStr)
	v.CurrencyCode = strings.TrimSpace(v.CurrencyCode)
	if err := json.Unmarshal(rawOpts, &v.Options); err != nil {
		return ProductVariant{}, err
	}
	return v, nil
}

// ListProductMedia returns verified media assets linked to productID ordered by primary flag then position.
func (r *PostgresRepository) ListProductMedia(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductMedia, error) {
	var out []ProductMedia
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.products WHERE id = $1::uuid)`, productID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		byProd, err := loadProductMediaByProductIDs(ctx, tx, []string{productID})
		if err != nil {
			return err
		}
		out = byProd[productID]
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ProductMedia{}
	}
	return out, nil
}

// AttachProductMedia links a ready, non-staging store media asset to productID atomically.
func (r *PostgresRepository) AttachProductMedia(ctx context.Context, sc middleware.StoreContext, productID string, input AttachProductMediaInput) (ProductMedia, error) {
	var out ProductMedia
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var prodExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.products WHERE id = $1::uuid FOR UPDATE)`, productID).Scan(&prodExists); err != nil {
			return err
		}
		if !prodExists {
			return fmt.Errorf("%w: product not found", ErrNotFound)
		}

		var uploadStatus, objectKey string
		err := tx.QueryRow(ctx, `
			SELECT upload_status, object_key
			FROM public.media
			WHERE id = $1::uuid`, input.MediaID).Scan(&uploadStatus, &objectKey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: media asset not found in this store", ErrNotFound)
			}
			return err
		}
		if uploadStatus != "ready" || strings.HasPrefix(objectKey, "staging/") {
			return fmt.Errorf("%w: only verified ready media assets can be attached to products", ErrConflict)
		}

		var existingCount, nextPos int
		var hasPrimary bool
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(MAX(position) + 1, 0), COALESCE(BOOL_OR(is_primary), FALSE)
			FROM public.product_media
			WHERE product_id = $1::uuid`, productID,
		).Scan(&existingCount, &nextPos, &hasPrimary); err != nil {
			return err
		}

		position := nextPos
		if input.Position != nil {
			position = *input.Position
		}
		isPrimary := !hasPrimary
		if input.IsPrimary != nil {
			isPrimary = *input.IsPrimary
		}
		if isPrimary {
			if _, err := tx.Exec(ctx, `
				UPDATE public.product_media
				SET is_primary = FALSE
				WHERE product_id = $1::uuid AND is_primary = TRUE`, productID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.product_media (tenant_id, store_id, product_id, media_id, position, is_primary)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6)`,
			sc.TenantID, sc.StoreID, productID, input.MediaID, position, isPrimary,
		); err != nil {
			if isUniqueViolation(err, "product_media_product_media_unique") {
				return fmt.Errorf("%w: media asset is already attached to this product", ErrConflict)
			}
			return err
		}

		byProd, err := loadProductMediaByProductIDs(ctx, tx, []string{productID})
		if err != nil {
			return err
		}
		for _, pm := range byProd[productID] {
			if pm.MediaID == input.MediaID {
				out = pm
				return nil
			}
		}
		return ErrNotFound
	})
	if err != nil {
		return ProductMedia{}, err
	}
	return out, nil
}

// UpdateProductMedia updates ordering or promotes a different attached image to primary atomically.
func (r *PostgresRepository) UpdateProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string, input UpdateProductMediaInput) (ProductMedia, error) {
	var out ProductMedia
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var linkID string
		var curPos int
		var curPrimary bool
		if err := tx.QueryRow(ctx, `
			SELECT id::text, position, is_primary
			FROM public.product_media
			WHERE product_id = $1::uuid AND media_id = $2::uuid
			FOR UPDATE`, productID, mediaID,
		).Scan(&linkID, &curPos, &curPrimary); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		newPos := curPos
		if input.Position != nil {
			newPos = *input.Position
		}
		newPrimary := curPrimary
		if input.IsPrimary != nil {
			newPrimary = *input.IsPrimary
		}

		if newPrimary && !curPrimary {
			if _, err := tx.Exec(ctx, `
				UPDATE public.product_media
				SET is_primary = FALSE
				WHERE product_id = $1::uuid AND is_primary = TRUE`, productID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.product_media
			SET position = $2, is_primary = $3
			WHERE id = $1::uuid`, linkID, newPos, newPrimary); err != nil {
			return err
		}

		byProd, err := loadProductMediaByProductIDs(ctx, tx, []string{productID})
		if err != nil {
			return err
		}
		for _, pm := range byProd[productID] {
			if pm.MediaID == mediaID {
				out = pm
				return nil
			}
		}
		return ErrNotFound
	})
	if err != nil {
		return ProductMedia{}, err
	}
	return out, nil
}

// DetachProductMedia unlinks a media asset from productID without deleting the underlying Media Library asset.
// If the removed image was primary, the next remaining image by position is promoted automatically.
func (r *PostgresRepository) DetachProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var wasPrimary bool
		if err := tx.QueryRow(ctx, `
			DELETE FROM public.product_media
			WHERE product_id = $1::uuid AND media_id = $2::uuid
			RETURNING is_primary`, productID, mediaID,
		).Scan(&wasPrimary); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if wasPrimary {
			_, err := tx.Exec(ctx, `
				WITH next_primary AS (
					SELECT id
					FROM public.product_media
					WHERE product_id = $1::uuid
					ORDER BY position ASC, created_at ASC, id ASC
					LIMIT 1
				)
				UPDATE public.product_media pm
				SET is_primary = TRUE
				FROM next_primary np
				WHERE pm.id = np.id`, productID)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func loadProductMediaByProductIDs(ctx context.Context, tx pgx.Tx, productIDs []string) (map[string][]ProductMedia, error) {
	out := make(map[string][]ProductMedia, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT
			pm.id::text, pm.media_id::text, pm.product_id::text,
			m.alt_text, m.mime_type, m.width, m.height, m.file_size_bytes,
			pm.position, pm.is_primary, pm.created_at
		FROM public.product_media pm
		INNER JOIN public.media m
			ON m.tenant_id = pm.tenant_id AND m.store_id = pm.store_id AND m.id = pm.media_id
		WHERE pm.product_id = ANY($1::uuid[])
		  AND m.upload_status = 'ready'
		  AND m.object_key NOT LIKE 'staging/%'
		ORDER BY pm.product_id ASC, pm.is_primary DESC, pm.position ASC, pm.created_at ASC`,
		productIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var mediaIDs []string
	seenMedia := make(map[string]struct{})
	for rows.Next() {
		var pm ProductMedia
		if err := rows.Scan(
			&pm.ID, &pm.MediaID, &pm.ProductID,
			&pm.AltText, &pm.MimeType, &pm.Width, &pm.Height, &pm.FileSizeBytes,
			&pm.Position, &pm.IsPrimary, &pm.CreatedAt,
		); err != nil {
			return nil, err
		}
		pm.URL = "/api/v1/public/media/" + pm.MediaID
		out[pm.ProductID] = append(out[pm.ProductID], pm)
		if _, ok := seenMedia[pm.MediaID]; !ok {
			seenMedia[pm.MediaID] = struct{}{}
			mediaIDs = append(mediaIDs, pm.MediaID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(mediaIDs) > 0 {
		vRows, err := tx.Query(ctx, `
			SELECT media_id::text, variant_name, mime_type, width, height, file_size_bytes
			FROM public.media_variants
			WHERE media_id = ANY($1::uuid[])
			  AND object_key NOT LIKE 'staging/%'
			ORDER BY width ASC, variant_name ASC`,
			mediaIDs,
		)
		if err != nil {
			return nil, err
		}
		defer vRows.Close()

		byMedia := make(map[string][]ProductMediaVariant, len(mediaIDs))
		for vRows.Next() {
			var mid string
			var mv ProductMediaVariant
			if err := vRows.Scan(&mid, &mv.Name, &mv.MimeType, &mv.Width, &mv.Height, &mv.FileSizeBytes); err != nil {
				return nil, err
			}
			mv.URL = "/api/v1/public/media/" + mid + "?variant=" + mv.Name
			byMedia[mid] = append(byMedia[mid], mv)
		}
		if err := vRows.Err(); err != nil {
			return nil, err
		}
		for pid := range out {
			for i := range out[pid] {
				out[pid][i].Variants = byMedia[out[pid][i].MediaID]
			}
		}
	}

	return out, nil
}

func applyPublicProductMedia(p *PublicProduct, images []ProductMedia) {
	if len(images) == 0 {
		return
	}
	p.Images = images
	primary := images[0]
	for _, img := range images {
		if img.IsPrimary {
			primary = img
			break
		}
	}
	u := primary.URL
	p.ImageURL = &u
	if primary.AltText != "" {
		alt := primary.AltText
		p.ImageAlt = &alt
	}
	p.ImageWidth = primary.Width
	p.ImageHeight = primary.Height
	p.ImageVariants = primary.Variants
}

func toPublicCategory(c Category) PublicCategory {
	return PublicCategory{
		ID:          c.ID,
		ParentID:    c.ParentID,
		Name:        c.Name,
		Slug:        c.Slug,
		Description: c.Description,
		ImageURL:    c.ImageURL,
		SortOrder:   c.SortOrder,
	}
}

func productOrderClause(sortKey string) string {
	switch sortKey {
	case "name_asc":
		return "p.name ASC, p.created_at DESC, p.id DESC"
	case "price_asc":
		return "pp.effective_min_price ASC NULLS LAST, p.created_at DESC, p.id DESC"
	case "price_desc":
		return "pp.effective_min_price DESC NULLS LAST, p.created_at DESC, p.id DESC"
	default:
		return "p.created_at DESC, p.id DESC"
	}
}

func likeSearchPattern(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(trimmed) + "%"
}

func mapProductPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "products_store_slug_unique":
			return fmt.Errorf("%w: product slug already exists in store", ErrConflict)
		case "products_store_sku_unique":
			return fmt.Errorf("%w: sku already exists in store", ErrConflict)
		}
		return fmt.Errorf("%w: duplicate product conflict", ErrConflict)
	}
	return err
}

func mapVariantPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "product_variants_store_sku_unique":
			return fmt.Errorf("%w: sku already exists in store", ErrConflict)
		case "product_variants_product_option_unique":
			return fmt.Errorf("%w: duplicate variant option combination for product", ErrConflict)
		}
		return fmt.Errorf("%w: duplicate variant conflict", ErrConflict)
	}
	return err
}

func isUniqueViolation(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}
