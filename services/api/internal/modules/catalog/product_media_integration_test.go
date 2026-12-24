//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func TestProductMediaAttachmentCategoryMediaURLAndRLSIsolationIntegration(t *testing.T) {
	env := openIntegrationEnv(t)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("pm-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("pm-b-%d@example.test", suffix)
	domainA := fmt.Sprintf("pm-a-%d.example.test", suffix)
	domainB := fmt.Sprintf("pm-b-%d.example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupTenantsAndUsers(t, env.ownerDB, tenantIDs, []string{emailA, emailB})
	})

	ownerA := registerAndLogin(t, env, emailA, "Media Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Media Owner B")

	tenantA, storeA := onboardTenantAndVerifyDomain(t, env, ownerA, fmt.Sprintf("pma-%d", suffix), "TND", domainA)
	tenantIDs = append(tenantIDs, tenantA)
	tenantB, storeB := onboardTenantAndVerifyDomain(t, env, ownerB, fmt.Sprintf("pmb-%d", suffix), "USD", domainB)
	tenantIDs = append(tenantIDs, tenantB)

	hdrA := map[string]string{"X-Store-ID": storeA}
	hdrB := map[string]string{"X-Store-ID": storeB}

	ctx := context.Background()

	// 1. Verify SECURITY DEFINER privilege hardening on public.resolve_ready_media.
	var secDef, publicExec, appExec bool
	var configOpts []string
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		SELECT
			p.prosecdef,
			COALESCE(p.proconfig, ARRAY[]::text[]),
			has_function_privilege('public', p.oid, 'EXECUTE'),
			has_function_privilege('arbah_app', p.oid, 'EXECUTE')
		FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.proname = 'resolve_ready_media'
	`).Scan(&secDef, &configOpts, &publicExec, &appExec); err != nil {
		t.Fatalf("inspect resolve_ready_media: %v", err)
	}
	if !secDef || publicExec || !appExec {
		t.Fatalf("unexpected resolve_ready_media privileges: secDef=%v publicExec=%v appExec=%v", secDef, publicExec, appExec)
	}
	hasSafePath := false
	for _, opt := range configOpts {
		if opt == "search_path=pg_catalog, pg_temp" {
			hasSafePath = true
		}
	}
	if !hasSafePath {
		t.Fatalf("resolve_ready_media missing fixed safe search_path, got %v", configOpts)
	}

	var nullRows int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.resolve_ready_media(NULL, NULL)`).Scan(&nullRows); err != nil {
		t.Fatalf("resolve_ready_media(NULL, NULL): %v", err)
	}
	if nullRows != 0 {
		t.Fatalf("expected 0 rows for NULL media id, got %d", nullRows)
	}

	// Fetch ownerA/ownerB user IDs for media.created_by FK.
	var userAID, userBID string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.users WHERE email = $1`, emailA).Scan(&userAID); err != nil {
		t.Fatalf("fetch userA: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.users WHERE email = $1`, emailB).Scan(&userBID); err != nil {
		t.Fatalf("fetch userB: %v", err)
	}

	// Seed 2 ready media rows + 1 pending media row in Store A, and 1 ready row in Store B.
	mediaA1 := fmt.Sprintf("11111111-1111-4111-8111-%012d", suffix%1_000_000_000_000)
	mediaA2 := fmt.Sprintf("22222222-2222-4222-8222-%012d", suffix%1_000_000_000_000)
	mediaAPending := fmt.Sprintf("33333333-3333-4333-8333-%012d", suffix%1_000_000_000_000)
	mediaB1 := fmt.Sprintf("44444444-4444-4444-8444-%012d", suffix%1_000_000_000_000)

	seedMedia := func(tenantID, storeID, userID, mediaID, key, status, alt string) {
		t.Helper()
		if err := env.runtimeDB.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID, UserID: userID}, func(ctx context.Context, tx pgx.Tx) error {
			sha := strings.Repeat("a", 64)
			var shaPtr *string
			if status == "ready" {
				shaPtr = &sha
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO public.media (
					id, tenant_id, store_id, object_key, original_filename, mime_type,
					file_size_bytes, width, height, alt_text, upload_status, verified_sha256, expires_at, created_by
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'photo.webp', 'image/webp', 1234, 800, 600, $5, $6, $7, NOW() + INTERVAL '1 hour', $8::uuid)`,
				mediaID, tenantID, storeID, key, alt, status, shaPtr, userID,
			)
			return err
		}); err != nil {
			t.Fatalf("seed media %s failed: %v", mediaID, err)
		}
	}

	seedMedia(tenantA, storeA, userAID, mediaA1, fmt.Sprintf("tenants/%s/stores/%s/media/%s.webp", tenantA, storeA, mediaA1), "ready", "Helmet front view")
	seedMedia(tenantA, storeA, userAID, mediaA2, fmt.Sprintf("tenants/%s/stores/%s/media/%s.webp", tenantA, storeA, mediaA2), "ready", "Helmet side view")
	seedMedia(tenantA, storeA, userAID, mediaAPending, fmt.Sprintf("staging/tenants/%s/stores/%s/media/%s.webp", tenantA, storeA, mediaAPending), "pending", "Pending photo")
	seedMedia(tenantB, storeB, userBID, mediaB1, fmt.Sprintf("tenants/%s/stores/%s/media/%s.webp", tenantB, storeB, mediaB1), "ready", "Store B image")

	// Verify resolve_ready_media returns ready Store A asset, and rejects pending/staging asset.
	var resolvedKey string
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT object_key FROM public.resolve_ready_media($1::uuid, NULL)`, mediaA1).Scan(&resolvedKey); err != nil {
		t.Fatalf("resolve_ready_media(ready): %v", err)
	}
	if !strings.Contains(resolvedKey, mediaA1) {
		t.Fatalf("unexpected resolved key: %q", resolvedKey)
	}
	var pendCount int
	if err := env.runtimeDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public.resolve_ready_media($1::uuid, NULL)`, mediaAPending).Scan(&pendCount); err != nil {
		t.Fatalf("resolve_ready_media(pending): %v", err)
	}
	if pendCount != 0 {
		t.Fatalf("pending/staging media must never resolve publicly, got %d rows", pendCount)
	}

	// 2. Category image_url accepts canonical /api/v1/public/media/<uuid> and rejects traversal/JS URLs.
	catRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"name":      "Helmets",
		"slug":      "helmets",
		"image_url": "/api/v1/public/media/" + mediaA1,
		"is_active": true,
	}, true, hdrA)
	if catRec.Code != http.StatusCreated {
		t.Fatalf("create category with public media path: %d %s", catRec.Code, catRec.Body.String())
	}
	badCatRec := ownerA.do(http.MethodPost, "/api/v1/categories", map[string]any{
		"name":      "Bad",
		"slug":      "bad-cat",
		"image_url": "/api/v1/public/media/../../etc/passwd",
		"is_active": true,
	}, true, hdrA)
	if badCatRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid category media path, got %d", badCatRec.Code)
	}

	// 3. Create active simple product on Store A.
	prodRec := ownerA.do(http.MethodPost, "/api/v1/products", map[string]any{
		"name":          "Carbon Full-Face Helmet",
		"slug":          "carbon-helmet",
		"status":        "active",
		"product_type":  "simple",
		"sku":           "HLM-001",
		"price":         "450.00",
		"initial_stock": 5,
	}, true, hdrA)
	if prodRec.Code != http.StatusCreated {
		t.Fatalf("create product: %d %s", prodRec.Code, prodRec.Body.String())
	}
	var prodOut struct {
		Product struct {
			ID string `json:"id"`
		} `json:"product"`
	}
	_ = json.Unmarshal(prodRec.Body.Bytes(), &prodOut)
	prodID := prodOut.Product.ID

	// 4. Reject pending media and cross-tenant media attachment.
	pendAttach := ownerA.do(http.MethodPost, "/api/v1/products/"+prodID+"/media", map[string]any{
		"media_id": mediaAPending,
	}, true, hdrA)
	if pendAttach.Code != http.StatusConflict {
		t.Fatalf("expected 409 attaching pending media, got %d %s", pendAttach.Code, pendAttach.Body.String())
	}
	crossAttach := ownerA.do(http.MethodPost, "/api/v1/products/"+prodID+"/media", map[string]any{
		"media_id": mediaB1,
	}, true, hdrA)
	if crossAttach.Code != http.StatusNotFound {
		t.Fatalf("expected 404 attaching cross-tenant media, got %d %s", crossAttach.Code, crossAttach.Body.String())
	}

	// 5. Attach first image (auto-becomes primary) and second image.
	a1Rec := ownerA.do(http.MethodPost, "/api/v1/products/"+prodID+"/media", map[string]any{
		"media_id": mediaA1,
	}, true, hdrA)
	if a1Rec.Code != http.StatusCreated {
		t.Fatalf("attach mediaA1: %d %s", a1Rec.Code, a1Rec.Body.String())
	}
	var a1Out struct {
		Media catalog.ProductMedia `json:"media"`
	}
	_ = json.Unmarshal(a1Rec.Body.Bytes(), &a1Out)
	if !a1Out.Media.IsPrimary || a1Out.Media.URL != "/api/v1/public/media/"+mediaA1 {
		t.Fatalf("unexpected first attached media: %+v", a1Out.Media)
	}

	a2Rec := ownerA.do(http.MethodPost, "/api/v1/products/"+prodID+"/media", map[string]any{
		"media_id": mediaA2,
	}, true, hdrA)
	if a2Rec.Code != http.StatusCreated {
		t.Fatalf("attach mediaA2: %d %s", a2Rec.Code, a2Rec.Body.String())
	}

	// Store B cannot read/detach Store A's product media.
	if rec := ownerB.do(http.MethodGet, "/api/v1/products/"+prodID+"/media", nil, false, hdrB); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-tenant GET product media, got %d", rec.Code)
	}
	if rec := ownerB.do(http.MethodDelete, "/api/v1/products/"+prodID+"/media/"+mediaA1, nil, true, hdrB); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-tenant DELETE product media, got %d", rec.Code)
	}

	// 6. Promote mediaA2 to primary atomically and verify public product response exposes it.
	patchRec := ownerA.do(http.MethodPatch, "/api/v1/products/"+prodID+"/media/"+mediaA2, map[string]any{
		"is_primary": true,
	}, true, hdrA)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("promote mediaA2: %d %s", patchRec.Code, patchRec.Body.String())
	}

	pubRec := ownerA.do(http.MethodGet, "/api/v1/public/products/carbon-helmet", nil, false, map[string]string{"Host": domainA})
	if pubRec.Code != http.StatusOK {
		t.Fatalf("GET public product: %d %s", pubRec.Code, pubRec.Body.String())
	}
	var pubOut struct {
		Product catalog.PublicProduct `json:"product"`
	}
	if err := json.Unmarshal(pubRec.Body.Bytes(), &pubOut); err != nil {
		t.Fatalf("unmarshal public product: %v", err)
	}
	if pubOut.Product.ImageURL == nil || *pubOut.Product.ImageURL != "/api/v1/public/media/"+mediaA2 {
		t.Fatalf("expected primary public image_url to be mediaA2, got %v", pubOut.Product.ImageURL)
	}
	if len(pubOut.Product.Images) != 2 || !pubOut.Product.Images[0].IsPrimary || pubOut.Product.Images[0].MediaID != mediaA2 {
		t.Fatalf("unexpected public product images: %+v", pubOut.Product.Images)
	}

	// 7. Detach primary image (mediaA2): mediaA1 is auto-promoted back to primary, underlying media row remains.
	delRec := ownerA.do(http.MethodDelete, "/api/v1/products/"+prodID+"/media/"+mediaA2, nil, true, hdrA)
	if delRec.Code != http.StatusOK {
		t.Fatalf("detach mediaA2: %d %s", delRec.Code, delRec.Body.String())
	}
	listRec := ownerA.do(http.MethodGet, "/api/v1/products/"+prodID+"/media", nil, false, hdrA)
	var listOut struct {
		Media []catalog.ProductMedia `json:"media"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listOut)
	if len(listOut.Media) != 1 || listOut.Media[0].MediaID != mediaA1 || !listOut.Media[0].IsPrimary {
		t.Fatalf("expected mediaA1 promoted to primary after detach, got %+v", listOut.Media)
	}

	var stillExists bool
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.media WHERE id = $1::uuid)`, mediaA2).Scan(&stillExists); err != nil || !stillExists {
		t.Fatalf("detach must not delete underlying media asset (exists=%v, err=%v)", stillExists, err)
	}
}
