package pricing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository defines RLS-scoped persistence for shipping, taxes, discounts,
// and transaction-scoped centralized pricing evaluation & redemption tracking.
type Repository interface {
	GetPricingSettings(ctx context.Context, sc middleware.StoreContext) (StorePricingSettings, error)
	UpdatePricingSettings(ctx context.Context, sc middleware.StoreContext, in UpdatePricingSettingsInput) (StorePricingSettings, error)

	ListShippingZones(ctx context.Context, sc middleware.StoreContext) ([]ShippingZone, error)
	CreateShippingZone(ctx context.Context, sc middleware.StoreContext, in CreateShippingZoneInput) (ShippingZone, error)
	UpdateShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string, in UpdateShippingZoneInput) (ShippingZone, error)
	DeleteShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string) error

	ListShippingMethods(ctx context.Context, sc middleware.StoreContext, zoneID *string) ([]ShippingMethod, error)
	CreateShippingMethod(ctx context.Context, sc middleware.StoreContext, in CreateShippingMethodInput) (ShippingMethod, error)
	UpdateShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string, in UpdateShippingMethodInput) (ShippingMethod, error)
	DeleteShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string) error

	ListTaxRules(ctx context.Context, sc middleware.StoreContext) ([]TaxRule, error)
	CreateTaxRule(ctx context.Context, sc middleware.StoreContext, in CreateTaxRuleInput) (TaxRule, error)
	UpdateTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string, in UpdateTaxRuleInput) (TaxRule, error)
	DeleteTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string) error

	ListDiscounts(ctx context.Context, sc middleware.StoreContext) ([]Discount, error)
	CreateDiscount(ctx context.Context, sc middleware.StoreContext, in CreateDiscountInput) (Discount, error)
	UpdateDiscount(ctx context.Context, sc middleware.StoreContext, discountID string, in UpdateDiscountInput) (Discount, error)
	DeleteDiscount(ctx context.Context, sc middleware.StoreContext, discountID string) error

	ListPublicShippingMethods(ctx context.Context, tc database.TenantContext, dest Destination, merchSubtotalMinor int64, weightLines []LineItemInput) (*ShippingZone, []PublicShippingMethod, error)
	ListShippingMethodsInTx(ctx context.Context, tx pgx.Tx, storeID string, dest Destination, merchSubtotalMinor int64, weightLines []LineItemInput) (*ShippingZone, []PublicShippingMethod, error)
	HasEnabledShippingZonesInTx(ctx context.Context, tx pgx.Tx) (bool, error)

	EvaluateInTx(ctx context.Context, tx pgx.Tx, req EvaluateRequest, lockDiscountsForOrder bool) (PriceBreakdown, error)
	RecordOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, customerEmail string, applied []AppliedDiscountSnapshot) error
	ReleaseOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, orderID string) error
}

// PostgresRepository implements Repository using transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a pricing PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("pricing: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// GetPricingSettings loads store tax inclusivity & missing-weight settings (returning defaults if not customized yet).
func (r *PostgresRepository) GetPricingSettings(ctx context.Context, sc middleware.StoreContext) (StorePricingSettings, error) {
	var out StorePricingSettings
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		s, err := loadSettingsInTx(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}
		out = s
		return nil
	})
	if err != nil {
		return StorePricingSettings{}, err
	}
	return out, nil
}

// UpdatePricingSettings upserts store tax_inclusive, missing_weight_policy, and default_weight_grams.
func (r *PostgresRepository) UpdatePricingSettings(ctx context.Context, sc middleware.StoreContext, in UpdatePricingSettingsInput) (StorePricingSettings, error) {
	var out StorePricingSettings
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := loadSettingsInTx(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}
		if in.TaxInclusive != nil {
			current.TaxInclusive = *in.TaxInclusive
		}
		if in.MissingWeightPolicy != nil {
			current.MissingWeightPolicy = *in.MissingWeightPolicy
		}
		if in.DefaultWeightGrams != nil {
			current.DefaultWeightGrams = *in.DefaultWeightGrams
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_pricing_settings (store_id, tenant_id, tax_inclusive, missing_weight_policy, default_weight_grams)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5)
			ON CONFLICT (store_id)
			DO UPDATE SET
				tax_inclusive = EXCLUDED.tax_inclusive,
				missing_weight_policy = EXCLUDED.missing_weight_policy,
				default_weight_grams = EXCLUDED.default_weight_grams,
				updated_at = NOW()
			RETURNING store_id::text, tax_inclusive, missing_weight_policy, default_weight_grams, updated_at`,
			sc.StoreID, sc.TenantID, current.TaxInclusive, current.MissingWeightPolicy, current.DefaultWeightGrams,
		).Scan(&out.StoreID, &out.TaxInclusive, &out.MissingWeightPolicy, &out.DefaultWeightGrams, &out.UpdatedAt); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return StorePricingSettings{}, err
	}
	return out, nil
}

// ListShippingZones returns store-scoped shipping zones.
func (r *PostgresRepository) ListShippingZones(ctx context.Context, sc middleware.StoreContext) ([]ShippingZone, error) {
	var out []ShippingZone
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		z, err := loadZonesInTx(ctx, tx, false)
		if err != nil {
			return err
		}
		out = z
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ShippingZone{}
	}
	return out, nil
}

// CreateShippingZone inserts a store shipping zone after verifying no enabled zone overlap.
func (r *PostgresRepository) CreateShippingZone(ctx context.Context, sc middleware.StoreContext, in CreateShippingZoneInput) (ShippingZone, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var out ShippingZone
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockStoreCurrency(ctx, tx, sc.StoreID); err != nil {
			return err
		}

		candidate := ShippingZone{
			Countries:      in.Countries,
			Regions:        in.Regions,
			PostalPatterns: in.PostalPatterns,
			Enabled:        enabled,
		}
		if err := ensureNoZoneOverlap(ctx, tx, "", candidate); err != nil {
			return err
		}

		z, err := scanZone(tx.QueryRow(ctx, `
			INSERT INTO public.shipping_zones (tenant_id, store_id, name, countries, regions, postal_patterns, priority, enabled)
			VALUES ($1::uuid, $2::uuid, $3, $4::text[], $5::text[], $6::text[], $7, $8)
			RETURNING id::text, tenant_id::text, store_id::text, name, countries, regions, postal_patterns, priority, enabled, created_at, updated_at`,
			sc.TenantID, sc.StoreID, in.Name, in.Countries, nonNilSlice(in.Regions), nonNilSlice(in.PostalPatterns), in.Priority, enabled,
		))
		if err != nil {
			return err
		}
		out = z
		return nil
	})
	if err != nil {
		return ShippingZone{}, err
	}
	return out, nil
}

// UpdateShippingZone updates a shipping zone while preserving non-overlapping invariants.
func (r *PostgresRepository) UpdateShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string, in UpdateShippingZoneInput) (ShippingZone, error) {
	var out ShippingZone
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockStoreCurrency(ctx, tx, sc.StoreID); err != nil {
			return err
		}
		cur, err := scanZone(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, name, countries, regions, postal_patterns, priority, enabled, created_at, updated_at
			FROM public.shipping_zones
			WHERE id = $1::uuid
			FOR UPDATE`, zoneID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if in.Name != nil {
			cur.Name = *in.Name
		}
		if in.Countries != nil {
			cur.Countries = in.Countries
		}
		if in.Regions != nil {
			cur.Regions = in.Regions
		}
		if in.PostalPatterns != nil {
			cur.PostalPatterns = in.PostalPatterns
		}
		if in.Priority != nil {
			cur.Priority = *in.Priority
		}
		if in.Enabled != nil {
			cur.Enabled = *in.Enabled
		}

		if err := ensureNoZoneOverlap(ctx, tx, cur.ID, cur); err != nil {
			return err
		}

		z, err := scanZone(tx.QueryRow(ctx, `
			UPDATE public.shipping_zones
			SET name = $2, countries = $3::text[], regions = $4::text[], postal_patterns = $5::text[],
			    priority = $6, enabled = $7, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, name, countries, regions, postal_patterns, priority, enabled, created_at, updated_at`,
			cur.ID, cur.Name, cur.Countries, nonNilSlice(cur.Regions), nonNilSlice(cur.PostalPatterns), cur.Priority, cur.Enabled,
		))
		if err != nil {
			return err
		}
		out = z
		return nil
	})
	if err != nil {
		return ShippingZone{}, err
	}
	return out, nil
}

// DeleteShippingZone deletes a store shipping zone and cascades its methods.
func (r *PostgresRepository) DeleteShippingZone(ctx context.Context, sc middleware.StoreContext, zoneID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.shipping_zones WHERE id = $1::uuid`, zoneID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListShippingMethods returns store-scoped shipping methods optionally filtered by zoneID.
func (r *PostgresRepository) ListShippingMethods(ctx context.Context, sc middleware.StoreContext, zoneID *string) ([]ShippingMethod, error) {
	var out []ShippingMethod
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, zone_id::text, name, description,
			       method_type, price::text, currency_code, conditions, sort_order, enabled, created_at, updated_at
			FROM public.shipping_methods
			WHERE ($1::uuid IS NULL OR zone_id = $1::uuid)
			ORDER BY sort_order ASC, created_at ASC, id ASC`,
			zoneID,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			m, err := scanMethod(rows)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ShippingMethod{}
	}
	return out, nil
}

// CreateShippingMethod adds a rate option to an existing store zone using store currency.
func (r *PostgresRepository) CreateShippingMethod(ctx context.Context, sc middleware.StoreContext, in CreateShippingMethodInput) (ShippingMethod, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	condBytes, err := json.Marshal(in.Conditions)
	if err != nil {
		return ShippingMethod{}, err
	}
	var out ShippingMethod
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		currency, err := lockStoreCurrency(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.shipping_zones WHERE id = $1::uuid)`, in.ZoneID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: shipping zone not found in store", ErrNotFound)
		}

		m, err := scanMethod(tx.QueryRow(ctx, `
			INSERT INTO public.shipping_methods (
				tenant_id, store_id, zone_id, name, description, method_type, price, currency_code, conditions, sort_order, enabled
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7::numeric(12,2), $8, $9::jsonb, $10, $11)
			RETURNING id::text, tenant_id::text, store_id::text, zone_id::text, name, description,
			          method_type, price::text, currency_code, conditions, sort_order, enabled, created_at, updated_at`,
			sc.TenantID, sc.StoreID, in.ZoneID, in.Name, in.Description, in.MethodType, in.Price, currency, condBytes, in.SortOrder, enabled,
		))
		if err != nil {
			return err
		}
		out = m
		return nil
	})
	if err != nil {
		return ShippingMethod{}, err
	}
	return out, nil
}

// UpdateShippingMethod updates permitted fields on a store shipping method.
func (r *PostgresRepository) UpdateShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string, in UpdateShippingMethodInput) (ShippingMethod, error) {
	var out ShippingMethod
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		cur, err := scanMethod(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, zone_id::text, name, description,
			       method_type, price::text, currency_code, conditions, sort_order, enabled, created_at, updated_at
			FROM public.shipping_methods
			WHERE id = $1::uuid
			FOR UPDATE`, methodID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if in.Name != nil {
			cur.Name = *in.Name
		}
		if in.Description != nil {
			cur.Description = *in.Description
		}
		if in.Price != nil {
			cur.Price = *in.Price
		}
		if in.Conditions != nil {
			cur.Conditions = *in.Conditions
		}
		if in.SortOrder != nil {
			cur.SortOrder = *in.SortOrder
		}
		if in.Enabled != nil {
			cur.Enabled = *in.Enabled
		}
		normPrice, normCond, err := validateShippingMethodConfig(cur.MethodType, cur.Price, cur.Conditions)
		if err != nil {
			return err
		}
		condBytes, err := json.Marshal(normCond)
		if err != nil {
			return err
		}

		m, err := scanMethod(tx.QueryRow(ctx, `
			UPDATE public.shipping_methods
			SET name = $2, description = $3, price = $4::numeric(12,2), conditions = $5::jsonb,
			    sort_order = $6, enabled = $7, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, zone_id::text, name, description,
			          method_type, price::text, currency_code, conditions, sort_order, enabled, created_at, updated_at`,
			cur.ID, cur.Name, cur.Description, normPrice, condBytes, cur.SortOrder, cur.Enabled,
		))
		if err != nil {
			return err
		}
		out = m
		return nil
	})
	if err != nil {
		return ShippingMethod{}, err
	}
	return out, nil
}

// DeleteShippingMethod deletes a store shipping method.
func (r *PostgresRepository) DeleteShippingMethod(ctx context.Context, sc middleware.StoreContext, methodID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.shipping_methods WHERE id = $1::uuid`, methodID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListTaxRules returns store-scoped tax rules with product/category applicability IDs.
func (r *PostgresRepository) ListTaxRules(ctx context.Context, sc middleware.StoreContext) ([]TaxRule, error) {
	var out []TaxRule
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rules, err := loadTaxRulesInTx(ctx, tx, false)
		if err != nil {
			return err
		}
		out = rules
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []TaxRule{}
	}
	return out, nil
}

// CreateTaxRule creates a store tax rule validating store ownership of target products/categories.
func (r *PostgresRepository) CreateTaxRule(ctx context.Context, sc middleware.StoreContext, in CreateTaxRuleInput) (TaxRule, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var out TaxRule
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := ensureStoreProductsExist(ctx, tx, in.ProductIDs); err != nil {
			return err
		}
		if err := ensureStoreCategoriesExist(ctx, tx, in.CategoryIDs); err != nil {
			return err
		}

		tr, err := scanTaxRule(tx.QueryRow(ctx, `
			INSERT INTO public.tax_rules (
				tenant_id, store_id, name, rate_percent, country_code, region_code,
				postal_pattern, applies_to, apply_to_shipping, priority, enabled
			)
			VALUES ($1::uuid, $2::uuid, $3, $4::numeric(7,4), $5, $6, $7, $8, $9, $10, $11)
			RETURNING id::text, tenant_id::text, store_id::text, name, rate_percent::text, country_code,
			          region_code, postal_pattern, applies_to, apply_to_shipping, priority, enabled, created_at, updated_at`,
			sc.TenantID, sc.StoreID, in.Name, in.RatePercent, in.CountryCode, in.RegionCode,
			in.PostalPattern, in.AppliesTo, in.ApplyToShipping, in.Priority, enabled,
		))
		if err != nil {
			return err
		}
		if err := setTaxRuleTargets(ctx, tx, sc.TenantID, sc.StoreID, tr.ID, in.AppliesTo, in.ProductIDs, in.CategoryIDs); err != nil {
			return err
		}
		tr.ProductIDs = in.ProductIDs
		tr.CategoryIDs = in.CategoryIDs
		out = tr
		return nil
	})
	if err != nil {
		return TaxRule{}, err
	}
	return out, nil
}

// UpdateTaxRule updates a store tax rule and its target products/categories.
func (r *PostgresRepository) UpdateTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string, in UpdateTaxRuleInput) (TaxRule, error) {
	var out TaxRule
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		cur, err := scanTaxRule(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, name, rate_percent::text, country_code,
			       region_code, postal_pattern, applies_to, apply_to_shipping, priority, enabled, created_at, updated_at
			FROM public.tax_rules
			WHERE id = $1::uuid
			FOR UPDATE`, ruleID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		cur.ProductIDs, cur.CategoryIDs, err = loadTaxTargets(ctx, tx, cur.ID)
		if err != nil {
			return err
		}

		if in.Name != nil {
			cur.Name = *in.Name
		}
		if in.RatePercent != nil {
			cur.RatePercent = *in.RatePercent
		}
		if in.CountryCode != nil {
			cur.CountryCode = *in.CountryCode
		}
		if in.RegionCode != nil {
			cur.RegionCode = *in.RegionCode
		}
		if in.PostalPattern != nil {
			cur.PostalPattern = *in.PostalPattern
		}
		if in.AppliesTo != nil {
			cur.AppliesTo = *in.AppliesTo
		}
		if in.ProductIDs != nil {
			if err := ensureStoreProductsExist(ctx, tx, in.ProductIDs); err != nil {
				return err
			}
			cur.ProductIDs = in.ProductIDs
		}
		if in.CategoryIDs != nil {
			if err := ensureStoreCategoriesExist(ctx, tx, in.CategoryIDs); err != nil {
				return err
			}
			cur.CategoryIDs = in.CategoryIDs
		}
		if in.ApplyToShipping != nil {
			cur.ApplyToShipping = *in.ApplyToShipping
		}
		if in.Priority != nil {
			cur.Priority = *in.Priority
		}
		if in.Enabled != nil {
			cur.Enabled = *in.Enabled
		}

		tr, err := scanTaxRule(tx.QueryRow(ctx, `
			UPDATE public.tax_rules
			SET name = $2, rate_percent = $3::numeric(7,4), country_code = $4, region_code = $5,
			    postal_pattern = $6, applies_to = $7, apply_to_shipping = $8, priority = $9, enabled = $10, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, name, rate_percent::text, country_code,
			          region_code, postal_pattern, applies_to, apply_to_shipping, priority, enabled, created_at, updated_at`,
			cur.ID, cur.Name, cur.RatePercent, cur.CountryCode, cur.RegionCode,
			cur.PostalPattern, cur.AppliesTo, cur.ApplyToShipping, cur.Priority, cur.Enabled,
		))
		if err != nil {
			return err
		}
		if err := setTaxRuleTargets(ctx, tx, sc.TenantID, sc.StoreID, cur.ID, cur.AppliesTo, cur.ProductIDs, cur.CategoryIDs); err != nil {
			return err
		}
		tr.ProductIDs, tr.CategoryIDs, err = loadTaxTargets(ctx, tx, cur.ID)
		if err != nil {
			return err
		}
		out = tr
		return nil
	})
	if err != nil {
		return TaxRule{}, err
	}
	return out, nil
}

// DeleteTaxRule deletes a store tax rule.
func (r *PostgresRepository) DeleteTaxRule(ctx context.Context, sc middleware.StoreContext, ruleID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.tax_rules WHERE id = $1::uuid`, ruleID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListDiscounts returns store-scoped discounts with product/category eligibility lists.
func (r *PostgresRepository) ListDiscounts(ctx context.Context, sc middleware.StoreContext) ([]Discount, error) {
	var out []Discount
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, code, is_automatic, description,
			       discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
			       usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at
			FROM public.discounts
			ORDER BY created_at DESC, id DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			d, err := scanDiscount(rows)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			if err := hydrateDiscountScopes(ctx, tx, &out[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Discount{}
	}
	return out, nil
}

// CreateDiscount persists a coupon code or automatic discount verifying product/category store ownership.
func (r *PostgresRepository) CreateDiscount(ctx context.Context, sc middleware.StoreContext, in CreateDiscountInput) (Discount, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var out Discount
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		currency, err := lockStoreCurrency(ctx, tx, sc.StoreID)
		if err != nil {
			return err
		}
		if err := ensureStoreProductsExist(ctx, tx, in.EligibleProductIDs); err != nil {
			return err
		}
		if err := ensureStoreProductsExist(ctx, tx, in.ExcludedProductIDs); err != nil {
			return err
		}
		if err := ensureStoreCategoriesExist(ctx, tx, in.EligibleCategoryIDs); err != nil {
			return err
		}

		var curPtr *string
		if in.DiscountType == DiscountFixedAmount {
			curPtr = &currency
		}

		d, err := scanDiscount(tx.QueryRow(ctx, `
			INSERT INTO public.discounts (
				tenant_id, store_id, code, is_automatic, description, discount_type, value, currency_code,
				min_order_amount, max_discount_amount, usage_limit, per_customer_limit, stackable, starts_at, expires_at, is_active
			)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::numeric(12,2), $8, $9::numeric(12,2), $10::numeric(12,2), $11, $12, $13, $14, $15, $16)
			RETURNING id::text, tenant_id::text, store_id::text, code, is_automatic, description,
			          discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
			          usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at`,
			sc.TenantID, sc.StoreID, in.Code, in.IsAutomatic, in.Description, in.DiscountType, in.Value, curPtr,
			in.MinOrderAmount, in.MaxDiscountAmount, in.UsageLimit, in.PerCustomerLimit, in.Stackable, in.StartsAt, in.ExpiresAt, active,
		))
		if err != nil {
			return mapPricingPGError(err)
		}
		if err := replaceDiscountScopes(ctx, tx, sc.TenantID, sc.StoreID, d.ID, true, in.EligibleProductIDs, true, in.EligibleCategoryIDs, true, in.ExcludedProductIDs); err != nil {
			return err
		}
		d.EligibleProductIDs = in.EligibleProductIDs
		d.EligibleCategoryIDs = in.EligibleCategoryIDs
		d.ExcludedProductIDs = in.ExcludedProductIDs
		out = d
		return nil
	})
	if err != nil {
		return Discount{}, err
	}
	return out, nil
}

// UpdateDiscount updates permitted discount settings without mutating discount type, code, or usage_count.
func (r *PostgresRepository) UpdateDiscount(ctx context.Context, sc middleware.StoreContext, discountID string, in UpdateDiscountInput) (Discount, error) {
	var out Discount
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		cur, err := scanDiscount(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, code, is_automatic, description,
			       discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
			       usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at
			FROM public.discounts
			WHERE id = $1::uuid
			FOR UPDATE`, discountID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if in.Description != nil {
			cur.Description = *in.Description
		}
		if in.Value != nil {
			cur.Value = *in.Value
		}
		if in.ClearMinOrder {
			cur.MinOrderAmount = nil
		} else if in.MinOrderAmount != nil {
			cur.MinOrderAmount = in.MinOrderAmount
		}
		if in.ClearMaxDiscount {
			cur.MaxDiscountAmount = nil
		} else if in.MaxDiscountAmount != nil {
			cur.MaxDiscountAmount = in.MaxDiscountAmount
		}
		if in.ClearUsageLimit {
			cur.UsageLimit = nil
		} else if in.UsageLimit != nil {
			cur.UsageLimit = in.UsageLimit
		}
		if in.ClearPerCustomer {
			cur.PerCustomerLimit = nil
		} else if in.PerCustomerLimit != nil {
			cur.PerCustomerLimit = in.PerCustomerLimit
		}
		if in.Stackable != nil {
			cur.Stackable = *in.Stackable
		}
		if in.ClearStartsAt {
			cur.StartsAt = nil
		} else if in.StartsAt != nil {
			cur.StartsAt = in.StartsAt
		}
		if in.ClearExpiresAt {
			cur.ExpiresAt = nil
		} else if in.ExpiresAt != nil {
			cur.ExpiresAt = in.ExpiresAt
		}
		if in.IsActive != nil {
			cur.IsActive = *in.IsActive
		}

		if in.ReplaceEligProducts {
			if err := ensureStoreProductsExist(ctx, tx, in.EligibleProductIDs); err != nil {
				return err
			}
		}
		if in.ReplaceEligCats {
			if err := ensureStoreCategoriesExist(ctx, tx, in.EligibleCategoryIDs); err != nil {
				return err
			}
		}
		if in.ReplaceExclProducts {
			if err := ensureStoreProductsExist(ctx, tx, in.ExcludedProductIDs); err != nil {
				return err
			}
		}

		d, err := scanDiscount(tx.QueryRow(ctx, `
			UPDATE public.discounts
			SET description = $2, value = $3::numeric(12,2), min_order_amount = $4::numeric(12,2),
			    max_discount_amount = $5::numeric(12,2), usage_limit = $6, per_customer_limit = $7,
			    stackable = $8, starts_at = $9, expires_at = $10, is_active = $11, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, store_id::text, code, is_automatic, description,
			          discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
			          usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at`,
			cur.ID, cur.Description, cur.Value, cur.MinOrderAmount, cur.MaxDiscountAmount,
			cur.UsageLimit, cur.PerCustomerLimit, cur.Stackable, cur.StartsAt, cur.ExpiresAt, cur.IsActive,
		))
		if err != nil {
			return mapPricingPGError(err)
		}
		if err := replaceDiscountScopes(ctx, tx, sc.TenantID, sc.StoreID, cur.ID,
			in.ReplaceEligProducts, in.EligibleProductIDs,
			in.ReplaceEligCats, in.EligibleCategoryIDs,
			in.ReplaceExclProducts, in.ExcludedProductIDs,
		); err != nil {
			return err
		}
		if err := hydrateDiscountScopes(ctx, tx, &d); err != nil {
			return err
		}
		out = d
		return nil
	})
	if err != nil {
		return Discount{}, err
	}
	return out, nil
}

// DeleteDiscount deletes a store discount.
func (r *PostgresRepository) DeleteDiscount(ctx context.Context, sc middleware.StoreContext, discountID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.discounts WHERE id = $1::uuid`, discountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListPublicShippingMethods resolves the applicable store shipping zone for dest and returns evaluated methods.
func (r *PostgresRepository) ListPublicShippingMethods(
	ctx context.Context,
	tc database.TenantContext,
	dest Destination,
	merchSubtotalMinor int64,
	weightLines []LineItemInput,
) (*ShippingZone, []PublicShippingMethod, error) {
	var zone *ShippingZone
	var methods []PublicShippingMethod

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		z, m, err := r.ListShippingMethodsInTx(ctx, tx, tc.StoreID, dest, merchSubtotalMinor, weightLines)
		if err != nil {
			return err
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

// ListShippingMethodsInTx resolves zone & evaluated methods inside an active RLS transaction.
func (r *PostgresRepository) ListShippingMethodsInTx(
	ctx context.Context,
	tx pgx.Tx,
	storeID string,
	dest Destination,
	merchSubtotalMinor int64,
	weightLines []LineItemInput,
) (*ShippingZone, []PublicShippingMethod, error) {
	settings, err := loadSettingsInTx(ctx, tx, storeID)
	if err != nil {
		return nil, nil, err
	}
	zones, err := loadZonesInTx(ctx, tx, true)
	if err != nil {
		return nil, nil, err
	}
	methodsByZone, err := loadMethodsByZoneInTx(ctx, tx, true)
	if err != nil {
		return nil, nil, err
	}
	totalWeight, err := computeTotalWeightGrams(linesInputWeight(weightLines), settings, false)
	if err != nil {
		return nil, nil, err
	}
	zone, methods := ResolveZoneAndEvaluateMethods(dest, zones, methodsByZone, merchSubtotalMinor, totalWeight)
	return zone, methods, nil
}

// HasEnabledShippingZonesInTx reports whether the active store has any enabled shipping zones.
func (r *PostgresRepository) HasEnabledShippingZonesInTx(ctx context.Context, tx pgx.Tx) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.shipping_zones WHERE enabled = TRUE)`).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// EvaluateInTx runs the centralized pricing engine inside an active RLS transaction.
// Orders pass lockDiscountsForOrder=true to serialize concurrent coupon usage checks FOR UPDATE.
func (r *PostgresRepository) EvaluateInTx(ctx context.Context, tx pgx.Tx, req EvaluateRequest, lockDiscountsForOrder bool) (PriceBreakdown, error) {
	settings, err := loadSettingsInTx(ctx, tx, req.StoreID)
	if err != nil {
		return PriceBreakdown{}, err
	}
	zones, err := loadZonesInTx(ctx, tx, true)
	if err != nil {
		return PriceBreakdown{}, err
	}
	methodsByZone, err := loadMethodsByZoneInTx(ctx, tx, true)
	if err != nil {
		return PriceBreakdown{}, err
	}
	taxRules, err := loadTaxRulesInTx(ctx, tx, true)
	if err != nil {
		return PriceBreakdown{}, err
	}
	// Canonical lock order (AUD-013):
	// When lockDiscountsForOrder=true, lock ALL candidate discounts (auto + code) in a single
	// sorted ORDER BY id ASC FOR UPDATE pass to eliminate deadlocks between concurrent checkouts.
	var codeDiscount *Discount
	var autoDiscounts []Discount
	var normCode string
	if req.DiscountCode != nil && strings.TrimSpace(*req.DiscountCode) != "" {
		nc, err := NormalizeDiscountCode(*req.DiscountCode)
		if err != nil {
			return PriceBreakdown{}, ErrDiscountInvalid
		}
		normCode = nc
	}

	if lockDiscountsForOrder {
		var codeParam *string
		if normCode != "" {
			codeParam = &normCode
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, code, is_automatic, description,
			       discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
			       usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at
			FROM public.discounts
			WHERE (is_automatic = TRUE AND is_active = TRUE)
			   OR ($1::text IS NOT NULL AND code = $1)
			ORDER BY id ASC
			FOR UPDATE`, codeParam)
		if err != nil {
			return PriceBreakdown{}, err
		}
		var lockedAll []Discount
		for rows.Next() {
			d, err := scanDiscount(rows)
			if err != nil {
				rows.Close()
				return PriceBreakdown{}, err
			}
			lockedAll = append(lockedAll, d)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return PriceBreakdown{}, err
		}
		rows.Close()

		for i := range lockedAll {
			if err := hydrateDiscountScopes(ctx, tx, &lockedAll[i]); err != nil {
				return PriceBreakdown{}, err
			}
			if normCode != "" && lockedAll[i].Code != nil && strings.EqualFold(*lockedAll[i].Code, normCode) {
				dCopy := lockedAll[i]
				codeDiscount = &dCopy
			} else if lockedAll[i].IsAutomatic && lockedAll[i].IsActive {
				autoDiscounts = append(autoDiscounts, lockedAll[i])
			}
		}
		if normCode != "" && codeDiscount == nil {
			return PriceBreakdown{}, fmt.Errorf("%w: unknown discount code", ErrDiscountInvalid)
		}
	} else {
		var err error
		autoDiscounts, err = loadAutomaticDiscountsInTx(ctx, tx, false)
		if err != nil {
			return PriceBreakdown{}, err
		}
		if normCode != "" {
			d, err := loadDiscountByCodeInTx(ctx, tx, normCode, false)
			if err != nil {
				return PriceBreakdown{}, err
			}
			codeDiscount = &d
		}
	}

	// AUD-015: Load per-customer consumed redemptions for ALL candidate discounts (code + automatic).
	var perCustUsed int
	perCustUsedByID := make(map[string]int)
	if req.CustomerEmail != "" {
		normEmail := strings.ToLower(strings.TrimSpace(req.CustomerEmail))
		var ids []string
		if codeDiscount != nil && codeDiscount.PerCustomerLimit != nil {
			ids = append(ids, codeDiscount.ID)
		}
		for _, ad := range autoDiscounts {
			if ad.PerCustomerLimit != nil {
				ids = append(ids, ad.ID)
			}
		}
		if len(ids) > 0 {
			rows, err := tx.Query(ctx, `
				SELECT discount_id::text, COUNT(*)::int
				FROM public.discount_redemptions
				WHERE discount_id = ANY($1::uuid[]) AND customer_email = $2 AND status = 'consumed'
				GROUP BY discount_id`,
				ids, normEmail,
			)
			if err != nil {
				return PriceBreakdown{}, err
			}
			for rows.Next() {
				var id string
				var cnt int
				if err := rows.Scan(&id, &cnt); err != nil {
					rows.Close()
					return PriceBreakdown{}, err
				}
				perCustUsedByID[id] = cnt
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return PriceBreakdown{}, err
			}
			rows.Close()
			if codeDiscount != nil {
				perCustUsed = perCustUsedByID[codeDiscount.ID]
			}
		}
	}

	return Calculate(req, calcSnapshotData{
		Settings:        settings,
		Zones:           zones,
		MethodsByZone:   methodsByZone,
		TaxRules:        taxRules,
		AutoDiscounts:   autoDiscounts,
		CodeDiscount:    codeDiscount,
		PerCustUsed:     perCustUsed,
		PerCustUsedByID: perCustUsedByID,
	})
}

// RecordOrderDiscountRedemptionsInTx increments discount usage counters and writes consumed redemption rows.
func (r *PostgresRepository) RecordOrderDiscountRedemptionsInTx(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, storeID, orderID, customerEmail string,
	applied []AppliedDiscountSnapshot,
) error {
	email := strings.ToLower(strings.TrimSpace(customerEmail))
	for _, ad := range applied {
		var usageLimit *int
		var usageCount int
		err := tx.QueryRow(ctx, `
			UPDATE public.discounts
			SET usage_count = usage_count + 1, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING usage_limit, usage_count`,
			ad.DiscountID,
		).Scan(&usageLimit, &usageCount)
		if err != nil {
			return mapPricingPGError(err)
		}
		if usageLimit != nil && usageCount > *usageLimit {
			return ErrDiscountUsageExceeded
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.discount_redemptions (
				tenant_id, store_id, discount_id, order_id, customer_email, discount_amount, status
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6::numeric(12,2), 'consumed')`,
			tenantID, storeID, ad.DiscountID, orderID, email, ad.Amount,
		); err != nil {
			return mapPricingPGError(err)
		}
	}
	return nil
}

// ReleaseOrderDiscountRedemptionsInTx releases consumed discount usage when an order is cancelled.
// Locks discounts in sorted ascending ID order (canonical lock order — AUD-013).
func (r *PostgresRepository) ReleaseOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, orderID string) error {
	rows, err := tx.Query(ctx, `
		SELECT id::text, discount_id::text
		FROM public.discount_redemptions
		WHERE order_id = $1::uuid AND status = 'consumed'
		ORDER BY discount_id ASC, id ASC
		FOR UPDATE`, orderID)
	if err != nil {
		return err
	}
	type red struct{ id, discountID string }
	var toRelease []red
	seen := make(map[string]struct{})
	var uniqueDiscIDs []string
	for rows.Next() {
		var item red
		if err := rows.Scan(&item.id, &item.discountID); err != nil {
			rows.Close()
			return err
		}
		toRelease = append(toRelease, item)
		if _, ok := seen[item.discountID]; !ok {
			seen[item.discountID] = struct{}{}
			uniqueDiscIDs = append(uniqueDiscIDs, item.discountID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if len(toRelease) == 0 {
		return nil
	}

	// Lock all affected discounts in ascending ID order before updating usage_count.
	if _, err := tx.Exec(ctx, `
		SELECT id
		FROM public.discounts
		WHERE id = ANY($1::uuid[])
		ORDER BY id ASC
		FOR UPDATE`, uniqueDiscIDs); err != nil {
		return err
	}

	for _, item := range toRelease {
		tag, err := tx.Exec(ctx, `
			UPDATE public.discount_redemptions
			SET status = 'released', released_at = NOW()
			WHERE id = $1::uuid AND status = 'consumed'`, item.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.discounts
			SET usage_count = GREATEST(usage_count - 1, 0), updated_at = NOW()
			WHERE id = $1::uuid`, item.discountID); err != nil {
			return err
		}
	}
	return nil
}

func loadSettingsInTx(ctx context.Context, tx pgx.Tx, storeID string) (StorePricingSettings, error) {
	var s StorePricingSettings
	err := tx.QueryRow(ctx, `
		SELECT store_id::text, tax_inclusive, missing_weight_policy, default_weight_grams, updated_at
		FROM public.store_pricing_settings
		WHERE store_id = $1::uuid`, storeID,
	).Scan(&s.StoreID, &s.TaxInclusive, &s.MissingWeightPolicy, &s.DefaultWeightGrams, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StorePricingSettings{
			StoreID:             storeID,
			TaxInclusive:        false,
			MissingWeightPolicy: WeightPolicyZero,
			DefaultWeightGrams:  0,
		}, nil
	}
	if err != nil {
		return StorePricingSettings{}, err
	}
	return s, nil
}

func loadZonesInTx(ctx context.Context, tx pgx.Tx, enabledOnly bool) ([]ShippingZone, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, name, countries, regions, postal_patterns, priority, enabled, created_at, updated_at
		FROM public.shipping_zones
		WHERE ($1 = FALSE OR enabled = TRUE)
		ORDER BY priority DESC, created_at ASC, id ASC`, enabledOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var zones []ShippingZone
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		zones = append(zones, z)
	}
	return zones, rows.Err()
}

func loadMethodsByZoneInTx(ctx context.Context, tx pgx.Tx, enabledOnly bool) (map[string][]ShippingMethod, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, zone_id::text, name, description,
		       method_type, price::text, currency_code, conditions, sort_order, enabled, created_at, updated_at
		FROM public.shipping_methods
		WHERE ($1 = FALSE OR enabled = TRUE)
		ORDER BY sort_order ASC, created_at ASC, id ASC`, enabledOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]ShippingMethod)
	for rows.Next() {
		m, err := scanMethod(rows)
		if err != nil {
			return nil, err
		}
		out[m.ZoneID] = append(out[m.ZoneID], m)
	}
	return out, rows.Err()
}

func loadTaxRulesInTx(ctx context.Context, tx pgx.Tx, enabledOnly bool) ([]TaxRule, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, tenant_id::text, store_id::text, name, rate_percent::text, country_code,
		       region_code, postal_pattern, applies_to, apply_to_shipping, priority, enabled, created_at, updated_at
		FROM public.tax_rules
		WHERE ($1 = FALSE OR enabled = TRUE)
		ORDER BY priority DESC, created_at ASC, id ASC`, enabledOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rules []TaxRule
	for rows.Next() {
		tr, err := scanTaxRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, tr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range rules {
		pids, cids, err := loadTaxTargets(ctx, tx, rules[i].ID)
		if err != nil {
			return nil, err
		}
		rules[i].ProductIDs = pids
		rules[i].CategoryIDs = cids
	}
	return rules, nil
}

func loadAutomaticDiscountsInTx(ctx context.Context, tx pgx.Tx, forUpdate bool) ([]Discount, error) {
	q := `
		SELECT id::text, tenant_id::text, store_id::text, code, is_automatic, description,
		       discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
		       usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at
		FROM public.discounts
		WHERE is_automatic = TRUE AND is_active = TRUE
		ORDER BY id ASC`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Discount
	for rows.Next() {
		d, err := scanDiscount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := hydrateDiscountScopes(ctx, tx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func loadDiscountByCodeInTx(ctx context.Context, tx pgx.Tx, code string, forUpdate bool) (Discount, error) {
	q := `
		SELECT id::text, tenant_id::text, store_id::text, code, is_automatic, description,
		       discount_type, value::text, currency_code, min_order_amount::text, max_discount_amount::text,
		       usage_limit, per_customer_limit, usage_count, stackable, starts_at, expires_at, is_active, created_at, updated_at
		FROM public.discounts
		WHERE code = $1`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	d, err := scanDiscount(tx.QueryRow(ctx, q, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Discount{}, fmt.Errorf("%w: unknown discount code", ErrDiscountInvalid)
		}
		return Discount{}, err
	}
	if err := hydrateDiscountScopes(ctx, tx, &d); err != nil {
		return Discount{}, err
	}
	return d, nil
}

func ensureNoZoneOverlap(ctx context.Context, tx pgx.Tx, excludeID string, candidate ShippingZone) error {
	if !candidate.Enabled {
		return nil
	}
	zones, err := loadZonesInTx(ctx, tx, true)
	if err != nil {
		return err
	}
	for _, z := range zones {
		if excludeID != "" && z.ID == excludeID {
			continue
		}
		if ZonesOverlap(candidate, z) {
			return fmt.Errorf("%w: shipping zone overlaps enabled zone %q", ErrConflict, z.Name)
		}
	}
	return nil
}

func lockStoreCurrency(ctx context.Context, tx pgx.Tx, storeID string) (string, error) {
	var cur string
	if err := tx.QueryRow(ctx, `SELECT currency_code FROM public.stores WHERE id = $1::uuid FOR UPDATE`, storeID).Scan(&cur); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return strings.TrimSpace(cur), nil
}

func ensureStoreProductsExist(ctx context.Context, tx pgx.Tx, productIDs []string) error {
	if len(productIDs) == 0 {
		return nil
	}
	var cnt int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM public.products WHERE id = ANY($1::uuid[])`, productIDs).Scan(&cnt); err != nil {
		return err
	}
	if cnt != len(productIDs) {
		return fmt.Errorf("%w: one or more products do not exist in store", ErrNotFound)
	}
	return nil
}

func ensureStoreCategoriesExist(ctx context.Context, tx pgx.Tx, categoryIDs []string) error {
	if len(categoryIDs) == 0 {
		return nil
	}
	var cnt int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM public.categories WHERE id = ANY($1::uuid[])`, categoryIDs).Scan(&cnt); err != nil {
		return err
	}
	if cnt != len(categoryIDs) {
		return fmt.Errorf("%w: one or more categories do not exist in store", ErrNotFound)
	}
	return nil
}

func setTaxRuleTargets(ctx context.Context, tx pgx.Tx, tenantID, storeID, ruleID, appliesTo string, productIDs, categoryIDs []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM public.tax_rule_products WHERE tax_rule_id = $1::uuid`, ruleID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.tax_rule_categories WHERE tax_rule_id = $1::uuid`, ruleID); err != nil {
		return err
	}
	if appliesTo == TaxAppliesProducts {
		for _, pid := range productIDs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.tax_rule_products (tenant_id, store_id, tax_rule_id, product_id)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, tenantID, storeID, ruleID, pid); err != nil {
				return err
			}
		}
	}
	if appliesTo == TaxAppliesCategories {
		for _, cid := range categoryIDs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.tax_rule_categories (tenant_id, store_id, tax_rule_id, category_id)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, tenantID, storeID, ruleID, cid); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadTaxTargets(ctx context.Context, tx pgx.Tx, ruleID string) ([]string, []string, error) {
	pids, err := queryUUIDColumn(ctx, tx, `SELECT product_id::text FROM public.tax_rule_products WHERE tax_rule_id = $1::uuid ORDER BY product_id ASC`, ruleID)
	if err != nil {
		return nil, nil, err
	}
	cids, err := queryUUIDColumn(ctx, tx, `SELECT category_id::text FROM public.tax_rule_categories WHERE tax_rule_id = $1::uuid ORDER BY category_id ASC`, ruleID)
	if err != nil {
		return nil, nil, err
	}
	return pids, cids, nil
}

func replaceDiscountScopes(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, storeID, discountID string,
	repEligProd bool, eligProds []string,
	repEligCat bool, eligCats []string,
	repExclProd bool, exclProds []string,
) error {
	if repEligProd {
		if _, err := tx.Exec(ctx, `DELETE FROM public.discount_eligible_products WHERE discount_id = $1::uuid`, discountID); err != nil {
			return err
		}
		for _, pid := range eligProds {
			if _, err := tx.Exec(ctx, `INSERT INTO public.discount_eligible_products (tenant_id, store_id, discount_id, product_id) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, tenantID, storeID, discountID, pid); err != nil {
				return err
			}
		}
	}
	if repEligCat {
		if _, err := tx.Exec(ctx, `DELETE FROM public.discount_eligible_categories WHERE discount_id = $1::uuid`, discountID); err != nil {
			return err
		}
		for _, cid := range eligCats {
			if _, err := tx.Exec(ctx, `INSERT INTO public.discount_eligible_categories (tenant_id, store_id, discount_id, category_id) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, tenantID, storeID, discountID, cid); err != nil {
				return err
			}
		}
	}
	if repExclProd {
		if _, err := tx.Exec(ctx, `DELETE FROM public.discount_excluded_products WHERE discount_id = $1::uuid`, discountID); err != nil {
			return err
		}
		for _, pid := range exclProds {
			if _, err := tx.Exec(ctx, `INSERT INTO public.discount_excluded_products (tenant_id, store_id, discount_id, product_id) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, tenantID, storeID, discountID, pid); err != nil {
				return err
			}
		}
	}
	return nil
}

func hydrateDiscountScopes(ctx context.Context, tx pgx.Tx, d *Discount) error {
	ep, err := queryUUIDColumn(ctx, tx, `SELECT product_id::text FROM public.discount_eligible_products WHERE discount_id = $1::uuid ORDER BY product_id ASC`, d.ID)
	if err != nil {
		return err
	}
	ec, err := queryUUIDColumn(ctx, tx, `SELECT category_id::text FROM public.discount_eligible_categories WHERE discount_id = $1::uuid ORDER BY category_id ASC`, d.ID)
	if err != nil {
		return err
	}
	xp, err := queryUUIDColumn(ctx, tx, `SELECT product_id::text FROM public.discount_excluded_products WHERE discount_id = $1::uuid ORDER BY product_id ASC`, d.ID)
	if err != nil {
		return err
	}
	d.EligibleProductIDs = ep
	d.EligibleCategoryIDs = ec
	d.ExcludedProductIDs = xp
	return nil
}

func queryUUIDColumn(ctx context.Context, tx pgx.Tx, query, id string) ([]string, error) {
	rows, err := tx.Query(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func scanZone(row pgx.Row) (ShippingZone, error) {
	var z ShippingZone
	if err := row.Scan(
		&z.ID, &z.TenantID, &z.StoreID, &z.Name, &z.Countries, &z.Regions, &z.PostalPatterns,
		&z.Priority, &z.Enabled, &z.CreatedAt, &z.UpdatedAt,
	); err != nil {
		return ShippingZone{}, err
	}
	if z.Regions == nil {
		z.Regions = []string{}
	}
	if z.PostalPatterns == nil {
		z.PostalPatterns = []string{}
	}
	return z, nil
}

func scanMethod(row pgx.Row) (ShippingMethod, error) {
	var m ShippingMethod
	var rawCond []byte
	if err := row.Scan(
		&m.ID, &m.TenantID, &m.StoreID, &m.ZoneID, &m.Name, &m.Description,
		&m.MethodType, &m.Price, &m.CurrencyCode, &rawCond, &m.SortOrder, &m.Enabled, &m.CreatedAt, &m.UpdatedAt,
	); err != nil {
		return ShippingMethod{}, err
	}
	m.CurrencyCode = strings.TrimSpace(m.CurrencyCode)
	if len(rawCond) > 0 {
		if err := json.Unmarshal(rawCond, &m.Conditions); err != nil {
			return ShippingMethod{}, err
		}
	}
	return m, nil
}

func scanTaxRule(row pgx.Row) (TaxRule, error) {
	var tr TaxRule
	if err := row.Scan(
		&tr.ID, &tr.TenantID, &tr.StoreID, &tr.Name, &tr.RatePercent, &tr.CountryCode,
		&tr.RegionCode, &tr.PostalPattern, &tr.AppliesTo, &tr.ApplyToShipping, &tr.Priority, &tr.Enabled, &tr.CreatedAt, &tr.UpdatedAt,
	); err != nil {
		return TaxRule{}, err
	}
	tr.CountryCode = strings.TrimSpace(tr.CountryCode)
	return tr, nil
}

func scanDiscount(row pgx.Row) (Discount, error) {
	var d Discount
	if err := row.Scan(
		&d.ID, &d.TenantID, &d.StoreID, &d.Code, &d.IsAutomatic, &d.Description,
		&d.DiscountType, &d.Value, &d.CurrencyCode, &d.MinOrderAmount, &d.MaxDiscountAmount,
		&d.UsageLimit, &d.PerCustomerLimit, &d.UsageCount, &d.Stackable, &d.StartsAt, &d.ExpiresAt, &d.IsActive, &d.CreatedAt, &d.UpdatedAt,
	); err != nil {
		return Discount{}, err
	}
	if d.CurrencyCode != nil {
		c := strings.TrimSpace(*d.CurrencyCode)
		d.CurrencyCode = &c
	}
	return d, nil
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func mapPricingPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505":
		if pgErr.ConstraintName == "discounts_store_code_unique" {
			return fmt.Errorf("%w: discount code already exists in store", ErrConflict)
		}
		if pgErr.ConstraintName == "discount_redemptions_discount_order_unique" {
			return fmt.Errorf("%w: discount already redeemed for this order", ErrConflict)
		}
		return fmt.Errorf("%w: duplicate pricing resource", ErrConflict)
	case "23514":
		if pgErr.ConstraintName == "discounts_usage_count_bounds" {
			return ErrDiscountUsageExceeded
		}
	}
	return err
}

// Re-use catalog decimal helper directly in service validation.
var _ = catalog.ParseDecimalPrice
