package identity_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/alexedwards/argon2id"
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

func TestPasswordHasherConcurrencyCap(t *testing.T) {
	// Light params keep the test fast while exercising the semaphore cap.
	params := &argon2id.Params{
		Memory:      16 * 1024,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
	hasher := identity.NewPasswordHasherWithLimit(params, 1, 20*time.Millisecond)

	// Launch a burst of concurrent hashes; at least one should fail fast with ErrPasswordHasherBusy.
	const workers = 6
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := hasher.HashContext(context.Background(), "Valid-Password-123!")
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)

	var busyCount, okCount int
	for err := range errCh {
		switch {
		case err == nil:
			okCount++
		case errors.Is(err, identity.ErrPasswordHasherBusy):
			busyCount++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount == 0 {
		t.Fatal("expected at least one concurrent hash to succeed")
	}
	if busyCount == 0 {
		t.Fatalf("expected semaphore cap (1, 20ms wait) to shed load with ErrPasswordHasherBusy; ok=%d", okCount)
	}

	// Context cancellation while waiting must return ctx.Err().
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hasher.HashContext(ctx, "Valid-Password-123!"); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, identity.ErrPasswordHasherBusy) {
		t.Fatalf("expected nil, context.Canceled, or busy, got %v", err)
	}
}
