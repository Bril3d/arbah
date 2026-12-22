package identity_test

import (
	"strings"
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
)

func TestPasswordHasherHashAndVerify(t *testing.T) {
	hasher := identity.NewPasswordHasher(nil)

	password := "Correct-Horse-Battery-99!"
	hash1, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("Hash() unexpected error: %v", err)
	}
	if !strings.HasPrefix(hash1, "$argon2id$v=19$") {
		t.Fatalf("expected Argon2id PHC hash, got %q", hash1)
	}
	if strings.Contains(hash1, password) {
		t.Fatal("hash must never contain plaintext password")
	}

	hash2, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("second Hash() unexpected error: %v", err)
	}
	if hash1 == hash2 {
		t.Fatal("expected distinct random salts across hashes of the same password")
	}

	ok, err := hasher.Verify(password, hash1)
	if err != nil {
		t.Fatalf("Verify(correct) unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected Verify(correct) = true")
	}

	ok, err = hasher.Verify("Wrong-Password-123!", hash1)
	if err != nil {
		t.Fatalf("Verify(wrong) unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected Verify(wrong) = false")
	}
}

func TestPasswordHasherValidationAndErrors(t *testing.T) {
	hasher := identity.NewPasswordHasher(nil)

	invalidPasswords := []struct {
		name string
		pw   string
	}{
		{name: "empty", pw: ""},
		{name: "whitespace only", pw: "        "},
		{name: "too short", pw: "short77"},
		{name: "too long", pw: strings.Repeat("a", 129)},
	}

	for _, tc := range invalidPasswords {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := hasher.Hash(tc.pw); err == nil {
				t.Fatalf("expected Hash(%s) to return validation error", tc.name)
			}
		})
	}

	if ok, err := hasher.Verify("any-password", "not-a-valid-phc-hash"); err == nil || ok {
		t.Fatalf("expected malformed hash verify to return (false, error), got (%v, %v)", ok, err)
	}
}
