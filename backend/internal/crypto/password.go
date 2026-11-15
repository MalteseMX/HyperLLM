// Package crypto provides cryptographic primitives for passwords, credentials,
// RFC 6238 TOTP, recovery codes, session tokens, and API keys.
package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const (
	pbkdf2Algorithm  = "pbkdf2"
	pbkdf2Iterations = 210_000
	pbkdf2SaltBytes  = 16
	pbkdf2KeyBytes   = 32
)

// PasswordHasher hashes and verifies passwords with PBKDF2-HMAC-SHA256.
type PasswordHasher struct {
	iterations int
}

// NewPasswordHasher constructs a PasswordHasher using the specification defaults
// (210,000 iterations).
func NewPasswordHasher() *PasswordHasher {
	return &PasswordHasher{iterations: pbkdf2Iterations}
}

// Hash derives a salted PBKDF2-HMAC-SHA256 digest encoded as:
// pbkdf2$<iterations>$<base64_std_salt>$<base64_std_hash>
func (h *PasswordHasher) Hash(password string) (string, error) {
	if password == "" {
		return "", errors.New("password must not be empty")
	}

	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	derived := pbkdf2.Key([]byte(password), salt, h.iterations, pbkdf2KeyBytes, sha256.New)
	return fmt.Sprintf("%s$%d$%s$%s",
		pbkdf2Algorithm,
		h.iterations,
		base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(derived),
	), nil
}

// Verify checks password against an encoded digest in constant time.
func (h *PasswordHasher) Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != pbkdf2Algorithm {
		return false, errors.New("invalid password hash format")
	}

	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations <= 0 {
		return false, errors.New("invalid password hash iterations")
	}

	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false, errors.New("invalid password hash salt")
	}

	expected, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false, errors.New("invalid password hash digest")
	}

	actual := pbkdf2.Key([]byte(password), salt, iterations, len(expected), sha256.New)
	return subtle.ConstantTimeCompare(expected, actual) == 1, nil
}
