package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// AuthAccountRecord contains joined account + credential state for authentication.
type AuthAccountRecord struct {
	ID                   uuid.UUID
	Email                string
	DisplayName          *string
	Role                 string
	Status               domain.AccountStatus
	CreatedAt            time.Time
	UpdatedAt            time.Time
	PasswordHash         string
	TOTPSecretCiphertext *string
	TOTPKeyVersion       *string
	TOTPEnabled          bool
	RecoveryCodes        []string
	FailedAttempts       int
	LockedUntil          *time.Time
}

// SessionWithAdmin holds an admin session and joined account view.
type SessionWithAdmin struct {
	Session domain.Session
	Account domain.AdminAccount
}

// SessionWithUser holds a user session and joined account view.
type SessionWithUser struct {
	Session domain.Session
	Account domain.UserAccount
}

// AccountRepo persists admin/user accounts, credentials, and sessions.
type AccountRepo struct {
	tx *TxManager
}

func NewAccountRepo(tx *TxManager) *AccountRepo {
	return &AccountRepo{tx: tx}
}

func (r *AccountRepo) CreateAdmin(ctx context.Context, q *sqlcdb.Queries, email string, displayName *string, role domain.AdminRole, passwordHash string) (domain.AdminAccount, error) {
	acc, err := q.CreateAdminAccount(ctx, sqlcdb.CreateAdminAccountParams{
		Email:       email,
		DisplayName: displayName,
		Role:        string(role),
	})
	if err != nil {
		return domain.AdminAccount{}, MapError(err, "", "admin email already exists")
	}
	if err := q.InsertAdminCredential(ctx, sqlcdb.InsertAdminCredentialParams{
		AdminAccountID: acc.ID,
		PasswordHash:   passwordHash,
	}); err != nil {
		return domain.AdminAccount{}, MapError(err, "", "")
	}
	return domain.AdminAccount{
		ID:          acc.ID,
		Email:       acc.Email,
		DisplayName: acc.DisplayName,
		Role:        domain.AdminRole(acc.Role),
		Status:      domain.AccountStatus(acc.Status),
		TOTPEnabled: false,
		CreatedAt:   acc.CreatedAt,
		UpdatedAt:   acc.UpdatedAt,
	}, nil
}

func (r *AccountRepo) GetAdminByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.AdminAccount, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetAdminAccountByID(ctx, id)
	if err != nil {
		return domain.AdminAccount{}, MapError(err, "admin account not found", "")
	}
	return domain.AdminAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Role:        domain.AdminRole(row.Role),
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: row.TotpEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *AccountRepo) GetAdminByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (domain.AdminAccount, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetAdminAccountByEmail(ctx, email)
	if err != nil {
		return domain.AdminAccount{}, MapError(err, "admin account not found", "")
	}
	return domain.AdminAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Role:        domain.AdminRole(row.Role),
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: row.TotpEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *AccountRepo) ListAdmins(ctx context.Context, limit, offset int) ([]domain.AdminAccount, bool, error) {
	rows, err := r.tx.Queries().ListAdminAccounts(ctx, sqlcdb.ListAdminAccountsParams{
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]domain.AdminAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.AdminAccount{
			ID:          row.ID,
			Email:       row.Email,
			DisplayName: row.DisplayName,
			Role:        domain.AdminRole(row.Role),
			Status:      domain.AccountStatus(row.Status),
			TOTPEnabled: row.TotpEnabled,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return out, hasMore, nil
}

func (r *AccountRepo) UpdateAdmin(ctx context.Context, q *sqlcdb.Queries, acc domain.AdminAccount) (domain.AdminAccount, error) {
	row, err := q.UpdateAdminAccount(ctx, sqlcdb.UpdateAdminAccountParams{
		Email:       acc.Email,
		DisplayName: acc.DisplayName,
		Role:        string(acc.Role),
		Status:      string(acc.Status),
		ID:          acc.ID,
	})
	if err != nil {
		return domain.AdminAccount{}, MapError(err, "admin account not found", "admin email already exists")
	}
	return domain.AdminAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Role:        domain.AdminRole(row.Role),
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: acc.TOTPEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *AccountRepo) LockActiveSuperAdmins(ctx context.Context, q *sqlcdb.Queries) ([]uuid.UUID, error) {
	ids, err := q.LockActiveSuperAdmins(ctx)
	return ids, MapError(err, "", "")
}

func (r *AccountRepo) CreateUser(ctx context.Context, q *sqlcdb.Queries, email string, displayName *string, passwordHash string) (domain.UserAccount, error) {
	acc, err := q.CreateUserAccount(ctx, sqlcdb.CreateUserAccountParams{
		Email:       email,
		DisplayName: displayName,
	})
	if err != nil {
		return domain.UserAccount{}, MapError(err, "", "user email already exists")
	}
	if err := q.InsertUserCredential(ctx, sqlcdb.InsertUserCredentialParams{
		UserAccountID: acc.ID,
		PasswordHash:  passwordHash,
	}); err != nil {
		return domain.UserAccount{}, MapError(err, "", "")
	}
	return domain.UserAccount{
		ID:          acc.ID,
		Email:       acc.Email,
		DisplayName: acc.DisplayName,
		Status:      domain.AccountStatus(acc.Status),
		TOTPEnabled: false,
		CreatedAt:   acc.CreatedAt,
		UpdatedAt:   acc.UpdatedAt,
	}, nil
}

func (r *AccountRepo) GetUserByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.UserAccount, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetUserAccountByID(ctx, id)
	if err != nil {
		return domain.UserAccount{}, MapError(err, "user account not found", "")
	}
	return domain.UserAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: row.TotpEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *AccountRepo) GetUserByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (domain.UserAccount, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetUserAccountByEmail(ctx, email)
	if err != nil {
		return domain.UserAccount{}, MapError(err, "user account not found", "")
	}
	return domain.UserAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: row.TotpEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (r *AccountRepo) ListUsers(ctx context.Context, limit, offset int) ([]domain.UserAccount, bool, error) {
	rows, err := r.tx.Queries().ListUserAccounts(ctx, sqlcdb.ListUserAccountsParams{
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]domain.UserAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.UserAccount{
			ID:          row.ID,
			Email:       row.Email,
			DisplayName: row.DisplayName,
			Status:      domain.AccountStatus(row.Status),
			TOTPEnabled: row.TotpEnabled,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return out, hasMore, nil
}

func (r *AccountRepo) UpdateUser(ctx context.Context, q *sqlcdb.Queries, acc domain.UserAccount) (domain.UserAccount, error) {
	row, err := q.UpdateUserAccount(ctx, sqlcdb.UpdateUserAccountParams{
		Email:       acc.Email,
		DisplayName: acc.DisplayName,
		Status:      string(acc.Status),
		ID:          acc.ID,
	})
	if err != nil {
		return domain.UserAccount{}, MapError(err, "user account not found", "user email already exists")
	}
	return domain.UserAccount{
		ID:          row.ID,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		Status:      domain.AccountStatus(row.Status),
		TOTPEnabled: acc.TOTPEnabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

// GetAdminAuthByEmail loads and locks admin credential row for login.
func (r *AccountRepo) GetAdminAuthByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (AuthAccountRecord, error) {
	row, err := q.GetAdminAuthByEmail(ctx, email)
	if err != nil {
		return AuthAccountRecord{}, MapError(err, "invalid credentials", "")
	}
	codes, err := decodeRecoveryCodes(row.RecoveryCodes)
	if err != nil {
		return AuthAccountRecord{}, err
	}
	return AuthAccountRecord{
		ID:                   row.ID,
		Email:                row.Email,
		DisplayName:          row.DisplayName,
		Role:                 row.Role,
		Status:               domain.AccountStatus(row.Status),
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
		PasswordHash:         row.PasswordHash,
		TOTPSecretCiphertext: row.TotpSecretCiphertext,
		TOTPKeyVersion:       row.TotpKeyVersion,
		TOTPEnabled:          row.TotpEnabled,
		RecoveryCodes:        codes,
		FailedAttempts:       int(row.FailedAttempts),
		LockedUntil:          row.LockedUntil,
	}, nil
}

// GetUserAuthByEmail loads and locks user credential row for login.
func (r *AccountRepo) GetUserAuthByEmail(ctx context.Context, q *sqlcdb.Queries, email string) (AuthAccountRecord, error) {
	row, err := q.GetUserAuthByEmail(ctx, email)
	if err != nil {
		return AuthAccountRecord{}, MapError(err, "invalid credentials", "")
	}
	codes, err := decodeRecoveryCodes(row.RecoveryCodes)
	if err != nil {
		return AuthAccountRecord{}, err
	}
	return AuthAccountRecord{
		ID:                   row.ID,
		Email:                row.Email,
		DisplayName:          row.DisplayName,
		Status:               domain.AccountStatus(row.Status),
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
		PasswordHash:         row.PasswordHash,
		TOTPSecretCiphertext: row.TotpSecretCiphertext,
		TOTPKeyVersion:       row.TotpKeyVersion,
		TOTPEnabled:          row.TotpEnabled,
		RecoveryCodes:        codes,
		FailedAttempts:       int(row.FailedAttempts),
		LockedUntil:          row.LockedUntil,
	}, nil
}

func (r *AccountRepo) GetAdminSessionByAccessHash(ctx context.Context, hash string) (SessionWithAdmin, error) {
	row, err := r.tx.Queries().GetAdminSessionByAccessHash(ctx, hash)
	if err != nil {
		return SessionWithAdmin{}, MapError(err, "session not found", "")
	}
	return SessionWithAdmin{
		Session: domain.Session{
			ID:               row.ID,
			AccountID:        row.AdminAccountID,
			AccessTokenHash:  row.AccessTokenHash,
			RefreshTokenHash: row.RefreshTokenHash,
			AccessExpiresAt:  row.AccessExpiresAt,
			RefreshExpiresAt: row.RefreshExpiresAt,
			CreatedAt:        row.CreatedAt,
			LastUsedAt:       row.LastUsedAt,
			RevokedAt:        row.RevokedAt,
		},
		Account: domain.AdminAccount{
			ID:          row.AdminAccountID,
			Email:       row.Email,
			DisplayName: row.DisplayName,
			Role:        domain.AdminRole(row.Role),
			Status:      domain.AccountStatus(row.AccountStatus),
			TOTPEnabled: row.TotpEnabled,
			CreatedAt:   row.AccountCreatedAt,
			UpdatedAt:   row.AccountUpdatedAt,
		},
	}, nil
}

func (r *AccountRepo) GetUserSessionByAccessHash(ctx context.Context, hash string) (SessionWithUser, error) {
	row, err := r.tx.Queries().GetUserSessionByAccessHash(ctx, hash)
	if err != nil {
		return SessionWithUser{}, MapError(err, "session not found", "")
	}
	return SessionWithUser{
		Session: domain.Session{
			ID:               row.ID,
			AccountID:        row.UserAccountID,
			AccessTokenHash:  row.AccessTokenHash,
			RefreshTokenHash: row.RefreshTokenHash,
			AccessExpiresAt:  row.AccessExpiresAt,
			RefreshExpiresAt: row.RefreshExpiresAt,
			CreatedAt:        row.CreatedAt,
			LastUsedAt:       row.LastUsedAt,
			RevokedAt:        row.RevokedAt,
		},
		Account: domain.UserAccount{
			ID:          row.UserAccountID,
			Email:       row.Email,
			DisplayName: row.DisplayName,
			Status:      domain.AccountStatus(row.AccountStatus),
			TOTPEnabled: row.TotpEnabled,
			CreatedAt:   row.AccountCreatedAt,
			UpdatedAt:   row.AccountUpdatedAt,
		},
	}, nil
}

func decodeRecoveryCodes(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	var codes []string
	if err := json.Unmarshal(raw, &codes); err != nil {
		return nil, err
	}
	return codes, nil
}
