package stores

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DomainChallengeRecord holds internal domain verification state returned to the service layer.
type DomainChallengeRecord struct {
	Domain                Domain
	VerificationTokenHash string
}

// Repository defines persistence operations for store management, memberships, domains,
// and public domain resolution.
type Repository interface {
	ListStoresByTenant(ctx context.Context, tenantID, userID string) ([]Store, error)
	CreateStoreInTenant(ctx context.Context, tenantID, userID, storeID string, input CreateStoreInput) (Store, error)
	GetStore(ctx context.Context, sc middleware.StoreContext, storeID string) (Store, error)
	UpdateStore(ctx context.Context, sc middleware.StoreContext, storeID string, input UpdateStoreInput) (Store, error)

	ListMembers(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Member, error)
	AddMemberByEmail(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, email, role string) (Member, error)
	UpdateMemberRole(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, targetUserID, newRole string) (Member, error)
	RemoveMember(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, targetUserID string) error

	ListDomains(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Domain, error)
	CreateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domain, tokenHash string, expiresAt time.Time) (Domain, error)
	GetDomainChallenge(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (DomainChallengeRecord, error)
	MarkDomainFailed(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) error
	MarkDomainVerified(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (Domain, error)
	UpdateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string, setPrimary *bool, newTokenHash *string, newExpiresAt *time.Time) (Domain, error)
	DeleteDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (string, error)

	ResolvePublicStoreByDomain(ctx context.Context, normalizedDomain string) (PublicStoreResolution, error)
}

// PostgresRepository implements Repository backed by PostgreSQL with transaction-local RLS.
type PostgresRepository struct {
	db *database.DB
}

// NewPostgresRepository constructs a PostgresRepository with a required database pool.
func NewPostgresRepository(db *database.DB) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("stores: database must not be nil")
	}
	return &PostgresRepository{db: db}, nil
}

// ListStoresByTenant returns stores within tenantID where userID holds a store membership.
func (r *PostgresRepository) ListStoresByTenant(ctx context.Context, tenantID, userID string) ([]Store, error) {
	var isTenantMember bool
	err := r.db.WithAuthUserTx(ctx, userID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM public.store_memberships
				WHERE tenant_id = $1::uuid AND user_id = $2::uuid
			)`, tenantID, userID).Scan(&isTenantMember)
	})
	if err != nil {
		return nil, fmt.Errorf("stores: check tenant membership: %w", err)
	}
	if !isTenantMember {
		return nil, ErrForbidden
	}

	var stores []Store
	err = r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		UserID:   userID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT s.id::text, s.tenant_id::text, s.name, s.slug, s.status, s.currency_code, s.time_zone, s.created_at, s.updated_at
			FROM public.stores s
			INNER JOIN public.store_memberships sm
				ON sm.tenant_id = s.tenant_id AND sm.store_id = s.id
			WHERE s.tenant_id = $1::uuid AND sm.user_id = $2::uuid
			ORDER BY s.created_at ASC, s.id ASC`,
			tenantID, userID,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			st, err := scanStore(rows)
			if err != nil {
				return err
			}
			stores = append(stores, st)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("stores: list tenant stores: %w", err)
	}
	if stores == nil {
		stores = []Store{}
	}
	return stores, nil
}

// CreateStoreInTenant creates a new store and assigns the creator as its owner when the caller
// already holds owner or admin privileges in at least one store of tenantID.
func (r *PostgresRepository) CreateStoreInTenant(ctx context.Context, tenantID, userID, storeID string, input CreateStoreInput) (Store, error) {
	var canCreate bool
	err := r.db.WithAuthUserTx(ctx, userID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM public.store_memberships
				WHERE tenant_id = $1::uuid
				  AND user_id = $2::uuid
				  AND role IN ('owner', 'admin')
			)`, tenantID, userID).Scan(&canCreate)
	})
	if err != nil {
		return Store{}, fmt.Errorf("stores: check store creation permission: %w", err)
	}
	if !canCreate {
		return Store{}, ErrForbidden
	}

	var created Store
	err = r.db.WithTenantTx(ctx, database.TenantContext{
		TenantID: tenantID,
		UserID:   userID,
	}, func(ctx context.Context, tx pgx.Tx) error {
		var tenantStatus string
		if err := tx.QueryRow(ctx, `
			SELECT status
			FROM public.tenants
			WHERE id = $1::uuid
			FOR SHARE`, tenantID).Scan(&tenantStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrForbidden
			}
			return err
		}
		if tenantStatus != "active" {
			return fmt.Errorf("%w: tenant is not active", ErrForbidden)
		}

		st, err := scanStore(tx.QueryRow(ctx, `
			INSERT INTO public.stores (id, tenant_id, name, slug, status, currency_code, time_zone)
			VALUES ($1::uuid, $2::uuid, $3, $4, 'active', $5, $6)
			RETURNING id::text, tenant_id::text, name, slug, status, currency_code, time_zone, created_at, updated_at`,
			storeID, tenantID, input.Name, input.Slug, input.CurrencyCode, input.TimeZone,
		))
		if err != nil {
			if isUniqueViolation(err, "stores_tenant_slug_unique") {
				return fmt.Errorf("%w: store slug already exists in tenant", ErrConflict)
			}
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'owner')`,
			tenantID, st.ID, userID,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.store_settings (store_id, tenant_id, settings)
			VALUES ($1::uuid, $2::uuid, '{}'::jsonb)`,
			st.ID, tenantID,
		); err != nil {
			return err
		}

		created = st
		return nil
	})
	if err != nil {
		return Store{}, err
	}
	return created, nil
}

// GetStore returns the authorized store record scoped by RLS.
func (r *PostgresRepository) GetStore(ctx context.Context, sc middleware.StoreContext, storeID string) (Store, error) {
	var st Store
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, name, slug, status, currency_code, time_zone, created_at, updated_at
			FROM public.stores
			WHERE id = $1::uuid`, storeID)
		var err error
		st, err = scanStore(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return Store{}, err
	}
	return st, nil
}

// UpdateStore updates explicitly permitted fields of an authorized store within a locked transaction.
func (r *PostgresRepository) UpdateStore(ctx context.Context, sc middleware.StoreContext, storeID string, input UpdateStoreInput) (Store, error) {
	var updated Store
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := scanStore(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, name, slug, status, currency_code, time_zone, created_at, updated_at
			FROM public.stores
			WHERE id = $1::uuid
			FOR UPDATE`, storeID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		name := current.Name
		if input.Name != nil {
			name = *input.Name
		}
		slug := current.Slug
		if input.Slug != nil {
			slug = *input.Slug
		}
		currency := current.CurrencyCode
		if input.CurrencyCode != nil {
			currency = *input.CurrencyCode
		}
		tz := current.TimeZone
		if input.TimeZone != nil {
			tz = *input.TimeZone
		}

		st, err := scanStore(tx.QueryRow(ctx, `
			UPDATE public.stores
			SET name = $2,
			    slug = $3,
			    currency_code = $4,
			    time_zone = $5,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, tenant_id::text, name, slug, status, currency_code, time_zone, created_at, updated_at`,
			storeID, name, slug, currency, tz,
		))
		if err != nil {
			if isUniqueViolation(err, "stores_tenant_slug_unique") {
				return fmt.Errorf("%w: store slug already exists in tenant", ErrConflict)
			}
			return err
		}

		updated = st
		return nil
	})
	if err != nil {
		return Store{}, err
	}
	return updated, nil
}

// ListMembers returns all memberships for the authorized store alongside user display details.
func (r *PostgresRepository) ListMembers(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Member, error) {
	var members []Member
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT sm.id::text, sm.tenant_id::text, sm.store_id::text, sm.user_id::text, u.email, u.name, sm.role, sm.created_at
			FROM public.store_memberships sm
			INNER JOIN public.users u ON u.id = sm.user_id
			WHERE sm.store_id = $1::uuid
			ORDER BY sm.created_at ASC, sm.id ASC`, storeID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var m Member
			if err := rows.Scan(&m.ID, &m.TenantID, &m.StoreID, &m.UserID, &m.Email, &m.Name, &m.Role, &m.CreatedAt); err != nil {
				return err
			}
			members = append(members, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("stores: list members: %w", err)
	}
	if members == nil {
		members = []Member{}
	}
	return members, nil
}

// AddMemberByEmail adds an existing platform user (by normalized email) to the store.
func (r *PostgresRepository) AddMemberByEmail(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, email, role string) (Member, error) {
	if role == "owner" && actorRole != "owner" {
		return Member{}, fmt.Errorf("%w: only store owners can grant owner role", ErrForbidden)
	}

	var added Member
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var userID, userEmail, userName string
		if err := tx.QueryRow(ctx, `
			SELECT id::text, email, name
			FROM public.users
			WHERE email = $1`, email).Scan(&userID, &userEmail, &userName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: user not found", ErrNotFound)
			}
			return err
		}

		var membershipID string
		var createdAt time.Time
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_memberships (tenant_id, store_id, user_id, role)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4)
			RETURNING id::text, created_at`,
			sc.TenantID, storeID, userID, role,
		).Scan(&membershipID, &createdAt); err != nil {
			if isUniqueViolation(err, "store_memberships_store_user_unique") {
				return fmt.Errorf("%w: user is already a member of this store", ErrConflict)
			}
			return err
		}

		added = Member{
			ID:        membershipID,
			TenantID:  sc.TenantID,
			StoreID:   storeID,
			UserID:    userID,
			Email:     userEmail,
			Name:      userName,
			Role:      role,
			CreatedAt: createdAt,
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return added, nil
}

// UpdateMemberRole atomically updates a member's role while enforcing owner privilege rules and
// ensuring the last owner of the store cannot be demoted.
func (r *PostgresRepository) UpdateMemberRole(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, targetUserID, newRole string) (Member, error) {
	var updated Member
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := lockStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		targetCurrentRole, ownerCount, err := inspectLockedMemberships(ctx, tx, storeID, targetUserID)
		if err != nil {
			return err
		}

		if actorRole != "owner" && (targetCurrentRole == "owner" || newRole == "owner") {
			return fmt.Errorf("%w: only store owners can grant or change owner privileges", ErrForbidden)
		}
		if targetCurrentRole == "owner" && newRole != "owner" && ownerCount <= 1 {
			return fmt.Errorf("%w: cannot demote the last owner of a store", ErrConflict)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.store_memberships
			SET role = $3
			WHERE store_id = $1::uuid AND user_id = $2::uuid`,
			storeID, targetUserID, newRole,
		); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			SELECT sm.id::text, sm.tenant_id::text, sm.store_id::text, sm.user_id::text, u.email, u.name, sm.role, sm.created_at
			FROM public.store_memberships sm
			INNER JOIN public.users u ON u.id = sm.user_id
			WHERE sm.store_id = $1::uuid AND sm.user_id = $2::uuid`,
			storeID, targetUserID,
		).Scan(&updated.ID, &updated.TenantID, &updated.StoreID, &updated.UserID, &updated.Email, &updated.Name, &updated.Role, &updated.CreatedAt); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return updated, nil
}

// RemoveMember atomically removes a membership while preventing non-owners from removing owners
// and preventing removal of the store's last owner.
func (r *PostgresRepository) RemoveMember(ctx context.Context, sc middleware.StoreContext, storeID, actorRole, targetUserID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := lockStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		targetCurrentRole, ownerCount, err := inspectLockedMemberships(ctx, tx, storeID, targetUserID)
		if err != nil {
			return err
		}

		if actorRole != "owner" && targetCurrentRole == "owner" {
			return fmt.Errorf("%w: only store owners can remove an owner", ErrForbidden)
		}
		if targetCurrentRole == "owner" && ownerCount <= 1 {
			return fmt.Errorf("%w: cannot remove the last owner of a store", ErrConflict)
		}

		tag, err := tx.Exec(ctx, `
			DELETE FROM public.store_memberships
			WHERE store_id = $1::uuid AND user_id = $2::uuid`,
			storeID, targetUserID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ListDomains lists custom domains registered for the authorized store without exposing token hashes.
func (r *PostgresRepository) ListDomains(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Domain, error) {
	var domains []Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			       verification_expires_at, verified_at, created_at, updated_at
			FROM public.store_domains
			WHERE store_id = $1::uuid
			ORDER BY is_primary DESC, created_at ASC, id ASC`, storeID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			d, err := scanDomain(rows)
			if err != nil {
				return err
			}
			domains = append(domains, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("stores: list domains: %w", err)
	}
	if domains == nil {
		domains = []Domain{}
	}
	return domains, nil
}

// CreateDomain registers a new custom domain in pending verification status with a hashed challenge token.
func (r *PostgresRepository) CreateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domain, tokenHash string, expiresAt time.Time) (Domain, error) {
	var created Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		d, err := scanDomain(tx.QueryRow(ctx, `
			INSERT INTO public.store_domains (
				tenant_id, store_id, domain, verification_status, is_primary,
				verification_token_hash, verification_expires_at
			)
			VALUES ($1::uuid, $2::uuid, $3, 'pending', FALSE, $4, $5)
			RETURNING id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			          verification_expires_at, verified_at, created_at, updated_at`,
			sc.TenantID, storeID, domain, tokenHash, expiresAt.UTC(),
		))
		if err != nil {
			if isUniqueViolation(err, "store_domains_domain_unique") {
				return fmt.Errorf("%w: domain is already registered", ErrConflict)
			}
			return err
		}
		created = d
		return nil
	})
	if err != nil {
		return Domain{}, err
	}
	return created, nil
}

// GetDomainChallenge fetches a domain record together with its verification token hash for DNS verification.
func (r *PostgresRepository) GetDomainChallenge(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (DomainChallengeRecord, error) {
	var rec DomainChallengeRecord
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var status string
		var tokenHash *string
		err := tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			       verification_expires_at, verified_at, created_at, updated_at, verification_token_hash
			FROM public.store_domains
			WHERE store_id = $1::uuid AND id = $2::uuid`,
			storeID, domainID,
		).Scan(
			&rec.Domain.ID,
			&rec.Domain.TenantID,
			&rec.Domain.StoreID,
			&rec.Domain.Domain,
			&status,
			&rec.Domain.IsPrimary,
			&rec.Domain.VerificationExpiresAt,
			&rec.Domain.VerifiedAt,
			&rec.Domain.CreatedAt,
			&rec.Domain.UpdatedAt,
			&tokenHash,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		rec.Domain.VerificationStatus = DomainVerificationStatus(status)
		if tokenHash != nil {
			rec.VerificationTokenHash = *tokenHash
		}
		return nil
	})
	if err != nil {
		return DomainChallengeRecord{}, err
	}
	return rec, nil
}

// MarkDomainFailed records a failed DNS verification attempt when the domain is not yet verified.
func (r *PostgresRepository) MarkDomainFailed(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE public.store_domains
			SET verification_status = 'failed', updated_at = NOW()
			WHERE store_id = $1::uuid AND id = $2::uuid AND verification_status <> 'verified'`,
			storeID, domainID,
		)
		return err
	})
}

// MarkDomainVerified transitions a domain to verified, clears one-time challenge material,
// and promotes it to primary if the store does not yet have a primary domain.
func (r *PostgresRepository) MarkDomainVerified(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (Domain, error) {
	var verified Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := lockStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		var hasOtherPrimary bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM public.store_domains
				WHERE store_id = $1::uuid AND is_primary = TRUE AND id <> $2::uuid
			)`, storeID, domainID).Scan(&hasOtherPrimary); err != nil {
			return err
		}

		d, err := scanDomain(tx.QueryRow(ctx, `
			UPDATE public.store_domains
			SET verification_status = 'verified',
			    verification_token_hash = NULL,
			    verification_expires_at = NULL,
			    verified_at = COALESCE(verified_at, NOW()),
			    is_primary = CASE WHEN $3 THEN is_primary ELSE TRUE END,
			    updated_at = NOW()
			WHERE store_id = $1::uuid AND id = $2::uuid
			RETURNING id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			          verification_expires_at, verified_at, created_at, updated_at`,
			storeID, domainID, hasOtherPrimary,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		verified = d
		return nil
	})
	if err != nil {
		return Domain{}, err
	}
	return verified, nil
}

// UpdateDomain updates primary-domain designation (for verified domains) or regenerates
// a fresh verification challenge for unverified domains.
func (r *PostgresRepository) UpdateDomain(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, domainID string,
	setPrimary *bool,
	newTokenHash *string,
	newExpiresAt *time.Time,
) (Domain, error) {
	var updated Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := lockStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		current, err := scanDomain(tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			       verification_expires_at, verified_at, created_at, updated_at
			FROM public.store_domains
			WHERE store_id = $1::uuid AND id = $2::uuid
			FOR UPDATE`, storeID, domainID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if newTokenHash != nil && newExpiresAt != nil {
			if current.VerificationStatus == VerificationStatusVerified {
				return fmt.Errorf("%w: domain is already verified", ErrConflict)
			}
			d, err := scanDomain(tx.QueryRow(ctx, `
				UPDATE public.store_domains
				SET verification_status = 'pending',
				    verification_token_hash = $3,
				    verification_expires_at = $4,
				    updated_at = NOW()
				WHERE store_id = $1::uuid AND id = $2::uuid
				RETURNING id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
				          verification_expires_at, verified_at, created_at, updated_at`,
				storeID, domainID, *newTokenHash, newExpiresAt.UTC(),
			))
			if err != nil {
				return err
			}
			current = d
		}

		if setPrimary != nil {
			if !*setPrimary {
				return fmt.Errorf("%w: primary domain cannot be unset directly; promote another verified domain instead", ErrConflict)
			}
			if current.VerificationStatus != VerificationStatusVerified {
				return fmt.Errorf("%w: domain must be verified before becoming primary", ErrConflict)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE public.store_domains
				SET is_primary = FALSE, updated_at = NOW()
				WHERE store_id = $1::uuid AND is_primary = TRUE AND id <> $2::uuid`,
				storeID, domainID,
			); err != nil {
				return err
			}

			d, err := scanDomain(tx.QueryRow(ctx, `
				UPDATE public.store_domains
				SET is_primary = TRUE, updated_at = NOW()
				WHERE store_id = $1::uuid AND id = $2::uuid
				RETURNING id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
				          verification_expires_at, verified_at, created_at, updated_at`,
				storeID, domainID,
			))
			if err != nil {
				return err
			}
			current = d
		}

		updated = current
		return nil
	})
	if err != nil {
		return Domain{}, err
	}
	return updated, nil
}

// DeleteDomain removes a custom domain while preventing removal of the store's last verified domain
// or deleting the active primary domain while other verified domains exist.
func (r *PostgresRepository) DeleteDomain(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (string, error) {
	var deletedDomain string
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := lockStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT id::text, domain, verification_status, is_primary
			FROM public.store_domains
			WHERE store_id = $1::uuid
			ORDER BY id ASC
			FOR UPDATE`, storeID)
		if err != nil {
			return err
		}
		defer rows.Close()

		type domainState struct {
			id      string
			domain  string
			status  string
			primary bool
		}
		var all []domainState
		var target *domainState
		verifiedCount := 0
		for rows.Next() {
			var ds domainState
			if err := rows.Scan(&ds.id, &ds.domain, &ds.status, &ds.primary); err != nil {
				return err
			}
			if ds.status == string(VerificationStatusVerified) {
				verifiedCount++
			}
			all = append(all, ds)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		for i := range all {
			if all[i].id == domainID {
				target = &all[i]
				break
			}
		}
		if target == nil {
			return ErrNotFound
		}

		if target.status == string(VerificationStatusVerified) {
			if verifiedCount <= 1 {
				return fmt.Errorf("%w: cannot remove the last verified domain for this store", ErrConflict)
			}
			if target.primary {
				return fmt.Errorf("%w: promote another verified domain to primary before removing the current primary domain", ErrConflict)
			}
		}

		tag, err := tx.Exec(ctx, `
			DELETE FROM public.store_domains
			WHERE store_id = $1::uuid AND id = $2::uuid`,
			storeID, domainID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		deletedDomain = target.domain
		return nil
	})
	if err != nil {
		return "", err
	}
	return deletedDomain, nil
}

// ResolvePublicStoreByDomain resolves a normalized hostname to active verified storefront metadata
// inside a read-only transaction using the narrowly scoped resolve_verified_store_by_domain function.
func (r *PostgresRepository) ResolvePublicStoreByDomain(ctx context.Context, normalizedDomain string) (PublicStoreResolution, error) {
	tx, err := r.db.Pool().BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return PublicStoreResolution{}, fmt.Errorf("stores: begin public resolution tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var res PublicStoreResolution
	if err := tx.QueryRow(ctx, `
		SELECT store_id::text, tenant_id::text, store_name, store_slug, currency_code, time_zone, domain, public_settings
		FROM public.resolve_verified_store_by_domain($1)`,
		normalizedDomain,
	).Scan(
		&res.StoreID,
		&res.TenantID,
		&res.StoreName,
		&res.StoreSlug,
		&res.CurrencyCode,
		&res.TimeZone,
		&res.Domain,
		&res.PublicSettings,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicStoreResolution{}, ErrNotFound
		}
		return PublicStoreResolution{}, fmt.Errorf("stores: resolve public store by domain: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return PublicStoreResolution{}, fmt.Errorf("stores: commit public resolution tx: %w", err)
	}
	return res, nil
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func lockStoreRow(ctx context.Context, tx pgx.Tx, storeID string) error {
	var id string
	if err := tx.QueryRow(ctx, `
		SELECT id::text
		FROM public.stores
		WHERE id = $1::uuid
		FOR UPDATE`, storeID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func inspectLockedMemberships(ctx context.Context, tx pgx.Tx, storeID, targetUserID string) (targetRole string, ownerCount int, err error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role
		FROM public.store_memberships
		WHERE store_id = $1::uuid
		ORDER BY user_id ASC
		FOR UPDATE`, storeID)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var uid, role string
		if err := rows.Scan(&uid, &role); err != nil {
			return "", 0, err
		}
		if role == "owner" {
			ownerCount++
		}
		if uid == targetUserID {
			targetRole = role
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", 0, err
	}
	if !found {
		return "", 0, ErrNotFound
	}
	return targetRole, ownerCount, nil
}

func scanStore(row pgx.Row) (Store, error) {
	var st Store
	err := row.Scan(
		&st.ID,
		&st.TenantID,
		&st.Name,
		&st.Slug,
		&st.Status,
		&st.CurrencyCode,
		&st.TimeZone,
		&st.CreatedAt,
		&st.UpdatedAt,
	)
	if err != nil {
		return Store{}, err
	}
	st.CurrencyCode = strings.TrimSpace(st.CurrencyCode)
	return st, nil
}

func scanDomain(row pgx.Row) (Domain, error) {
	var d Domain
	var status string
	err := row.Scan(
		&d.ID,
		&d.TenantID,
		&d.StoreID,
		&d.Domain,
		&status,
		&d.IsPrimary,
		&d.VerificationExpiresAt,
		&d.VerifiedAt,
		&d.CreatedAt,
		&d.UpdatedAt,
	)
	if err != nil {
		return Domain{}, err
	}
	d.VerificationStatus = DomainVerificationStatus(status)
	return d, nil
}

func isUniqueViolation(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}
