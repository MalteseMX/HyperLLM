// Package consolehttp exposes the tenant self-service HTTP API on Gin.
// It must never import internal/infra/archive or internal/service/payload.
package consolehttp

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

// Dependencies bundles the service dependencies required by the Console HTTP API.
type Dependencies struct {
	Accounts *postgres.AccountRepo
	Auth     *auth.Service
	Tenants  *tenant.Service
	Catalog  *catalog.Service
	Wallets  *billing.WalletService
	Logs     *requestlog.Service
}

type server struct {
	auth    *auth.Service
	tenants *tenant.Service
	catalog *catalog.Service
	wallets *billing.WalletService
	logs    *requestlog.Service
	logger  *slog.Logger
}

// NewHandler constructs the Console router with all 27 /v1/console endpoints.
func NewHandler(logger *slog.Logger, deps ...Dependencies) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	router := ginx.NewRouter(logger)
	if len(deps) == 0 || deps[0].Auth == nil {
		return router
	}

	d := deps[0]
	s := &server{
		auth:    d.Auth,
		tenants: d.Tenants,
		catalog: d.Catalog,
		wallets: d.Wallets,
		logs:    d.Logs,
		logger:  logger,
	}

	public := router.Group("/v1/console/auth")
	public.POST("/login", s.login)
	public.POST("/refresh", s.refresh)

	authed := router.Group("/v1/console", ginx.UserAuthMiddleware(d.Accounts))

	// Auth & Personal Security
	authed.POST("/auth/logout", s.logout)
	authed.POST("/auth/totp/setup", s.setupTOTP)
	authed.POST("/auth/totp/confirm", s.confirmTOTP)
	authed.POST("/auth/recovery-codes", s.regenerateRecoveryCodes)
	authed.GET("/me", s.getMe)
	authed.PATCH("/me", s.updateMe)

	// Workspaces
	authed.GET("/workspaces", s.listWorkspaces)
	authed.POST("/workspaces", s.createWorkspace)

	wsMember := authed.Group("/workspaces/:id", ginx.WorkspaceRoleGuard(d.Tenants, "id", domain.MemberRoleMember))
	wsMember.GET("", s.getWorkspace)
	wsMember.GET("/members", s.listMembers)
	wsMember.GET("/projects", s.listProjects)
	wsMember.GET("/wallet", s.getWallet)
	wsMember.GET("/request-logs", s.listRequestLogs)

	wsAdmin := authed.Group("/workspaces/:id", ginx.WorkspaceRoleGuard(d.Tenants, "id", domain.MemberRoleAdmin))
	wsAdmin.PATCH("", s.updateWorkspace)
	wsAdmin.POST("/members", s.addMember)
	wsAdmin.PATCH("/members/:user_id", s.updateMemberRole)
	wsAdmin.DELETE("/members/:user_id", s.deleteMember)
	wsAdmin.POST("/projects", s.createProject)

	// Projects & API Keys (RBAC checked against owning workspace inside handler)
	authed.GET("/projects/:id", s.getProject)
	authed.PATCH("/projects/:id", s.updateProject)
	authed.GET("/projects/:id/api-keys", s.listAPIKeys)
	authed.POST("/projects/:id/api-keys", s.createAPIKey)
	authed.POST("/api-keys/:id/revoke", s.revokeAPIKey)

	// Model Catalog
	authed.GET("/models", s.listModels)
	authed.GET("/models/:name", s.getModel)

	return router
}

func (s *server) actor(c *gin.Context) tenant.Actor {
	userAcc, _ := ginx.GetUserPrincipal(c)
	return tenant.Actor{
		UserID: &userAcc.ID,
		IP:     ginx.ClientIP(c.Request),
	}
}
