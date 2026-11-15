package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

const gcmNonceBytes = 12

// ErrCipherUnavailable indicates HYPERLLM_CREDENTIAL_KEY was not configured.
var ErrCipherUnavailable = domain.NewError(domain.ErrServiceUnavailable, "credential encryption key is not configured")

// CredentialCipher encrypts and decrypts sensitive credentials with AES-256-GCM
// and supports key-versioned decryption for zero-downtime key rotation.
type CredentialCipher struct {
	currentVersion string
	keys           map[string][]byte
}

// NewCredentialCipher builds a CredentialCipher keyring. An empty currentKeyB64
// returns an unconfigured cipher that allows services to boot and degrades
// credential operations to ErrCipherUnavailable.
func NewCredentialCipher(currentVersion, currentKeyB64, previousKeysCSV string) (*CredentialCipher, error) {
	keys := make(map[string][]byte)
	version := strings.TrimSpace(currentVersion)
	if version == "" {
		version = "v1"
	}

	if strings.TrimSpace(currentKeyB64) != "" {
		key, err := decodeAES256Key(currentKeyB64)
		if err != nil {
			return nil, fmt.Errorf("HYPERLLM_CREDENTIAL_KEY: %w", err)
		}
		keys[version] = key
	}

	if strings.TrimSpace(previousKeysCSV) != "" {
		for _, entry := range strings.Split(previousKeysCSV, ",") {
			trimmed := strings.TrimSpace(entry)
			if trimmed == "" {
				continue
			}
			ver, keyB64, ok := strings.Cut(trimmed, ":")
			ver = strings.TrimSpace(ver)
			if !ok || ver == "" {
				return nil, errors.New("HYPERLLM_CREDENTIAL_PREVIOUS_KEYS must use <version>:<base64> entries")
			}
			if _, exists := keys[ver]; exists {
				return nil, fmt.Errorf("duplicate credential key version %q", ver)
			}
			key, err := decodeAES256Key(keyB64)
			if err != nil {
				return nil, fmt.Errorf("HYPERLLM_CREDENTIAL_PREVIOUS_KEYS (%s): %w", ver, err)
			}
			keys[ver] = key
		}
	}

	if _, hasCurrent := keys[version]; !hasCurrent {
		version = ""
	}

	return &CredentialCipher{
		currentVersion: version,
		keys:           keys,
	}, nil
}

// Configured reports whether an active encryption key is available.
func (c *CredentialCipher) Configured() bool {
	return c != nil && c.currentVersion != "" && len(c.keys[c.currentVersion]) == 32
}

// Encrypt encrypts plaintext using the active key version and a fresh 12-byte
// CSPRNG nonce, returning (base64(nonce || ciphertext || tag), keyVersion).
func (c *CredentialCipher) Encrypt(plaintext string) (string, string, error) {
	if !c.Configured() {
		return "", "", ErrCipherUnavailable
	}

	gcm, err := newGCM(c.keys[c.currentVersion])
	if err != nil {
		return "", "", err
	}

	nonce := make([]byte, gcmNonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("generate gcm nonce: %w", err)
	}

	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), c.currentVersion, nil
}

// Decrypt authenticates and decrypts ciphertextB64 under the stored keyVersion.
func (c *CredentialCipher) Decrypt(ciphertextB64, keyVersion string) (string, error) {
	if c == nil || len(c.keys) == 0 {
		return "", ErrCipherUnavailable
	}
	key, ok := c.keys[strings.TrimSpace(keyVersion)]
	if !ok {
		return "", fmt.Errorf("unknown credential key version %q", keyVersion)
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertextB64))
	if err != nil {
		return "", fmt.Errorf("decode credential ciphertext: %w", err)
	}

	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	if len(raw) <= gcmNonceBytes+gcm.Overhead() {
		return "", errors.New("invalid credential ciphertext length")
	}

	nonce := raw[:gcmNonceBytes]
	body := raw[gcmNonceBytes:]
	plaintext, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt credential: %w", err)
	}
	return string(plaintext), nil
}

func decodeAES256Key(b64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("invalid base64 encoding: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("expected 32 raw bytes, got %d", len(key))
	}
	return key, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return gcm, nil
}
