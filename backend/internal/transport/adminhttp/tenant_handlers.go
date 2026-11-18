package adminhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

type createAdminRequest struct {
	Email       string           `json:"email" binding:"required"`
	DisplayName *string          `json:"display_name"`
	Role        domain.AdminRole `json:"role"`
	Password    string           `json:"password" binding:"required"`
}

type updateAdminRequest struct {
	Email       *string               `json:"email"`
	DisplayName *string               `json:"display_name"`
	Role        *domain.AdminRole     `json:"role"`
	Status      *domain.AccountStatus `json:"status"`
}

type createUserRequest struct {
	Email       string  `json:"email" binding:"required"`
	DisplayName *string `json:"display_name"`
	Password    string  `json:"password" binding:"required"`
}

type updateUserRequest struct {
	Email       *string               `json:"email"`
	DisplayName *string               `json:"display_name"`
	Status      *domain.AccountStatus `json:"status"`
}

type createWorkspaceRequest struct {
	Name        string     `json:"name" binding:"required"`
	Slug        string     `json:"slug" binding:"required"`
	OwnerUserID *uuid.UUID `json:"owner_user_id"`
	ZDREnabled  bool       `json:"zdr_enabled"`
}

type updateWorkspaceRequest struct {
	Name       *string                 `json:"name"`
	Slug       *string                 `json:"slug"`
	Status     *domain.WorkspaceStatus `json:"status"`
	ZDREnabled *bool                   `json:"zdr_enabled"`
}

type addMemberRequest struct {
	UserID uuid.UUID         `json:"user_id" binding:"required"`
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

func (s *server) listAdmins(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.tenants.ListAdmins(c.Request.Context(), limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[AdminAccountDTO]{
		Items:   mapSlice(items, mapAdmin),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) createAdmin(c *gin.Context) {
	var body createAdminRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	acc, err := s.tenants.CreateAdmin(c.Request.Context(), s.actor(c), body.Email, body.DisplayName, body.Role, body.Password)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapAdmin(acc))
}

func (s *server) getAdmin(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	acc, err := s.tenants.GetAdmin(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapAdmin(acc))
}

func (s *server) updateAdmin(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateAdminRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	acc, err := s.tenants.UpdateAdmin(c.Request.Context(), s.actor(c), id, tenant.AdminUpdateInput{
		Email:       body.Email,
		DisplayName: body.DisplayName,
		Role:        body.Role,
		Status:      body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapAdmin(acc))
}

func (s *server) listUsers(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.tenants.ListUsers(c.Request.Context(), limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[UserAccountDTO]{
		Items:   mapSlice(items, mapUser),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) createUser(c *gin.Context) {
	var body createUserRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	u, err := s.tenants.CreateUser(c.Request.Context(), s.actor(c), body.Email, body.DisplayName, body.Password)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapUser(u))
}

func (s *server) getUser(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	u, err := s.tenants.GetUser(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapUser(u))
}

func (s *server) updateUser(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateUserRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	u, err := s.tenants.UpdateUser(c.Request.Context(), s.actor(c), id, tenant.UserUpdateInput{
		Email:       body.Email,
		DisplayName: body.DisplayName,
		Status:      body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapUser(u))
}

func (s *server) listWorkspaces(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.tenants.ListWorkspaces(c.Request.Context(), limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[WorkspaceDTO]{
		Items:   mapSlice(items, mapWorkspace),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) listWorkspacesByUser(c *gin.Context) {
	userID, ok := ginx.ParseUUIDParam(c, "user_id")
	if !ok {
		return
	}
	items, err := s.tenants.ListWorkspacesByUser(c.Request.Context(), userID)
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
	ws, err := s.tenants.CreateWorkspace(c.Request.Context(), s.actor(c), body.Name, body.Slug, body.OwnerUserID, body.ZDREnabled)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapWorkspace(ws))
}

func (s *server) getWorkspace(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	ws, err := s.tenants.GetWorkspace(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWorkspace(ws))
}

func (s *server) updateWorkspace(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateWorkspaceRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	ws, err := s.tenants.UpdateWorkspaceAdmin(c.Request.Context(), s.actor(c), id, tenant.WorkspaceUpdateInput{
		Name:       body.Name,
		Slug:       body.Slug,
		Status:     body.Status,
		ZDREnabled: body.ZDREnabled,
	})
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
	m, err := s.tenants.AddMember(c.Request.Context(), s.actor(c), wsID, &body.UserID, nil, body.Role)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapMember(m))
}

func (s *server) updateMemberRole(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	userID, ok := ginx.ParseUUIDParam(c, "user_id")
	if !ok {
		return
	}
	var body updateMemberRoleRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	m, err := s.tenants.UpdateMemberRole(c.Request.Context(), s.actor(c), wsID, userID, body.Role)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapMember(m))
}

func (s *server) deleteMember(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	userID, ok := ginx.ParseUUIDParam(c, "user_id")
	if !ok {
		return
	}
	if err := s.tenants.RemoveMember(c.Request.Context(), s.actor(c), wsID, userID); err != nil {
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
	p, err := s.tenants.CreateProject(c.Request.Context(), s.actor(c), wsID, body.Name, body.Slug)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapProject(p))
}

func (s *server) getProject(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	p, err := s.tenants.GetProject(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProject(p))
}

func (s *server) updateProject(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateProjectRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	p, err := s.tenants.UpdateProject(c.Request.Context(), s.actor(c), id, body.Name, body.Slug, body.Status)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProject(p))
}

func (s *server) listAPIKeys(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.tenants.ListAPIKeysByProject(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapAPIKey))
}

func (s *server) revokeAPIKey(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	k, err := s.tenants.RevokeAPIKey(c.Request.Context(), s.actor(c), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapAPIKey(k))
}
