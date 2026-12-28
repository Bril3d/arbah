//go:build integration

package delivery_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/delivery"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/crypto"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFDGIntegrationLocalitiesRateLimitPickupAndRLS(t *testing.T) {
	rtURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	ownerURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if rtURL == "" || ownerURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_MIGRATION_DATABASE_URL not set")
	}

	ctx := context.Background()
	ownerPool, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatalf("open owner pool: %v", err)
	}
	defer ownerPool.Close()

	db, err := database.New(ctx, database.Config{
		URL: rtURL, MaxConns: 6, MinConns: 1,
		MaxConnLifetime: 5 * time.Minute, MaxConnIdleTime: time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("open runtime db: %v", err)
	}
	defer db.Close()

	// Verify ENABLE + FORCE RLS on delivery_pickup_batches and no BYPASSRLS on runtime role.
	var rls, force bool
	if err := ownerPool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'public.delivery_pickup_batches'::regclass`).Scan(&rls, &force); err != nil {
		t.Fatalf("check rls delivery_pickup_batches: %v", err)
	}
	if !rls || !force {
		t.Fatalf("delivery_pickup_batches missing ENABLE/FORCE RLS (rls=%v force=%v)", rls, force)
	}

	// Verify SECURITY DEFINER helper functions have safe search_path and restricted PUBLIC execute.
	for _, fn := range []string{
		"public.try_acquire_delivery_rate_limit(uuid, text, interval)",
		"public.list_shipments_due_for_tracking(interval, integer)",
	} {
		var secDef, pubExec bool
		if err := ownerPool.QueryRow(ctx, `
			SELECT p.prosecdef, has_function_privilege('public', p.oid, 'EXECUTE')
			FROM pg_proc p WHERE p.oid = $1::regprocedure`, fn).Scan(&secDef, &pubExec); err != nil {
			t.Fatalf("inspect function %s: %v", fn, err)
		}
		if !secDef || pubExec {
			t.Fatalf("function %s unsafe: prosecdef=%v pubExec=%v", fn, secDef, pubExec)
		}
	}

	// Seed Tenant A + Store A and Tenant B + Store B directly via ownerPool.
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	seedTenantStore := func(label string) (string, string) {
		var tid, sid string
		slug := fmt.Sprintf("%s-%s", label, suffix[len(suffix)-8:])
		if err := ownerPool.QueryRow(ctx, `
			INSERT INTO public.tenants (name, slug, status) VALUES ($1, $2, 'active') RETURNING id::text`,
			label, slug).Scan(&tid); err != nil {
			t.Fatalf("seed tenant %s: %v", label, err)
		}
		if err := ownerPool.QueryRow(ctx, `
			INSERT INTO public.stores (tenant_id, name, slug, currency_code, time_zone, status)
			VALUES ($1::uuid, $2, 'main', 'TND', 'Africa/Tunis', 'active') RETURNING id::text`,
			tid, label).Scan(&sid); err != nil {
			t.Fatalf("seed store %s: %v", label, err)
		}
		return tid, sid
	}
	tA, sA := seedTenantStore("fdg-a")
	tB, sB := seedTenantStore("fdg-b")

	t.Cleanup(func() {
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.shipment_events WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.shipments WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.delivery_pickup_batches WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.delivery_provider_rate_limits WHERE integration_id IN (SELECT id FROM public.store_delivery_integrations WHERE tenant_id IN ($1::uuid,$2::uuid))`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.store_delivery_integrations WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.payments WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_addresses WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_items WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.order_status_history WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.orders WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.carts WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.stores WHERE tenant_id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.tenants WHERE id IN ($1::uuid,$2::uuid)`, tA, tB)
		_, _ = ownerPool.Exec(context.Background(), `DELETE FROM public.delivery_provider_localities WHERE provider_id = 'first_delivery_group' AND locality_id IN (9001, 9002)`)
	})

	seedOrder := func(ordNum, grandTotal string, isCOD bool) string {
		var cartID, ordID string
		if err := ownerPool.QueryRow(ctx, `
			INSERT INTO public.carts (tenant_id, store_id, token_hash, currency_code, status, expires_at)
			VALUES ($1::uuid,$2::uuid,encode(sha256(($3 || gen_random_uuid()::text)::bytea),'hex'),'TND','converted',NOW()+INTERVAL '1 day')
			RETURNING id::text`, tA, sA, ordNum).Scan(&cartID); err != nil {
			t.Fatalf("seed cart %s: %v", ordNum, err)
		}
		payStatus := "pending"
		if !isCOD {
			payStatus = "paid"
		}
		if err := ownerPool.QueryRow(ctx, `
			INSERT INTO public.orders (
				tenant_id, store_id, cart_id, order_number, customer_name, customer_email, customer_phone,
				currency_code, subtotal, shipping_total, grand_total, order_status, payment_status,
				fulfillment_status, guest_access_token_hash
			) VALUES (
				$1::uuid,$2::uuid,$3::uuid,$4,'Youssef Test','youssef@test.tn','+21655111222',
				'TND',$5::numeric(12,2),7.00,$5::numeric(12,2)+7.00,'confirmed',$6,
				'unfulfilled',encode(sha256(($4 || gen_random_uuid()::text)::bytea),'hex')
			) RETURNING id::text`, tA, sA, cartID, ordNum, grandTotal, payStatus).Scan(&ordID); err != nil {
			t.Fatalf("seed order %s: %v", ordNum, err)
		}
		_, _ = ownerPool.Exec(ctx, `
			INSERT INTO public.order_addresses (tenant_id, store_id, order_id, address_type, full_name, phone, line1, city, country_code)
			VALUES ($1::uuid,$2::uuid,$3::uuid,'shipping','Youssef Test','+21655111222','10 Av Bourguiba','La Marsa','TN')`,
			tA, sA, ordID)
		method := "cod"
		if !isCOD {
			method = "card"
		}
		_, _ = ownerPool.Exec(ctx, `
			INSERT INTO public.payments (tenant_id, store_id, order_id, provider, payment_method, amount, currency_code, status)
			VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$4,$5::numeric(12,2)+7.00,'TND',$6)`,
			tA, sA, ordID, method, grandTotal, payStatus)
		return ordID
	}

	orderA1 := seedOrder("ORD-FDG-1", "118.50", true) // grand total = 125.50 DT
	orderA2 := seedOrder("ORD-FDG-2", "995.00", true) // grand total = 1002.00 DT (> 999.00)
	orderA3 := seedOrder("ORD-FDG-3", "73.00", false) // prepaid
	orderA4 := seedOrder("ORD-FDG-4", "58.00", true)  // grand total = 65.00 DT

	scA := middleware.StoreContext{TenantID: tA, StoreID: sA}
	scB := middleware.StoreContext{TenantID: tB, StoreID: sB}

	var outage atomic.Bool
	var stateCode atomic.Int32
	stateCode.Store(0)
	var createCount atomic.Int32
	var barCodeSeq atomic.Int32
	var trackCalls atomic.Int32

	fdgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fdg_test_token_abcdef" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if outage.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/localities":
			_, _ = w.Write([]byte(`[
				{"locality_id":9001,"locality_name":"La Marsa","delegation_name":"La Marsa","governorate_name":"Tunis"},
				{"locality_id":9002,"locality_name":"Sfax Ville","delegation_name":"Sfax Ville","governorate_name":"Sfax"}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/create":
			createCount.Add(1)
			seq := barCodeSeq.Add(1)
			code := fmt.Sprintf("FDG-BC-%04d", seq)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  201,
				"isError": false,
				"result": map[string]any{
					"barCode": code,
					"link":    "https://www.firstdeliverygroup.com/print/" + code + ".pdf",
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/etat":
			trackCalls.Add(1)
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  200,
				"isError": false,
				"result":  map[string]any{"barCode": body["barCode"], "state": int(stateCode.Load())},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/pickup":
			_, _ = w.Write([]byte(`{"status":201,"isError":false,"message":"ok","result":{"pickup":"FDG-PK-900","link":"https://www.firstdeliverygroup.com/pickup/900.pdf"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/request-print/FDG-PK-900":
			_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"link":"https://www.firstdeliverygroup.com/pickup/900-reprint.pdf"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fdgSrv.Close()

	keyBytes := make([]byte, 32)
	for i := range keyBytes {
		keyBytes[i] = byte(i + 1)
	}
	sealer, err := crypto.NewAESGCMEncryptor("k1", keyBytes, nil)
	if err != nil {
		t.Fatalf("NewAESGCMEncryptor: %v", err)
	}
	repo, err := delivery.NewPostgresRepository(db)
	if err != nil {
		t.Fatalf("NewPostgresRepository: %v", err)
	}
	fdgProv := delivery.NewFirstDeliveryGroupProviderForTest(fdgSrv.URL, fdgSrv.Client())
	reg, err := delivery.NewRegistry(fdgProv)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	svc, err := delivery.NewService(repo, reg, sealer)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	intA, err := svc.CreateIntegration(ctx, scA, delivery.CreateIntegrationInput{
		ProviderID:  delivery.FDGProviderID,
		Name:        "FDG Tunis Account",
		Credentials: map[string]string{"api_token": "fdg_test_token_abcdef"},
	})
	if err != nil {
		t.Fatalf("CreateIntegration A: %v", err)
	}
	_, connRes, err := svc.TestConnection(ctx, scA, intA.ID)
	if err != nil || !connRes.OK {
		t.Fatalf("TestConnection A failed: %+v %v", connRes, err)
	}

	// 1. Localities cached, filterable, and preserved across carrier outage.
	locs, syncedAt, err := svc.ListLocalities(ctx, delivery.FDGProviderID, delivery.ListLocalitiesFilter{Governorate: "Tunis"})
	if err != nil || syncedAt == nil || len(locs) == 0 {
		t.Fatalf("expected Tunis localities cached, got len=%d syncedAt=%v err=%v", len(locs), syncedAt, err)
	}
	outage.Store(true)
	if _, _, err := svc.RefreshLocalities(ctx, scA, delivery.FDGProviderID, intA.ID); err == nil {
		t.Fatal("expected refresh failure during carrier outage")
	}
	locsAfter, _, err := svc.ListLocalities(ctx, delivery.FDGProviderID, delivery.ListLocalitiesFilter{Governorate: "Sfax"})
	if err != nil || len(locsAfter) == 0 {
		t.Fatalf("cached localities MUST survive outage: len=%d err=%v", len(locsAfter), err)
	}
	outage.Store(false)

	// 2. Guards: missing locality, >999.00 DT, prepaid rejected before calling carrier.
	if _, _, err := svc.CreateShipment(ctx, scA, orderA1, delivery.CreateShipmentInput{IntegrationID: intA.ID}); !errors.Is(err, delivery.ErrInvalidInput) {
		t.Fatalf("expected missing locality_id rejected, got %v", err)
	}
	locID := 9001
	if _, _, err := svc.CreateShipment(ctx, scA, orderA2, delivery.CreateShipmentInput{IntegrationID: intA.ID, LocalityID: &locID}); !errors.Is(err, delivery.ErrInvalidInput) {
		t.Fatalf("expected >999.00 DT rejected, got %v", err)
	}
	if _, _, err := svc.CreateShipment(ctx, scA, orderA3, delivery.CreateShipmentInput{IntegrationID: intA.ID, LocalityID: &locID}); !errors.Is(err, delivery.ErrOrderIneligible) {
		t.Fatalf("expected prepaid order rejected, got %v", err)
	}
	if createCount.Load() != 0 {
		t.Fatalf("rejected creations must not hit carrier (got %d calls)", createCount.Load())
	}

	// 3. Valid shipment creation persists parcel options + exact COD + label URL.
	shA1, created, err := svc.CreateShipment(ctx, scA, orderA1, delivery.CreateShipmentInput{
		IntegrationID:    intA.ID,
		LocalityID:       &locID,
		IsFragile:        true,
		AllowOpenPackage: true,
		ExchangeCount:    1,
		PackageNotes:     "Fragile helmet visor",
	})
	if err != nil || !created {
		t.Fatalf("CreateShipment A1 failed: created=%v err=%v", created, err)
	}
	if shA1.LocalityID == nil || *shA1.LocalityID != 9001 || !shA1.IsFragile || !shA1.AllowOpenPackage || shA1.ExchangeCount != 1 {
		t.Fatalf("parcel options not persisted: %+v", shA1)
	}
	if shA1.Status != delivery.StatusPending || shA1.CODExpectedAmount != "125.50" {
		t.Fatalf("unexpected shipment state: %+v", shA1)
	}

	// Immediate second create on same integration blocked by distributed rate limit (1/10s).
	if _, _, err := svc.CreateShipment(ctx, scA, orderA4, delivery.CreateShipmentInput{IntegrationID: intA.ID, LocalityID: &locID}); !errors.Is(err, delivery.ErrProviderTransient) {
		t.Fatalf("expected distributed create rate limit (ErrProviderTransient), got %v", err)
	}
	otherIntID, _ := stores.NewUUIDv4()
	allowedOther, _, err := repo.TryAcquireRateLimit(ctx, otherIntID, "create", 10*time.Second)
	if err != nil || !allowedOther {
		t.Fatalf("expected independent integration rate limit allowed, got allowed=%v err=%v", allowedOther, err)
	}

	// 4. Tracking sync: unknown state code 999 preserves known status, records event; duplicate suppressed.
	stateCode.Store(999)
	shUnk, err := svc.TrackShipment(ctx, scA, shA1.ID)
	if err != nil {
		t.Fatalf("TrackShipment unknown failed: %v", err)
	}
	if shUnk.Status != delivery.StatusPending {
		t.Fatalf("unknown state code MUST NOT overwrite known status pending, got %q", shUnk.Status)
	}
	if shUnk.ProviderStateCode == nil || *shUnk.ProviderStateCode != 999 {
		t.Fatalf("expected provider_state_code=999 persisted, got %v", shUnk.ProviderStateCode)
	}
	if _, err := svc.TrackShipment(ctx, scA, shA1.ID); !errors.Is(err, delivery.ErrProviderTransient) {
		t.Fatalf("expected tracking 1/s rate limit, got %v", err)
	}
	time.Sleep(1050 * time.Millisecond)

	beforeEvents := len(shUnk.Events)
	shUnkDup, err := svc.TrackShipment(ctx, scA, shA1.ID)
	if err != nil || len(shUnkDup.Events) != beforeEvents {
		t.Fatalf("unchanged tracking state must suppress duplicate event: before=%d after=%d err=%v", beforeEvents, len(shUnkDup.Events), err)
	}

	// 5. Pickup batch creation, duplicate prevention, receipt print, and Tenant B FORCE RLS isolation.
	pk, err := svc.CreatePickupBatch(ctx, scA, delivery.CreatePickupInput{
		IntegrationID: intA.ID,
		ShipmentIDs:   []string{shA1.ID},
	})
	if err != nil {
		t.Fatalf("CreatePickupBatch failed: %v", err)
	}
	if pk.ProviderPickupID == nil || *pk.ProviderPickupID != "FDG-PK-900" {
		t.Fatalf("unexpected pickup batch: %+v", pk)
	}
	if _, err := svc.CreatePickupBatch(ctx, scA, delivery.CreatePickupInput{
		IntegrationID: intA.ID,
		ShipmentIDs:   []string{shA1.ID},
	}); !errors.Is(err, delivery.ErrConflict) {
		t.Fatalf("expected duplicate pickup batch rejected, got %v", err)
	}
	reprintURL, err := svc.PrintPickupBatch(ctx, scA, pk.ID)
	if err != nil || reprintURL != "https://www.firstdeliverygroup.com/pickup/900-reprint.pdf" {
		t.Fatalf("PrintPickupBatch failed: %q %v", reprintURL, err)
	}
	listB, err := svc.ListPickupBatches(ctx, scB)
	if err != nil || len(listB) != 0 {
		t.Fatalf("Tenant B leaked Tenant A pickup batches: len=%d err=%v", len(listB), err)
	}
	if _, err := svc.PrintPickupBatch(ctx, scB, pk.ID); !errors.Is(err, delivery.ErrNotFound) {
		t.Fatalf("Tenant B MUST NOT access Tenant A pickup batch, got %v", err)
	}

	// 6. Scheduler query & durable worker job (terminal shipment skipped).
	if _, err := svc.ListShipmentsDueForTracking(ctx, 1*time.Second, 50); err != nil {
		t.Fatalf("ListShipmentsDueForTracking failed: %v", err)
	}
	time.Sleep(1050 * time.Millisecond)
	stateCode.Store(2)
	payload, _ := json.Marshal(delivery.TrackingSyncJobPayload{TenantID: tA, StoreID: sA, ShipmentID: shA1.ID, IntegrationID: intA.ID})
	if err := svc.ProcessTrackingSyncJob(ctx, jobs.Job{TenantID: tA, StoreID: sA, Payload: payload}); err != nil {
		t.Fatalf("ProcessTrackingSyncJob delivered failed: %v", err)
	}
	delivered, err := svc.GetShipment(ctx, scA, shA1.ID)
	if err != nil || delivered.Status != delivery.StatusDelivered {
		t.Fatalf("expected delivered after tracking job, got %+v err=%v", delivered, err)
	}
	beforeCalls := trackCalls.Load()
	if err := svc.ProcessTrackingSyncJob(ctx, jobs.Job{TenantID: tA, StoreID: sA, Payload: payload}); err != nil {
		t.Fatalf("expected terminal tracking job no-op, got %v", err)
	}
	if trackCalls.Load() != beforeCalls {
		t.Fatal("terminal shipment MUST NOT trigger carrier tracking call")
	}

	// 7. Zero writes to customer payment_transactions ledger.
	var ledgerCount int
	if err := ownerPool.QueryRow(ctx, `SELECT COUNT(*) FROM public.payment_transactions WHERE tenant_id = $1::uuid AND store_id = $2::uuid`, tA, sA).Scan(&ledgerCount); err != nil {
		t.Fatalf("ledger check failed: %v", err)
	}
	if ledgerCount != 0 {
		t.Fatalf("delivery operations MUST NOT write to payment_transactions ledger (got %d rows)", ledgerCount)
	}
}
