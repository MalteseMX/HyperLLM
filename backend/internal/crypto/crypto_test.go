package crypto

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func TestPasswordHasherHashAndVerify(t *testing.T) {
	hasher := NewPasswordHasher()
	digest, err := hasher.Hash("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !strings.HasPrefix(digest, "pbkdf2$210000$") {
		t.Fatalf("unexpected digest format: %q", digest)
	}

	ok, err := hasher.Verify("correct-horse-battery-staple", digest)
	if err != nil || !ok {
		t.Fatalf("Verify valid password = (%v, %v)", ok, err)
	}
	ok, err = hasher.Verify("wrong-password", digest)
	if err != nil || ok {
		t.Fatalf("Verify wrong password = (%v, %v)", ok, err)
	}
	if _, err := hasher.Hash(""); err == nil {
		t.Fatal("expected error for empty password")
	}
	if _, err := hasher.Verify("pw", "argon2$bad"); err == nil {
		t.Fatal("expected error for invalid hash format")
	}
}

func TestCredentialCipherEncryptDecryptAndRotation(t *testing.T) {
	unconfigured, err := NewCredentialCipher("v1", "", "")
	if err != nil {
		t.Fatalf("NewCredentialCipher unconfigured: %v", err)
	}
	if unconfigured.Configured() {
		t.Fatal("expected Configured() == false")
	}
	if _, _, err := unconfigured.Encrypt("secret"); !errors.Is(err, domain.ErrServiceUnavailable) {
		t.Fatalf("expected ErrServiceUnavailable, got %v", err)
	}

	keyV0 := make([]byte, 32)
	keyV1 := make([]byte, 32)
	if _, err := rand.Read(keyV0); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(keyV1); err != nil {
		t.Fatal(err)
	}
	v0B64 := base64.StdEncoding.EncodeToString(keyV0)
	v1B64 := base64.StdEncoding.EncodeToString(keyV1)

	cipherV0, err := NewCredentialCipher("v0", v0B64, "")
	if err != nil {
		t.Fatal(err)
	}
	ctV0, ver0, err := cipherV0.Encrypt("sk-upstream-secret")
	if err != nil || ver0 != "v0" {
		t.Fatalf("Encrypt v0 = (%q, %q, %v)", ctV0, ver0, err)
	}

	cipherV1, err := NewCredentialCipher("v1", v1B64, "v0:"+v0B64)
	if err != nil {
		t.Fatal(err)
	}
	plainV0, err := cipherV1.Decrypt(ctV0, "v0")
	if err != nil || plainV0 != "sk-upstream-secret" {
		t.Fatalf("Decrypt rotated v0 = (%q, %v)", plainV0, err)
	}

	ctV1, ver1, err := cipherV1.Encrypt("totp-secret")
	if err != nil || ver1 != "v1" {
		t.Fatalf("Encrypt v1 = (%q, %q, %v)", ctV1, ver1, err)
	}
	plainV1, err := cipherV1.Decrypt(ctV1, "v1")
	if err != nil || plainV1 != "totp-secret" {
		t.Fatalf("Decrypt v1 = (%q, %v)", plainV1, err)
	}

	if _, err := cipherV1.Decrypt("dG9vc2hvcnQ=", "v1"); err == nil {
		t.Fatal("expected error for truncated ciphertext")
	}
	if _, err := cipherV1.Decrypt(ctV1, "v99"); err == nil {
		t.Fatal("expected error for unknown version")
	}
	if _, err := NewCredentialCipher("v1", "not-32-bytes", ""); err == nil {
		t.Fatal("expected error for invalid key")
	}
}

func TestTOTPGenerateURIAndWindowTolerance(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if len(secret) != 32 || strings.Contains(secret, "=") {
		t.Fatalf("unexpected secret %q", secret)
	}

	uri := FormatOTPAuthURI("HyperLLM Admin", "admin@example.com", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/HyperLLM%20Admin:admin@example.com?") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth URI: %s", uri)
	}

	now := time.Unix(1_700_000_000, 0).UTC()
	codeCurr, err := GenerateTOTPCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	codePrev, err := GenerateTOTPCode(secret, now.Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	codeNext, err := GenerateTOTPCode(secret, now.Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	codeTooOld, err := GenerateTOTPCode(secret, now.Add(-90*time.Second))
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []string{codeCurr, codePrev, codeNext} {
		ok, err := VerifyTOTPCode(secret, c, now)
		if err != nil || !ok {
			t.Fatalf("expected valid TOTP for code %q: (%v, %v)", c, ok, err)
		}
	}
	if ok, err := VerifyTOTPCode(secret, codeTooOld, now); err != nil || ok {
		t.Fatalf("expected expired TOTP outside +/-1 window to fail: (%v, %v)", ok, err)
	}
	if ok, err := VerifyTOTPCode(secret, "12345", now); err != nil || ok {
		t.Fatalf("expected non-6-digit code to be rejected")
	}
}

func TestRecoverySessionTokensAndAPIKeys(t *testing.T) {
	codes, hashes, err := GenerateRecoveryCodes()
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("unexpected counts: %d / %d", len(codes), len(hashes))
	}
	for i, code := range codes {
		if len(code) != 10 {
			t.Fatalf("code %d length = %d, want 10", i, len(code))
		}
		if got := HashRecoveryCode(" " + strings.ToLower(code) + " "); got != hashes[i] {
			t.Fatalf("HashRecoveryCode mismatch for %q", code)
		}
	}

	tok, tokHash, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken: %v", err)
	}
	if len(tok) != 43 || len(tokHash) != 64 || HashToken(tok) != tokHash {
		t.Fatalf("unexpected session token (%q, %q)", tok, tokHash)
	}

	key, prefix, keyHash, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	if !strings.HasPrefix(key, "sk-") || len(key) != 51 || prefix != key[:12] || HashToken(key) != keyHash {
		t.Fatalf("unexpected API key (%q, %q, %q)", key, prefix, keyHash)
	}
}
