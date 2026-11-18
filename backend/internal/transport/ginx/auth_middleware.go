package ginx

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
)

const (
	ctxKeyAdminPrincipal  = "hyperllm.admin_principal"
	ctxKeyUserPrincipal   = "hyperllm.user_principal"
	ctxKeyBearerToken     = "hyperllm.bearer_token"
	ctxKeyWorkspaceMember = "hyperllm.workspace_member"
)

// AdminAuthMiddleware validates Admin Bearer access tokens and attaches the principal.
func AdminAuthMiddleware(accounts *postgres.AccountRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := ExtractBearerToken(c.Request)
		if !ok {
			WriteError(c, http.StatusUnauthorized, "unauthenticated", "missing bearer token")
			return
		}
		adminAcc, err := auth.AuthenticateAdmin(c.Request.Context(), accounts, token, time.Now().UTC())
		if err != nil {
			WriteDomainError(c, nil, err)
			return
		}
		c.Set(ctxKeyAdminPrincipal, adminAcc)
		c.Set(ctxKeyBearerToken, token)
		c.Next()
	}
}

// RequireSuperAdmin restricts routes to active super_admin operators.
func RequireSuperAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		adminAcc, ok := GetAdminPrincipal(c)
		if !ok {
			WriteError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		if adminAcc.Role != domain.AdminRoleSuperAdmin {
			WriteError(c, http.StatusForbidden, "forbidden", "super_admin role required")
			return
		}
		c.Next()
	}
}

// UserAuthMiddleware validates Console User Bearer access tokens and attaches the principal.
func UserAuthMiddleware(accounts *postgres.AccountRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := ExtractBearerToken(c.Request)
		if !ok {
			WriteError(c, http.StatusUnauthorized, "unauthenticated", "missing bearer token")
			return
		}
		userAcc, err := auth.AuthenticateUser(c.Request.Context(), accounts, token, time.Now().UTC())
		if err != nil {
			WriteDomainError(c, nil, err)
			return
		}
		c.Set(ctxKeyUserPrincipal, userAcc)
		c.Set(ctxKeyBearerToken, token)
		c.Next()
	}
}

// WorkspaceRoleGuard verifies workspace existence (404), membership (403), and
// minimum workspace role rank (403), storing the resolved member on c.
func WorkspaceRoleGuard(tenants *tenant.Service, paramName string, minRole domain.MemberRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		userAcc, ok := GetUserPrincipal(c)
		if !ok {
			WriteError(c, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		wsID, valid := ParseUUIDParam(c, paramName)
		if !valid {
			return
		}
		member, err := tenants.GetWorkspaceMember(c.Request.Context(), wsID, userAcc.ID)
		if err != nil {
			WriteDomainError(c, nil, err)
			return
		}
		if member.Role.Rank() < minRole.Rank() {
			WriteError(c, http.StatusForbidden, "forbidden", "insufficient workspace role")
			return
		}
		c.Set(ctxKeyWorkspaceMember, member)
		c.Next()
	}
}

func GetAdminPrincipal(c *gin.Context) (domain.AdminAccount, bool) {
	v, ok := c.Get(ctxKeyAdminPrincipal)
	if !ok {
		return domain.AdminAccount{}, false
	}
	acc, ok := v.(domain.AdminAccount)
	return acc, ok
}

func GetUserPrincipal(c *gin.Context) (domain.UserAccount, bool) {
	v, ok := c.Get(ctxKeyUserPrincipal)
	if !ok {
		return domain.UserAccount{}, false
	}
	acc, ok := v.(domain.UserAccount)
	return acc, ok
}

func GetBearerToken(c *gin.Context) string {
	v, _ := c.Get(ctxKeyBearerToken)
	s, _ := v.(string)
	return s
}

func GetWorkspaceMember(c *gin.Context) (domain.WorkspaceMember, bool) {
	v, ok := c.Get(ctxKeyWorkspaceMember)
	if !ok {
		return domain.WorkspaceMember{}, false
	}
	m, ok := v.(domain.WorkspaceMember)
	return m, ok
}
