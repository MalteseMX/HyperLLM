package tenant

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

// AuthCacheInvalidator clears stale data-plane API key cache entries after mutations.
type AuthCacheInvalidator interface {
	Invalidate(ctx context.Context, keyHashes ...string) error
}

// Actor identifies who performed a control-plane mutation for audit logging.
type Actor struct {
	AdminID *uuid.UUID
	UserID  *uuid.UUID
	IP      *netip.Addr
}

// Service implements account, workspace, RBAC member, project, and API key use cases.
type Service struct {
	tx        *postgres.TxManager
	accounts  *postgres.AccountRepo
	tenants   *postgres.TenantRepo
	audit     *audit.Recorder
	hasher    *crypto.PasswordHasher
	authCache AuthCacheInvalidator
	logger    *slog.Logger
}

func NewService(
	tx *postgres.TxManager,
	accounts *postgres.AccountRepo,
	tenants *postgres.TenantRepo,
	auditRec *audit.Recorder,
	hasher *crypto.PasswordHasher,
	authCache AuthCacheInvalidator,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		tx:        tx,
		accounts:  accounts,
		tenants:   tenants,
		audit:     auditRec,
		hasher:    hasher,
		authCache: authCache,
		logger:    logger,
	}
}

// --- Admins & Users ---

func (s *Service) ListAdmins(ctx context.Context, limit, offset int) ([]domain.AdminAccount, bool, error) {
	limit, offset, err := normalizePage(limit, offset)
	if err != nil {
		return nil, false, err
	}
	return s.accounts.ListAdmins(ctx, limit, offset)
}

func (s *Service) GetAdmin(ctx context.Context, id uuid.UUID) (domain.AdminAccount, error) {
	return s.accounts.GetAdminByID(ctx, nil, id)
}

func (s *Service) CreateAdmin(ctx context.Context, actor Actor, rawEmail string, displayName *string, role domain.AdminRole, password string) (domain.AdminAccount, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return domain.AdminAccount{}, err
	}
	if role == "" {
		role = domain.AdminRoleAdmin
	}
	if !role.Valid() {
		return domain.AdminAccount{}, domain.NewError(domain.ErrValidation, "invalid admin role")
	}
	if len(password) < 8 {
		return domain.AdminAccount{}, domain.NewError(domain.ErrValidation, "password must be at least 8 characters")
	}
	pwHash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.AdminAccount{}, err
	}

	var out domain.AdminAccount
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		created, cErr := s.accounts.CreateAdmin(ctx, qtx, email, trimOptional(displayName), role, pwHash)
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "admin_account",
			ObjectID:     created.ID.String(),
			After:        redactedAdminAudit(created),
			IP:           actor.IP,
		})
	})
	return out, err
}

type AdminUpdateInput struct {
	Email       *string
	DisplayName *string
	Role        *domain.AdminRole
	Status      *domain.AccountStatus
}

func (s *Service) UpdateAdmin(ctx context.Context, actor Actor, id uuid.UUID, in AdminUpdateInput) (domain.AdminAccount, error) {
	var out domain.AdminAccount
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.accounts.GetAdminByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		after := before
		if in.Email != nil {
			norm, eErr := domain.NormalizeEmail(*in.Email)
			if eErr != nil {
				return eErr
			}
			after.Email = norm
		}
		if in.DisplayName != nil {
			after.DisplayName = trimOptional(in.DisplayName)
		}
		if in.Role != nil {
			if !in.Role.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid admin role")
			}
			after.Role = *in.Role
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid account status")
			}
			after.Status = *in.Status
		}

		if before.Role == domain.AdminRoleSuperAdmin && before.Status == domain.AccountStatusActive &&
			(after.Role != domain.AdminRoleSuperAdmin || after.Status != domain.AccountStatusActive) {
			activeSupers, lockErr := s.accounts.LockActiveSuperAdmins(ctx, qtx)
			if lockErr != nil {
				return lockErr
			}
			if len(activeSupers) <= 1 {
				return domain.NewError(domain.ErrUnprocessable, "platform must retain at least one active super_admin")
			}
		}

		updated, uErr := s.accounts.UpdateAdmin(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		if updated.Status != domain.AccountStatusActive {
			if revErr := qtx.RevokeAllAdminSessionsByAccountID(ctx, updated.ID); revErr != nil {
				return revErr
			}
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "update",
			ObjectType:   "admin_account",
			ObjectID:     updated.ID.String(),
			Before:       redactedAdminAudit(before),
			After:        redactedAdminAudit(updated),
			IP:           actor.IP,
		})
	})
	return out, err
}

func (s *Service) ListUsers(ctx context.Context, limit, offset int) ([]domain.UserAccount, bool, error) {
	limit, offset, err := normalizePage(limit, offset)
	if err != nil {
		return nil, false, err
	}
	return s.accounts.ListUsers(ctx, limit, offset)
}

func (s *Service) GetUser(ctx context.Context, id uuid.UUID) (domain.UserAccount, error) {
	return s.accounts.GetUserByID(ctx, nil, id)
}

func (s *Service) CreateUser(ctx context.Context, actor Actor, rawEmail string, displayName *string, password string) (domain.UserAccount, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return domain.UserAccount{}, err
	}
	if len(password) < 8 {
		return domain.UserAccount{}, domain.NewError(domain.ErrValidation, "password must be at least 8 characters")
	}
	pwHash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.UserAccount{}, err
	}

	var out domain.UserAccount
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		created, cErr := s.accounts.CreateUser(ctx, qtx, email, trimOptional(displayName), pwHash)
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "user_account",
			ObjectID:     created.ID.String(),
			After:        redactedUserAudit(created),
			IP:           actor.IP,
		})
	})
	return out, err
}

type UserUpdateInput struct {
	Email       *string
	DisplayName *string
	Status      *domain.AccountStatus
}

func (s *Service) UpdateUser(ctx context.Context, actor Actor, id uuid.UUID, in UserUpdateInput) (domain.UserAccount, error) {
	var out domain.UserAccount
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.accounts.GetUserByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		after := before
		if in.Email != nil {
			norm, eErr := domain.NormalizeEmail(*in.Email)
			if eErr != nil {
				return eErr
			}
			after.Email = norm
		}
		if in.DisplayName != nil {
			after.DisplayName = trimOptional(in.DisplayName)
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid account status")
			}
			after.Status = *in.Status
		}

		updated, uErr := s.accounts.UpdateUser(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		if updated.Status != domain.AccountStatusActive {
			if revErr := qtx.RevokeAllUserSessionsByAccountID(ctx, updated.ID); revErr != nil {
				return revErr
			}
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "update",
			ObjectType:   "user_account",
			ObjectID:     updated.ID.String(),
			Before:       redactedUserAudit(before),
			After:        redactedUserAudit(updated),
			IP:           actor.IP,
		})
	})
	return out, err
}

// UpdateProfile allows a Console user to update only their own display_name.
func (s *Service) UpdateProfile(ctx context.Context, actor Actor, userID uuid.UUID, displayName *string) (domain.UserAccount, error) {
	return s.UpdateUser(ctx, actor, userID, UserUpdateInput{
		DisplayName: displayName,
	})
}

// --- Workspaces & Members ---

func (s *Service) ListWorkspaces(ctx context.Context, limit, offset int) ([]domain.Workspace, bool, error) {
	limit, offset, err := normalizePage(limit, offset)
	if err != nil {
		return nil, false, err
	}
	return s.tenants.ListWorkspaces(ctx, limit, offset)
}

func (s *Service) ListWorkspacesByUser(ctx context.Context, userID uuid.UUID) ([]domain.Workspace, error) {
	return s.tenants.ListWorkspacesByUserID(ctx, userID)
}

func (s *Service) GetWorkspace(ctx context.Context, id uuid.UUID) (domain.Workspace, error) {
	return s.tenants.GetWorkspaceByID(ctx, nil, id)
}

func (s *Service) CreateWorkspace(ctx context.Context, actor Actor, name, slug string, ownerUserID *uuid.UUID, zdrEnabled bool) (domain.Workspace, error) {
	cleanName := strings.TrimSpace(name)
	cleanSlug := strings.TrimSpace(slug)
	if cleanName == "" || cleanSlug == "" {
		return domain.Workspace{}, domain.NewError(domain.ErrValidation, "name and slug are required")
	}

	var out domain.Workspace
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		ws, err := s.tenants.CreateWorkspace(ctx, qtx, cleanName, cleanSlug, zdrEnabled)
		if err != nil {
			return err
		}
		if ownerUserID != nil {
			if _, mErr := s.tenants.AddMember(ctx, qtx, ws.ID, *ownerUserID, domain.MemberRoleOwner); mErr != nil {
				return mErr
			}
		}
		out = ws
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &ws.ID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "workspace",
			ObjectID:     ws.ID.String(),
			After:        workspaceAudit(ws),
			IP:           actor.IP,
		})
	})
	return out, err
}

type WorkspaceUpdateInput struct {
	Name       *string
	Slug       *string
	Status     *domain.WorkspaceStatus
	ZDREnabled *bool
}

func (s *Service) UpdateWorkspaceAdmin(ctx context.Context, actor Actor, id uuid.UUID, in WorkspaceUpdateInput) (domain.Workspace, error) {
	return s.updateWorkspace(ctx, actor, id, in, true)
}

func (s *Service) UpdateWorkspaceConsole(ctx context.Context, actor Actor, id uuid.UUID, name, slug *string) (domain.Workspace, error) {
	return s.updateWorkspace(ctx, actor, id, WorkspaceUpdateInput{
		Name: name,
		Slug: slug,
	}, false)
}

func (s *Service) updateWorkspace(ctx context.Context, actor Actor, id uuid.UUID, in WorkspaceUpdateInput, allowCompliance bool) (domain.Workspace, error) {
	var out domain.Workspace
	var invalidateHashes []string

	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.tenants.GetWorkspaceByIDForUpdate(ctx, qtx, id)
		if err != nil {
			return err
		}
		after := before
		if in.Name != nil {
			v := strings.TrimSpace(*in.Name)
			if v == "" {
				return domain.NewError(domain.ErrValidation, "name must not be empty")
			}
			after.Name = v
		}
		if in.Slug != nil {
			v := strings.TrimSpace(*in.Slug)
			if v == "" {
				return domain.NewError(domain.ErrValidation, "slug must not be empty")
			}
			after.Slug = v
		}
		if allowCompliance && in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid workspace status")
			}
			after.Status = *in.Status
		}
		if allowCompliance && in.ZDREnabled != nil {
			after.ZDREnabled = *in.ZDREnabled
		}

		updated, uErr := s.tenants.UpdateWorkspace(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		if before.Status != updated.Status || before.ZDREnabled != updated.ZDREnabled {
			hashes, hErr := s.tenants.ListActiveAPIKeyHashesByWorkspaceID(ctx, qtx, updated.ID)
			if hErr != nil {
				return hErr
			}
			invalidateHashes = hashes
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &updated.ID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "update",
			ObjectType:   "workspace",
			ObjectID:     updated.ID.String(),
			Before:       workspaceAudit(before),
			After:        workspaceAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Workspace{}, err
	}
	s.invalidateAuthHashes(ctx, invalidateHashes)
	return out, nil
}

// GetWorkspaceMember checks workspace existence (404) before membership (403).
func (s *Service) GetWorkspaceMember(ctx context.Context, workspaceID, userID uuid.UUID) (domain.WorkspaceMember, error) {
	if _, err := s.tenants.GetWorkspaceByID(ctx, nil, workspaceID); err != nil {
		return domain.WorkspaceMember{}, err
	}
	m, err := s.tenants.GetMember(ctx, nil, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.WorkspaceMember{}, domain.NewError(domain.ErrForbidden, "user is not a member of this workspace")
		}
		return domain.WorkspaceMember{}, err
	}
	return m, nil
}

func (s *Service) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]domain.WorkspaceMember, error) {
	if _, err := s.tenants.GetWorkspaceByID(ctx, nil, workspaceID); err != nil {
		return nil, err
	}
	return s.tenants.ListMembers(ctx, workspaceID)
}

func (s *Service) AddMember(ctx context.Context, actor Actor, workspaceID uuid.UUID, userID *uuid.UUID, rawEmail *string, role domain.MemberRole) (domain.WorkspaceMember, error) {
	if !role.Valid() {
		return domain.WorkspaceMember{}, domain.NewError(domain.ErrValidation, "invalid workspace member role")
	}

	var out domain.WorkspaceMember
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, err := s.tenants.GetWorkspaceByIDForUpdate(ctx, qtx, workspaceID); err != nil {
			return err
		}

		var targetUserID uuid.UUID
		switch {
		case userID != nil:
			u, uErr := s.accounts.GetUserByID(ctx, qtx, *userID)
			if uErr != nil {
				return uErr
			}
			targetUserID = u.ID
		case rawEmail != nil:
			norm, eErr := domain.NormalizeEmail(*rawEmail)
			if eErr != nil {
				return eErr
			}
			u, uErr := s.accounts.GetUserByEmail(ctx, qtx, norm)
			if uErr != nil {
				return uErr
			}
			targetUserID = u.ID
		default:
			return domain.NewError(domain.ErrValidation, "user_id or email is required")
		}

		member, addErr := s.tenants.AddMember(ctx, qtx, workspaceID, targetUserID, role)
		if addErr != nil {
			return addErr
		}
		out = member
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "workspace_member",
			ObjectID:     targetUserID.String(),
			After:        memberAudit(member),
			IP:           actor.IP,
		})
	})
	return out, err
}

func (s *Service) UpdateMemberRole(ctx context.Context, actor Actor, workspaceID, targetUserID uuid.UUID, newRole domain.MemberRole) (domain.WorkspaceMember, error) {
	if !newRole.Valid() {
		return domain.WorkspaceMember{}, domain.NewError(domain.ErrValidation, "invalid workspace member role")
	}

	var out domain.WorkspaceMember
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, err := s.tenants.GetWorkspaceByIDForUpdate(ctx, qtx, workspaceID); err != nil {
			return err
		}
		before, err := s.tenants.GetMember(ctx, qtx, workspaceID, targetUserID)
		if err != nil {
			return err
		}
		if before.Role == domain.MemberRoleOwner && newRole != domain.MemberRoleOwner {
			owners, countErr := s.tenants.CountOwners(ctx, qtx, workspaceID)
			if countErr != nil {
				return countErr
			}
			if owners <= 1 {
				return domain.NewError(domain.ErrUnprocessable, "workspace must retain at least one owner")
			}
		}

		updated, uErr := s.tenants.UpdateMemberRole(ctx, qtx, workspaceID, targetUserID, newRole)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "update",
			ObjectType:   "workspace_member",
			ObjectID:     targetUserID.String(),
			Before:       memberAudit(before),
			After:        memberAudit(updated),
			IP:           actor.IP,
		})
	})
	return out, err
}

func (s *Service) RemoveMember(ctx context.Context, actor Actor, workspaceID, targetUserID uuid.UUID) error {
	return s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, err := s.tenants.GetWorkspaceByIDForUpdate(ctx, qtx, workspaceID); err != nil {
			return err
		}
		before, err := s.tenants.GetMember(ctx, qtx, workspaceID, targetUserID)
		if err != nil {
			return err
		}
		if before.Role == domain.MemberRoleOwner {
			owners, countErr := s.tenants.CountOwners(ctx, qtx, workspaceID)
			if countErr != nil {
				return countErr
			}
			if owners <= 1 {
				return domain.NewError(domain.ErrUnprocessable, "workspace must retain at least one owner")
			}
		}
		if delErr := s.tenants.DeleteMember(ctx, qtx, workspaceID, targetUserID); delErr != nil {
			return delErr
		}
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "delete",
			ObjectType:   "workspace_member",
			ObjectID:     targetUserID.String(),
			Before:       memberAudit(before),
			IP:           actor.IP,
		})
	})
}

// --- Projects & API Keys ---

func (s *Service) ListProjectsByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]domain.Project, error) {
	if _, err := s.tenants.GetWorkspaceByID(ctx, nil, workspaceID); err != nil {
		return nil, err
	}
	return s.tenants.ListProjectsByWorkspaceID(ctx, workspaceID)
}

func (s *Service) GetProject(ctx context.Context, id uuid.UUID) (domain.Project, error) {
	return s.tenants.GetProjectByID(ctx, nil, id)
}

func (s *Service) CreateProject(ctx context.Context, actor Actor, workspaceID uuid.UUID, name, slug string) (domain.Project, error) {
	cleanName := strings.TrimSpace(name)
	cleanSlug := strings.TrimSpace(slug)
	if cleanName == "" || cleanSlug == "" {
		return domain.Project{}, domain.NewError(domain.ErrValidation, "name and slug are required")
	}

	var out domain.Project
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, err := s.tenants.GetWorkspaceByID(ctx, qtx, workspaceID); err != nil {
			return err
		}
		proj, err := s.tenants.CreateProject(ctx, qtx, workspaceID, cleanName, cleanSlug)
		if err != nil {
			return err
		}
		out = proj
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &workspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "project",
			ObjectID:     proj.ID.String(),
			After:        projectAudit(proj),
			IP:           actor.IP,
		})
	})
	return out, err
}

func (s *Service) UpdateProject(ctx context.Context, actor Actor, projectID uuid.UUID, name, slug *string, status *domain.ProjectStatus) (domain.Project, error) {
	var out domain.Project
	var invalidateHashes []string

	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.tenants.GetProjectByID(ctx, qtx, projectID)
		if err != nil {
			return err
		}
		after := before
		if name != nil {
			v := strings.TrimSpace(*name)
			if v == "" {
				return domain.NewError(domain.ErrValidation, "name must not be empty")
			}
			after.Name = v
		}
		if slug != nil {
			v := strings.TrimSpace(*slug)
			if v == "" {
				return domain.NewError(domain.ErrValidation, "slug must not be empty")
			}
			after.Slug = v
		}
		if status != nil {
			if !status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid project status")
			}
			after.Status = *status
		}

		updated, uErr := s.tenants.UpdateProject(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		if before.Status != updated.Status && updated.Status == domain.ProjectStatusArchived {
			hashes, hErr := s.tenants.ListActiveAPIKeyHashesByProjectID(ctx, qtx, updated.ID)
			if hErr != nil {
				return hErr
			}
			invalidateHashes = hashes
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &updated.WorkspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "update",
			ObjectType:   "project",
			ObjectID:     updated.ID.String(),
			Before:       projectAudit(before),
			After:        projectAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Project{}, err
	}
	s.invalidateAuthHashes(ctx, invalidateHashes)
	return out, nil
}

func (s *Service) ListAPIKeysByProject(ctx context.Context, projectID uuid.UUID) ([]domain.APIKey, error) {
	if _, err := s.tenants.GetProjectByID(ctx, nil, projectID); err != nil {
		return nil, err
	}
	return s.tenants.ListAPIKeysByProjectID(ctx, projectID)
}

func (s *Service) GetAPIKey(ctx context.Context, id uuid.UUID) (domain.APIKey, error) {
	return s.tenants.GetAPIKeyByID(ctx, nil, id)
}

func (s *Service) CreateAPIKey(ctx context.Context, actor Actor, projectID uuid.UUID, name string, expiresAt *time.Time) (domain.APIKey, string, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return domain.APIKey{}, "", domain.NewError(domain.ErrValidation, "name is required")
	}
	plaintext, prefix, hash, err := crypto.GenerateAPIKey()
	if err != nil {
		return domain.APIKey{}, "", err
	}

	var out domain.APIKey
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		proj, pErr := s.tenants.GetProjectByID(ctx, qtx, projectID)
		if pErr != nil {
			return pErr
		}
		key, kErr := s.tenants.CreateAPIKey(ctx, qtx, proj.WorkspaceID, proj.ID, cleanName, prefix, hash, expiresAt)
		if kErr != nil {
			return kErr
		}
		out = key
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &proj.WorkspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "create",
			ObjectType:   "api_key",
			ObjectID:     key.ID.String(),
			After:        apiKeyAudit(key),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.APIKey{}, "", err
	}
	return out, plaintext, nil
}

func (s *Service) RevokeAPIKey(ctx context.Context, actor Actor, keyID uuid.UUID) (domain.APIKey, error) {
	var out domain.APIKey
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.tenants.GetAPIKeyByID(ctx, qtx, keyID)
		if err != nil {
			return err
		}
		updated, uErr := s.tenants.RevokeAPIKeyByID(ctx, qtx, keyID)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			WorkspaceID:  &updated.WorkspaceID,
			ActorAdminID: actor.AdminID,
			ActorUserID:  actor.UserID,
			Action:       "revoke",
			ObjectType:   "api_key",
			ObjectID:     updated.ID.String(),
			Before:       apiKeyAudit(before),
			After:        apiKeyAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.APIKey{}, err
	}
	s.invalidateAuthHashes(ctx, []string{out.KeyHash})
	return out, nil
}

func (s *Service) invalidateAuthHashes(ctx context.Context, hashes []string) {
	if s.authCache == nil || len(hashes) == 0 {
		return
	}
	if err := s.authCache.Invalidate(ctx, hashes...); err != nil {
		s.logger.WarnContext(ctx, "failed to invalidate auth cache keys", "count", len(hashes), "error", err)
	}
}

func normalizePage(limit, offset int) (int, int, error) {
	if offset < 0 {
		return 0, 0, domain.NewError(domain.ErrValidation, "offset must be non-negative")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return limit, offset, nil
}

func trimOptional(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

func redactedAdminAudit(a domain.AdminAccount) map[string]any {
	return map[string]any{
		"id":           a.ID,
		"email":        a.Email,
		"display_name": a.DisplayName,
		"role":         a.Role,
		"status":       a.Status,
	}
}

func redactedUserAudit(u domain.UserAccount) map[string]any {
	return map[string]any{
		"id":           u.ID,
		"email":        u.Email,
		"display_name": u.DisplayName,
		"status":       u.Status,
	}
}

func workspaceAudit(w domain.Workspace) map[string]any {
	return map[string]any{
		"id":          w.ID,
		"name":        w.Name,
		"slug":        w.Slug,
		"status":      w.Status,
		"zdr_enabled": w.ZDREnabled,
	}
}

func memberAudit(m domain.WorkspaceMember) map[string]any {
	return map[string]any{
		"workspace_id":    m.WorkspaceID,
		"user_account_id": m.UserAccountID,
		"role":            m.Role,
	}
}

func projectAudit(p domain.Project) map[string]any {
	return map[string]any{
		"id":           p.ID,
		"workspace_id": p.WorkspaceID,
		"name":         p.Name,
		"slug":         p.Slug,
		"status":       p.Status,
	}
}

func apiKeyAudit(k domain.APIKey) map[string]any {
	return map[string]any{
		"id":           k.ID,
		"workspace_id": k.WorkspaceID,
		"project_id":   k.ProjectID,
		"name":         k.Name,
		"key_prefix":   k.KeyPrefix,
		"status":       k.Status,
	}
}
