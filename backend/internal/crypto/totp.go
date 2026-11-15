package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP specifies HMAC-SHA1 for authenticator compatibility.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"time"
)

const (
	totpSecretBytes = 20
	totpPeriodSecs  = 30
)

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret generates a 160-bit CSPRNG secret encoded as unpadded uppercase Base32.
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, totpSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate totp secret: %w", err)
	}
	return totpBase32.EncodeToString(raw), nil
}

// FormatOTPAuthURI builds the standard otpauth:// URI for authenticator provisioning.
func FormatOTPAuthURI(issuer, email, secret string) string {
	escapedIssuer := url.PathEscape(issuer)
	escapedEmail := url.PathEscape(email)
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", "6")
	query.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s:%s?%s", escapedIssuer, escapedEmail, query.Encode())
}

// GenerateTOTPCode computes the 6-digit RFC 6238 code for the given counter instant.
func GenerateTOTPCode(secret string, at time.Time) (string, error) {
	key, err := totpBase32.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("decode totp secret: %w", err)
	}
	counter := at.Unix() / totpPeriodSecs
	return computeHOTP(key, counter), nil
}

// VerifyTOTPCode validates a 6-digit decimal TOTP code with +/- 1 step (30s) drift tolerance.
func VerifyTOTPCode(secret, code string, now time.Time) (bool, error) {
	if !isSixDigits(code) {
		return false, nil
	}
	key, err := totpBase32.DecodeString(secret)
	if err != nil {
		return false, fmt.Errorf("decode totp secret: %w", err)
	}
	if len(key) == 0 {
		return false, errors.New("empty totp secret")
	}

	baseCounter := now.Unix() / totpPeriodSecs
	for offset := int64(-1); offset <= 1; offset++ {
		expected := computeHOTP(key, baseCounter+offset)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return true, nil
		}
	}
	return false, nil
}

func computeHOTP(key []byte, counter int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(counter))

	mac := hmac.New(sha1.New, key) //nolint:gosec // RFC 6238 requires SHA1.
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) |
		(uint32(sum[off+1]) << 16) |
		(uint32(sum[off+2]) << 8) |
		uint32(sum[off+3])

	return fmt.Sprintf("%06d", bin%1_000_000)
}

func isSixDigits(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}
