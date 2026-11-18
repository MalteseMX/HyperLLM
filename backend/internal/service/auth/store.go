package auth

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// AuthAccount represents either an admin or user credential row for login/TOTP.
type AuthAccount struct {
	ID                   uuid.UUID
	Email                string
	DisplayName          *string
	Role                 string
	Status               domain.AccountStatus
	PasswordHash         string
	TOTPSecretCiphertext *string
	TOTPKeyVersion       *string
	TOTPEnabled          bool
	RecoveryCodes        []string
	FailedAttempts       int
	LockedUntil          *time.Time
}

// SessionInfo holds persisted session state joined with account status.
type SessionInfo struct {
	ID               uuid.UUID
	AccountID        uuid.UUID
	AccessTokenHash  string
	RefreshTokenHash string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	RevokedAt        *time.Time
	AccountStatus    domain.AccountStatus
}

// PrincipalStore abstracts Admin vs User auth table operations so both control
// planes share the exact same authentication state machine.
type PrincipalStore interface {
	Issuer() string
	WithinTx(ctx context.Context, fn func(qtx *sqlcdb.Queries) error) error

	GetAuthByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (AuthAccount, error)
	GetCredentialForUpdate(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) (AuthAccount, error)
	UpdateLoginFailure(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, failedAttempts int, lockedUntil *time.Time) error
	ResetLoginFailures(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) error
	SetTOTPSecret(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, ciphertext, keyVersion string) error
	EnableTOTP(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error
	UpdateRecoveryCodes(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error

	InsertSession(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error)
	GetSessionByRefreshHashForUpdate(ctx context.Context, q *sqlcdb.Queries, refreshHash string) (SessionInfo, error)
	RotateSession(ctx context.Context, q *sqlcdb.Queries, sessionID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error)
	RevokeSessionByAccessHash(ctx context.Context, accessHash string) error
}

// AdminPrincipalStore implements PrincipalStore over admin_account/credential/session.
type AdminPrincipalStore struct {
	tx       *postgres.TxManager
	accounts *postgres.AccountRepo
}

func NewAdminPrincipalStore(tx *postgres.TxManager, accounts *postgres.AccountRepo) *AdminPrincipalStore {
	return &AdminPrincipalStore{tx: tx, accounts: accounts}
}

func (s *AdminPrincipalStore) Issuer() string { return "HyperLLM Admin" }

func (s *AdminPrincipalStore) WithinTx(ctx context.Context, fn func(qtx *sqlcdb.Queries) error) error {
	return s.tx.WithinTx(ctx, fn)
}

func (s *AdminPrincipalStore) GetAuthByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (AuthAccount, error) {
	rec, err := s.accounts.GetAdminAuthByEmail(ctx, q, email)
	if err != nil {
		return AuthAccount{}, err
	}
	return AuthAccount{
		ID:                   rec.ID,
		Email:                rec.Email,
		DisplayName:          rec.DisplayName,
		Role:                 rec.Role,
		Status:               rec.Status,
		PasswordHash:         rec.PasswordHash,
		TOTPSecretCiphertext: rec.TOTPSecretCiphertext,
		TOTPKeyVersion:       rec.TOTPKeyVersion,
		TOTPEnabled:          rec.TOTPEnabled,
		RecoveryCodes:        rec.RecoveryCodes,
		FailedAttempts:       rec.FailedAttempts,
		LockedUntil:          rec.LockedUntil,
	}, nil
}

func (s *AdminPrincipalStore) GetCredentialForUpdate(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) (AuthAccount, error) {
	acc, err := s.accounts.GetAdminByID(ctx, q, accountID)
	if err != nil {
		return AuthAccount{}, err
	}
	cred, err := q.GetAdminCredentialForUpdate(ctx, accountID)
	if err != nil {
		return AuthAccount{}, postgres.MapError(err, "admin credential not found", "")
	}
	codes, err := unmarshalStringSlice(cred.RecoveryCodes)
	if err != nil {
		return AuthAccount{}, err
	}
	return AuthAccount{
		ID:                   acc.ID,
		Email:                acc.Email,
		DisplayName:          acc.DisplayName,
		Role:                 string(acc.Role),
		Status:               acc.Status,
		PasswordHash:         cred.PasswordHash,
		TOTPSecretCiphertext: cred.TotpSecretCiphertext,
		TOTPKeyVersion:       cred.TotpKeyVersion,
		TOTPEnabled:          cred.TotpEnabled,
		RecoveryCodes:        codes,
		FailedAttempts:       int(cred.FailedAttempts),
		LockedUntil:          cred.LockedUntil,
	}, nil
}

func (s *AdminPrincipalStore) UpdateLoginFailure(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, failedAttempts int, lockedUntil *time.Time) error {
	return q.UpdateAdminLoginFailure(ctx, sqlcdb.UpdateAdminLoginFailureParams{
		FailedAttempts: int32(failedAttempts),
		LockedUntil:    lockedUntil,
		AdminAccountID: accountID,
	})
}

func (s *AdminPrincipalStore) ResetLoginFailures(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) error {
	return q.ResetAdminLoginFailures(ctx, accountID)
}

func (s *AdminPrincipalStore) SetTOTPSecret(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, ciphertext, keyVersion string) error {
	return q.SetAdminTOTPSecret(ctx, sqlcdb.SetAdminTOTPSecretParams{
		TotpSecretCiphertext: &ciphertext,
		TotpKeyVersion:       &keyVersion,
		AdminAccountID:       accountID,
	})
}

func (s *AdminPrincipalStore) EnableTOTP(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return q.EnableAdminTOTP(ctx, sqlcdb.EnableAdminTOTPParams{
		RecoveryCodes:  raw,
		AdminAccountID: accountID,
	})
}

func (s *AdminPrincipalStore) UpdateRecoveryCodes(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return q.UpdateAdminRecoveryCodes(ctx, sqlcdb.UpdateAdminRecoveryCodesParams{
		RecoveryCodes:  raw,
		AdminAccountID: accountID,
	})
}

func (s *AdminPrincipalStore) InsertSession(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	row, err := q.InsertAdminSession(ctx, sqlcdb.InsertAdminSessionParams{
		AdminAccountID:   accountID,
		AccessTokenHash:  accessHash,
		RefreshTokenHash: refreshHash,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
	})
	if err != nil {
		return domain.Session{}, postgres.MapError(err, "", "")
	}
	return domain.Session{
		ID:               row.ID,
		AccountID:        row.AdminAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		CreatedAt:        row.CreatedAt,
		LastUsedAt:       row.LastUsedAt,
		RevokedAt:        row.RevokedAt,
	}, nil
}

func (s *AdminPrincipalStore) GetSessionByRefreshHashForUpdate(ctx context.Context, q *sqlcdb.Queries, refreshHash string) (SessionInfo, error) {
	row, err := q.GetAdminSessionByRefreshHashForUpdate(ctx, refreshHash)
	if err != nil {
		return SessionInfo{}, postgres.MapError(err, "invalid refresh token", "")
	}
	return SessionInfo{
		ID:               row.ID,
		AccountID:        row.AdminAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		RevokedAt:        row.RevokedAt,
		AccountStatus:    domain.AccountStatus(row.AccountStatus),
	}, nil
}

func (s *AdminPrincipalStore) RotateSession(ctx context.Context, q *sqlcdb.Queries, sessionID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	row, err := q.RotateAdminSession(ctx, sqlcdb.RotateAdminSessionParams{
		AccessTokenHash:  accessHash,
		RefreshTokenHash: refreshHash,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
		ID:               sessionID,
	})
	if err != nil {
		return domain.Session{}, postgres.MapError(err, "session not found", "")
	}
	return domain.Session{
		ID:               row.ID,
		AccountID:        row.AdminAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		CreatedAt:        row.CreatedAt,
		LastUsedAt:       row.LastUsedAt,
		RevokedAt:        row.RevokedAt,
	}, nil
}

func (s *AdminPrincipalStore) RevokeSessionByAccessHash(ctx context.Context, accessHash string) error {
	return s.tx.Queries().RevokeAdminSessionByAccessHash(ctx, accessHash)
}

// UserPrincipalStore implements PrincipalStore over user_account/credential/session.
type UserPrincipalStore struct {
	tx       *postgres.TxManager
	accounts *postgres.AccountRepo
}

func NewUserPrincipalStore(tx *postgres.TxManager, accounts *postgres.AccountRepo) *UserPrincipalStore {
	return &UserPrincipalStore{tx: tx, accounts: accounts}
}

func (s *UserPrincipalStore) Issuer() string { return "HyperLLM Console" }

func (s *UserPrincipalStore) WithinTx(ctx context.Context, fn func(qtx *sqlcdb.Queries) error) error {
	return s.tx.WithinTx(ctx, fn)
}

func (s *UserPrincipalStore) GetAuthByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (AuthAccount, error) {
	rec, err := s.accounts.GetUserAuthByEmail(ctx, q, email)
	if err != nil {
		return AuthAccount{}, err
	}
	return AuthAccount{
		ID:                   rec.ID,
		Email:                rec.Email,
		DisplayName:          rec.DisplayName,
		Status:               rec.Status,
		PasswordHash:         rec.PasswordHash,
		TOTPSecretCiphertext: rec.TOTPSecretCiphertext,
		TOTPKeyVersion:       rec.TOTPKeyVersion,
		TOTPEnabled:          rec.TOTPEnabled,
		RecoveryCodes:        rec.RecoveryCodes,
		FailedAttempts:       rec.FailedAttempts,
		LockedUntil:          rec.LockedUntil,
	}, nil
}

func (s *UserPrincipalStore) GetCredentialForUpdate(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) (AuthAccount, error) {
	acc, err := s.accounts.GetUserByID(ctx, q, accountID)
	if err != nil {
		return AuthAccount{}, err
	}
	cred, err := q.GetUserCredentialForUpdate(ctx, accountID)
	if err != nil {
		return AuthAccount{}, postgres.MapError(err, "user credential not found", "")
	}
	codes, err := unmarshalStringSlice(cred.RecoveryCodes)
	if err != nil {
		return AuthAccount{}, err
	}
	return AuthAccount{
		ID:                   acc.ID,
		Email:                acc.Email,
		DisplayName:          acc.DisplayName,
		Status:               acc.Status,
		PasswordHash:         cred.PasswordHash,
		TOTPSecretCiphertext: cred.TotpSecretCiphertext,
		TOTPKeyVersion:       cred.TotpKeyVersion,
		TOTPEnabled:          cred.TotpEnabled,
		RecoveryCodes:        codes,
		FailedAttempts:       int(cred.FailedAttempts),
		LockedUntil:          cred.LockedUntil,
	}, nil
}

func (s *UserPrincipalStore) UpdateLoginFailure(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, failedAttempts int, lockedUntil *time.Time) error {
	return q.UpdateUserLoginFailure(ctx, sqlcdb.UpdateUserLoginFailureParams{
		FailedAttempts: int32(failedAttempts),
		LockedUntil:    lockedUntil,
		UserAccountID:  accountID,
	})
}

func (s *UserPrincipalStore) ResetLoginFailures(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID) error {
	return q.ResetUserLoginFailures(ctx, accountID)
}

func (s *UserPrincipalStore) SetTOTPSecret(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, ciphertext, keyVersion string) error {
	return q.SetUserTOTPSecret(ctx, sqlcdb.SetUserTOTPSecretParams{
		TotpSecretCiphertext: &ciphertext,
		TotpKeyVersion:       &keyVersion,
		UserAccountID:        accountID,
	})
}

func (s *UserPrincipalStore) EnableTOTP(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return q.EnableUserTOTP(ctx, sqlcdb.EnableUserTOTPParams{
		RecoveryCodes: raw,
		UserAccountID: accountID,
	})
}

func (s *UserPrincipalStore) UpdateRecoveryCodes(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return q.UpdateUserRecoveryCodes(ctx, sqlcdb.UpdateUserRecoveryCodesParams{
		RecoveryCodes: raw,
		UserAccountID: accountID,
	})
}

func (s *UserPrincipalStore) InsertSession(ctx context.Context, q *sqlcdb.Queries, accountID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	row, err := q.InsertUserSession(ctx, sqlcdb.InsertUserSessionParams{
		UserAccountID:    accountID,
		AccessTokenHash:  accessHash,
		RefreshTokenHash: refreshHash,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
	})
	if err != nil {
		return domain.Session{}, postgres.MapError(err, "", "")
	}
	return domain.Session{
		ID:               row.ID,
		AccountID:        row.UserAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		CreatedAt:        row.CreatedAt,
		LastUsedAt:       row.LastUsedAt,
		RevokedAt:        row.RevokedAt,
	}, nil
}

func (s *UserPrincipalStore) GetSessionByRefreshHashForUpdate(ctx context.Context, q *sqlcdb.Queries, refreshHash string) (SessionInfo, error) {
	row, err := q.GetUserSessionByRefreshHashForUpdate(ctx, refreshHash)
	if err != nil {
		return SessionInfo{}, postgres.MapError(err, "invalid refresh token", "")
	}
	return SessionInfo{
		ID:               row.ID,
		AccountID:        row.UserAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		RevokedAt:        row.RevokedAt,
		AccountStatus:    domain.AccountStatus(row.AccountStatus),
	}, nil
}

func (s *UserPrincipalStore) RotateSession(ctx context.Context, q *sqlcdb.Queries, sessionID uuid.UUID, accessHash, refreshHash string, accessExp, refreshExp time.Time) (domain.Session, error) {
	row, err := q.RotateUserSession(ctx, sqlcdb.RotateUserSessionParams{
		AccessTokenHash:  accessHash,
		RefreshTokenHash: refreshHash,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
		ID:               sessionID,
	})
	if err != nil {
		return domain.Session{}, postgres.MapError(err, "session not found", "")
	}
	return domain.Session{
		ID:               row.ID,
		AccountID:        row.UserAccountID,
		AccessTokenHash:  row.AccessTokenHash,
		RefreshTokenHash: row.RefreshTokenHash,
		AccessExpiresAt:  row.AccessExpiresAt,
		RefreshExpiresAt: row.RefreshExpiresAt,
		CreatedAt:        row.CreatedAt,
		LastUsedAt:       row.LastUsedAt,
		RevokedAt:        row.RevokedAt,
	}, nil
}

func (s *UserPrincipalStore) RevokeSessionByAccessHash(ctx context.Context, accessHash string) error {
	return s.tx.Queries().RevokeUserSessionByAccessHash(ctx, accessHash)
}

func unmarshalStringSlice(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
