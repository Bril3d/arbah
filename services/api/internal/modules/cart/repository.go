package cart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const cartSelectCols = `id::text, tenant_id::text, store_id::text, status, currency_code, applied_discount_code, estimated_shipping_method_id::text, estimated_country_code, estimated_region_code, estimated_postal_code, created_at, updated_at, expires_at`

// Repository defines RLS-scoped persistence for guest shopping carts and expired-cart cleanup.
type Repository interface {
	CreateCart(ctx context.Context, tc database.TenantContext, storeCurrency, tokenHash string, now, expiresAt time.Time) (cartRecord, error)
	GetCart(ctx context.Context, tc database.TenantContext, tokenHash string, now time.Time, rotateToHash *string, extendExpiresAt *time.Time) (cartRecord, []cartLineRecord, error)
	AddOrIncrementItem(
		ctx context.Context,
		tc database.TenantContext,
		storeCurrency string,
		existingTokenHash *string,
		newTokenHash string,
		productID string,
		variantID *string,
		addQty int,
		now, expiresAt time.Time,
	) (cartRecord, []cartLineRecord, bool, error)
	UpdateItemQuantity(ctx context.Context, tc database.TenantContext, tokenHash, itemID string, quantity int, now, expiresAt time.Time) (cartRecord, []cartLineRecord, error)
	RemoveItem(ctx context.Context, tc database.TenantContext, tokenHash, itemID string, now, expiresAt time.Time) (cartRecord, []cartLineRecord, error)
	ClearCart(ctx context.Context, tc database.TenantContext, tokenHash, rotatedTokenHash string, now, expiresAt time.Time) (cartRecord, error)
	ApplyDiscountCode(ctx context.Context, tc database.TenantContext, tokenHash, code string, now, expiresAt time.Time) (cartRecord, []cartLineRecord, error)
	RemoveDiscountCode(ctx context.Context, tc database.TenantContext, tokenHash string, now, expiresAt time.Time) (cartRecord, []cartLineRecord, error)
	EstimateShipping(ctx context.Context, tc database.TenantContext, tokenHash string, dest pricing.Destination, shippingMethodID *string, now, expiresAt time.Time) (cartRecord, []cartLineRecord, *pricing.ShippingZone, []pricing.PublicShippingMethod, error)
	GetShippingMethodsForCart(ctx context.Context, tc database.TenantContext, tokenHash *string, dest pricing.Destination, now time.Time) (*pricing.ShippingZone, []pricing.PublicShippingMethod, error)
	CleanupExpiredCartsForStore(ctx context.Context, tc database.TenantContext, retention time.Duration) (int64, error)
	CleanupExpiredCartsGlobal(ctx context.Context, retention time.Duration, batchLimit int) (int64, error)
}

// RepoOption customizes cart PostgresRepository construction.
type RepoOption func(*PostgresRepository)

// WithPricingEvaluator attaches a centralized pricing engine inside cart transactions.
func WithPricingEvaluator(pe PricingEvaluator) RepoOption {
	return func(r *PostgresRepository) {
		r.pricing = pe
	}
}

// PostgresRepository implements Repository using transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db      *database.DB
	pricing PricingEvaluator
}

// NewPostgresRepository constructs a cart PostgresRepository.
func NewPostgresRepository(db *database.DB, opts ...RepoOption) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("cart: database must not be nil")
	}
	repo := &PostgresRepository{db: db}
	for _, opt := range opts {
		if opt != nil {
			opt(repo)
		}
	}
	return repo, nil
}

// CreateCart persists a new active store-scoped cart holding only the hashed guest token.
func (r *PostgresRepository) CreateCart(
	ctx context.Context,
	tc database.TenantContext,
	storeCurrency, tokenHash string,
	now, expiresAt time.Time,
) (cartRecord, error) {
	var created cartRecord
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		cur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, storeCurrency)
		if err != nil {
			return err
		}
		rec, err := insertCart(ctx, tx, tc.TenantID, tc.StoreID, tokenHash, cur, now, expiresAt)
		if err != nil {
			return err
		}
		created = rec
		return nil
	})
	if err != nil {
		return cartRecord{}, err
	}
	return created, nil
}

// GetCart loads a cart and its hydrated items inside the verified store RLS context,
// optionally rotating its token hash and extending expiration when idle.
func (r *PostgresRepository) GetCart(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash string,
	now time.Time,
	rotateToHash *string,
	extendExpiresAt *time.Time,
) (cartRecord, []cartLineRecord, error) {
	var rec cartRecord
	var lines []cartLineRecord

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}

		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}
		loaded.CurrencyCode = storeCur

		if rotateToHash != nil && *rotateToHash != "" {
			exp := loaded.ExpiresAt
			if extendExpiresAt != nil {
				exp = *extendExpiresAt
			}
			loaded, err = scanCartRecord(tx.QueryRow(ctx, `
				UPDATE public.carts
				SET token_hash = $2, currency_code = $3, updated_at = $4, expires_at = $5
				WHERE id = $1::uuid
				RETURNING `+cartSelectCols,
				loaded.ID, *rotateToHash, storeCur, now, exp,
			))
			if err != nil {
				return mapCartPGError(err)
			}
		}

		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if err := r.evaluateCartInTx(ctx, tx, &loaded, fetched, now); err != nil {
			return err
		}
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, err
	}
	return rec, lines, nil
}

// AddOrIncrementItem atomically creates a cart if none was presented, validates product/variant
// availability and inventory without reserving stock, and adds or increments the item line.
func (r *PostgresRepository) AddOrIncrementItem(
	ctx context.Context,
	tc database.TenantContext,
	storeCurrency string,
	existingTokenHash *string,
	newTokenHash string,
	productID string,
	variantID *string,
	addQty int,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, bool, error) {
	var rec cartRecord
	var lines []cartLineRecord
	var tokenIssued bool

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		cur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, storeCurrency)
		if err != nil {
			return err
		}

		var loaded cartRecord
		if existingTokenHash != nil && *existingTokenHash != "" {
			loaded, err = lockCartByTokenHash(ctx, tx, *existingTokenHash, now)
			if err != nil {
				return err
			}
		} else {
			loaded, err = insertCart(ctx, tx, tc.TenantID, tc.StoreID, newTokenHash, cur, now, expiresAt)
			if err != nil {
				return err
			}
			tokenIssued = true
		}

		target, err := loadPurchasableTarget(ctx, tx, productID, variantID)
		if err != nil {
			return err
		}

		var existingID string
		var existingQty int
		err = tx.QueryRow(ctx, `
			SELECT id::text, quantity
			FROM public.cart_items
			WHERE cart_id = $1::uuid
			  AND product_id = $2::uuid
			  AND variant_id IS NOT DISTINCT FROM $3::uuid
			FOR UPDATE`,
			loaded.ID, productID, variantID,
		).Scan(&existingID, &existingQty)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		lineExists := err == nil

		if !lineExists {
			var lineCount int
			if err := tx.QueryRow(ctx, `
				SELECT COUNT(*)
				FROM public.cart_items
				WHERE cart_id = $1::uuid`, loaded.ID,
			).Scan(&lineCount); err != nil {
				return err
			}
			if lineCount >= maxCartLineItems {
				return fmt.Errorf("%w: cart cannot contain more than %d distinct items", ErrInvalidInput, maxCartLineItems)
			}
		}

		newQty := existingQty + addQty
		if newQty < 1 || newQty > maxItemQuantity {
			return fmt.Errorf("%w: item quantity must not exceed %d", ErrInvalidInput, maxItemQuantity)
		}

		if !target.HasInventory {
			return fmt.Errorf("%w: requested item is out of stock", ErrInsufficientStock)
		}
		if target.TrackInventory && !target.AllowNegative && newQty > target.AvailableQuantity {
			return fmt.Errorf("%w: requested quantity (%d) exceeds available stock (%d)", ErrInsufficientStock, newQty, target.AvailableQuantity)
		}

		if lineExists {
			if _, err := tx.Exec(ctx, `
				UPDATE public.cart_items
				SET quantity = $2, updated_at = $3
				WHERE id = $1::uuid`,
				existingID, newQty, now,
			); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.cart_items (
					tenant_id, store_id, cart_id, product_id, variant_id,
					quantity, added_unit_price, added_currency_code, created_at, updated_at
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7::numeric(12,2), $8, $9, $9)`,
				tc.TenantID, tc.StoreID, loaded.ID, productID, variantID,
				newQty, target.UnitPrice, target.CurrencyCode, now,
			); err != nil {
				return mapCartPGError(err)
			}
		}

		loaded, err = touchCart(ctx, tx, loaded.ID, cur, now, expiresAt)
		if err != nil {
			return err
		}
		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if err := r.evaluateCartInTx(ctx, tx, &loaded, fetched, now); err != nil {
			return err
		}
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, false, err
	}
	return rec, lines, tokenIssued, nil
}

// UpdateItemQuantity replaces an existing cart line's quantity after validating active status and stock.
func (r *PostgresRepository) UpdateItemQuantity(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash, itemID string,
	quantity int,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, error) {
	var rec cartRecord
	var lines []cartLineRecord

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}

		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}

		var productID string
		var variantID *string
		if err := tx.QueryRow(ctx, `
			SELECT product_id::text, variant_id::text
			FROM public.cart_items
			WHERE id = $1::uuid AND cart_id = $2::uuid
			FOR UPDATE`,
			itemID, loaded.ID,
		).Scan(&productID, &variantID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		target, err := loadPurchasableTarget(ctx, tx, productID, variantID)
		if err != nil {
			return err
		}
		if !target.HasInventory {
			return fmt.Errorf("%w: requested item is out of stock", ErrInsufficientStock)
		}
		if target.TrackInventory && !target.AllowNegative && quantity > target.AvailableQuantity {
			return fmt.Errorf("%w: requested quantity (%d) exceeds available stock (%d)", ErrInsufficientStock, quantity, target.AvailableQuantity)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.cart_items
			SET quantity = $2, updated_at = $3
			WHERE id = $1::uuid`,
			itemID, quantity, now,
		); err != nil {
			return err
		}

		loaded, err = touchCart(ctx, tx, loaded.ID, storeCur, now, expiresAt)
		if err != nil {
			return err
		}
		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if err := r.evaluateCartInTx(ctx, tx, &loaded, fetched, now); err != nil {
			return err
		}
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, err
	}
	return rec, lines, nil
}

// RemoveItem deletes one item owned by the caller's active cart.
func (r *PostgresRepository) RemoveItem(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash, itemID string,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, error) {
	var rec cartRecord
	var lines []cartLineRecord

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}

		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, `
			DELETE FROM public.cart_items
			WHERE id = $1::uuid AND cart_id = $2::uuid`,
			itemID, loaded.ID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}

		loaded, err = touchCart(ctx, tx, loaded.ID, storeCur, now, expiresAt)
		if err != nil {
			return err
		}
		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if err := r.evaluateCartInTx(ctx, tx, &loaded, fetched, now); err != nil {
			return err
		}
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, err
	}
	return rec, lines, nil
}

// ClearCart deletes all items from the cart and rotates its guest cart token hash.
func (r *PostgresRepository) ClearCart(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash, rotatedTokenHash string,
	now, expiresAt time.Time,
) (cartRecord, error) {
	var rec cartRecord
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}

		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM public.cart_items WHERE cart_id = $1::uuid`, loaded.ID); err != nil {
			return err
		}

		updated, err := scanCartRecord(tx.QueryRow(ctx, `
			UPDATE public.carts
			SET token_hash = $2,
			    currency_code = $3,
			    applied_discount_code = NULL,
			    estimated_shipping_method_id = NULL,
			    estimated_country_code = NULL,
			    estimated_region_code = '',
			    estimated_postal_code = '',
			    updated_at = $4,
			    expires_at = $5
			WHERE id = $1::uuid
			RETURNING `+cartSelectCols,
			loaded.ID, rotatedTokenHash, storeCur, now, expiresAt,
		))
		if err != nil {
			return mapCartPGError(err)
		}
		rec = updated
		return nil
	})
	if err != nil {
		return cartRecord{}, err
	}
	return rec, nil
}

// ApplyDiscountCode validates a coupon code against the live cart without reserving usage and stores it on the cart.
func (r *PostgresRepository) ApplyDiscountCode(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash, code string,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, error) {
	if r.pricing == nil {
		return cartRecord{}, nil, fmt.Errorf("%w: discount engine is not enabled", ErrConflict)
	}
	var rec cartRecord
	var lines []cartLineRecord

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}
		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}
		loaded.CurrencyCode = storeCur

		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if len(fetched) == 0 {
			return fmt.Errorf("%w: cannot apply a discount code to an empty cart", ErrDiscountInvalid)
		}

		loaded.AppliedDiscountCode = &code
		evalReq, err := buildPricingEvalRequest(loaded, fetched, now)
		if err != nil {
			return err
		}
		pb, err := r.pricing.EvaluateInTx(ctx, tx, evalReq, false)
		if err != nil {
			return mapPricingErr(err)
		}

		loaded, err = scanCartRecord(tx.QueryRow(ctx, `
			UPDATE public.carts
			SET applied_discount_code = $2, currency_code = $3, updated_at = $4, expires_at = $5
			WHERE id = $1::uuid
			RETURNING `+cartSelectCols,
			loaded.ID, code, storeCur, now, expiresAt,
		))
		if err != nil {
			return mapCartPGError(err)
		}
		loaded.Breakdown = &pb
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, err
	}
	return rec, lines, nil
}

// RemoveDiscountCode clears any applied discount code on the cart and recalculates totals.
func (r *PostgresRepository) RemoveDiscountCode(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash string,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, error) {
	var rec cartRecord
	var lines []cartLineRecord

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}
		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}
		loaded, err = scanCartRecord(tx.QueryRow(ctx, `
			UPDATE public.carts
			SET applied_discount_code = NULL, currency_code = $2, updated_at = $3, expires_at = $4
			WHERE id = $1::uuid
			RETURNING `+cartSelectCols,
			loaded.ID, storeCur, now, expiresAt,
		))
		if err != nil {
			return mapCartPGError(err)
		}
		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}
		if err := r.evaluateCartInTx(ctx, tx, &loaded, fetched, now); err != nil {
			return err
		}
		rec = loaded
		lines = fetched
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, err
	}
	return rec, lines, nil
}

// EstimateShipping validates a delivery destination and optional method against store shipping zones,
// persists the estimate destination/method on the cart, and returns updated totals + available rates.
func (r *PostgresRepository) EstimateShipping(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash string,
	dest pricing.Destination,
	shippingMethodID *string,
	now, expiresAt time.Time,
) (cartRecord, []cartLineRecord, *pricing.ShippingZone, []pricing.PublicShippingMethod, error) {
	if r.pricing == nil {
		return cartRecord{}, nil, nil, nil, fmt.Errorf("%w: shipping calculation engine is not enabled", ErrConflict)
	}
	var rec cartRecord
	var lines []cartLineRecord
	var zone *pricing.ShippingZone
	var methods []pricing.PublicShippingMethod

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := lockCartByTokenHash(ctx, tx, tokenHash, now)
		if err != nil {
			return err
		}
		storeCur, err := fetchActiveStoreCurrency(ctx, tx, tc.StoreID, loaded.CurrencyCode)
		if err != nil {
			return err
		}
		loaded.CurrencyCode = storeCur

		fetched, err := fetchCartLines(ctx, tx, loaded.ID)
		if err != nil {
			return err
		}

		// Save destination + selected method candidates in memory and run strict pricing evaluation.
		loaded.EstimatedCountryCode = &dest.CountryCode
		loaded.EstimatedRegionCode = dest.RegionCode
		loaded.EstimatedPostalCode = dest.PostalCode

		evalReq, err := buildPricingEvalRequest(loaded, fetched, now)
		if err != nil {
			return err
		}
		evalReq.ShippingMethodID = shippingMethodID
		evalReq.RequireShipping = true

		pb, err := r.pricing.EvaluateInTx(ctx, tx, evalReq, false)
		if err != nil {
			return mapPricingErr(err)
		}

		_, postDiscMinor, _ := catalog.ParseDecimalPrice(pb.ProductSubtotal, "product_subtotal")
		_, merchDiscMinor, _ := catalog.ParseDecimalPrice(pb.MerchandiseDiscount, "merchandise_discount")
		if merchDiscMinor > 0 && merchDiscMinor <= postDiscMinor {
			postDiscMinor -= merchDiscMinor
		}

		z, m, err := r.pricing.ListShippingMethodsInTx(ctx, tx, tc.StoreID, dest, postDiscMinor, evalReq.Lines)
		if err != nil {
			return mapPricingErr(err)
		}
		if z == nil {
			return fmt.Errorf("%w: no shipping zone serves %s", ErrShippingUnavailable, dest.CountryCode)
		}

		selectedID := pb.ShippingMethodID
		if selectedID == nil && shippingMethodID != nil {
			selectedID = shippingMethodID
		}

		loaded, err = scanCartRecord(tx.QueryRow(ctx, `
			UPDATE public.carts
			SET estimated_country_code = $2,
			    estimated_region_code = $3,
			    estimated_postal_code = $4,
			    estimated_shipping_method_id = $5::uuid,
			    currency_code = $6,
			    updated_at = $7,
			    expires_at = $8
			WHERE id = $1::uuid
			RETURNING `+cartSelectCols,
			loaded.ID, loaded.EstimatedCountryCode, loaded.EstimatedRegionCode, loaded.EstimatedPostalCode,
			selectedID, storeCur, now, expiresAt,
		))
		if err != nil {
			return mapCartPGError(err)
		}
		loaded.Breakdown = &pb
		rec = loaded
		lines = fetched
		zone = z
		methods = m
		return nil
	})
	if err != nil {
		return cartRecord{}, nil, nil, nil, err
	}
	return rec, lines, zone, methods, nil
}

// GetShippingMethodsForCart resolves destination shipping methods optionally using live cart subtotal & weights.
func (r *PostgresRepository) GetShippingMethodsForCart(
	ctx context.Context,
	tc database.TenantContext,
	tokenHash *string,
	dest pricing.Destination,
	now time.Time,
) (*pricing.ShippingZone, []pricing.PublicShippingMethod, error) {
	if r.pricing == nil {
		return nil, nil, fmt.Errorf("%w: shipping calculation engine is not enabled", ErrConflict)
	}
	var zone *pricing.ShippingZone
	var methods []pricing.PublicShippingMethod

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		var merchMinor int64
		var lineInputs []pricing.LineItemInput

		if tokenHash != nil && *tokenHash != "" {
			if loaded, err := lockCartByTokenHash(ctx, tx, *tokenHash, now); err == nil {
				fetched, ferr := fetchCartLines(ctx, tx, loaded.ID)
				if ferr == nil && len(fetched) > 0 {
					if req, rerr := buildPricingEvalRequest(loaded, fetched, now); rerr == nil {
						lineInputs = req.Lines
						if pb, perr := r.pricing.EvaluateInTx(ctx, tx, req, false); perr == nil {
							_, subM, _ := catalog.ParseDecimalPrice(pb.ProductSubtotal, "product_subtotal")
							_, discM, _ := catalog.ParseDecimalPrice(pb.MerchandiseDiscount, "merchandise_discount")
							merchMinor = subM - discM
							if merchMinor < 0 {
								merchMinor = 0
							}
						}
					}
				}
			}
		}

		z, m, err := r.pricing.ListShippingMethodsInTx(ctx, tx, tc.StoreID, dest, merchMinor, lineInputs)
		if err != nil {
			return mapPricingErr(err)
		}
		zone = z
		methods = m
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return zone, methods, nil
}

// CleanupExpiredCartsForStore deletes expired carts for a single store inside its RLS transaction.
// Active unexpired carts (expires_at > NOW()) and converted carts are never deleted.
func (r *PostgresRepository) CleanupExpiredCartsForStore(
	ctx context.Context,
	tc database.TenantContext,
	retention time.Duration,
) (int64, error) {
	if retention < 0 {
		retention = 0
	}
	var deleted int64
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM public.carts
			WHERE status IN ('active', 'expired')
			  AND expires_at <= NOW() - ($1::bigint * INTERVAL '1 microsecond')`,
			retention.Microseconds(),
		)
		if err != nil {
			return err
		}
		deleted = tag.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("cart: store cleanup: %w", err)
	}
	return deleted, nil
}

// CleanupExpiredCartsGlobal invokes the hardened PostgreSQL cleanup function using the runtime role.
func (r *PostgresRepository) CleanupExpiredCartsGlobal(ctx context.Context, retention time.Duration, batchLimit int) (int64, error) {
	if retention < 0 {
		retention = 0
	}
	if batchLimit <= 0 {
		batchLimit = 1000
	}
	var deleted int
	if err := r.db.Pool().QueryRow(ctx, `
		SELECT public.cleanup_expired_carts(($1::bigint * INTERVAL '1 microsecond'), $2)`,
		retention.Microseconds(), batchLimit,
	).Scan(&deleted); err != nil {
		return 0, fmt.Errorf("cart: global cleanup: %w", err)
	}
	return int64(deleted), nil
}

type purchasableTarget struct {
	UnitPrice         string
	CurrencyCode      string
	HasInventory      bool
	TrackInventory    bool
	AllowNegative     bool
	AvailableQuantity int
}

func loadPurchasableTarget(ctx context.Context, tx pgx.Tx, productID string, variantID *string) (purchasableTarget, error) {
	var status, pType, currency string
	var simplePrice *string
	err := tx.QueryRow(ctx, `
		SELECT status, product_type, price::text, currency_code
		FROM public.products
		WHERE id = $1::uuid`,
		productID,
	).Scan(&status, &pType, &simplePrice, &currency)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return purchasableTarget{}, ErrNotFound
		}
		return purchasableTarget{}, err
	}
	if status != string(catalog.ProductStatusActive) {
		return purchasableTarget{}, ErrNotFound
	}

	var unitPrice string
	var targetCurrency string
	switch catalog.ProductType(pType) {
	case catalog.ProductTypeSimple:
		if variantID != nil {
			return purchasableTarget{}, fmt.Errorf("%w: simple products do not accept variant_id", ErrInvalidInput)
		}
		if simplePrice == nil {
			return purchasableTarget{}, ErrNotFound
		}
		unitPrice = *simplePrice
		targetCurrency = strings.TrimSpace(currency)
	case catalog.ProductTypeVariable:
		if variantID == nil {
			return purchasableTarget{}, fmt.Errorf("%w: variant_id is required for variable products", ErrInvalidInput)
		}
		var vPrice, vCurrency, vStatus string
		err := tx.QueryRow(ctx, `
			SELECT price::text, currency_code, status
			FROM public.product_variants
			WHERE id = $1::uuid AND product_id = $2::uuid`,
			*variantID, productID,
		).Scan(&vPrice, &vCurrency, &vStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return purchasableTarget{}, ErrNotFound
			}
			return purchasableTarget{}, err
		}
		if vStatus != string(catalog.VariantStatusActive) {
			return purchasableTarget{}, ErrNotFound
		}
		unitPrice = vPrice
		targetCurrency = strings.TrimSpace(vCurrency)
	default:
		return purchasableTarget{}, ErrNotFound
	}

	var track, allowNeg bool
	var avail int
	invErr := tx.QueryRow(ctx, `
		SELECT track_inventory, allow_negative, available_quantity
		FROM public.inventory_items
		WHERE product_id = $1::uuid
		  AND variant_id IS NOT DISTINCT FROM $2::uuid
		FOR SHARE`,
		productID, variantID,
	).Scan(&track, &allowNeg, &avail)
	if invErr != nil {
		if errors.Is(invErr, pgx.ErrNoRows) {
			return purchasableTarget{
				UnitPrice:    unitPrice,
				CurrencyCode: targetCurrency,
				HasInventory: false,
			}, nil
		}
		return purchasableTarget{}, invErr
	}

	return purchasableTarget{
		UnitPrice:         unitPrice,
		CurrencyCode:      targetCurrency,
		HasInventory:      true,
		TrackInventory:    track,
		AllowNegative:     allowNeg,
		AvailableQuantity: avail,
	}, nil
}

func fetchActiveStoreCurrency(ctx context.Context, tx pgx.Tx, storeID, fallback string) (string, error) {
	var cur string
	err := tx.QueryRow(ctx, `
		SELECT currency_code
		FROM public.stores
		WHERE id = $1::uuid AND status = 'active'`,
		storeID,
	).Scan(&cur)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if fallback != "" {
				return strings.TrimSpace(fallback), nil
			}
			return "", ErrNotFound
		}
		return "", err
	}
	return strings.TrimSpace(cur), nil
}

func insertCart(ctx context.Context, tx pgx.Tx, tenantID, storeID, tokenHash, currency string, now, expiresAt time.Time) (cartRecord, error) {
	rec, err := scanCartRecord(tx.QueryRow(ctx, `
		INSERT INTO public.carts (tenant_id, store_id, token_hash, status, currency_code, created_at, updated_at, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, 'active', $4, $5, $5, $6)
		RETURNING `+cartSelectCols,
		tenantID, storeID, tokenHash, currency, now, expiresAt,
	))
	if err != nil {
		return cartRecord{}, mapCartPGError(err)
	}
	return rec, nil
}

func touchCart(ctx context.Context, tx pgx.Tx, cartID, currency string, now, expiresAt time.Time) (cartRecord, error) {
	rec, err := scanCartRecord(tx.QueryRow(ctx, `
		UPDATE public.carts
		SET currency_code = $2, updated_at = $3, expires_at = $4
		WHERE id = $1::uuid
		RETURNING `+cartSelectCols,
		cartID, currency, now, expiresAt,
	))
	if err != nil {
		return cartRecord{}, err
	}
	return rec, nil
}

func lockCartByTokenHash(ctx context.Context, tx pgx.Tx, tokenHash string, now time.Time) (cartRecord, error) {
	rec, err := scanCartRecord(tx.QueryRow(ctx, `
		SELECT `+cartSelectCols+`
		FROM public.carts
		WHERE token_hash = $1
		FOR UPDATE`,
		tokenHash,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return cartRecord{}, ErrCartTokenInvalid
		}
		return cartRecord{}, err
	}
	if rec.Status == CartStatusExpired || !rec.ExpiresAt.After(now) {
		return cartRecord{}, ErrCartExpired
	}
	if rec.Status != CartStatusActive {
		return cartRecord{}, ErrCartTokenInvalid
	}
	return rec, nil
}

func fetchCartLines(ctx context.Context, tx pgx.Tx, cartID string) ([]cartLineRecord, error) {
	rows, err := tx.Query(ctx, `
		SELECT
			ci.id::text,
			ci.product_id::text,
			ci.variant_id::text,
			ci.quantity,
			ci.added_unit_price::text,
			ci.added_currency_code,
			p.name,
			p.slug,
			p.status,
			p.product_type,
			p.sku,
			p.price::text,
			p.currency_code,
			p.weight_grams,
			pv.sku,
			pv.price::text,
			pv.currency_code,
			pv.weight_grams,
			pv.status,
			pv.options,
			ARRAY(SELECT pc.category_id::text FROM public.product_categories pc WHERE pc.product_id = p.id ORDER BY pc.category_id),
			COALESCE(ii.track_inventory, TRUE),
			COALESCE(ii.allow_negative, FALSE),
			COALESCE(ii.available_quantity, 0),
			(ii.id IS NOT NULL),
			s.currency_code
		FROM public.cart_items ci
		INNER JOIN public.stores s ON s.id = ci.store_id
		INNER JOIN public.products p ON p.id = ci.product_id
		LEFT JOIN public.product_variants pv ON pv.id = ci.variant_id
		LEFT JOIN public.inventory_items ii
			ON ii.product_id = ci.product_id
			AND ii.variant_id IS NOT DISTINCT FROM ci.variant_id
		WHERE ci.cart_id = $1::uuid
		ORDER BY ci.created_at ASC, ci.id ASC`,
		cartID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []cartLineRecord
	for rows.Next() {
		var line cartLineRecord
		var rawOpts []byte
		if err := rows.Scan(
			&line.ID,
			&line.ProductID,
			&line.VariantID,
			&line.Quantity,
			&line.AddedUnitPrice,
			&line.AddedCurrencyCode,
			&line.ProductName,
			&line.ProductSlug,
			&line.ProductStatus,
			&line.ProductType,
			&line.ProductSKU,
			&line.ProductPrice,
			&line.ProductCurrency,
			&line.ProductWeightGrams,
			&line.VariantSKU,
			&line.VariantPrice,
			&line.VariantCurrency,
			&line.VariantWeightGrams,
			&line.VariantStatus,
			&rawOpts,
			&line.CategoryIDs,
			&line.TrackInventory,
			&line.AllowNegative,
			&line.AvailableQuantity,
			&line.HasInventoryRecord,
			&line.CurrentStoreCurCode,
		); err != nil {
			return nil, err
		}
		if len(rawOpts) > 0 {
			if err := json.Unmarshal(rawOpts, &line.VariantOptions); err != nil {
				return nil, err
			}
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []cartLineRecord{}
	}
	return out, nil
}

func scanCartRecord(row pgx.Row) (cartRecord, error) {
	var rec cartRecord
	var status string
	if err := row.Scan(
		&rec.ID, &rec.TenantID, &rec.StoreID, &status, &rec.CurrencyCode,
		&rec.AppliedDiscountCode, &rec.EstimatedShippingMethodID,
		&rec.EstimatedCountryCode, &rec.EstimatedRegionCode, &rec.EstimatedPostalCode,
		&rec.CreatedAt, &rec.UpdatedAt, &rec.ExpiresAt,
	); err != nil {
		return cartRecord{}, err
	}
	rec.Status = CartStatus(status)
	rec.CurrencyCode = strings.TrimSpace(rec.CurrencyCode)
	return rec, nil
}

func (r *PostgresRepository) evaluateCartInTx(
	ctx context.Context,
	tx pgx.Tx,
	rec *cartRecord,
	lines []cartLineRecord,
	now time.Time,
) error {
	if r.pricing == nil || len(lines) == 0 {
		return nil
	}

	req, err := buildPricingEvalRequest(*rec, lines, now)
	if err != nil {
		return err
	}

	pb, evalErr := r.pricing.EvaluateInTx(ctx, tx, req, false)
	if evalErr != nil {
		if errors.Is(evalErr, pricing.ErrDiscountInvalid) || errors.Is(evalErr, pricing.ErrDiscountUsageExceeded) {
			rec.DiscountFeedback = evalErr.Error()
			req.DiscountCode = nil
			pb, evalErr = r.pricing.EvaluateInTx(ctx, tx, req, false)
		}
		if evalErr != nil && (errors.Is(evalErr, pricing.ErrShippingUnavailable) || errors.Is(evalErr, pricing.ErrMissingProductWeight)) {
			req.ShippingMethodID = nil
			req.RequireShipping = false
			pb, evalErr = r.pricing.EvaluateInTx(ctx, tx, req, false)
		}
		if evalErr != nil {
			return mapPricingErr(evalErr)
		}
	}

	rec.Breakdown = &pb
	return nil
}

func buildPricingEvalRequest(rec cartRecord, lines []cartLineRecord, now time.Time) (pricing.EvaluateRequest, error) {
	pLines := make([]pricing.LineItemInput, 0, len(lines))
	for _, line := range lines {
		var unitPrice string
		var weight *int
		if line.VariantID != nil {
			if line.VariantPrice != nil {
				unitPrice = *line.VariantPrice
			}
			weight = line.VariantWeightGrams
			if weight == nil {
				weight = line.ProductWeightGrams
			}
		} else {
			if line.ProductPrice != nil {
				unitPrice = *line.ProductPrice
			}
			weight = line.ProductWeightGrams
		}
		if unitPrice == "" {
			unitPrice = line.AddedUnitPrice
		}
		pLines = append(pLines, pricing.LineItemInput{
			ItemID:      line.ID,
			ProductID:   line.ProductID,
			VariantID:   line.VariantID,
			CategoryIDs: line.CategoryIDs,
			UnitPrice:   unitPrice,
			Quantity:    line.Quantity,
			WeightGrams: weight,
		})
	}

	var dest *pricing.Destination
	if rec.EstimatedCountryCode != nil && strings.TrimSpace(*rec.EstimatedCountryCode) != "" {
		d := pricing.Destination{
			CountryCode: strings.TrimSpace(*rec.EstimatedCountryCode),
			RegionCode:  strings.TrimSpace(rec.EstimatedRegionCode),
			PostalCode:  strings.TrimSpace(rec.EstimatedPostalCode),
		}
		dest = &d
	}

	return pricing.EvaluateRequest{
		StoreID:          rec.StoreID,
		CurrencyCode:     rec.CurrencyCode,
		Lines:            pLines,
		Destination:      dest,
		ShippingMethodID: rec.EstimatedShippingMethodID,
		DiscountCode:     rec.AppliedDiscountCode,
		Now:              now,
	}, nil
}

func mapPricingErr(err error) error {
	switch {
	case errors.Is(err, pricing.ErrShippingUnavailable):
		return fmt.Errorf("%w: %v", ErrShippingUnavailable, err)
	case errors.Is(err, pricing.ErrMissingProductWeight):
		return fmt.Errorf("%w: %v", ErrMissingProductWeight, err)
	case errors.Is(err, pricing.ErrDiscountInvalid):
		return fmt.Errorf("%w: %v", ErrDiscountInvalid, err)
	case errors.Is(err, pricing.ErrDiscountUsageExceeded):
		return fmt.Errorf("%w: %v", ErrDiscountUsageExceeded, err)
	case errors.Is(err, pricing.ErrInvalidInput):
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	case errors.Is(err, pricing.ErrNotFound):
		return ErrNotFound
	default:
		return err
	}
}

func mapCartPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23505" {
		return fmt.Errorf("%w: concurrent cart conflict", ErrConflict)
	}
	return err
}
