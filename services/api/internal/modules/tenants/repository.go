package tenants

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository defines atomic tenant onboarding persistence.
type Repository interface {
	OnboardTenant(ctx context.Context, userID, tenantID, storeID string, input OnboardInput) (OnboardResult, error)
}

// PostgresRepository implements Repository against PostgreSQL using transaction-local RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a tenants PostgresRepository.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("tenants: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// OnboardTenant atomically creates a tenant, its initial active store, initial owner membership
// for the authenticated userID, and initial store_settings inside a single RLS-scoped transaction.
// If any step fails, the entire onboarding transaction rolls back cleanly.
func (r *PostgresRepository) OnboardTenant(ctx context.Context, userID, tenantID, storeID string, input OnboardInput) (OnboardResult, error) {
	var res OnboardResult

	err := r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		UserID:   userID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		var t Tenant
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.tenants (id, name, slug, status)
			VALUES ($1::uuid, $2, $3, 'active')
			RETURNING id::text, name, slug, status, created_at, updated_at`,
			tenantID, input.TenantName, input.TenantSlug,
		).Scan(&t.ID, &t.Name, &t.Slug, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			if isUniqueViolation(err, "tenants_slug_unique") {
				return fmt.Errorf("%w: tenant slug already exists", ErrConflict)
			}
			return err
		}

		var st stores.Store
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
			VALUES ($1::uuid, $2::uuid, $3, $4, 'active', $5, $6)
			RETURNING id::text, tenant_id::text, name, slug, status, currency_code, time_zone, created_at, updated_at`,
			storeID, tenantID, input.StoreName, input.StoreSlug, input.CurrencyCode, input.TimeZone,
		).Scan(&st.ID, &st.TenantID, &st.Name, &st.Slug, &st.Status, &st.CurrencyCode, &st.TimeZone, &st.CreatedAt, &st.UpdatedAt); err != nil {
			if isUniqueViolation(err, "stores_tenant_slug_unique") {
				return fmt.Errorf("%w: store slug already exists in tenant", ErrConflict)
			}
			return err
		}
		st.CurrencyCode = strings.TrimSpace(st.CurrencyCode)

		var m MembershipSummary
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner')
			RETURNING id::text, tenant_id::text, store_id::text, user_id::text, role, created_at`,
			tenantID, st.ID, userID,
		).Scan(&m.ID, &m.TenantID, &m.StoreID, &m.UserID, &m.Role, &m.CreatedAt); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_settings (store_id, tenant_id, settings)
			VALUES ($1::uuid, $2::uuid, '{}'::jsonb)`,
			st.ID, tenantID,
		); err != nil {
			return err
		}

		res = OnboardResult{
			Tenant:     t,
			Store:      st,
			Membership: m,
		}
		return nil
	})
	if err != nil {
		return OnboardResult{}, err
	}
	return res, nil
}

func isUniqueViolation(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}
