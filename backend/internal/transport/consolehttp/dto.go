package consolehttp

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/requestlog"
)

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

type APIKeyCreateResultDTO struct {
	Key       APIKeyDTO `json:"key"`
	Plaintext string    `json:"plaintext"`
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

type ConsoleModelDTO struct {
	ID           uuid.UUID            `json:"id"`
	ModelGroupID uuid.UUID            `json:"model_group_id"`
	ModelGroup   string               `json:"model_group"`
	Name         string               `json:"name"`
	DisplayName  *string              `json:"display_name"`
	Capabilities json.RawMessage      `json:"capabilities"`
	Status       domain.CatalogStatus `json:"status"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
}

func mapConsoleModel(m domain.DownstreamModel) ConsoleModelDTO {
	caps := m.CapabilitiesJSON
	if len(caps) == 0 {
		caps = []byte(`{}`)
	}
	return ConsoleModelDTO{
		ID:           m.ID,
		ModelGroupID: m.ModelGroupID,
		ModelGroup:   m.ModelGroupName,
		Name:         m.Name,
		DisplayName:  m.DisplayName,
		Capabilities: json.RawMessage(caps),
		Status:       m.Status,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

// ConsoleRequestLogDTO deliberately omits upstream provider_id, provider_model,
// wallet_id, and all archive pointers.
type ConsoleRequestLogDTO struct {
	RequestID        uuid.UUID  `json:"request_id"`
	OccurredAt       time.Time  `json:"occurred_at"`
	WorkspaceID      uuid.UUID  `json:"workspace_id"`
	ProjectID        *uuid.UUID `json:"project_id"`
	APIKeyID         *uuid.UUID `json:"api_key_id"`
	InboundProtocol  string     `json:"inbound_protocol"`
	UpstreamProtocol *string    `json:"upstream_protocol"`
	Model            string     `json:"model"`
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
}

func mapConsoleRequestLog(item requestlog.ConsoleLogItem) ConsoleRequestLogDTO {
	return ConsoleRequestLogDTO{
		RequestID:        item.RequestID,
		OccurredAt:       item.OccurredAt,
		WorkspaceID:      item.WorkspaceID,
		ProjectID:        item.ProjectID,
		APIKeyID:         item.APIKeyID,
		InboundProtocol:  item.InboundProtocol,
		UpstreamProtocol: item.UpstreamProtocol,
		Model:            item.Model,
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
	}
}

func mapSlice[S, D any](src []S, fn func(S) D) []D {
	out := make([]D, 0, len(src))
	for _, item := range src {
		out = append(out, fn(item))
	}
	return out
}
