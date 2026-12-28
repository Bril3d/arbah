// Package crypto provides authenticated symmetric encryption (AES-256-GCM)
// for merchant integration secrets persisted in PostgreSQL.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// KeySizeBytes is the required raw AES-256 key length.
	KeySizeBytes     = 32
	ciphertextPrefix = "v1"
	defaultKeyID     = "k1"
)

var (
	// ErrEncryptionUnavailable indicates no valid encryption key is configured.
	ErrEncryptionUnavailable = errors.New("credential encryption key is not configured")
	// ErrInvalidKey indicates a configured key does not decode to 32 bytes.
	ErrInvalidKey = errors.New("credential encryption key must decode to exactly 32 bytes")
	// ErrDecryptFailed indicates ciphertext is malformed, corrupted, or AAD-mismatched.
	ErrDecryptFailed = errors.New("failed to decrypt credentials")
)

// Sealer encrypts and decrypts secret payloads with associated authenticated data (AAD).
type Sealer interface {
	KeyID() string
	Seal(plaintext, aad []byte) (ciphertext string, keyID string, err error)
	Open(ciphertext string, aad []byte) ([]byte, error)
}

// AESGCMEncryptor implements Sealer using AES-256-GCM and a keyring supporting rotation.
type AESGCMEncryptor struct {
	primaryKeyID string
	ciphers      map[string]cipher.AEAD
}

// NewAESGCMEncryptorFromBase64 constructs an AESGCMEncryptor from a standard or URL base64-encoded 32-byte key.
func NewAESGCMEncryptorFromBase64(keyID, b64Key string) (*AESGCMEncryptor, error) {
	raw, err := decodeKeyBase64(b64Key)
	if err != nil {
		return nil, err
	}
	return NewAESGCMEncryptor(keyID, raw, nil)
}

// NewAESGCMEncryptor constructs an AESGCMEncryptor with a primary key and optional legacy decryption keys.
func NewAESGCMEncryptor(primaryKeyID string, primaryKey []byte, legacyKeys map[string][]byte) (*AESGCMEncryptor, error) {
	id := strings.TrimSpace(primaryKeyID)
	if id == "" {
		id = defaultKeyID
	}
	if strings.Contains(id, ":") || len(id) > 64 {
		return nil, fmt.Errorf("%w: invalid key id", ErrInvalidKey)
	}

	ciphers := make(map[string]cipher.AEAD, 1+len(legacyKeys))
	primary, err := buildGCM(primaryKey)
	if err != nil {
		return nil, err
	}
	ciphers[id] = primary

	for legacyID, legacyKey := range legacyKeys {
		lid := strings.TrimSpace(legacyID)
		if lid == "" || strings.Contains(lid, ":") || len(lid) > 64 {
			return nil, fmt.Errorf("%w: invalid legacy key id", ErrInvalidKey)
		}
		aead, lErr := buildGCM(legacyKey)
		if lErr != nil {
			return nil, lErr
		}
		ciphers[lid] = aead
	}

	return &AESGCMEncryptor{
		primaryKeyID: id,
		ciphers:      ciphers,
	}, nil
}

// KeyID returns the active primary encryption key identifier.
func (e *AESGCMEncryptor) KeyID() string {
	return e.primaryKeyID
}

// Seal encrypts plaintext with AES-256-GCM bound to aad and returns a versioned string:
// "v1:<key_id>:<base64(nonce|ciphertext|tag)>".
func (e *AESGCMEncryptor) Seal(plaintext, aad []byte) (string, string, error) {
	if e == nil {
		return "", "", ErrEncryptionUnavailable
	}
	aead, ok := e.ciphers[e.primaryKeyID]
	if !ok {
		return "", "", ErrEncryptionUnavailable
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", fmt.Errorf("crypto: generate nonce: %w", err)
	}
	sealed := aead.Seal(nonce, nonce, plaintext, aad)
	encoded := base64.StdEncoding.EncodeToString(sealed)
	return ciphertextPrefix + ":" + e.primaryKeyID + ":" + encoded, e.primaryKeyID, nil
}

// Open decrypts a versioned ciphertext string verifying aad integrity.
func (e *AESGCMEncryptor) Open(ciphertext string, aad []byte) ([]byte, error) {
	if e == nil {
		return nil, ErrEncryptionUnavailable
	}
	parts := strings.SplitN(strings.TrimSpace(ciphertext), ":", 3)
	if len(parts) != 3 || parts[0] != ciphertextPrefix {
		return nil, ErrDecryptFailed
	}
	aead, ok := e.ciphers[parts[1]]
	if !ok {
		return nil, ErrDecryptFailed
	}
	raw, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrDecryptFailed
	}
	nonceSize := aead.NonceSize()
	if len(raw) < nonceSize+aead.Overhead() {
		return nil, ErrDecryptFailed
	}
	nonce, body := raw[:nonceSize], raw[nonceSize:]
	plain, err := aead.Open(nil, nonce, body, aad)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	return plain, nil
}

// UnconfiguredSealer always fails closed when no encryption key is provisioned.
type UnconfiguredSealer struct{}

// KeyID returns an empty string.
func (UnconfiguredSealer) KeyID() string { return "" }

// Seal fails closed with ErrEncryptionUnavailable.
func (UnconfiguredSealer) Seal(_, _ []byte) (string, string, error) {
	return "", "", ErrEncryptionUnavailable
}

// Open fails closed with ErrEncryptionUnavailable.
func (UnconfiguredSealer) Open(_ string, _ []byte) ([]byte, error) {
	return nil, ErrEncryptionUnavailable
}

func buildGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySizeBytes {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: init aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: init gcm: %w", err)
	}
	return aead, nil
}

// DecodeKeyBase64 decodes a standard or URL base64-encoded 32-byte AES-256 key.
func DecodeKeyBase64(b64 string) ([]byte, error) {
	return decodeKeyBase64(b64)
}

func decodeKeyBase64(b64 string) ([]byte, error) {
	trimmed := strings.TrimSpace(b64)
	if trimmed == "" {
		return nil, ErrEncryptionUnavailable
	}
	if raw, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(raw) == KeySizeBytes {
		return raw, nil
	}
	if raw, err := base64.RawStdEncoding.DecodeString(trimmed); err == nil && len(raw) == KeySizeBytes {
		return raw, nil
	}
	if raw, err := base64.URLEncoding.DecodeString(trimmed); err == nil && len(raw) == KeySizeBytes {
		return raw, nil
	}
	return nil, ErrInvalidKey
}
