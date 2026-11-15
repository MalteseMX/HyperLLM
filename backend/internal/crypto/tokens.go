package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

const (
	recoveryAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // exact length 32 (2^5) -> zero modulo bias
	recoveryCodeCount = 10
	recoveryCodeLen   = 10

	sessionTokenBytes = 32

	apiKeyAlphabet    = "abcdefghijklmnopqrstuvwxyz0123456789" // length 36
	apiKeyRandomLen   = 48
	apiKeyRejectLimit = 252 // 256 - (256 % 36)
	apiKeyPrefixLen   = 12  // "sk-" + 9 chars
)

// GenerateRecoveryCodes returns 10 single-use recovery codes and their lowercase
// SHA-256 hex digests for storage.
func GenerateRecoveryCodes() (codes []string, hashes []string, err error) {
	codes = make([]string, recoveryCodeCount)
	hashes = make([]string, recoveryCodeCount)
	buf := make([]byte, recoveryCodeLen)

	for i := 0; i < recoveryCodeCount; i++ {
		if _, err := io.ReadFull(rand.Reader, buf); err != nil {
			return nil, nil, fmt.Errorf("generate recovery code: %w", err)
		}
		var b strings.Builder
		b.Grow(recoveryCodeLen)
		for _, v := range buf {
			b.WriteByte(recoveryAlphabet[v&0x1f])
		}
		code := b.String()
		codes[i] = code
		hashes[i] = HashRecoveryCode(code)
	}
	return codes, hashes, nil
}

// HashRecoveryCode normalizes a user-submitted recovery code and returns its
// lowercase SHA-256 hex digest.
func HashRecoveryCode(input string) string {
	normalized := strings.ToUpper(strings.TrimSpace(input))
	return HashToken(normalized)
}

// GenerateSessionToken creates a 32-byte CSPRNG token encoded with unpadded
// URL-safe Base64 (43 characters) and its SHA-256 hex digest.
func GenerateSessionToken() (plaintext string, sha256Hex string, err error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	plaintext = base64.RawURLEncoding.EncodeToString(raw)
	return plaintext, HashToken(plaintext), nil
}

// HashToken returns the lowercase SHA-256 hex digest of an opaque token or API key.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIKey generates a data-plane API key ("sk-" + 48 lowercase
// alphanumeric chars) using rejection sampling to eliminate modulo bias.
func GenerateAPIKey() (plaintext, prefix, sha256Hex string, err error) {
	var out strings.Builder
	out.Grow(3 + apiKeyRandomLen)
	out.WriteString("sk-")

	buf := make([]byte, 64)
	remaining := apiKeyRandomLen
	for remaining > 0 {
		if _, err := io.ReadFull(rand.Reader, buf); err != nil {
			return "", "", "", fmt.Errorf("generate api key: %w", err)
		}
		for _, b := range buf {
			if b >= apiKeyRejectLimit {
				continue
			}
			out.WriteByte(apiKeyAlphabet[int(b)%len(apiKeyAlphabet)])
			remaining--
			if remaining == 0 {
				break
			}
		}
	}

	plaintext = out.String()
	prefix = plaintext[:apiKeyPrefixLen]
	return plaintext, prefix, HashToken(plaintext), nil
}
