package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// TenantRepo provides PostgreSQL persistence for workspaces, members, projects, and API keys.
type TenantRepo struct {
	tx *TxManager
}

func NewTenantRepo(tx *TxManager) *TenantRepo {
	return &TenantRepo{tx: tx}
}

func (r *TenantRepo) CreateWorkspace(ctx context.Context, q *sqlcdb.Queries, name, slug string, zdrEnabled bool) (domain.Workspace, error) {
	row, err := q.CreateWorkspace(ctx, sqlcdb.CreateWorkspaceParams{
		Name:       name,
		Slug:       slug,
		ZdrEnabled: zdrEnabled,
	})
	if err != nil {
		return domain.Workspace{}, MapError(err, "", "workspace slug already exists")
	}
	return mapWorkspace(row), nil
}

func (r *TenantRepo) GetWorkspaceByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Workspace, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetWorkspaceByID(ctx, id)
	if err != nil {
		return domain.Workspace{}, MapError(err, "workspace not found", "")
	}
	return mapWorkspace(row), nil
}

func (r *TenantRepo) GetWorkspaceByIDForUpdate(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Workspace, error) {
	row, err := q.GetWorkspaceByIDForUpdate(ctx, id)
	if err != nil {
		return domain.Workspace{}, MapError(err, "workspace not found", "")
	}
	return mapWorkspace(row), nil
}

func (r *TenantRepo) ListWorkspaces(ctx context.Context, limit, offset int) ([]domain.Workspace, bool, error) {
	rows, err := r.tx.Queries().ListWorkspaces(ctx, sqlcdb.ListWorkspacesParams{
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
	out := make([]domain.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapWorkspace(row))
	}
	return out, hasMore, nil
}

func (r *TenantRepo) ListWorkspacesByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Workspace, error) {
	rows, err := r.tx.Queries().ListWorkspacesByUserID(ctx, userID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapWorkspace(row))
	}
	return out, nil
}

func (r *TenantRepo) UpdateWorkspace(ctx context.Context, q *sqlcdb.Queries, ws domain.Workspace) (domain.Workspace, error) {
	row, err := q.UpdateWorkspace(ctx, sqlcdb.UpdateWorkspaceParams{
		Name:       ws.Name,
		Slug:       ws.Slug,
		Status:     string(ws.Status),
		ZdrEnabled: ws.ZDREnabled,
		ID:         ws.ID,
	})
	if err != nil {
		return domain.Workspace{}, MapError(err, "workspace not found", "workspace slug already exists")
	}
	return mapWorkspace(row), nil
}

func (r *TenantRepo) AddMember(ctx context.Context, q *sqlcdb.Queries, workspaceID, userID uuid.UUID, role domain.MemberRole) (domain.WorkspaceMember, error) {
	if _, err := q.AddWorkspaceMember(ctx, sqlcdb.AddWorkspaceMemberParams{
		WorkspaceID:   workspaceID,
		UserAccountID: userID,
		Role:          string(role),
	}); err != nil {
		return domain.WorkspaceMember{}, MapError(err, "workspace or user not found", "user is already a workspace member")
	}
	return r.GetMember(ctx, q, workspaceID, userID)
}

func (r *TenantRepo) GetMember(ctx context.Context, q *sqlcdb.Queries, workspaceID, userID uuid.UUID) (domain.WorkspaceMember, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetWorkspaceMember(ctx, sqlcdb.GetWorkspaceMemberParams{
		WorkspaceID:   workspaceID,
		UserAccountID: userID,
	})
	if err != nil {
		return domain.WorkspaceMember{}, MapError(err, "workspace member not found", "")
	}
	return domain.WorkspaceMember{
		WorkspaceID:   row.WorkspaceID,
		UserAccountID: row.UserAccountID,
		Role:          domain.MemberRole(row.Role),
		Email:         row.Email,
		DisplayName:   row.DisplayName,
		CreatedAt:     row.CreatedAt,
	}, nil
}

func (r *TenantRepo) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]domain.WorkspaceMember, error) {
	rows, err := r.tx.Queries().ListWorkspaceMembers(ctx, workspaceID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.WorkspaceMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.WorkspaceMember{
			WorkspaceID:   row.WorkspaceID,
			UserAccountID: row.UserAccountID,
			Role:          domain.MemberRole(row.Role),
			Email:         row.Email,
			DisplayName:   row.DisplayName,
			CreatedAt:     row.CreatedAt,
		})
	}
	return out, nil
}

func (r *TenantRepo) UpdateMemberRole(ctx context.Context, q *sqlcdb.Queries, workspaceID, userID uuid.UUID, role domain.MemberRole) (domain.WorkspaceMember, error) {
	if _, err := q.UpdateWorkspaceMemberRole(ctx, sqlcdb.UpdateWorkspaceMemberRoleParams{
		Role:          string(role),
		WorkspaceID:   workspaceID,
		UserAccountID: userID,
	}); err != nil {
		return domain.WorkspaceMember{}, MapError(err, "workspace member not found", "")
	}
	return r.GetMember(ctx, q, workspaceID, userID)
}

func (r *TenantRepo) DeleteMember(ctx context.Context, q *sqlcdb.Queries, workspaceID, userID uuid.UUID) error {
	affected, err := q.DeleteWorkspaceMember(ctx, sqlcdb.DeleteWorkspaceMemberParams{
		WorkspaceID:   workspaceID,
		UserAccountID: userID,
	})
	if err != nil {
		return MapError(err, "", "")
	}
	if affected == 0 {
		return domain.NewError(domain.ErrNotFound, "workspace member not found")
	}
	return nil
}

func (r *TenantRepo) CountOwners(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID) (int64, error) {
	return q.CountWorkspaceOwners(ctx, workspaceID)
}

func (r *TenantRepo) CreateProject(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID, name, slug string) (domain.Project, error) {
	row, err := q.CreateProject(ctx, sqlcdb.CreateProjectParams{
		WorkspaceID: workspaceID,
		Name:        name,
		Slug:        slug,
	})
	if err != nil {
		return domain.Project{}, MapError(err, "workspace not found", "project slug already exists in workspace")
	}
	return mapProject(row), nil
}

func (r *TenantRepo) GetProjectByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Project, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetProjectByID(ctx, id)
	if err != nil {
		return domain.Project{}, MapError(err, "project not found", "")
	}
	return mapProject(row), nil
}

func (r *TenantRepo) ListProjectsByWorkspaceID(ctx context.Context, workspaceID uuid.UUID) ([]domain.Project, error) {
	rows, err := r.tx.Queries().ListProjectsByWorkspaceID(ctx, workspaceID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapProject(row))
	}
	return out, nil
}

func (r *TenantRepo) UpdateProject(ctx context.Context, q *sqlcdb.Queries, proj domain.Project) (domain.Project, error) {
	row, err := q.UpdateProject(ctx, sqlcdb.UpdateProjectParams{
		Name:   proj.Name,
		Slug:   proj.Slug,
		Status: string(proj.Status),
		ID:     proj.ID,
	})
	if err != nil {
		return domain.Project{}, MapError(err, "project not found", "project slug already exists in workspace")
	}
	return mapProject(row), nil
}

func (r *TenantRepo) CreateAPIKey(ctx context.Context, q *sqlcdb.Queries, workspaceID, projectID uuid.UUID, name, prefix, hash string, expiresAt *time.Time) (domain.APIKey, error) {
	row, err := q.CreateAPIKey(ctx, sqlcdb.CreateAPIKeyParams{
		WorkspaceID: workspaceID,
		ProjectID:   projectID,
		Name:        name,
		KeyPrefix:   prefix,
		KeyHash:     hash,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		return domain.APIKey{}, MapError(err, "project not found", "api key conflict")
	}
	return mapAPIKey(row), nil
}

func (r *TenantRepo) GetAPIKeyByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.APIKey, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetAPIKeyByID(ctx, id)
	if err != nil {
		return domain.APIKey{}, MapError(err, "api key not found", "")
	}
	return mapAPIKey(row), nil
}

func (r *TenantRepo) ListAPIKeysByProjectID(ctx context.Context, projectID uuid.UUID) ([]domain.APIKey, error) {
	rows, err := r.tx.Queries().ListAPIKeysByProjectID(ctx, projectID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapAPIKey(row))
	}
	return out, nil
}

func (r *TenantRepo) RevokeAPIKeyByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.APIKey, error) {
	row, err := q.RevokeAPIKeyByID(ctx, id)
	if err != nil {
		return domain.APIKey{}, MapError(err, "api key not found", "")
	}
	return mapAPIKey(row), nil
}

func (r *TenantRepo) ListActiveAPIKeyHashesByWorkspaceID(ctx context.Context, q *sqlcdb.Queries, workspaceID uuid.UUID) ([]string, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	return q.ListActiveAPIKeyHashesByWorkspaceID(ctx, workspaceID)
}

func (r *TenantRepo) ListActiveAPIKeyHashesByProjectID(ctx context.Context, q *sqlcdb.Queries, projectID uuid.UUID) ([]string, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	return q.ListActiveAPIKeyHashesByProjectID(ctx, projectID)
}

func mapWorkspace(row sqlcdb.Workspace) domain.Workspace {
	return domain.Workspace{
		ID:         row.ID,
		Name:       row.Name,
		Slug:       row.Slug,
		Status:     domain.WorkspaceStatus(row.Status),
		ZDREnabled: row.ZdrEnabled,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}
}

func mapProject(row sqlcdb.Project) domain.Project {
	return domain.Project{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Name:        row.Name,
		Slug:        row.Slug,
		Status:      domain.ProjectStatus(row.Status),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func mapAPIKey(row sqlcdb.ApiKey) domain.APIKey {
	return domain.APIKey{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		ProjectID:   row.ProjectID,
		Name:        row.Name,
		KeyPrefix:   row.KeyPrefix,
		KeyHash:     row.KeyHash,
		Status:      domain.APIKeyStatus(row.Status),
		ExpiresAt:   row.ExpiresAt,
		LastUsedAt:  row.LastUsedAt,
		CreatedAt:   row.CreatedAt,
		RevokedAt:   row.RevokedAt,
	}
}
