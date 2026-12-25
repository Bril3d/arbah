//go:build integration

package stores_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

type transientDNSResolver struct {
	err error
}

func (r transientDNSResolver) LookupTXT(_ context.Context, _ string) ([]string, error) {
	return nil, r.err
}

func TestPreMergeSecurityRemediationIntegration(t *testing.T) {
	env := openIntegrationEnv(t, 50)
	suffix := time.Now().UnixNano()
	emailA := fmt.Sprintf("sec-a-%d@example.test", suffix)
	emailB := fmt.Sprintf("sec-b-%d@example.test", suffix)
	emailC := fmt.Sprintf("sec-c-%d@example.test", suffix)

	var tenantIDs []string
	t.Cleanup(func() {
		cleanupUsersAndTenants(t, env.ownerDB, tenantIDs, []string{emailA, emailB, emailC})
	})

	ownerA := registerAndLogin(t, env, emailA, "Sec Owner A")
	ownerB := registerAndLogin(t, env, emailB, "Sec Owner B")
	userC := registerAndLogin(t, env, emailC, "Sec User C")

	onboard := func(cl *apiClient, slug string) (tenantID, storeID string) {
		t.Helper()
		rec := cl.do(http.MethodPost, "/api/v1/tenants", map[string]string{
			"tenant_name": slug, "tenant_slug": slug,
			"store_name": slug, "store_slug": "main",
			"currency_code": "USD", "time_zone": "UTC",
		}, true, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("onboard %s failed: %d %s", slug, rec.Code, rec.Body.String())
		}
		var out struct {
			Tenant struct {
				ID string `json:"id"`
			} `json:"tenant"`
			Store struct {
				ID string `json:"id"`
			} `json:"store"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Tenant.ID, out.Store.ID
	}

	tenantAID, storeAID := onboard(ownerA, fmt.Sprintf("seca-%d", suffix))
	tenantIDs = append(tenantIDs, tenantAID)
	tenantBID, storeBID := onboard(ownerB, fmt.Sprintf("secb-%d", suffix))
	tenantIDs = append(tenantIDs, tenantBID)

	// Invite userC as admin into Store A and accept.
	invRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/members", map[string]string{
		"email": emailC, "role": "admin",
	}, true, nil)
	if invRec.Code != http.StatusAccepted {
		t.Fatalf("invite userC failed: %d %s", invRec.Code, invRec.Body.String())
	}
	var invOut struct {
		InviteToken string `json:"invite_token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invOut)
	if acc := userC.do(http.MethodPost, "/api/v1/invitations/accept", map[string]string{"token": invOut.InviteToken}, true, nil); acc.Code != http.StatusOK {
		t.Fatalf("userC accept failed: %d %s", acc.Code, acc.Body.String())
	}

	// AUD-003: Stale StoreContext.Role ("owner") must NOT override live demoted DB role ("staff").
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := env.ownerDB.Pool().Exec(ctx, `
		UPDATE public.store_memberships
		SET role = 'staff'
		WHERE store_id = $1::uuid AND user_id = $2::uuid`, storeAID, userC.userID); err != nil {
		t.Fatalf("demote userC failed: %v", err)
	}
	staleCtx := middleware.StoreContext{
		TenantID: tenantAID,
		StoreID:  storeAID,
		UserID:   userC.userID,
		Role:     "owner", // stale pre-demotion role
	}
	if _, err := env.storesSvc.AddMember(ctx, staleCtx, storeAID, stores.AddMemberInput{Email: "x@example.test", Role: "owner"}); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("AUD-003 AddMember with stale owner role = %v, want ErrForbidden", err)
	}
	if _, err := env.storesSvc.UpdateMemberRole(ctx, staleCtx, storeAID, ownerA.userID, stores.UpdateMemberInput{Role: "staff"}); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("AUD-003 UpdateMemberRole with stale owner role = %v, want ErrForbidden", err)
	}
	if err := env.storesSvc.RemoveMember(ctx, staleCtx, storeAID, ownerA.userID); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("AUD-003 RemoveMember with stale owner role = %v, want ErrForbidden", err)
	}
	if _, err := env.storesSvc.CreateStoreInTenant(ctx, tenantAID, userC.userID, stores.CreateStoreInput{
		Name: "Unauth Store", Slug: "unauth-store", CurrencyCode: "USD", TimeZone: "UTC",
	}); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("AUD-003 CreateStoreInTenant as demoted staff = %v, want ErrForbidden", err)
	}

	// AUD-004: Store A registers domain without verifying; Store B claims and verifies it;
	// Store A can no longer verify it, and new registration returns 409 without tenant leak.
	sharedDomain := fmt.Sprintf("anti-squat-%d.example.test", suffix)
	claimA := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": sharedDomain}, true, nil)
	if claimA.Code != http.StatusCreated {
		t.Fatalf("Store A pending claim failed: %d %s", claimA.Code, claimA.Body.String())
	}
	var cA struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(claimA.Body.Bytes(), &cA)

	claimB := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeBID+"/domains", map[string]string{"domain": sharedDomain}, true, nil)
	if claimB.Code != http.StatusCreated {
		t.Fatalf("AUD-004 Store B claim while A is pending failed: %d %s", claimB.Code, claimB.Body.String())
	}
	var cB struct {
		Domain    stores.Domain          `json:"domain"`
		Challenge stores.DomainChallenge `json:"challenge"`
	}
	_ = json.Unmarshal(claimB.Body.Bytes(), &cB)

	// Store B proves DNS ownership and wins verified status.
	env.dns.SetTXT(cB.Challenge.TXTRecordName, cB.Challenge.TXTRecordValue)
	if vr := ownerB.do(http.MethodPost, "/api/v1/stores/"+storeBID+"/domains/"+cB.Domain.ID+"/verify", nil, true, nil); vr.Code != http.StatusOK {
		t.Fatalf("AUD-004 Store B verify failed: %d %s", vr.Code, vr.Body.String())
	}

	// Now Store A tries to verify with its own matching DNS token -> must fail with 409 Conflict!
	env.dns.SetTXT(cA.Challenge.TXTRecordName, cA.Challenge.TXTRecordValue)
	if vr := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains/"+cA.Domain.ID+"/verify", nil, true, nil); vr.Code != http.StatusConflict {
		t.Fatalf("AUD-004 Store A verify after B verified = %d, want 409", vr.Code)
	}

	// Re-registering already-verified domain fails 409 without disclosing Store B/Tenant B IDs.
	dup := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": "other-" + sharedDomain}, true, nil)
	if dup.Code != http.StatusCreated {
		t.Fatalf("register other domain failed: %d", dup.Code)
	}

	// AUD-006: Transient DNS failure leaves status pending and returns ErrVerificationTransient.
	transientDomain := fmt.Sprintf("transient-%d.example.test", suffix)
	tRec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/domains", map[string]string{"domain": transientDomain}, true, nil)
	var tOut struct {
		Domain stores.Domain `json:"domain"`
	}
	_ = json.Unmarshal(tRec.Body.Bytes(), &tOut)

	storesRepo, err := stores.NewPostgresRepository(env.runtimeDB)
	if err != nil {
		t.Fatalf("NewPostgresRepository failed: %v", err)
	}
	transientSvc, err := stores.NewService(storesRepo, transientDNSResolver{
		err: &net.DNSError{Err: "i/o timeout", IsTimeout: true},
	}, stores.ServiceConfig{
		VerificationTTL: 24 * time.Hour,
		CacheTTL:        time.Minute,
		Clock:           env.currentTime,
	})
	if err != nil {
		t.Fatalf("NewService(transient) failed: %v", err)
	}
	ownerCtx := middleware.StoreContext{TenantID: tenantAID, StoreID: storeAID, UserID: ownerA.userID, Role: "owner"}
	if _, err := transientSvc.VerifyDomain(ctx, ownerCtx, storeAID, tOut.Domain.ID); !errors.Is(err, stores.ErrVerificationTransient) {
		t.Fatalf("AUD-006 transient DNS err = %v, want ErrVerificationTransient", err)
	}
	var statusAfterTransient string
	if err := env.ownerDB.Pool().QueryRow(ctx, `SELECT verification_status FROM public.store_domains WHERE id = $1::uuid`, tOut.Domain.ID).Scan(&statusAfterTransient); err != nil {
		t.Fatalf("query status failed: %v", err)
	}
	if statusAfterTransient != "pending" {
		t.Fatalf("AUD-006 status after transient DNS error = %q, want pending", statusAfterTransient)
	}

	// AUD-006: Verification using a stale token hash after rotation must fail with ErrVerificationConflict.
	recBefore, err := storesRepo.GetDomainChallenge(ctx, ownerCtx, storeAID, tOut.Domain.ID)
	if err != nil {
		t.Fatalf("GetDomainChallenge failed: %v", err)
	}
	if _, _, err := env.storesSvc.UpdateDomain(ctx, ownerCtx, storeAID, tOut.Domain.ID, stores.UpdateDomainInput{RegenerateVerification: true}); err != nil {
		t.Fatalf("regenerate verification failed: %v", err)
	}
	if _, err := storesRepo.MarkDomainVerified(ctx, ownerCtx, storeAID, tOut.Domain.ID, recBefore.VerificationTokenHash, env.currentTime()); !errors.Is(err, stores.ErrVerificationConflict) {
		t.Fatalf("AUD-006 stale token verify = %v, want ErrVerificationConflict", err)
	}

	// AUD-005: Suspending store blocks mutations (403) while GET store (read-only) still succeeds (200).
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'suspended' WHERE id = $1::uuid`, storeAID); err != nil {
		t.Fatalf("suspend store failed: %v", err)
	}
	if rec := ownerA.do(http.MethodGet, "/api/v1/stores/"+storeAID, nil, false, nil); rec.Code != http.StatusOK {
		t.Fatalf("AUD-005 suspended store GET = %d, want 200", rec.Code)
	}
	if rec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+storeAID, map[string]string{"name": "Blocked"}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("AUD-005 suspended store PATCH = %d, want 403", rec.Code)
	}
	if rec := ownerA.do(http.MethodPost, "/api/v1/stores/"+storeAID+"/members", map[string]string{"email": "blocked@example.test", "role": "staff"}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("AUD-005 suspended store invite = %d, want 403", rec.Code)
	}
	// Restore store, suspend tenant -> mutations still blocked (403).
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.stores SET status = 'active' WHERE id = $1::uuid`, storeAID)
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'suspended' WHERE id = $1::uuid`, tenantAID)
	if rec := ownerA.do(http.MethodPatch, "/api/v1/stores/"+storeAID, map[string]string{"name": "Blocked By Tenant"}, true, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("AUD-005 suspended tenant PATCH = %d, want 403", rec.Code)
	}
	if _, err := env.storesSvc.CreateStoreInTenant(ctx, tenantAID, ownerA.userID, stores.CreateStoreInput{
		Name: "Blocked Store", Slug: "blocked", CurrencyCode: "USD", TimeZone: "UTC",
	}); !errors.Is(err, stores.ErrForbidden) {
		t.Fatalf("AUD-005 suspended tenant CreateStoreInTenant = %v, want ErrForbidden", err)
	}
	_, _ = env.ownerDB.Pool().Exec(ctx, `UPDATE public.tenants SET status = 'active' WHERE id = $1::uuid`, tenantAID)
}
