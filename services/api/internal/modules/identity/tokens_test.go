package identity

import (
	"strings"
	"testing"
)

func TestAccountTokenGenerationAndHashing(t *testing.T) {
	raw1, hash1, err := GenerateAccountToken()
	if err != nil {
		t.Fatalf("GenerateAccountToken() error: %v", err)
	}
	raw2, hash2, err := GenerateAccountToken()
	if err != nil {
		t.Fatalf("GenerateAccountToken() second error: %v", err)
	}

	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("generated tokens must be unique")
	}
	if len(raw1) < 40 {
		t.Errorf("raw token length = %d, expected >= 40 base64url chars for 256-bit entropy", len(raw1))
	}
	if len(hash1) != 64 {
		t.Errorf("token hash length = %d, want 64 hex chars", len(hash1))
	}
	if strings.Contains(hash1, raw1) {
		t.Fatal("hash must not contain raw token")
	}
	if got := HashAccountToken(raw1); got != hash1 {
		t.Errorf("HashAccountToken() mismatch: got %q, want %q", got, hash1)
	}
	if got := HashAccountToken("  " + raw1 + "  "); got != hash1 {
		t.Errorf("HashAccountToken() should trim whitespace")
	}
	if got := HashAccountToken("short"); got != "" {
		t.Errorf("short token must fail closed, got %q", got)
	}
	if got := HashAccountToken(""); got != "" {
		t.Errorf("empty token must fail closed, got %q", got)
	}
}

func TestHashEmailDigestAndPurpose(t *testing.T) {
	d1 := HashEmailDigest("Merchant@Example.TN")
	d2 := HashEmailDigest("  merchant@example.tn  ")
	if d1 != d2 {
		t.Errorf("email digest must normalize case and whitespace")
	}
	if len(d1) != 64 || strings.Contains(d1, "merchant") {
		t.Errorf("digest must be 64-char SHA-256 hex without plaintext email: %q", d1)
	}
	if !IsValidTokenPurpose(TokenPurposeEmailVerification) || !IsValidTokenPurpose(TokenPurposePasswordReset) {
		t.Fatal("expected valid token purposes")
	}
	if IsValidTokenPurpose("session") || IsValidTokenPurpose("") {
		t.Fatal("unexpected invalid purpose accepted")
	}
}
