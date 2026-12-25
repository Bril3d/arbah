package identity_test

import (
	"strings"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
)

func TestGenerateAndHashSessionToken(t *testing.T) {
	raw1, hash1, err := identity.GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken() unexpected error: %v", err)
	}
	if len(raw1) < 32 {
		t.Fatalf("raw token too short: len=%d", len(raw1))
	}
	if len(hash1) != 64 {
		t.Fatalf("token hash length = %d, want 64 hex chars", len(hash1))
	}
	if raw1 == hash1 || strings.Contains(hash1, raw1) {
		t.Fatal("token hash must never equal or contain raw token")
	}

	if got := identity.HashSessionToken(raw1); got != hash1 {
		t.Errorf("HashSessionToken(raw1) = %q, want %q", got, hash1)
	}
	if got := identity.HashSessionToken("   "); got != "" {
		t.Errorf("HashSessionToken(blank) = %q, want empty", got)
	}

	raw2, hash2, err := identity.GenerateSessionToken()
	if err != nil {
		t.Fatalf("second GenerateSessionToken() unexpected error: %v", err)
	}
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("expected distinct session tokens across generations")
	}
}

func TestNormalizeEmailAndName(t *testing.T) {
	email, err := identity.NormalizeEmail("  Alice.Merchant@Example.COM ")
	if err != nil {
		t.Fatalf("NormalizeEmail() unexpected error: %v", err)
	}
	if email != "alice.merchant@example.com" {
		t.Errorf("email = %q, want alice.merchant@example.com", email)
	}

	for _, bad := range []string{"", "not-an-email", "Alice <alice@example.com>", "a@", "@b.com", strings.Repeat("a", 250) + "@b.com"} {
		if _, err := identity.NormalizeEmail(bad); err == nil {
			t.Errorf("expected NormalizeEmail(%q) to fail", bad)
		}
	}

	name, err := identity.NormalizeName("  Alice Merchant  ")
	if err != nil {
		t.Fatalf("NormalizeName() unexpected error: %v", err)
	}
	if name != "Alice Merchant" {
		t.Errorf("name = %q, want 'Alice Merchant'", name)
	}
	if _, err := identity.NormalizeName("   "); err == nil {
		t.Error("expected blank name to fail")
	}
}
