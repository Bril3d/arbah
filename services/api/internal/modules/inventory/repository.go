package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository defines RLS-scoped inventory persistence and concurrency-safe stock updates.
type Repository interface {
	GetProductInventory(ctx context.Context, sc middleware.StoreContext, productID string) ([]InventoryItem, error)
	AdjustInventory(ctx context.Context, sc middleware.StoreContext, productID string, input AdjustInventoryInput) (AdjustmentResult, error)
	UpdateConfig(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateConfigInput) (InventoryItem, error)
	ListMovements(ctx context.Context, sc middleware.StoreContext, productID string, variantID *string, page, limit int) ([]InventoryMovement, PageMeta, error)
}

// PostgresRepository implements Repository against PostgreSQL using row-level locks inside WithTenantTx.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs an inventory PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("inventory: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// GetProductInventory returns inventory items for a simple product or all variants of a variable product.
func (r *PostgresRepository) GetProductInventory(ctx context.Context, sc middleware.StoreContext, productID string) ([]InventoryItem, error) {
	var items []InventoryItem
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := loadProductType(ctx, tx, productID); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT ii.id::text, ii.tenant_id::text, ii.store_id::text, ii.product_id::text,
			       ii.variant_id::text, pv.sku, ii.stock_quantity, ii.reserved_quantity,
			       ii.available_quantity, ii.track_inventory, ii.allow_negative, ii.created_at, ii.updated_at
			FROM public.inventory_items ii
			LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id
			WHERE ii.product_id = $1::uuid
			ORDER BY ii.variant_id NULLS FIRST, ii.created_at ASC, ii.id ASC`,
			productID,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			it, err := scanInventoryItem(rows)
			if err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []InventoryItem{}
	}
	return items, nil
}

// AdjustInventory locks the target inventory_items row FOR UPDATE, validates stock invariants,
// updates stock_quantity, and appends an immutable inventory_movements audit record.
func (r *PostgresRepository) AdjustInventory(ctx context.Context, sc middleware.StoreContext, productID string, input AdjustInventoryInput) (AdjustmentResult, error) {
	var out AdjustmentResult
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		pType, err := loadProductType(ctx, tx, productID)
		if err != nil {
			return err
		}
		if err := validateTargetForProductType(pType, input.VariantID); err != nil {
			return err
		}

		current, err := lockInventoryItem(ctx, tx, productID, input.VariantID)
		if err != nil {
			return err
		}

		newStock := current.StockQuantity + input.Delta
		if !current.AllowNegative && (newStock < 0 || newStock < current.ReservedQuantity) {
			return fmt.Errorf("%w: insufficient stock; adjustment would result in negative available inventory", ErrConflict)
		}

		updated, err := scanInventoryItem(tx.QueryRow(ctx, `
			UPDATE public.inventory_items
			SET stock_quantity = $2, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, product_id::text,
			          variant_id::text, NULL::text, stock_quantity, reserved_quantity,
			          available_quantity, track_inventory, allow_negative, created_at, updated_at`,
			current.ID, newStock,
		))
		if err != nil {
			return mapInventoryPGError(err)
		}
		updated.VariantSKU = current.VariantSKU

		var mov InventoryMovement
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.inventory_movements (
				tenant_id, store_id, inventory_item_id, product_id, variant_id,
				delta, quantity_before, quantity_after, reserved_before, reserved_after,
				movement_type, reason, performed_by
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8, $9, $9, 'adjustment', $10, $11::uuid)
			RETURNING id::text, tenant_id::text, store_id::text, inventory_item_id::text,
			          product_id::text, variant_id::text, delta, quantity_before, quantity_after,
			          reserved_before, reserved_after,
			          movement_type, order_id::text, reason, COALESCE(performed_by::text, ''), created_at`,
			sc.TenantID, sc.StoreID, current.ID, productID, input.VariantID,
			input.Delta, current.StockQuantity, newStock, current.ReservedQuantity, input.Reason, sc.UserID,
		).Scan(
			&mov.ID, &mov.TenantID, &mov.StoreID, &mov.InventoryItemID,
			&mov.ProductID, &mov.VariantID, &mov.Delta, &mov.QuantityBefore, &mov.QuantityAfter,
			&mov.ReservedBefore, &mov.ReservedAfter,
			&mov.MovementType, &mov.OrderID, &mov.Reason, &mov.PerformedBy, &mov.CreatedAt,
		); err != nil {
			return err
		}

		out = AdjustmentResult{Item: updated, Movement: mov}
		return nil
	})
	if err != nil {
		return AdjustmentResult{}, err
	}
	return out, nil
}

// UpdateConfig updates track_inventory and allow_negative settings under a row lock.
func (r *PostgresRepository) UpdateConfig(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateConfigInput) (InventoryItem, error) {
	var out InventoryItem
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		pType, err := loadProductType(ctx, tx, productID)
		if err != nil {
			return err
		}
		if err := validateTargetForProductType(pType, input.VariantID); err != nil {
			return err
		}

		current, err := lockInventoryItem(ctx, tx, productID, input.VariantID)
		if err != nil {
			return err
		}

		track := current.TrackInventory
		if input.TrackInventory != nil {
			track = *input.TrackInventory
		}
		allowNeg := current.AllowNegative
		if input.AllowNegative != nil {
			allowNeg = *input.AllowNegative
		}
		if !allowNeg && (current.StockQuantity < 0 || current.StockQuantity < current.ReservedQuantity) {
			return fmt.Errorf("%w: cannot disable allow_negative while stock is below zero or reserved quantity", ErrConflict)
		}

		updated, err := scanInventoryItem(tx.QueryRow(ctx, `
			UPDATE public.inventory_items
			SET track_inventory = $2, allow_negative = $3, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, product_id::text,
			          variant_id::text, NULL::text, stock_quantity, reserved_quantity,
			          available_quantity, track_inventory, allow_negative, created_at, updated_at`,
			current.ID, track, allowNeg,
		))
		if err != nil {
			return mapInventoryPGError(err)
		}
		updated.VariantSKU = current.VariantSKU
		out = updated
		return nil
	})
	if err != nil {
		return InventoryItem{}, err
	}
	return out, nil
}

// ListMovements returns paginated immutable inventory history for productID.
func (r *PostgresRepository) ListMovements(ctx context.Context, sc middleware.StoreContext, productID string, variantID *string, page, limit int) ([]InventoryMovement, PageMeta, error) {
	var items []InventoryMovement
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := loadProductType(ctx, tx, productID); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.inventory_movements
			WHERE product_id = $1::uuid
			  AND ($2::uuid IS NULL OR variant_id = $2::uuid)`,
			productID, variantID,
		).Scan(&total); err != nil {
			return err
		}

		offset := (page - 1) * limit
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, inventory_item_id::text,
			       product_id::text, variant_id::text, delta, quantity_before, quantity_after,
			       reserved_before, reserved_after,
			       movement_type, order_id::text, reason, COALESCE(performed_by::text, ''), created_at
			FROM public.inventory_movements
			WHERE product_id = $1::uuid
			  AND ($2::uuid IS NULL OR variant_id = $2::uuid)
			ORDER BY created_at DESC, id DESC
			LIMIT $3 OFFSET $4`,
			productID, variantID, limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var m InventoryMovement
			if err := rows.Scan(
				&m.ID, &m.TenantID, &m.StoreID, &m.InventoryItemID,
				&m.ProductID, &m.VariantID, &m.Delta, &m.QuantityBefore, &m.QuantityAfter,
				&m.ReservedBefore, &m.ReservedAfter,
				&m.MovementType, &m.OrderID, &m.Reason, &m.PerformedBy, &m.CreatedAt,
			); err != nil {
				return err
			}
			items = append(items, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, PageMeta{}, err
	}
	if items == nil {
		items = []InventoryMovement{}
	}
	return items, PageMeta{Page: page, Limit: limit, Total: total}, nil
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func loadProductType(ctx context.Context, tx pgx.Tx, productID string) (string, error) {
	var pType string
	if err := tx.QueryRow(ctx, `SELECT product_type FROM public.products WHERE id = $1::uuid`, productID).Scan(&pType); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return pType, nil
}

func validateTargetForProductType(productType string, variantID *string) error {
	switch productType {
	case "simple":
		if variantID != nil {
			return fmt.Errorf("%w: variant_id must not be set for simple products", ErrInvalidInput)
		}
	case "variable":
		if variantID == nil {
			return fmt.Errorf("%w: variant_id is required for variable products", ErrInvalidInput)
		}
	}
	return nil
}

func lockInventoryItem(ctx context.Context, tx pgx.Tx, productID string, variantID *string) (InventoryItem, error) {
	row := tx.QueryRow(ctx, `
		SELECT ii.id::text, ii.tenant_id::text, ii.store_id::text, ii.product_id::text,
		       ii.variant_id::text, pv.sku, ii.stock_quantity, ii.reserved_quantity,
		       ii.available_quantity, ii.track_inventory, ii.allow_negative, ii.created_at, ii.updated_at
		FROM public.inventory_items ii
		LEFT JOIN public.product_variants pv ON pv.id = ii.variant_id
		WHERE ii.product_id = $1::uuid
		  AND (($2::uuid IS NULL AND ii.variant_id IS NULL) OR ii.variant_id = $2::uuid)
		FOR UPDATE OF ii`,
		productID, variantID,
	)
	it, err := scanInventoryItem(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return InventoryItem{}, ErrNotFound
		}
		return InventoryItem{}, err
	}
	return it, nil
}

func scanInventoryItem(row pgx.Row) (InventoryItem, error) {
	var it InventoryItem
	err := row.Scan(
		&it.ID, &it.TenantID, &it.StoreID, &it.ProductID,
		&it.VariantID, &it.VariantSKU, &it.StockQuantity, &it.ReservedQuantity,
		&it.AvailableQuantity, &it.TrackInventory, &it.AllowNegative, &it.CreatedAt, &it.UpdatedAt,
	)
	if err != nil {
		return InventoryItem{}, err
	}
	return it, nil
}

func mapInventoryPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == "inventory_items_stock_bounds" {
		return fmt.Errorf("%w: insufficient stock; adjustment would result in negative available inventory", ErrConflict)
	}
	return err
}
