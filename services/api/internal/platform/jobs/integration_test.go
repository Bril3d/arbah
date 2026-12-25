//go:build integration

package jobs

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func TestPostgresBackgroundJobsIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	migURL := os.Getenv("TEST_MIGRATION_DATABASE_URL")
	if dbURL == "" || migURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_MIGRATION_DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := database.New(ctx, database.Config{
		URL:               dbURL,
		MaxConns:          6,
		MinConns:          1,
		MaxConnLifetime:   30 * time.Minute,
		MaxConnIdleTime:   5 * time.Minute,
		HealthCheckPeriod: time.Minute,
	})
	if err != nil {
		t.Fatalf("database.New app: %v", err)
	}
	defer db.Close()

	adminDB, err := database.New(ctx, database.Config{
		URL:               migURL,
		MaxConns:          2,
		MinConns:          1,
		MaxConnLifetime:   30 * time.Minute,
		MaxConnIdleTime:   5 * time.Minute,
		HealthCheckPeriod: time.Minute,
	})
	if err != nil {
		t.Fatalf("database.New mig: %v", err)
	}
	defer adminDB.Close()

	// Seed isolated tenant & store using migration owner; verify job operations run as restricted arbah_app.
	var tenantA, storeA, tenantB, storeB string
	err = adminDB.Pool().QueryRow(ctx, `INSERT INTO public.tenants (name, slug, status) VALUES ('Jobs A', 'jobs-a-' || substr(gen_random_uuid()::text,1,8), 'active') RETURNING id::text`).Scan(&tenantA)
	if err != nil {
		t.Fatalf("seed tenantA: %v", err)
	}
	err = adminDB.Pool().QueryRow(ctx, `INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'Store A', 'sa', 'active', 'TND', 'Africa/Tunis') RETURNING id::text`, tenantA).Scan(&storeA)
	if err != nil {
		t.Fatalf("seed storeA: %v", err)
	}
	err = adminDB.Pool().QueryRow(ctx, `INSERT INTO public.tenants (name, slug, status) VALUES ('Jobs B', 'jobs-b-' || substr(gen_random_uuid()::text,1,8), 'active') RETURNING id::text`).Scan(&tenantB)
	if err != nil {
		t.Fatalf("seed tenantB: %v", err)
	}
	err = adminDB.Pool().QueryRow(ctx, `INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'Store B', 'sb', 'active', 'TND', 'Africa/Tunis') RETURNING id::text`, tenantB).Scan(&storeB)
	if err != nil {
		t.Fatalf("seed storeB: %v", err)
	}
	defer func() {
		_, _ = adminDB.Pool().Exec(context.Background(), `DELETE FROM public.tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
	}()

	repo, err := NewPostgresRepository(db)
	if err != nil {
		t.Fatalf("NewPostgresRepository: %v", err)
	}

	// 1. Enqueue idempotency & RLS isolation.
	id1, ins1, err := repo.Enqueue(ctx, EnqueueInput{
		TenantID:       tenantA,
		StoreID:        storeA,
		Type:           "it.jobs.echo",
		Payload:        map[string]string{"v": "one"},
		MaxAttempts:    2,
		IdempotencyKey: "it-idem-" + storeA,
	})
	if err != nil || !ins1 || id1 == "" {
		t.Fatalf("enqueue 1 failed: id=%q ins=%v err=%v", id1, ins1, err)
	}
	_, insDup, err := repo.Enqueue(ctx, EnqueueInput{
		TenantID:       tenantA,
		StoreID:        storeA,
		Type:           "it.jobs.echo",
		Payload:        map[string]string{"v": "dup"},
		MaxAttempts:    2,
		IdempotencyKey: "it-idem-" + storeA,
	})
	if err != nil || insDup {
		t.Fatalf("expected duplicate active idempotency key skipped, got ins=%v err=%v", insDup, err)
	}

	// Cross-tenant RLS read must see zero jobs belonging to tenantA.
	var visibleToB int
	err = db.WithTenantTx(ctx, database.TenantContext{TenantID: tenantB, StoreID: storeB}, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM public.background_jobs WHERE id = $1::uuid`, id1).Scan(&visibleToB)
	})
	if err != nil || visibleToB != 0 {
		t.Fatalf("RLS leak! tenantB saw %d jobs (err=%v)", visibleToB, err)
	}

	// 2. Concurrent FOR UPDATE SKIP LOCKED claiming: enqueue 5 jobs, 2 workers claim disjoint sets.
	for i := 0; i < 5; i++ {
		if _, _, err := repo.Enqueue(ctx, EnqueueInput{
			TenantID: tenantA,
			StoreID:  storeA,
			Type:     "it.jobs.concurrent",
			Payload:  map[string]int{"i": i},
		}); err != nil {
			t.Fatalf("enqueue concurrent %d: %v", i, err)
		}
	}

	seen := sync.Map{}
	var claimedTotal atomic.Int32
	var wg sync.WaitGroup
	for w := 0; w < 2; w++ {
		wg.Add(1)
		go func(wid string) {
			defer wg.Done()
			for {
				j, ok, cErr := repo.ClaimNext(ctx, wid, 30*time.Second, []string{"it.jobs.concurrent"})
				if cErr != nil {
					t.Errorf("ClaimNext %s: %v", wid, cErr)
					return
				}
				if !ok {
					return
				}
				if _, loaded := seen.LoadOrStore(j.ID, wid); loaded {
					t.Errorf("job %s claimed twice concurrently!", j.ID)
				}
				claimedTotal.Add(1)
				_, _ = repo.Complete(ctx, j.ID, wid)
			}
		}(map[int]string{0: "w1", 1: "w2"}[w])
	}
	wg.Wait()
	if claimedTotal.Load() != 5 {
		t.Fatalf("expected 5 concurrent jobs claimed once each, got %d", claimedTotal.Load())
	}

	// 3. Lease expiration recovery & dead-letter after max_attempts.
	jDead, claimed, err := repo.ClaimNext(ctx, "dead-worker", 10*time.Second, []string{"it.jobs.echo"})
	if err != nil || !claimed || jDead.ID != id1 {
		t.Fatalf("claim echo job: claimed=%v id=%q err=%v", claimed, jDead.ID, err)
	}
	// Simulate crash leaving expired lease.
	_, err = adminDB.Pool().Exec(ctx, `UPDATE public.background_jobs SET locked_until = NOW() - INTERVAL '5 seconds' WHERE id = $1::uuid`, jDead.ID)
	if err != nil {
		t.Fatalf("expire lease: %v", err)
	}
	recovered, err := repo.RecoverExpired(ctx, 10)
	if err != nil || recovered < 1 {
		t.Fatalf("expected >=1 recovered job, got %d err=%v", recovered, err)
	}

	// Second attempt exhausts max_attempts=2 -> dead_letter.
	jDead2, claimed2, err := repo.ClaimNext(ctx, "dead-worker-2", 10*time.Second, []string{"it.jobs.echo"})
	if err != nil || !claimed2 || jDead2.AttemptCount != 2 {
		t.Fatalf("expected attempt 2, got claimed=%v attempt=%d err=%v", claimed2, jDead2.AttemptCount, err)
	}
	finalStatus, err := repo.Fail(ctx, jDead2.ID, "dead-worker-2", "simulated failure", true, time.Second)
	if err != nil || finalStatus != StatusDeadLetter {
		t.Fatalf("expected dead_letter after max_attempts, got status=%q err=%v", finalStatus, err)
	}

	qm, err := repo.Metrics(ctx)
	if err != nil || qm.DeadLetter < 1 {
		t.Fatalf("expected metrics dead_letter >= 1, got %+v err=%v", qm, err)
	}
}
