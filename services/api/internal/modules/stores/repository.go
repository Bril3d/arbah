package stores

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
	GetStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string) (LocaleSettings, error)
	UpdateStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string, settings LocaleSettings) (LocaleSettings, error)

	ListMembers(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Member, error)
	CreateInvitation(ctx context.Context, sc middleware.StoreContext, storeID, email, role, tokenHash string, createdAt, expiresAt time.Time) (Invitation, error)
	ListInvitations(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Invitation, error)
	RevokeInvitation(ctx context.Context, sc middleware.StoreContext, storeID, invitationID string) error
	AcceptInvitation(ctx context.Context, tokenHash, userID string, now time.Time) (AcceptInvitationResult, error)
	UpdateMemberRole(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID, newRole string) (Member, error)
	RemoveMember(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID string) error

	ListDomains(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Domain, error)
	CreateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domain, tokenHash string, expiresAt time.Time) (Domain, error)
	GetDomainChallenge(ctx context.Context, sc middleware.StoreContext, storeID, domainID string) (DomainChallengeRecord, error)
	MarkDomainFailed(ctx context.Context, sc middleware.StoreContext, storeID, domainID, expectedTokenHash string) error
	MarkDomainVerified(ctx context.Context, sc middleware.StoreContext, storeID, domainID, expectedTokenHash string, now time.Time) (Domain, error)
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

// CreateStoreInTenant creates a new store and assigns the creator as its owner atomically inside
// a single tenant-scoped transaction (eliminating authorization TOCTOU — AUD-003).
func (r *PostgresRepository) CreateStoreInTenant(ctx context.Context, tenantID, userID, storeID string, input CreateStoreInput) (Store, error) {
	var created Store
	err := r.db.WithTenantTx(ctx, database.TenantContext{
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

		// Revalidate caller's live owner/admin membership inside the same transaction (FOR SHARE).
		var actorRole string
		if err := tx.QueryRow(ctx, `
			SELECT role
			FROM public.store_memberships
			WHERE tenant_id = $1::uuid
			  AND user_id = $2::uuid
			  AND role IN ('owner', 'admin')
			ORDER BY id ASC
			LIMIT 1
			FOR SHARE`, tenantID, userID).Scan(&actorRole); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrForbidden
			}
			return err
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
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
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
		if current.Status != "active" {
			return fmt.Errorf("%w: store is not active", ErrForbidden)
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

// GetStoreLocaleSettings returns the store's normalized storefront locale settings from
// public.store_settings.settings -> 'public' -> 'locale'.
func (r *PostgresRepository) GetStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string) (LocaleSettings, error) {
	out := DefaultLocaleSettings()
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var pubRaw json.RawMessage
		err := tx.QueryRow(ctx, `
			SELECT CASE
				WHEN jsonb_typeof(settings -> 'public') = 'object' THEN settings -> 'public'
				ELSE '{}'::jsonb
			END
			FROM public.store_settings
			WHERE store_id = $1::uuid`, storeID,
		).Scan(&pubRaw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out = ParsePublicLocaleSettings(pubRaw)
		return nil
	})
	if err != nil {
		return LocaleSettings{}, err
	}
	return out, nil
}

// UpdateStoreLocaleSettings persists storefront locale configuration under
// public.store_settings.settings -> 'public' -> 'locale' without overwriting sibling keys.
func (r *PostgresRepository) UpdateStoreLocaleSettings(ctx context.Context, sc middleware.StoreContext, storeID string, settings LocaleSettings) (LocaleSettings, error) {
	payload, err := json.Marshal(settings)
	if err != nil {
		return LocaleSettings{}, fmt.Errorf("stores: marshal locale settings: %w", err)
	}
	err = r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO public.store_settings (store_id, tenant_id, settings, created_at, updated_at)
			VALUES (
				$1::uuid,
				$2::uuid,
				jsonb_build_object('public', jsonb_build_object('locale', $3::jsonb)),
				NOW(),
				NOW()
			)
			ON CONFLICT (store_id) DO UPDATE
			SET settings = jsonb_set(
				jsonb_set(
					CASE WHEN jsonb_typeof(public.store_settings.settings) = 'object' THEN public.store_settings.settings ELSE '{}'::jsonb END,
					'{public}',
					CASE WHEN jsonb_typeof(public.store_settings.settings -> 'public') = 'object' THEN public.store_settings.settings -> 'public' ELSE '{}'::jsonb END,
					true
				),
				'{public,locale}',
				$3::jsonb,
				true
			),
			updated_at = NOW()`,
			storeID, sc.TenantID, string(payload),
		)
		return err
	})
	if err != nil {
		return LocaleSettings{}, err
	}
	return settings, nil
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

// CreateInvitation creates or rotates a pending store invitation without querying public.users,
// eliminating platform email enumeration and unconsented account attachment (AUD-002).
// Revalidates the actor's live membership role under the store lock (AUD-003).
func (r *PostgresRepository) CreateInvitation(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, email, role, tokenHash string,
	createdAt, expiresAt time.Time,
) (Invitation, error) {
	var inv Invitation
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}
		liveRole, err := loadLockedActorRole(ctx, tx, storeID, sc.UserID)
		if err != nil {
			return err
		}
		if liveRole != "owner" && liveRole != "admin" {
			return ErrForbidden
		}
		if role == "owner" && liveRole != "owner" {
			return fmt.Errorf("%w: only store owners can grant owner role", ErrForbidden)
		}

		// Rotate any previous pending invitation for the same (store_id, email).
		if _, err := tx.Exec(ctx, `
			UPDATE public.store_invitations
			SET revoked_at = NOW()
			WHERE store_id = $1::uuid AND email = $2
			  AND accepted_at IS NULL AND revoked_at IS NULL`,
			storeID, email,
		); err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_invitations (
				tenant_id, store_id, email, role, token_hash, created_by, created_at, expires_at
			)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::uuid, $7, $8)
			RETURNING id::text, tenant_id::text, store_id::text, email, role, expires_at, accepted_at, revoked_at, created_at`,
			sc.TenantID, storeID, email, role, tokenHash, sc.UserID, createdAt.UTC(), expiresAt.UTC(),
		).Scan(&inv.ID, &inv.TenantID, &inv.StoreID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.RevokedAt, &inv.CreatedAt); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// ListInvitations lists pending (unaccepted, unrevoked) invitations for the store without token hashes.
func (r *PostgresRepository) ListInvitations(ctx context.Context, sc middleware.StoreContext, storeID string) ([]Invitation, error) {
	var invitations []Invitation
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, store_id::text, email, role, expires_at, accepted_at, revoked_at, created_at
			FROM public.store_invitations
			WHERE store_id = $1::uuid
			  AND accepted_at IS NULL AND revoked_at IS NULL
			ORDER BY created_at DESC, id DESC`, storeID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var inv Invitation
			if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.StoreID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.RevokedAt, &inv.CreatedAt); err != nil {
				return err
			}
			invitations = append(invitations, inv)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("stores: list invitations: %w", err)
	}
	if invitations == nil {
		invitations = []Invitation{}
	}
	return invitations, nil
}

// RevokeInvitation revokes a pending store invitation after revalidating the actor's live role.
func (r *PostgresRepository) RevokeInvitation(ctx context.Context, sc middleware.StoreContext, storeID, invitationID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}
		liveRole, err := loadLockedActorRole(ctx, tx, storeID, sc.UserID)
		if err != nil {
			return err
		}
		if liveRole != "owner" && liveRole != "admin" {
			return ErrForbidden
		}
		tag, err := tx.Exec(ctx, `
			UPDATE public.store_invitations
			SET revoked_at = NOW()
			WHERE store_id = $1::uuid AND id = $2::uuid
			  AND accepted_at IS NULL AND revoked_at IS NULL`,
			storeID, invitationID,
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

// AcceptInvitation validates and accepts a pending invitation for userID via public.accept_store_invitation.
// The database function strictly verifies token hash, expiration, email match, and active tenant/store.
func (r *PostgresRepository) AcceptInvitation(ctx context.Context, tokenHash, userID string, now time.Time) (AcceptInvitationResult, error) {
	var res AcceptInvitationResult
	err := r.db.Pool().QueryRow(ctx, `
		SELECT invitation_id::text, tenant_id::text, store_id::text, role
		FROM public.accept_store_invitation($1, $2::uuid, $3)`,
		tokenHash, userID, now.UTC(),
	).Scan(&res.InvitationID, &res.TenantID, &res.StoreID, &res.Role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AcceptInvitationResult{}, ErrNotFound
		}
		return AcceptInvitationResult{}, fmt.Errorf("stores: accept invitation: %w", err)
	}
	return res, nil
}

// UpdateMemberRole atomically updates a member's role while revalidating the actor's live role
// inside the locked transaction (AUD-003) and ensuring the last owner cannot be demoted.
func (r *PostgresRepository) UpdateMemberRole(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID, newRole string) (Member, error) {
	var updated Member
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		actorRole, targetCurrentRole, ownerCount, err := inspectLockedMembershipsWithActor(ctx, tx, storeID, sc.UserID, targetUserID)
		if err != nil {
			return err
		}
		if actorRole != "owner" && actorRole != "admin" {
			return ErrForbidden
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

// RemoveMember atomically removes a membership while revalidating the actor's live role inside
// the locked transaction (AUD-003) and preventing removal of the store's last owner.
func (r *PostgresRepository) RemoveMember(ctx context.Context, sc middleware.StoreContext, storeID, targetUserID string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		actorRole, targetCurrentRole, ownerCount, err := inspectLockedMembershipsWithActor(ctx, tx, storeID, sc.UserID, targetUserID)
		if err != nil {
			return err
		}
		if actorRole != "owner" && actorRole != "admin" {
			return ErrForbidden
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
// Only verified domains are globally unique (AUD-004), preventing unverified domain squatting.
func (r *PostgresRepository) CreateDomain(ctx context.Context, sc middleware.StoreContext, storeID, domain, tokenHash string, expiresAt time.Time) (Domain, error) {
	var created Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
			return err
		}

		var alreadyVerified bool
		if err := tx.QueryRow(ctx, `SELECT public.is_domain_verified($1)`, domain).Scan(&alreadyVerified); err != nil {
			return err
		}
		if alreadyVerified {
			return fmt.Errorf("%w: domain is already registered and verified", ErrConflict)
		}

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
			if isUniqueViolation(err, "store_domains_store_domain_unique") || isUniqueViolation(err, "store_domains_verified_domain_unique") {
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

// MarkDomainFailed records a failed DNS verification attempt only when the domain is not yet
// verified and the challenged token hash has not been concurrently rotated (AUD-006).
func (r *PostgresRepository) MarkDomainFailed(ctx context.Context, sc middleware.StoreContext, storeID, domainID, expectedTokenHash string) error {
	return r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE public.store_domains
			SET verification_status = 'failed', updated_at = NOW()
			WHERE store_id = $1::uuid AND id = $2::uuid
			  AND verification_status <> 'verified'
			  AND verification_token_hash = $3`,
			storeID, domainID, expectedTokenHash,
		)
		return err
	})
}

// MarkDomainVerified transitions a domain to verified only if the challenged token hash still
// matches and has not expired (AUD-006), clears one-time challenge material, and promotes it
// to primary if the store does not yet have a primary domain.
func (r *PostgresRepository) MarkDomainVerified(ctx context.Context, sc middleware.StoreContext, storeID, domainID, expectedTokenHash string, now time.Time) (Domain, error) {
	var verified Domain
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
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
			    verified_at = COALESCE(verified_at, $5),
			    is_primary = CASE WHEN $3 THEN is_primary ELSE TRUE END,
			    updated_at = $5
			WHERE store_id = $1::uuid AND id = $2::uuid
			  AND verification_status <> 'verified'
			  AND verification_token_hash = $4
			  AND verification_expires_at > $5
			RETURNING id::text, tenant_id::text, store_id::text, domain, verification_status, is_primary,
			          verification_expires_at, verified_at, created_at, updated_at`,
			storeID, domainID, hasOtherPrimary, expectedTokenHash, now.UTC(),
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrVerificationConflict
			}
			if isUniqueViolation(err, "store_domains_verified_domain_unique") {
				return fmt.Errorf("%w: domain has already been verified by another store", ErrConflict)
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
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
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
		if err := requireActiveTenant(ctx, tx, sc.TenantID); err != nil {
			return err
		}
		if err := lockActiveStoreRow(ctx, tx, storeID); err != nil {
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

func requireActiveTenant(ctx context.Context, tx pgx.Tx, tenantID string) error {
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM public.tenants
		WHERE id = $1::uuid
		FOR SHARE`, tenantID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		return err
	}
	if status != "active" {
		return fmt.Errorf("%w: tenant is not active", ErrForbidden)
	}
	return nil
}

func lockActiveStoreRow(ctx context.Context, tx pgx.Tx, storeID string) error {
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM public.stores
		WHERE id = $1::uuid
		FOR UPDATE`, storeID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "active" {
		return fmt.Errorf("%w: store is not active", ErrForbidden)
	}
	return nil
}

func loadLockedActorRole(ctx context.Context, tx pgx.Tx, storeID, actorUserID string) (string, error) {
	var role string
	if err := tx.QueryRow(ctx, `
		SELECT role
		FROM public.store_memberships
		WHERE store_id = $1::uuid AND user_id = $2::uuid
		FOR SHARE`, storeID, actorUserID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrForbidden
		}
		return "", err
	}
	return role, nil
}

func inspectLockedMembershipsWithActor(ctx context.Context, tx pgx.Tx, storeID, actorUserID, targetUserID string) (actorRole, targetRole string, ownerCount int, err error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role
		FROM public.store_memberships
		WHERE store_id = $1::uuid
		ORDER BY user_id ASC
		FOR UPDATE`, storeID)
	if err != nil {
		return "", "", 0, err
	}
	defer rows.Close()

	actorFound := false
	targetFound := false
	for rows.Next() {
		var uid, role string
		if err := rows.Scan(&uid, &role); err != nil {
			return "", "", 0, err
		}
		if role == "owner" {
			ownerCount++
		}
		if uid == actorUserID {
			actorRole = role
			actorFound = true
		}
		if uid == targetUserID {
			targetRole = role
			targetFound = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", 0, err
	}
	if !actorFound {
		return "", "", 0, ErrForbidden
	}
	if !targetFound {
		return "", "", 0, ErrNotFound
	}
	return actorRole, targetRole, ownerCount, nil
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
