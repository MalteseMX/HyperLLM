package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

type memoryPrincipalStore struct {
	account  AuthAccount
	sessions map[uuid.UUID]SessionInfo
}

func newMemoryPrincipalStore(email, passwordHash string) *memoryPrincipalStore {
	return &memoryPrincipalStore{
		account: AuthAccount{
			ID:           uuid.New(),
			Email:        email,
			Status:       domain.AccountStatusActive,
			PasswordHash: passwordHash,
		},
		sessions: make(map[uuid.UUID]SessionInfo),
	}
}

func (m *memoryPrincipalStore) Issuer() string { return "HyperLLM Test" }

func (m *memoryPrincipalStore) WithinTx(_ context.Context, fn func(*sqlcdb.Queries) error) error {
	return fn(nil)
}

func (m *memoryPrincipalStore) GetAuthByEmail(_ context.Context, _ *sqlcdb.Queries, email string) (AuthAccount, error) {
	if email != m.account.Email {
		return AuthAccount{}, domain.NewError(domain.ErrNotFound, "not found")
	}
	return m.account, nil
}

func (m *memoryPrincipalStore) GetCredentialForUpdate(_ context.Context, _ *sqlcdb.Queries, id uuid.UUID) (AuthAccount, error) {
	if id != m.account.ID {
		return AuthAccount{}, domain.NewError(domain.ErrNotFound, "not found")
	}
	return m.account, nil
}

func (m *memoryPrincipalStore) UpdateLoginFailure(_ context.Context, _ *sqlcdb.Queries, _ uuid.UUID, failed int, lockedUntil *time.Time) error {
	m.account.FailedAttempts = failed
	m.account.LockedUntil = lockedUntil
	return nil
}

func (m *memoryPrincipalStore) ResetLoginFailures(_ context.Context, _ *sqlcdb.Queries, _ uuid.UUID) error {
	m.account.FailedAttempts = 0
	m.account.LockedUntil = nil
	return nil
}

func (m *memoryPrincipalStore) SetTOTPSecret(_ context.Context, _ *sqlcdb.Queries, _ uuid.UUID, ct, ver string) error {
	m.account.TOTPSecretCiphertext = &ct
	m.account.TOTPKeyVersion = &ver
	m.account.TOTPEnabled = false
	return nil
}

func (m *memoryPrincipalStore) EnableTOTP(_ context.Context, _ *sqlcdb.Queries, _ uuid.UUID, hashes []string) error {
	m.account.TOTPEnabled = true
	m.account.RecoveryCodes = hashes
	return nil
}

func (m *memoryPrincipalStore) UpdateRecoveryCodes(_ context.Context, _ *sqlcdb.Queries, _ uuid.UUID, hashes []string) error {
	m.account.RecoveryCodes = hashes
	return nil
}

func (m *memoryPrincipalStore) InsertSession(_ context.Context, _ *sqlcdb.Queries, accountID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	id := uuid.New()
	m.sessions[id] = SessionInfo{
		ID:               id,
		AccountID:        accountID,
		AccessTokenHash:  accessHash,
		RefreshTokenHash: refreshHash,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
		AccountStatus:    m.account.Status,
	}
	return domain.Session{ID: id, AccountID: accountID}, nil
}

func (m *memoryPrincipalStore) GetSessionByRefreshHashForUpdate(_ context.Context, _ *sqlcdb.Queries, refreshHash string) (SessionInfo, error) {
	for _, s := range m.sessions {
		if s.RefreshTokenHash == refreshHash {
			return s, nil
		}
	}
	return SessionInfo{}, domain.NewError(domain.ErrNotFound, "not found")
}

func (m *memoryPrincipalStore) RotateSession(_ context.Context, _ *sqlcdb.Queries, id uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	s := m.sessions[id]
	s.AccessTokenHash = accessHash
	s.RefreshTokenHash = refreshHash
	s.AccessExpiresAt = accessExp
	s.RefreshExpiresAt = refreshExp
	m.sessions[id] = s
	return domain.Session{ID: id, AccountID: s.AccountID}, nil
}

func (m *memoryPrincipalStore) RevokeSessionByAccessHash(_ context.Context, accessHash string) error {
	now := time.Now().UTC()
	for id, s := range m.sessions {
		if s.AccessTokenHash == accessHash {
			s.RevokedAt = &now
			m.sessions[id] = s
		}
	}
	return nil
}

func newTestCipher(t *testing.T) *crypto.CredentialCipher {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	c, err := crypto.NewCredentialCipher("v1", base64.StdEncoding.EncodeToString(key), "")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAuthStateMachine428LockoutRecoveryAndRefreshRotation(t *testing.T) {
	hasher := crypto.NewPasswordHasher()
	pwHash, err := hasher.Hash("super-secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0).UTC()
	store := newMemoryPrincipalStore("user@example.com", pwHash)
	svc := NewService(store, hasher, newTestCipher(t), Config{
		MaxFailedAttempts: 2,
		LockDuration:      15 * time.Minute,
		Now:               func() time.Time { return now },
	})

	// 1. Setup and confirm TOTP
	setup, err := svc.SetupTOTP(context.Background(), store.account.ID)
	if err != nil {
		t.Fatalf("SetupTOTP: %v", err)
	}
	code, err := crypto.GenerateTOTPCode(setup.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	recoveryCodes, err := svc.ConfirmTOTP(context.Background(), store.account.ID, code)
	if err != nil || len(recoveryCodes) != 10 {
		t.Fatalf("ConfirmTOTP = (%d codes, %v)", len(recoveryCodes), err)
	}

	// 2. Password without 2FA -> 428 second_factor_required (does NOT increment failed_attempts)
	if _, err := svc.Login(context.Background(), LoginInput{
		Email:    "USER@example.com",
		Password: "super-secret-pass",
	}); !errors.Is(err, domain.ErrSecondFactorRequired) {
		t.Fatalf("expected ErrSecondFactorRequired, got %v", err)
	}
	if store.account.FailedAttempts != 0 || len(store.sessions) != 0 {
		t.Fatalf("428 should not mutate failed_attempts or sessions: failed=%d sessions=%d", store.account.FailedAttempts, len(store.sessions))
	}

	// 3. Single-use recovery code login + second attempt with same recovery code increments failure
	pair, err := svc.Login(context.Background(), LoginInput{
		Email:        "user@example.com",
		Password:     "super-secret-pass",
		RecoveryCode: recoveryCodes[0],
	})
	if err != nil || pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("recovery login failed: %v", err)
	}
	if len(store.account.RecoveryCodes) != 9 {
		t.Fatalf("expected 9 recovery codes left, got %d", len(store.account.RecoveryCodes))
	}

	// Reuse consumed recovery code -> fails and increments attempts (1), second bad attempt locks (2).
	if _, err := svc.Login(context.Background(), LoginInput{
		Email:        "user@example.com",
		Password:     "super-secret-pass",
		RecoveryCode: recoveryCodes[0],
	}); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated on reused recovery code, got %v", err)
	}
	if _, err := svc.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "wrong",
	}); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated on wrong password, got %v", err)
	}
	if store.account.LockedUntil == nil {
		t.Fatal("expected account locked after 2 failed attempts")
	}

	// 4. Refresh rotation invalidates old refresh token
	rotated, err := svc.Refresh(context.Background(), pair.RefreshToken)
	if err != nil || rotated.RefreshToken == pair.RefreshToken {
		t.Fatalf("Refresh rotation failed: (%+v, %v)", rotated, err)
	}
	if _, err := svc.Refresh(context.Background(), pair.RefreshToken); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("expected reused old refresh token to be rejected, got %v", err)
	}
}
