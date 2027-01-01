package onboarding

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const pgUniqueViolation = "23505"

// ProvisionParams holds validated, server-generated parameters for atomic merchant provisioning.
type ProvisionParams struct {
	TenantID        string
	StoreID         string
	FullName        string
	Email           string
	PasswordHash    string
	Phone           string
	StoreName       string
	Slug            string
	PlatformDomain  string
	BusinessType    string
	PlanID          string
	BillingInterval string
	CurrencyCode    string
	TimeZone        string
	TokenHash       string
	Now             time.Time
	ExpiresAt       time.Time
}

// Repository defines plan catalog reads and atomic merchant/store provisioning.
type Repository interface {
	ListActivePlans(ctx context.Context) ([]Plan, error)
	GetActivePlan(ctx context.Context, planID string) (Plan, error)
	ProvisionMerchant(ctx context.Context, p ProvisionParams) (RegisterMerchantResult, error)
	ProvisionAdditionalStore(ctx context.Context, userID string, p ProvisionParams) (CreateAdditionalStoreResult, error)
}

// PostgresRepository implements Repository with FORCE RLS tenant scoping.
type PostgresRepository struct {
	db *database.DB
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository constructs an onboarding PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil || db.Pool() == nil {
		return nil, errors.New("onboarding: database pool must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// ListActivePlans returns active SaaS plans sorted by display order.
func (r *PostgresRepository) ListActivePlans(ctx context.Context) ([]Plan, error) {
	rows, err := r.db.Pool().Query(ctx, `
		SELECT id, name, description, currency_code, monthly_price_millimes, annual_price_millimes, sort_order
		FROM public.plans
		WHERE active = true
		ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list active plans: %w", err)
	}
	defer rows.Close()

	plans := make([]Plan, 0)
	for rows.Next() {
		var p Plan
		var cur string
		if err := rows.Scan(
			&p.ID,
			&p.Name,
			&p.Description,
			&cur,
			&p.MonthlyPriceMillimes,
			&p.AnnualPriceMillimes,
			&p.SortOrder,
		); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		p.CurrencyCode = strings.TrimSpace(cur)
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate plans: %w", err)
	}
	return plans, nil
}

// GetActivePlan verifies planID exists and is active.
func (r *PostgresRepository) GetActivePlan(ctx context.Context, planID string) (Plan, error) {
	var p Plan
	var cur string
	err := r.db.Pool().QueryRow(ctx, `
		SELECT id, name, description, currency_code, monthly_price_millimes, annual_price_millimes, sort_order
		FROM public.plans
		WHERE id = $1 AND active = true
	`, planID).Scan(
		&p.ID,
		&p.Name,
		&p.Description,
		&cur,
		&p.MonthlyPriceMillimes,
		&p.AnnualPriceMillimes,
		&p.SortOrder,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Plan{}, ErrInvalidPlan
		}
		return Plan{}, fmt.Errorf("get active plan: %w", err)
	}
	p.CurrencyCode = strings.TrimSpace(cur)
	return p, nil
}

// ProvisionMerchant atomically creates user, Argon2id credential, tenant, initial store,
// owner membership, store settings, pending_activation subscription, and opaque session
// inside ONE transaction respecting PostgreSQL FORCE RLS.
func (r *PostgresRepository) ProvisionMerchant(ctx context.Context, p ProvisionParams) (RegisterMerchantResult, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("begin provision tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	// Re-verify active plan inside transaction to avoid race with plan deactivation.
	var activePlanID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM public.plans WHERE id = $1 AND active = true
	`, p.PlanID).Scan(&activePlanID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RegisterMerchantResult{}, ErrInvalidPlan
		}
		return RegisterMerchantResult{}, fmt.Errorf("verify plan in tx: %w", err)
	}

	var user UserSummary
	err = tx.QueryRow(ctx, `
		INSERT INTO public.users (email, name)
		VALUES ($1, $2)
		RETURNING id::text, email, name, created_at
	`, p.Email, p.FullName).Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt)
	if err != nil {
		if isUniqueViolation(err, "users_email_unique") {
			return RegisterMerchantResult{}, ErrEmailExists
		}
		return RegisterMerchantResult{}, fmt.Errorf("insert user: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.user_credentials (user_id, password_hash)
		VALUES ($1::uuid, $2)
	`, user.ID, p.PasswordHash); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("insert credential: %w", err)
	}

	// Set transaction-local RLS context before touching any tenant-isolated table.
	if _, err := tx.Exec(ctx, `
		SELECT set_config('app.current_tenant_id', $1, true),
		       set_config('app.current_user_id', $2, true),
		       set_config('app.current_store_id', '', true)
	`, p.TenantID, user.ID); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("set rls context: %w", err)
	}

	var tenant TenantSummary
	err = tx.QueryRow(ctx, `
		INSERT INTO public.tenants (id, name, slug, status)
		VALUES ($1::uuid, $2, $3, 'active')
		RETURNING id::text, name, slug, status
	`, p.TenantID, p.StoreName, p.Slug).Scan(&tenant.ID, &tenant.Name, &tenant.Slug, &tenant.Status)
	if err != nil {
		if isUniqueViolation(err, "tenants_slug_unique") {
			return RegisterMerchantResult{}, ErrConflict
		}
		return RegisterMerchantResult{}, fmt.Errorf("insert tenant: %w", err)
	}

	var store StoreSummary
	var rawCur string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
		VALUES ($1::uuid, $2::uuid, $3, $4, 'active', $5, $6)
		RETURNING id::text, name, slug, status, currency_code, time_zone
	`, p.StoreID, p.TenantID, p.StoreName, p.Slug, p.CurrencyCode, p.TimeZone).Scan(
		&store.ID, &store.Name, &store.Slug, &store.Status, &rawCur, &store.TimeZone,
	)
	if err != nil {
		if isUniqueViolation(err, "stores_tenant_slug_unique") {
			return RegisterMerchantResult{}, ErrConflict
		}
		return RegisterMerchantResult{}, fmt.Errorf("insert store: %w", err)
	}
	store.CurrencyCode = strings.TrimSpace(rawCur)

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner')
	`, p.TenantID, store.ID, user.ID); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("insert owner membership: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_settings (store_id, tenant_id, settings)
		VALUES ($1::uuid, $2::uuid, jsonb_build_object('business_type', $3::text, 'contact_phone', $4::text))
	`, store.ID, p.TenantID, p.BusinessType, p.Phone); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("insert store settings: %w", err)
	}

	if p.PlatformDomain != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_domains (
				tenant_id, store_id, domain, verification_status, is_primary, verified_at
			)
			VALUES ($1::uuid, $2::uuid, $3, 'verified', true, NOW())
		`, p.TenantID, store.ID, p.PlatformDomain); err != nil {
			if isUniqueViolation(err, "store_domains_verified_domain_unique") || isUniqueViolation(err, "store_domains_store_domain_unique") {
				return RegisterMerchantResult{}, ErrConflict
			}
			return RegisterMerchantResult{}, fmt.Errorf("insert platform subdomain: %w", err)
		}
	}

	if err := seedRecommendedTheme(ctx, tx, p.TenantID, store.ID, user.ID, p.BusinessType, p.StoreName); err != nil {
		return RegisterMerchantResult{}, err
	}

	var sub SubscriptionSummary
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.tenant_subscriptions (
			tenant_id, selected_plan_id, selected_billing_interval, status, business_type, contact_phone
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		RETURNING selected_plan_id, selected_billing_interval, status, business_type
	`, p.TenantID, activePlanID, p.BillingInterval, StatusPendingActivation, p.BusinessType, p.Phone).Scan(
		&sub.PlanID, &sub.BillingInterval, &sub.Status, &sub.BusinessType,
	); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("insert tenant subscription: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.sessions (user_id, token_hash, expires_at, created_at, last_activity_at)
		VALUES ($1::uuid, $2, $3, $4, $4)
	`, user.ID, p.TokenHash, p.ExpiresAt, p.Now); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("insert session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return RegisterMerchantResult{}, fmt.Errorf("commit provision tx: %w", err)
	}
	committed = true

	return RegisterMerchantResult{
		User:         user,
		Tenant:       tenant,
		Store:        store,
		Subscription: sub,
		RedirectPath: "/stores/" + store.ID,
	}, nil
}

// ProvisionAdditionalStore atomically creates a new tenant, store, owner membership
// for the existing authenticated userID, store settings, and pending_activation subscription.
// Creates NO new user or duplicate email and NEVER bypasses FORCE RLS.
func (r *PostgresRepository) ProvisionAdditionalStore(ctx context.Context, userID string, p ProvisionParams) (CreateAdditionalStoreResult, error) {
	tx, err := r.db.Pool().Begin(ctx)
	if err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("begin additional store tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	var activePlanID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM public.plans WHERE id = $1 AND active = true
	`, p.PlanID).Scan(&activePlanID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CreateAdditionalStoreResult{}, ErrInvalidPlan
		}
		return CreateAdditionalStoreResult{}, fmt.Errorf("verify plan in tx: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		SELECT set_config('app.current_tenant_id', $1, true),
		       set_config('app.current_user_id', $2, true),
		       set_config('app.current_store_id', '', true)
	`, p.TenantID, userID); err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("set rls context: %w", err)
	}

	var tenant TenantSummary
	err = tx.QueryRow(ctx, `
		INSERT INTO public.tenants (id, name, slug, status)
		VALUES ($1::uuid, $2, $3, 'active')
		RETURNING id::text, name, slug, status
	`, p.TenantID, p.StoreName, p.Slug).Scan(&tenant.ID, &tenant.Name, &tenant.Slug, &tenant.Status)
	if err != nil {
		if isUniqueViolation(err, "tenants_slug_unique") {
			return CreateAdditionalStoreResult{}, ErrConflict
		}
		return CreateAdditionalStoreResult{}, fmt.Errorf("insert tenant: %w", err)
	}

	var store StoreSummary
	var rawCur string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
		VALUES ($1::uuid, $2::uuid, $3, $4, 'active', $5, $6)
		RETURNING id::text, name, slug, status, currency_code, time_zone
	`, p.StoreID, p.TenantID, p.StoreName, p.Slug, p.CurrencyCode, p.TimeZone).Scan(
		&store.ID, &store.Name, &store.Slug, &store.Status, &rawCur, &store.TimeZone,
	)
	if err != nil {
		if isUniqueViolation(err, "stores_tenant_slug_unique") {
			return CreateAdditionalStoreResult{}, ErrConflict
		}
		return CreateAdditionalStoreResult{}, fmt.Errorf("insert store: %w", err)
	}
	store.CurrencyCode = strings.TrimSpace(rawCur)

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner')
	`, p.TenantID, store.ID, userID); err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("insert owner membership: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_settings (store_id, tenant_id, settings)
		VALUES ($1::uuid, $2::uuid, jsonb_build_object('business_type', $3::text, 'contact_phone', $4::text))
	`, store.ID, p.TenantID, p.BusinessType, p.Phone); err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("insert store settings: %w", err)
	}

	if p.PlatformDomain != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_domains (
				tenant_id, store_id, domain, verification_status, is_primary, verified_at
			)
			VALUES ($1::uuid, $2::uuid, $3, 'verified', true, NOW())
		`, p.TenantID, store.ID, p.PlatformDomain); err != nil {
			if isUniqueViolation(err, "store_domains_verified_domain_unique") || isUniqueViolation(err, "store_domains_store_domain_unique") {
				return CreateAdditionalStoreResult{}, ErrConflict
			}
			return CreateAdditionalStoreResult{}, fmt.Errorf("insert platform subdomain: %w", err)
		}
	}

	if err := seedRecommendedTheme(ctx, tx, p.TenantID, store.ID, userID, p.BusinessType, p.StoreName); err != nil {
		return CreateAdditionalStoreResult{}, err
	}

	var sub SubscriptionSummary
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.tenant_subscriptions (
			tenant_id, selected_plan_id, selected_billing_interval, status, business_type, contact_phone
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		RETURNING selected_plan_id, selected_billing_interval, status, business_type
	`, p.TenantID, activePlanID, p.BillingInterval, StatusPendingActivation, p.BusinessType, p.Phone).Scan(
		&sub.PlanID, &sub.BillingInterval, &sub.Status, &sub.BusinessType,
	); err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("insert tenant subscription: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return CreateAdditionalStoreResult{}, fmt.Errorf("commit additional store tx: %w", err)
	}
	committed = true

	return CreateAdditionalStoreResult{
		Tenant:       tenant,
		Store:        store,
		Subscription: sub,
		RedirectPath: "/stores/" + store.ID,
	}, nil
}

func seedRecommendedTheme(ctx context.Context, tx pgx.Tx, tenantID, storeID, userID, businessType, storeName string) error {
	rec := themes.RecommendForBusinessType(businessType, storeName)
	rawCfg, err := themes.MarshalRecommendedJSON(rec)
	if err != nil {
		return fmt.Errorf("marshal recommended theme config: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_theme_selections (
			store_id, tenant_id, active_theme_key, revision, updated_by
		)
		VALUES ($1::uuid, $2::uuid, $3, 1, $4::uuid)
		ON CONFLICT (store_id) DO NOTHING
	`, storeID, tenantID, string(rec.ThemeKey), userID); err != nil {
		return fmt.Errorf("insert recommended theme selection: %w", err)
	}

	// Keep published_config strictly NULL so new stores stay honestly unpublished
	// until the merchant explicitly reviews and clicks Publish.
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.store_theme_configs (
			tenant_id, store_id, theme_key, theme_version, draft_config, published_config, revision, updated_by
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, NULL, 1, $6::uuid)
		ON CONFLICT (store_id, theme_key) DO NOTHING
	`, tenantID, storeID, string(rec.ThemeKey), rec.ThemeVersion, string(rawCfg), userID); err != nil {
		return fmt.Errorf("insert recommended theme config: %w", err)
	}
	return nil
}

func isUniqueViolation(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgUniqueViolation {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}
