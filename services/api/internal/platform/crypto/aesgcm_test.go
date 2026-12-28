package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, KeySizeBytes)
	if _, err := rand.Read(k); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	return k
}

func TestAESGCMSealOpenRoundTripAndAADBinding(t *testing.T) {
	key := testKey(t)
	enc, err := NewAESGCMEncryptorFromBase64("k2026", base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatalf("NewAESGCMEncryptorFromBase64: %v", err)
	}

	secret := []byte(`{"api_key":"sk_live_very_secret_value","account_code":"TN-991"}`)
	aadA := []byte("tenantA:storeA:int1")
	aadB := []byte("tenantB:storeB:int1")

	ct, keyID, err := enc.Seal(secret, aadA)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if keyID != "k2026" {
		t.Fatalf("keyID = %q, want k2026", keyID)
	}
	if strings.Contains(ct, "sk_live_very_secret_value") {
		t.Fatal("ciphertext leaked plaintext secret")
	}

	// Valid decrypt with matching AAD succeeds.
	got, err := enc.Open(ct, aadA)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, secret) {
		t.Fatalf("plaintext mismatch: got %q", got)
	}

	// Cross-tenant/store AAD mismatch MUST fail.
	if _, err := enc.Open(ct, aadB); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on wrong AAD, got %v", err)
	}

	// Tampered ciphertext MUST fail.
	tampered := ct[:len(ct)-4] + "AAAA"
	if _, err := enc.Open(tampered, aadA); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on tampered ciphertext, got %v", err)
	}

	// Non-deterministic nonces produce distinct ciphertexts.
	ct2, _, err := enc.Seal(secret, aadA)
	if err != nil {
		t.Fatalf("Seal #2: %v", err)
	}
	if ct == ct2 {
		t.Fatal("expected distinct ciphertexts due to random nonces")
	}
}

func TestAESGCMKeyRotationAndUnconfiguredFailClosed(t *testing.T) {
	oldKey := testKey(t)
	newKey := testKey(t)

	oldEnc, err := NewAESGCMEncryptor("k1", oldKey, nil)
	if err != nil {
		t.Fatalf("oldEnc: %v", err)
	}
	aad := []byte("t:s:i")
	oldCT, _, err := oldEnc.Seal([]byte(`{"token":"abc"}`), aad)
	if err != nil {
		t.Fatalf("old Seal: %v", err)
	}

	rotatedEnc, err := NewAESGCMEncryptor("k2", newKey, map[string][]byte{"k1": oldKey})
	if err != nil {
		t.Fatalf("rotatedEnc: %v", err)
	}
	plain, err := rotatedEnc.Open(oldCT, aad)
	if err != nil {
		t.Fatalf("rotated Open legacy ciphertext: %v", err)
	}
	if string(plain) != `{"token":"abc"}` {
		t.Fatalf("unexpected plain: %q", plain)
	}

	// Short key rejected.
	if _, err := NewAESGCMEncryptorFromBase64("k1", base64.StdEncoding.EncodeToString([]byte("short"))); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for short key, got %v", err)
	}

	// Unconfigured sealer fails closed.
	var unconf UnconfiguredSealer
	if _, _, err := unconf.Seal([]byte("x"), aad); !errors.Is(err, ErrEncryptionUnavailable) {
		t.Fatalf("expected ErrEncryptionUnavailable on Seal, got %v", err)
	}
	if _, err := unconf.Open(oldCT, aad); !errors.Is(err, ErrEncryptionUnavailable) {
		t.Fatalf("expected ErrEncryptionUnavailable on Open, got %v", err)
	}
}
