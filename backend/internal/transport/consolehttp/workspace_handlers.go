package consolehttp

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

type createWorkspaceRequest struct {
	Name string `json:"name" binding:"required"`
	Slug string `json:"slug" binding:"required"`
}

type updateWorkspaceRequest struct {
	Name *string `json:"name"`
	Slug *string `json:"slug"`
}

type addMemberRequest struct {
	UserID *uuid.UUID        `json:"user_id"`
	Email  *string           `json:"email"`
	Role   domain.MemberRole `json:"role" binding:"required"`
}

type updateMemberRoleRequest struct {
	Role domain.MemberRole `json:"role" binding:"required"`
}

type createProjectRequest struct {
	Name string `json:"name" binding:"required"`
	Slug string `json:"slug" binding:"required"`
}

type updateProjectRequest struct {
	Name   *string               `json:"name"`
	Slug   *string               `json:"slug"`
	Status *domain.ProjectStatus `json:"status"`
}

type createAPIKeyRequest struct {
	Name      string     `json:"name" binding:"required"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func (s *server) requireWorkspaceRole(c *gin.Context, wsID uuid.UUID, minRole domain.MemberRole) bool {
	userAcc, ok := ginx.GetUserPrincipal(c)
	if !ok {
		ginx.WriteError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return false
	}
	member, err := s.tenants.GetWorkspaceMember(c.Request.Context(), wsID, userAcc.ID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return false
	}
	if member.Role.Rank() < minRole.Rank() {
		ginx.WriteError(c, http.StatusForbidden, "forbidden", "insufficient workspace role")
		return false
	}
	return true
}

func (s *server) listWorkspaces(c *gin.Context) {
	userAcc, _ := ginx.GetUserPrincipal(c)
	items, err := s.tenants.ListWorkspacesByUser(c.Request.Context(), userAcc.ID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapWorkspace))
}

func (s *server) createWorkspace(c *gin.Context) {
	var body createWorkspaceRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	userAcc, _ := ginx.GetUserPrincipal(c)
	ws, err := s.tenants.CreateWorkspace(c.Request.Context(), s.actor(c), body.Name, body.Slug, &userAcc.ID, false)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapWorkspace(ws))
}

func (s *server) getWorkspace(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	ws, err := s.tenants.GetWorkspace(c.Request.Context(), wsID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWorkspace(ws))
}

func (s *server) updateWorkspace(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateWorkspaceRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	ws, err := s.tenants.UpdateWorkspaceConsole(c.Request.Context(), s.actor(c), wsID, body.Name, body.Slug)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWorkspace(ws))
}

func (s *server) listMembers(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.tenants.ListMembers(c.Request.Context(), wsID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapMember))
}

func (s *server) addMember(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body addMemberRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	caller, _ := ginx.GetWorkspaceMember(c)
	if body.Role == domain.MemberRoleOwner && caller.Role != domain.MemberRoleOwner {
		ginx.WriteError(c, http.StatusForbidden, "forbidden", "only workspace owners may add an owner")
		return
	}
	member, err := s.tenants.AddMember(c.Request.Context(), s.actor(c), wsID, body.UserID, body.Email, body.Role)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapMember(member))
}

func (s *server) updateMemberRole(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := ginx.ParseUUIDParam(c, "user_id")
	if !ok {
		return
	}
	var body updateMemberRoleRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	caller, _ := ginx.GetWorkspaceMember(c)
	if caller.Role != domain.MemberRoleOwner {
		if body.Role == domain.MemberRoleOwner {
			ginx.WriteError(c, http.StatusForbidden, "forbidden", "only workspace owners may grant owner role")
			return
		}
		target, err := s.tenants.GetWorkspaceMember(c.Request.Context(), wsID, targetUserID)
		if err != nil {
			ginx.WriteDomainError(c, s.logger, err)
			return
		}
		if target.Role == domain.MemberRoleOwner {
			ginx.WriteError(c, http.StatusForbidden, "forbidden", "only workspace owners may modify an owner role")
			return
		}
	}
	member, err := s.tenants.UpdateMemberRole(c.Request.Context(), s.actor(c), wsID, targetUserID, body.Role)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapMember(member))
}

func (s *server) deleteMember(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := ginx.ParseUUIDParam(c, "user_id")
	if !ok {
		return
	}
	caller, _ := ginx.GetWorkspaceMember(c)
	if caller.Role != domain.MemberRoleOwner {
		target, err := s.tenants.GetWorkspaceMember(c.Request.Context(), wsID, targetUserID)
		if err != nil {
			ginx.WriteDomainError(c, s.logger, err)
			return
		}
		if target.Role == domain.MemberRoleOwner {
			ginx.WriteError(c, http.StatusForbidden, "forbidden", "only workspace owners may remove an owner")
			return
		}
	}
	if err := s.tenants.RemoveMember(c.Request.Context(), s.actor(c), wsID, targetUserID); err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK[any](c, http.StatusOK, nil)
}

func (s *server) listProjects(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.tenants.ListProjectsByWorkspace(c.Request.Context(), wsID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapProject))
}

func (s *server) createProject(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body createProjectRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	proj, err := s.tenants.CreateProject(c.Request.Context(), s.actor(c), wsID, body.Name, body.Slug)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapProject(proj))
}

func (s *server) getProject(c *gin.Context) {
	projID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	proj, err := s.tenants.GetProject(c.Request.Context(), projID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	if !s.requireWorkspaceRole(c, proj.WorkspaceID, domain.MemberRoleMember) {
		return
	}
	ginx.OK(c, http.StatusOK, mapProject(proj))
}

func (s *server) updateProject(c *gin.Context) {
	projID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	proj, err := s.tenants.GetProject(c.Request.Context(), projID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	if !s.requireWorkspaceRole(c, proj.WorkspaceID, domain.MemberRoleAdmin) {
		return
	}
	var body updateProjectRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	updated, err := s.tenants.UpdateProject(c.Request.Context(), s.actor(c), projID, body.Name, body.Slug, body.Status)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProject(updated))
}

func (s *server) listAPIKeys(c *gin.Context) {
	projID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	proj, err := s.tenants.GetProject(c.Request.Context(), projID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	if !s.requireWorkspaceRole(c, proj.WorkspaceID, domain.MemberRoleAdmin) {
		return
	}
	items, err := s.tenants.ListAPIKeysByProject(c.Request.Context(), projID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapAPIKey))
}

func (s *server) createAPIKey(c *gin.Context) {
	projID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	proj, err := s.tenants.GetProject(c.Request.Context(), projID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	if !s.requireWorkspaceRole(c, proj.WorkspaceID, domain.MemberRoleAdmin) {
		return
	}
	var body createAPIKeyRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	key, plaintext, err := s.tenants.CreateAPIKey(c.Request.Context(), s.actor(c), projID, body.Name, body.ExpiresAt)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, APIKeyCreateResultDTO{
		Key:       mapAPIKey(key),
		Plaintext: plaintext,
	})
}

func (s *server) revokeAPIKey(c *gin.Context) {
	keyID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	key, err := s.tenants.GetAPIKey(c.Request.Context(), keyID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	if !s.requireWorkspaceRole(c, key.WorkspaceID, domain.MemberRoleAdmin) {
		return
	}
	revoked, err := s.tenants.RevokeAPIKey(c.Request.Context(), s.actor(c), keyID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapAPIKey(revoked))
}

func (s *server) getWallet(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	wallet, err := s.wallets.GetWallet(c.Request.Context(), wsID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWallet(wallet))
}

func (s *server) listModels(c *gin.Context) {
	items, err := s.catalog.ListActiveDownstreamModels(c.Request.Context())
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapConsoleModel))
}

func (s *server) getModel(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "model name is required")
		return
	}
	item, err := s.catalog.GetActiveDownstreamModelByName(c.Request.Context(), name)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapConsoleModel(item))
}

func (s *server) listRequestLogs(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	filter, ok := parseRequestLogFilter(c, wsID, limit, offset)
	if !ok {
		return
	}
	items, hasMore, err := s.logs.ListConsole(c.Request.Context(), filter)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[ConsoleRequestLogDTO]{
		Items:   mapSlice(items, mapConsoleRequestLog),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func parseRequestLogFilter(c *gin.Context, wsID uuid.UUID, limit, offset int) (clickhouse.RequestLogFilter, bool) {
	filter := clickhouse.RequestLogFilter{
		WorkspaceID: wsID,
		Model:       strings.TrimSpace(c.Query("model")),
		Outcome:     strings.TrimSpace(c.Query("outcome")),
		Limit:       limit,
		Offset:      offset,
	}
	if raw := strings.TrimSpace(c.Query("project_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid project_id")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.ProjectID = &parsed
	}
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "from must be RFC3339 timestamp")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.From = &parsed
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "to must be RFC3339 timestamp")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.To = &parsed
	}
	return filter, true
}
