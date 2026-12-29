//go:build integration

package onboarding_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/onboarding"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/alexedwards/argon2id"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func openIntegrationDBs(t *testing.T) (ownerDB, runtimeDB *database.DB) {
	t.Helper()
	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if testURL == "" || migURL == "" {
		t.Fatal("TEST_DATABASE_URL and TEST_MIGRATION_DATABASE_URL are required")
	}
	for _, u := range []string{testURL, migURL} {
		parsed, err := pgxpool.ParseConfig(u)
		if err != nil || !strings.Contains(strings.ToLower(parsed.ConnConfig.Database), "test") {
			t.Fatalf("refusing non-test database %q", u)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, database.Config{URL: migURL, MaxConns: 4, MinConns: 1, MaxConnLifetime: 10 * time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ownerDB.Close)

	sqlDB := stdlib.OpenDBFromPool(ownerDB.Pool())
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	migDir := filepath.Join("..", "..", "..", "migrations")
	if err := goose.Up(sqlDB, migDir); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	runtimeDB, err = database.New(ctx, database.Config{URL: testURL, MaxConns: 4, MinConns: 1, MaxConnLifetime: 10 * time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtimeDB.Close)
	return ownerDB, runtimeDB
}

func TestOnboardingAtomicProvisioningAndRLS(t *testing.T) {
	ownerDB, runtimeDB := openIntegrationDBs(t)
	ctx := context.Background()

	repo, err := onboarding.NewPostgresRepository(runtimeDB)
	if err != nil {
		t.Fatal(err)
	}
	hasher := identity.NewPasswordHasher(&argon2id.Params{Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 16})
	svc, err := onboarding.NewService(repo, hasher, onboarding.ServiceConfig{SessionTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	// Verify plans catalog loaded and read-only for runtime role
	plans, err := svc.ListPlans(ctx)
	if err != nil || len(plans) < 3 {
		t.Fatalf("expected seeded plans, got len=%d err=%v", len(plans), err)
	}
	if _, err := runtimeDB.Pool().Exec(ctx, `DELETE FROM public.plans WHERE id = 'starter'`); err == nil {
		t.Fatal("expected arbah_app to be denied DELETE on public.plans")
	}

	emailA := "ob-a-" + time.Now().Format("150405.000000") + "@example.tn"
	emailB := "ob-b-" + time.Now().Format("150405.000000") + "@example.tn"
	t.Cleanup(func() {
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.sessions WHERE user_id IN (SELECT id FROM public.users WHERE email = ANY($1))`, []string{emailA, emailB})
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.tenant_subscriptions WHERE tenant_id IN (SELECT tenant_id FROM public.store_memberships WHERE user_id IN (SELECT id FROM public.users WHERE email = ANY($1)))`, []string{emailA, emailB})
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.store_settings WHERE tenant_id IN (SELECT tenant_id FROM public.store_memberships WHERE user_id IN (SELECT id FROM public.users WHERE email = ANY($1)))`, []string{emailA, emailB})
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.store_memberships WHERE user_id IN (SELECT id FROM public.users WHERE email = ANY($1))`, []string{emailA, emailB})
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.stores WHERE tenant_id NOT IN (SELECT tenant_id FROM public.store_memberships) AND name LIKE 'Dar Amira%'`)
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.tenants WHERE id NOT IN (SELECT tenant_id FROM public.stores) AND name LIKE 'Dar Amira%'`)
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.user_credentials WHERE user_id IN (SELECT id FROM public.users WHERE email = ANY($1))`, []string{emailA, emailB})
		_, _ = ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.users WHERE email = ANY($1)`, []string{emailA, emailB})
	})

	// Merchant A
	resA, err := svc.RegisterMerchant(ctx, onboarding.RegisterMerchantInput{
		FullName: "Amira Ben Ali", Email: emailA, Password: "strong-password-123",
		Phone: "22 123 456", StoreName: "Dar Amira OB", BusinessType: "fashion",
		PlanID: "growth", BillingInterval: "annual",
	})
	if err != nil {
		t.Fatalf("merchant A failed: %v", err)
	}
	if resA.Subscription.Status != onboarding.StatusPendingActivation {
		t.Fatalf("expected pending_activation, got %s", resA.Subscription.Status)
	}

	// Duplicate email leaves zero extra tenants/stores
	_, err = svc.RegisterMerchant(ctx, onboarding.RegisterMerchantInput{
		FullName: "Dup", Email: emailA, Password: "strong-password-123",
		Phone: "22 123 456", StoreName: "Dar Amira Dup", BusinessType: "fashion",
		PlanID: "starter", BillingInterval: "monthly",
	})
	if !errors.Is(err, onboarding.ErrEmailExists) {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}

	// Merchant B with same store name triggers slug retry cleanly
	resB, err := svc.RegisterMerchant(ctx, onboarding.RegisterMerchantInput{
		FullName: "Youssef K", Email: emailB, Password: "strong-password-123",
		Phone: "55 987 654", StoreName: "Dar Amira OB", BusinessType: "home_living",
		PlanID: "starter", BillingInterval: "monthly",
	})
	if err != nil {
		t.Fatalf("merchant B failed: %v", err)
	}
	if resA.Tenant.Slug == resB.Tenant.Slug {
		t.Fatalf("expected unique slug suffix on collision, both got %q", resA.Tenant.Slug)
	}

	// RLS isolation check: Merchant A context cannot read Merchant B subscription
	var crossCount int
	if err := runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: resA.Tenant.ID, UserID: resA.User.ID}, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM public.tenant_subscriptions WHERE tenant_id = $1::uuid`, resB.Tenant.ID).Scan(&crossCount)
	}); err != nil {
		t.Fatalf("rls check failed: %v", err)
	}
	if crossCount != 0 {
		t.Fatalf("RLS LEAK: merchant A saw %d rows from merchant B", crossCount)
	}
}
