package adminhttp

import (
	"encoding/json"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/tenant"
)

// OptionalInt distinguishes an omitted JSON field from an explicit null or integer value.
type OptionalInt struct {
	Set bool
	Val *int
}

func (o *OptionalInt) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Val = nil
		return nil
	}
	var v int
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Val = &v
	return nil
}

type TokenResponseDTO struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

func mapTokens(p auth.TokenPair) TokenResponseDTO {
	return TokenResponseDTO{
		AccessToken:      p.AccessToken,
		RefreshToken:     p.RefreshToken,
		AccessExpiresAt:  p.AccessExpiresAt,
		RefreshExpiresAt: p.RefreshExpiresAt,
	}
}

type AdminAccountDTO struct {
	ID          uuid.UUID            `json:"id"`
	Email       string               `json:"email"`
	DisplayName *string              `json:"display_name"`
	Role        domain.AdminRole     `json:"role"`
	Status      domain.AccountStatus `json:"status"`
	TOTPEnabled bool                 `json:"totp_enabled"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

func mapAdmin(a domain.AdminAccount) AdminAccountDTO {
	return AdminAccountDTO{
		ID:          a.ID,
		Email:       a.Email,
		DisplayName: a.DisplayName,
		Role:        a.Role,
		Status:      a.Status,
		TOTPEnabled: a.TOTPEnabled,
		CreatedAt:   a.CreatedAt,
		UpdatedAt:   a.UpdatedAt,
	}
}

type UserAccountDTO struct {
	ID          uuid.UUID            `json:"id"`
	Email       string               `json:"email"`
	DisplayName *string              `json:"display_name"`
	Status      domain.AccountStatus `json:"status"`
	TOTPEnabled bool                 `json:"totp_enabled"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

func mapUser(u domain.UserAccount) UserAccountDTO {
	return UserAccountDTO{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Status:      u.Status,
		TOTPEnabled: u.TOTPEnabled,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

type WorkspaceDTO struct {
	ID         uuid.UUID              `json:"id"`
	Name       string                 `json:"name"`
	Slug       string                 `json:"slug"`
	Status     domain.WorkspaceStatus `json:"status"`
	ZDREnabled bool                   `json:"zdr_enabled"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

func mapWorkspace(w domain.Workspace) WorkspaceDTO {
	return WorkspaceDTO{
		ID:         w.ID,
		Name:       w.Name,
		Slug:       w.Slug,
		Status:     w.Status,
		ZDREnabled: w.ZDREnabled,
		CreatedAt:  w.CreatedAt,
		UpdatedAt:  w.UpdatedAt,
	}
}

type WorkspaceMemberDTO struct {
	WorkspaceID   uuid.UUID         `json:"workspace_id"`
	UserAccountID uuid.UUID         `json:"user_account_id"`
	Role          domain.MemberRole `json:"role"`
	Email         string            `json:"email"`
	DisplayName   *string           `json:"display_name"`
	CreatedAt     time.Time         `json:"created_at"`
}

func mapMember(m domain.WorkspaceMember) WorkspaceMemberDTO {
	return WorkspaceMemberDTO{
		WorkspaceID:   m.WorkspaceID,
		UserAccountID: m.UserAccountID,
		Role:          m.Role,
		Email:         m.Email,
		DisplayName:   m.DisplayName,
		CreatedAt:     m.CreatedAt,
	}
}

type ProjectDTO struct {
	ID          uuid.UUID            `json:"id"`
	WorkspaceID uuid.UUID            `json:"workspace_id"`
	Name        string               `json:"name"`
	Slug        string               `json:"slug"`
	Status      domain.ProjectStatus `json:"status"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

func mapProject(p domain.Project) ProjectDTO {
	return ProjectDTO{
		ID:          p.ID,
		WorkspaceID: p.WorkspaceID,
		Name:        p.Name,
		Slug:        p.Slug,
		Status:      p.Status,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

type APIKeyDTO struct {
	ID          uuid.UUID           `json:"id"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	ProjectID   uuid.UUID           `json:"project_id"`
	Name        string              `json:"name"`
	KeyPrefix   string              `json:"key_prefix"`
	Status      domain.APIKeyStatus `json:"status"`
	ExpiresAt   *time.Time          `json:"expires_at"`
	LastUsedAt  *time.Time          `json:"last_used_at"`
	CreatedAt   time.Time           `json:"created_at"`
	RevokedAt   *time.Time          `json:"revoked_at"`
}

func mapAPIKey(k domain.APIKey) APIKeyDTO {
	return APIKeyDTO{
		ID:          k.ID,
		WorkspaceID: k.WorkspaceID,
		ProjectID:   k.ProjectID,
		Name:        k.Name,
		KeyPrefix:   k.KeyPrefix,
		Status:      k.Status,
		ExpiresAt:   k.ExpiresAt,
		LastUsedAt:  k.LastUsedAt,
		CreatedAt:   k.CreatedAt,
		RevokedAt:   k.RevokedAt,
	}
}

type ProviderDTO struct {
	ID            uuid.UUID            `json:"id"`
	Name          string               `json:"name"`
	BaseURL       string               `json:"base_url"`
	HasCredential bool                 `json:"has_credential"`
	Status        domain.CatalogStatus `json:"status"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

func mapProvider(p domain.Provider) ProviderDTO {
	return ProviderDTO{
		ID:            p.ID,
		Name:          p.Name,
		BaseURL:       p.BaseURL,
		HasCredential: p.HasCredential,
		Status:        p.Status,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
	}
}

type ProviderModelDTO struct {
	ID            uuid.UUID            `json:"id"`
	ProviderID    uuid.UUID            `json:"provider_id"`
	UpstreamModel string               `json:"upstream_model"`
	Protocol      string               `json:"protocol"`
	Capabilities  json.RawMessage      `json:"capabilities"`
	Status        domain.CatalogStatus `json:"status"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

func mapProviderModel(pm domain.ProviderModel) ProviderModelDTO {
	caps := pm.CapabilitiesJSON
	if len(caps) == 0 {
		caps = []byte("{}")
	}
	return ProviderModelDTO{
		ID:            pm.ID,
		ProviderID:    pm.ProviderID,
		UpstreamModel: pm.UpstreamModel,
		Protocol:      pm.Protocol,
		Capabilities:  json.RawMessage(caps),
		Status:        pm.Status,
		CreatedAt:     pm.CreatedAt,
		UpdatedAt:     pm.UpdatedAt,
	}
}

type ModelGroupDTO struct {
	ID              uuid.UUID              `json:"id"`
	Name            string                 `json:"name"`
	Description     *string                `json:"description"`
	RoutingStrategy domain.RoutingStrategy `json:"routing_strategy"`
	Status          domain.CatalogStatus   `json:"status"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

func mapModelGroup(mg domain.ModelGroup) ModelGroupDTO {
	return ModelGroupDTO{
		ID:              mg.ID,
		Name:            mg.Name,
		Description:     mg.Description,
		RoutingStrategy: mg.RoutingStrategy,
		Status:          mg.Status,
		CreatedAt:       mg.CreatedAt,
		UpdatedAt:       mg.UpdatedAt,
	}
}

type DownstreamModelDTO struct {
	ID           uuid.UUID            `json:"id"`
	ModelGroupID uuid.UUID            `json:"model_group_id"`
	Name         string               `json:"name"`
	DisplayName  *string              `json:"display_name"`
	Capabilities json.RawMessage      `json:"capabilities"`
	Status       domain.CatalogStatus `json:"status"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
}

func mapDownstreamModel(dm domain.DownstreamModel) DownstreamModelDTO {
	caps := dm.CapabilitiesJSON
	if len(caps) == 0 {
		caps = []byte("{}")
	}
	return DownstreamModelDTO{
		ID:           dm.ID,
		ModelGroupID: dm.ModelGroupID,
		Name:         dm.Name,
		DisplayName:  dm.DisplayName,
		Capabilities: json.RawMessage(caps),
		Status:       dm.Status,
		CreatedAt:    dm.CreatedAt,
		UpdatedAt:    dm.UpdatedAt,
	}
}

type RouteDTO struct {
	ID                uuid.UUID            `json:"id"`
	DownstreamModelID uuid.UUID            `json:"downstream_model_id"`
	ProviderModelID   uuid.UUID            `json:"provider_model_id"`
	Priority          int                  `json:"priority"`
	Weight            int                  `json:"weight"`
	MaxConcurrency    *int                 `json:"max_concurrency"`
	Status            domain.CatalogStatus `json:"status"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}

func mapRoute(rt domain.Route) RouteDTO {
	return RouteDTO{
		ID:                rt.ID,
		DownstreamModelID: rt.DownstreamModelID,
		ProviderModelID:   rt.ProviderModelID,
		Priority:          rt.Priority,
		Weight:            rt.Weight,
		MaxConcurrency:    rt.MaxConcurrency,
		Status:            rt.Status,
		CreatedAt:         rt.CreatedAt,
		UpdatedAt:         rt.UpdatedAt,
	}
}

type PriceVersionDTO struct {
	ID                   uuid.UUID         `json:"id"`
	Scope                domain.PriceScope `json:"scope"`
	DownstreamModelID    *uuid.UUID        `json:"downstream_model_id"`
	ProviderModelID      *uuid.UUID        `json:"provider_model_id"`
	Currency             string            `json:"currency"`
	InputPerMillion      string            `json:"input_per_million"`
	OutputPerMillion     string            `json:"output_per_million"`
	CacheReadPerMillion  string            `json:"cache_read_per_million"`
	CacheWritePerMillion string            `json:"cache_write_per_million"`
	EffectiveAt          time.Time         `json:"effective_at"`
	CreatedAt            time.Time         `json:"created_at"`
}

func mapPriceVersion(p domain.PriceVersion) PriceVersionDTO {
	return PriceVersionDTO{
		ID:                   p.ID,
		Scope:                p.Scope,
		DownstreamModelID:    p.DownstreamModelID,
		ProviderModelID:      p.ProviderModelID,
		Currency:             p.Currency,
		InputPerMillion:      p.InputPerMillion.String(),
		OutputPerMillion:     p.OutputPerMillion.String(),
		CacheReadPerMillion:  p.CacheReadPerMillion.String(),
		CacheWritePerMillion: p.CacheWritePerMillion.String(),
		EffectiveAt:          p.EffectiveAt,
		CreatedAt:            p.CreatedAt,
	}
}

type WalletDTO struct {
	ID          uuid.UUID           `json:"id"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	Currency    string              `json:"currency"`
	Status      domain.WalletStatus `json:"status"`
	Balance     string              `json:"balance"`
	Version     int64               `json:"version"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
}

func mapWallet(w domain.Wallet) WalletDTO {
	return WalletDTO{
		ID:          w.ID,
		WorkspaceID: w.WorkspaceID,
		Currency:    w.Currency,
		Status:      w.Status,
		Balance:     w.Balance.String(),
		Version:     w.Version,
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
}

type WalletAdjustmentDTO struct {
	ID             uuid.UUID                  `json:"id"`
	WalletID       uuid.UUID                  `json:"wallet_id"`
	WorkspaceID    uuid.UUID                  `json:"workspace_id"`
	ActorAdminID   *uuid.UUID                 `json:"actor_admin_id"`
	IdempotencyKey *string                    `json:"idempotency_key"`
	Direction      domain.AdjustmentDirection `json:"direction"`
	Amount         string                     `json:"amount"`
	BalanceAfter   string                     `json:"balance_after"`
	Reason         *string                    `json:"reason"`
	CreatedAt      time.Time                  `json:"created_at"`
}

func mapWalletAdjustment(a domain.WalletAdjustment) WalletAdjustmentDTO {
	return WalletAdjustmentDTO{
		ID:             a.ID,
		WalletID:       a.WalletID,
		WorkspaceID:    a.WorkspaceID,
		ActorAdminID:   a.ActorAdminID,
		IdempotencyKey: a.IdempotencyKey,
		Direction:      a.Direction,
		Amount:         a.Amount.String(),
		BalanceAfter:   a.BalanceAfter.String(),
		Reason:         a.Reason,
		CreatedAt:      a.CreatedAt,
	}
}

type AdminRequestLogDTO struct {
	RequestID        uuid.UUID  `json:"request_id"`
	OccurredAt       time.Time  `json:"occurred_at"`
	WorkspaceID      uuid.UUID  `json:"workspace_id"`
	ProjectID        *uuid.UUID `json:"project_id"`
	APIKeyID         *uuid.UUID `json:"api_key_id"`
	WalletID         *uuid.UUID `json:"wallet_id"`
	InboundProtocol  string     `json:"inbound_protocol"`
	UpstreamProtocol *string    `json:"upstream_protocol"`
	Model            string     `json:"model"`
	ProviderID       *uuid.UUID `json:"provider_id"`
	ProviderModel    *string    `json:"provider_model"`
	Stream           bool       `json:"stream"`
	StatusCode       uint16     `json:"status_code"`
	Outcome          string     `json:"outcome"`
	ErrorType        *string    `json:"error_type"`
	TTFTMs           uint32     `json:"ttft_ms"`
	DurationMs       uint32     `json:"duration_ms"`
	InputTokens      uint64     `json:"input_tokens"`
	OutputTokens     uint64     `json:"output_tokens"`
	CacheReadTokens  uint64     `json:"cache_read_tokens"`
	CacheWriteTokens uint64     `json:"cache_write_tokens"`
	UsageSource      *string    `json:"usage_source"`
	Amount           string     `json:"amount"`
	Currency         *string    `json:"currency"`
	ZDR              bool       `json:"zdr"`
	RiskFlagged      bool       `json:"risk_flagged"`
	RetentionTier    string     `json:"retention_tier"`
	HasArchive       bool       `json:"has_archive"`
}

func mapAdminRequestLog(item requestlog.AdminLogItem) AdminRequestLogDTO {
	return AdminRequestLogDTO{
		RequestID:        item.RequestID,
		OccurredAt:       item.OccurredAt,
		WorkspaceID:      item.WorkspaceID,
		ProjectID:        item.ProjectID,
		APIKeyID:         item.APIKeyID,
		WalletID:         item.WalletID,
		InboundProtocol:  item.InboundProtocol,
		UpstreamProtocol: item.UpstreamProtocol,
		Model:            item.Model,
		ProviderID:       item.ProviderID,
		ProviderModel:    item.ProviderModel,
		Stream:           item.Stream,
		StatusCode:       item.StatusCode,
		Outcome:          item.Outcome,
		ErrorType:        item.ErrorType,
		TTFTMs:           item.TTFTMs,
		DurationMs:       item.DurationMs,
		InputTokens:      item.InputTokens,
		OutputTokens:     item.OutputTokens,
		CacheReadTokens:  item.CacheReadTokens,
		CacheWriteTokens: item.CacheWriteTokens,
		UsageSource:      item.UsageSource,
		Amount:           item.Amount,
		Currency:         item.Currency,
		ZDR:              item.ZDR,
		RiskFlagged:      item.RiskFlagged,
		RetentionTier:    item.RetentionTier,
		HasArchive:       item.HasArchive,
	}
}

type AuditLogDTO struct {
	ID           uuid.UUID       `json:"id"`
	WorkspaceID  *uuid.UUID      `json:"workspace_id"`
	ActorAdminID *uuid.UUID      `json:"actor_admin_id"`
	ActorUserID  *uuid.UUID      `json:"actor_user_id"`
	Action       string          `json:"action"`
	ObjectType   string          `json:"object_type"`
	ObjectID     string          `json:"object_id"`
	BeforeJSON   json.RawMessage `json:"before_json"`
	AfterJSON    json.RawMessage `json:"after_json"`
	IP           *netip.Addr     `json:"ip"`
	CreatedAt    time.Time       `json:"created_at"`
}

func mapAuditLog(a domain.AuditLog) AuditLogDTO {
	var before, after json.RawMessage
	if len(a.BeforeJSON) > 0 {
		before = json.RawMessage(a.BeforeJSON)
	}
	if len(a.AfterJSON) > 0 {
		after = json.RawMessage(a.AfterJSON)
	}
	return AuditLogDTO{
		ID:           a.ID,
		WorkspaceID:  a.WorkspaceID,
		ActorAdminID: a.ActorAdminID,
		ActorUserID:  a.ActorUserID,
		Action:       a.Action,
		ObjectType:   a.ObjectType,
		ObjectID:     a.ObjectID,
		BeforeJSON:   before,
		AfterJSON:    after,
		IP:           a.IP,
		CreatedAt:    a.CreatedAt,
	}
}

func mapSlice[S, D any](src []S, fn func(S) D) []D {
	out := make([]D, 0, len(src))
	for _, item := range src {
		out = append(out, fn(item))
	}
	return out
}

// Unused blank imports protection if needed by future handlers:
var (
	_ = audit.Entry{}
	_ = billing.Actor{}
	_ = catalog.Actor{}
	_ = tenant.Actor{}
)
