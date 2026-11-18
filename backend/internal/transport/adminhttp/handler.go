// Package adminhttp exposes the platform-operator HTTP API on Gin.
package adminhttp

import (
	"log/slog"
	"net/http"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/payload"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
	"github.com/gin-gonic/gin"
)

// Dependencies bundles the service dependencies required by the Admin HTTP API.
type Dependencies struct {
	Accounts *postgres.AccountRepo
	Auth     *auth.Service
	Tenants  *tenant.Service
	Catalog  *catalog.Service
	Wallets  *billing.WalletService
	Logs     *requestlog.Service
	Payloads *payload.Service
	Audit    *audit.Recorder
}

type server struct {
	auth     *auth.Service
	tenants  *tenant.Service
	catalog  *catalog.Service
	wallets  *billing.WalletService
	logs     *requestlog.Service
	payloads *payload.Service
	audit    *audit.Recorder
	logger   *slog.Logger
}

// NewHandler constructs the Admin router with all 63 /v1/admin endpoints.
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
		auth:     d.Auth,
		tenants:  d.Tenants,
		catalog:  d.Catalog,
		wallets:  d.Wallets,
		logs:     d.Logs,
		payloads: d.Payloads,
		audit:    d.Audit,
		logger:   logger,
	}

	public := router.Group("/v1/admin/auth")
	public.POST("/login", s.login)
	public.POST("/refresh", s.refresh)

	authed := router.Group("/v1/admin", ginx.AdminAuthMiddleware(d.Accounts))

	// 2.1 Auth & Personal Security
	authed.POST("/auth/logout", s.logout)
	authed.POST("/auth/totp/setup", s.setupTOTP)
	authed.POST("/auth/totp/confirm", s.confirmTOTP)
	authed.POST("/auth/recovery-codes", s.regenerateRecoveryCodes)
	authed.GET("/admins/me", s.getMe)

	// 2.2 Admins & Users
	authed.GET("/admins", s.listAdmins)
	authed.POST("/admins", ginx.RequireSuperAdmin(), s.createAdmin)
	authed.GET("/admins/:id", s.getAdmin)
	authed.PATCH("/admins/:id", ginx.RequireSuperAdmin(), s.updateAdmin)
	authed.GET("/users", s.listUsers)
	authed.POST("/users", s.createUser)
	authed.GET("/users/:id", s.getUser)
	authed.PATCH("/users/:id", s.updateUser)

	// 2.3 Workspaces, Members, Projects & API Keys
	authed.GET("/workspaces", s.listWorkspaces)
	authed.GET("/workspaces/by-user/:user_id", s.listWorkspacesByUser)
	authed.POST("/workspaces", s.createWorkspace)
	authed.GET("/workspaces/:id", s.getWorkspace)
	authed.PATCH("/workspaces/:id", s.updateWorkspace)
	authed.GET("/workspaces/:id/members", s.listMembers)
	authed.POST("/workspaces/:id/members", s.addMember)
	authed.PATCH("/workspaces/:id/members/:user_id", s.updateMemberRole)
	authed.DELETE("/workspaces/:id/members/:user_id", s.deleteMember)
	authed.GET("/workspaces/:id/projects", s.listProjects)
	authed.POST("/workspaces/:id/projects", s.createProject)
	authed.GET("/projects/:id", s.getProject)
	authed.PATCH("/projects/:id", s.updateProject)
	authed.GET("/projects/:id/api-keys", s.listAPIKeys)
	authed.POST("/api-keys/:id/revoke", s.revokeAPIKey)

	// 2.4 Catalog & Routes
	authed.GET("/providers", s.listProviders)
	authed.POST("/providers", s.createProvider)
	authed.GET("/providers/:id", s.getProvider)
	authed.PATCH("/providers/:id", s.updateProvider)
	authed.PUT("/providers/:id/credential", s.putProviderCredential)
	authed.DELETE("/providers/:id/credential", s.deleteProviderCredential)
	authed.GET("/providers/:id/models", s.listProviderModels)
	authed.POST("/providers/:id/models", s.createProviderModel)
	authed.GET("/provider-models/:id", s.getProviderModel)
	authed.PATCH("/provider-models/:id", s.updateProviderModel)
	authed.GET("/model-groups", s.listModelGroups)
	authed.POST("/model-groups", s.createModelGroup)
	authed.GET("/model-groups/:id", s.getModelGroup)
	authed.PATCH("/model-groups/:id", s.updateModelGroup)
	authed.GET("/model-groups/:id/downstream-models", s.listDownstreamModels)
	authed.POST("/model-groups/:id/downstream-models", s.createDownstreamModel)
	authed.GET("/downstream-models/:id", s.getDownstreamModel)
	authed.PATCH("/downstream-models/:id", s.updateDownstreamModel)
	authed.GET("/downstream-models/:id/routes", s.listRoutes)
	authed.POST("/downstream-models/:id/routes", s.createRoute)
	authed.GET("/routes/:id", s.getRoute)
	authed.PATCH("/routes/:id", s.updateRoute)

	// 2.5 Pricing, Wallets, Adjustments, Request Logs, Payloads & Audit
	authed.GET("/price-versions", s.listPriceVersions)
	authed.POST("/price-versions", s.createPriceVersion)
	authed.GET("/price-versions/:id", s.getPriceVersion)
	authed.GET("/workspaces/:id/wallet", s.getWallet)
	authed.POST("/workspaces/:id/wallet", s.createWallet)
	authed.PATCH("/workspaces/:id/wallet", s.updateWallet)
	authed.GET("/workspaces/:id/wallet/adjustments", s.listWalletAdjustments)
	authed.POST("/workspaces/:id/wallet/adjustments", s.adjustWallet)
	authed.GET("/workspaces/:id/request-logs", s.listRequestLogs)
	authed.GET("/workspaces/:id/request-logs/:request_id/payload", s.getRequestPayload)
	authed.GET("/audit-logs", s.listAuditLogs)

	return router
}

func (s *server) actor(c *gin.Context) tenant.Actor {
	adminAcc, _ := ginx.GetAdminPrincipal(c)
	return tenant.Actor{
		AdminID: &adminAcc.ID,
		IP:      ginx.ClientIP(c.Request),
	}
}

func (s *server) catalogActor(c *gin.Context) catalog.Actor {
	adminAcc, _ := ginx.GetAdminPrincipal(c)
	return catalog.Actor{
		AdminID: &adminAcc.ID,
		IP:      ginx.ClientIP(c.Request),
	}
}

func (s *server) billingActor(c *gin.Context) billing.Actor {
	adminAcc, _ := ginx.GetAdminPrincipal(c)
	return billing.Actor{
		AdminID: &adminAcc.ID,
		IP:      ginx.ClientIP(c.Request),
	}
}
