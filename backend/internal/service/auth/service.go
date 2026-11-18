package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

const (
	DefaultAccessTTL         = 15 * time.Minute
	DefaultRefreshTTL        = 7 * 24 * time.Hour
	DefaultMaxFailedAttempts = 5
	DefaultLockDuration      = 15 * time.Minute
)

// Config tunes session TTLs and brute-force lockout behavior.
type Config struct {
	AccessTTL         time.Duration
	RefreshTTL        time.Duration
	MaxFailedAttempts int
	LockDuration      time.Duration
	Now               func() time.Time
}

// TokenPair represents issued control-plane credentials.
type TokenPair struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

// TOTPSetup holds newly generated TOTP setup material.
type TOTPSetup struct {
	Secret     string
	OTPAuthURI string
}

// LoginInput captures login credentials and optional second factor.
type LoginInput struct {
	Email        string
	Password     string
	TOTPCode     string
	RecoveryCode string
}

// Service implements shared control-plane login, session rotation, TOTP, and recovery codes.
type Service struct {
	store  PrincipalStore
	hasher *crypto.PasswordHasher
	cipher *crypto.CredentialCipher
	cfg    Config
}

func NewService(store PrincipalStore, hasher *crypto.PasswordHasher, cipher *crypto.CredentialCipher, cfg Config) *Service {
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = DefaultAccessTTL
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = DefaultRefreshTTL
	}
	if cfg.MaxFailedAttempts <= 0 {
		cfg.MaxFailedAttempts = DefaultMaxFailedAttempts
	}
	if cfg.LockDuration <= 0 {
		cfg.LockDuration = DefaultLockDuration
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:  store,
		hasher: hasher,
		cipher: cipher,
		cfg:    cfg,
	}
}

func (s *Service) Login(ctx context.Context, in LoginInput) (TokenPair, error) {
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return TokenPair{}, domain.NewError(domain.ErrUnauthenticated, "invalid email or password")
	}
	if in.Password == "" {
		return TokenPair{}, domain.NewError(domain.ErrUnauthenticated, "invalid email or password")
	}

	now := s.cfg.Now()
	var tokens TokenPair
	var authErr error

	txErr := s.store.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		acc, getErr := s.store.GetAuthByEmail(ctx, qtx, email)
		if getErr != nil {
			if errors.Is(getErr, domain.ErrNotFound) {
				authErr = domain.NewError(domain.ErrUnauthenticated, "invalid email or password")
				return nil
			}
			return getErr
		}

		if acc.Status != domain.AccountStatusActive {
			authErr = domain.NewError(domain.ErrUnauthenticated, "account is not active")
			return nil
		}
		if acc.LockedUntil != nil && acc.LockedUntil.After(now) {
			authErr = domain.NewError(domain.ErrUnauthenticated, "account is temporarily locked")
			return nil
		}

		ok, verErr := s.hasher.Verify(in.Password, acc.PasswordHash)
		if verErr != nil || !ok {
			authErr = domain.NewError(domain.ErrUnauthenticated, "invalid email or password")
			return s.recordFailure(ctx, qtx, acc, now)
		}

		if acc.TOTPEnabled {
			totpCode := strings.TrimSpace(in.TOTPCode)
			recoveryCode := strings.TrimSpace(in.RecoveryCode)
			if totpCode == "" && recoveryCode == "" {
				// Valid primary credentials without 2FA -> 428, do NOT increment failed_attempts.
				authErr = domain.NewError(domain.ErrSecondFactorRequired, "second factor verification is required")
				return nil
			}

			if totpCode != "" {
				if acc.TOTPSecretCiphertext == nil || acc.TOTPKeyVersion == nil {
					return domain.NewError(domain.ErrServiceUnavailable, "totp secret unavailable")
				}
				secret, decErr := s.cipher.Decrypt(*acc.TOTPSecretCiphertext, *acc.TOTPKeyVersion)
				if decErr != nil {
					return decErr
				}
				validTOTP, totpErr := crypto.VerifyTOTPCode(secret, totpCode, now)
				if totpErr != nil || !validTOTP {
					authErr = domain.NewError(domain.ErrUnauthenticated, "invalid verification code")
					return s.recordFailure(ctx, qtx, acc, now)
				}
			} else {
				remaining, matched := consumeRecoveryCode(acc.RecoveryCodes, recoveryCode)
				if !matched {
					authErr = domain.NewError(domain.ErrUnauthenticated, "invalid recovery code")
					return s.recordFailure(ctx, qtx, acc, now)
				}
				if updErr := s.store.UpdateRecoveryCodes(ctx, qtx, acc.ID, remaining); updErr != nil {
					return updErr
				}
			}
		}

		if acc.FailedAttempts > 0 || acc.LockedUntil != nil {
			if resetErr := s.store.ResetLoginFailures(ctx, qtx, acc.ID); resetErr != nil {
				return resetErr
			}
		}

		pair, sessErr := s.issueSession(ctx, qtx, acc.ID, now)
		if sessErr != nil {
			return sessErr
		}
		tokens = pair
		return nil
	})
	if txErr != nil {
		return TokenPair{}, txErr
	}
	if authErr != nil {
		return TokenPair{}, authErr
	}
	return tokens, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	trimmed := strings.TrimSpace(refreshToken)
	if trimmed == "" {
		return TokenPair{}, domain.NewError(domain.ErrUnauthenticated, "refresh token is required")
	}

	now := s.cfg.Now()
	refreshHash := crypto.HashToken(trimmed)
	var out TokenPair

	err := s.store.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		sess, getErr := s.store.GetSessionByRefreshHashForUpdate(ctx, qtx, refreshHash)
		if getErr != nil {
			if errors.Is(getErr, domain.ErrNotFound) {
				return domain.NewError(domain.ErrUnauthenticated, "invalid refresh token")
			}
			return getErr
		}
		if sess.RevokedAt != nil || !sess.RefreshExpiresAt.After(now) || sess.AccountStatus != domain.AccountStatusActive {
			return domain.NewError(domain.ErrUnauthenticated, "refresh token expired or revoked")
		}

		accessPlain, accessHash, err := crypto.GenerateSessionToken()
		if err != nil {
			return err
		}
		refreshPlain, newRefreshHash, err := crypto.GenerateSessionToken()
		if err != nil {
			return err
		}
		accessExp := now.Add(s.cfg.AccessTTL)
		refreshExp := now.Add(s.cfg.RefreshTTL)

		if _, err := s.store.RotateSession(ctx, qtx, sess.ID, accessHash, newRefreshHash, accessExp, refreshExp); err != nil {
			return err
		}
		out = TokenPair{
			AccessToken:      accessPlain,
			RefreshToken:     refreshPlain,
			AccessExpiresAt:  accessExp,
			RefreshExpiresAt: refreshExp,
		}
		return nil
	})
	if err != nil {
		return TokenPair{}, err
	}
	return out, nil
}

func (s *Service) Logout(ctx context.Context, accessToken string) error {
	trimmed := strings.TrimSpace(accessToken)
	if trimmed == "" {
		return domain.NewError(domain.ErrUnauthenticated, "access token is required")
	}
	return s.store.RevokeSessionByAccessHash(ctx, crypto.HashToken(trimmed))
}

func (s *Service) SetupTOTP(ctx context.Context, accountID uuid.UUID) (TOTPSetup, error) {
	if !s.cipher.Configured() {
		return TOTPSetup{}, crypto.ErrCipherUnavailable
	}

	var out TOTPSetup
	err := s.store.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		acc, err := s.store.GetCredentialForUpdate(ctx, qtx, accountID)
		if err != nil {
			return err
		}
		if acc.TOTPEnabled {
			return domain.NewError(domain.ErrConflict, "totp is already enabled")
		}
		secret, err := crypto.GenerateTOTPSecret()
		if err != nil {
			return err
		}
		ciphertext, keyVer, err := s.cipher.Encrypt(secret)
		if err != nil {
			return err
		}
		if err := s.store.SetTOTPSecret(ctx, qtx, accountID, ciphertext, keyVer); err != nil {
			return err
		}
		out = TOTPSetup{
			Secret:     secret,
			OTPAuthURI: crypto.FormatOTPAuthURI(s.store.Issuer(), acc.Email, secret),
		}
		return nil
	})
	if err != nil {
		return TOTPSetup{}, err
	}
	return out, nil
}

func (s *Service) ConfirmTOTP(ctx context.Context, accountID uuid.UUID, code string) ([]string, error) {
	if !s.cipher.Configured() {
		return nil, crypto.ErrCipherUnavailable
	}

	now := s.cfg.Now()
	var recoveryCodes []string
	err := s.store.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		acc, err := s.store.GetCredentialForUpdate(ctx, qtx, accountID)
		if err != nil {
			return err
		}
		if acc.TOTPEnabled {
			return domain.NewError(domain.ErrConflict, "totp is already enabled")
		}
		if acc.TOTPSecretCiphertext == nil || acc.TOTPKeyVersion == nil {
			return domain.NewError(domain.ErrValidation, "totp setup has not been initialized")
		}

		secret, err := s.cipher.Decrypt(*acc.TOTPSecretCiphertext, *acc.TOTPKeyVersion)
		if err != nil {
			return err
		}
		valid, err := crypto.VerifyTOTPCode(secret, strings.TrimSpace(code), now)
		if err != nil || !valid {
			return domain.NewError(domain.ErrUnauthenticated, "invalid totp verification code")
		}

		codes, hashes, err := crypto.GenerateRecoveryCodes()
		if err != nil {
			return err
		}
		if err := s.store.EnableTOTP(ctx, qtx, accountID, hashes); err != nil {
			return err
		}
		recoveryCodes = codes
		return nil
	})
	if err != nil {
		return nil, err
	}
	return recoveryCodes, nil
}

func (s *Service) RegenerateRecoveryCodes(ctx context.Context, accountID uuid.UUID) ([]string, error) {
	var recoveryCodes []string
	err := s.store.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		acc, err := s.store.GetCredentialForUpdate(ctx, qtx, accountID)
		if err != nil {
			return err
		}
		if !acc.TOTPEnabled {
			return domain.NewError(domain.ErrConflict, "totp must be enabled before regenerating recovery codes")
		}
		codes, hashes, err := crypto.GenerateRecoveryCodes()
		if err != nil {
			return err
		}
		if err := s.store.UpdateRecoveryCodes(ctx, qtx, accountID, hashes); err != nil {
			return err
		}
		recoveryCodes = codes
		return nil
	})
	if err != nil {
		return nil, err
	}
	return recoveryCodes, nil
}

// AuthenticateAdmin validates a Bearer access token against admin_session.
func AuthenticateAdmin(ctx context.Context, accounts *postgres.AccountRepo, accessToken string, now time.Time) (domain.AdminAccount, error) {
	trimmed := strings.TrimSpace(accessToken)
	if trimmed == "" {
		return domain.AdminAccount{}, domain.NewError(domain.ErrUnauthenticated, "missing access token")
	}
	sess, err := accounts.GetAdminSessionByAccessHash(ctx, crypto.HashToken(trimmed))
	if err != nil {
		return domain.AdminAccount{}, domain.NewError(domain.ErrUnauthenticated, "invalid access token")
	}
	if sess.Session.RevokedAt != nil || !sess.Session.AccessExpiresAt.After(now) || sess.Account.Status != domain.AccountStatusActive {
		return domain.AdminAccount{}, domain.NewError(domain.ErrUnauthenticated, "session expired or revoked")
	}
	return sess.Account, nil
}

// AuthenticateUser validates a Bearer access token against user_session.
func AuthenticateUser(ctx context.Context, accounts *postgres.AccountRepo, accessToken string, now time.Time) (domain.UserAccount, error) {
	trimmed := strings.TrimSpace(accessToken)
	if trimmed == "" {
		return domain.UserAccount{}, domain.NewError(domain.ErrUnauthenticated, "missing access token")
	}
	sess, err := accounts.GetUserSessionByAccessHash(ctx, crypto.HashToken(trimmed))
	if err != nil {
		return domain.UserAccount{}, domain.NewError(domain.ErrUnauthenticated, "invalid access token")
	}
	if sess.Session.RevokedAt != nil || !sess.Session.AccessExpiresAt.After(now) || sess.Account.Status != domain.AccountStatusActive {
		return domain.UserAccount{}, domain.NewError(domain.ErrUnauthenticated, "session expired or revoked")
	}
	return sess.Account, nil
}

// BootstrapSuperAdmin idempotently creates the initial super_admin account when
// both email and password are provided via environment configuration.
func BootstrapSuperAdmin(ctx context.Context, tx *postgres.TxManager, accounts *postgres.AccountRepo, hasher *crypto.PasswordHasher, rawEmail, password string) error {
	if strings.TrimSpace(rawEmail) == "" || password == "" {
		return nil
	}
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	return tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		_, getErr := accounts.GetAdminByEmail(ctx, qtx, email)
		if getErr == nil {
			return nil
		}
		if !errors.Is(getErr, domain.ErrNotFound) {
			return getErr
		}
		hash, hashErr := hasher.Hash(password)
		if hashErr != nil {
			return hashErr
		}
		_, createErr := accounts.CreateAdmin(ctx, qtx, email, nil, domain.AdminRoleSuperAdmin, hash)
		if errors.Is(createErr, domain.ErrConflict) {
			return nil
		}
		return createErr
	})
}

func (s *Service) recordFailure(ctx context.Context, qtx *sqlcdb.Queries, acc AuthAccount, now time.Time) error {
	nextAttempts := acc.FailedAttempts + 1
	var lockedUntil *time.Time
	if nextAttempts >= s.cfg.MaxFailedAttempts {
		t := now.Add(s.cfg.LockDuration)
		lockedUntil = &t
	}
	return s.store.UpdateLoginFailure(ctx, qtx, acc.ID, nextAttempts, lockedUntil)
}

func (s *Service) issueSession(ctx context.Context, qtx *sqlcdb.Queries, accountID uuid.UUID, now time.Time) (TokenPair, error) {
	accessPlain, accessHash, err := crypto.GenerateSessionToken()
	if err != nil {
		return TokenPair{}, err
	}
	refreshPlain, refreshHash, err := crypto.GenerateSessionToken()
	if err != nil {
		return TokenPair{}, err
	}
	accessExp := now.Add(s.cfg.AccessTTL)
	refreshExp := now.Add(s.cfg.RefreshTTL)

	if _, err := s.store.InsertSession(ctx, qtx, accountID, accessHash, refreshHash, accessExp, refreshExp); err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:      accessPlain,
		RefreshToken:     refreshPlain,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
	}, nil
}

func consumeRecoveryCode(storedHashes []string, rawInput string) ([]string, bool) {
	targetHash := crypto.HashRecoveryCode(rawInput)
	for i, h := range storedHashes {
		if h == targetHash {
			next := make([]string, 0, len(storedHashes)-1)
			next = append(next, storedHashes[:i]...)
			next = append(next, storedHashes[i+1:]...)
			return next, true
		}
	}
	return storedHashes, false
}
