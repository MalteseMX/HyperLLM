package domain

import (
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

type AccountStatus string

const (
	AccountStatusActive    AccountStatus = "active"
	AccountStatusSuspended AccountStatus = "suspended"
	AccountStatusClosed    AccountStatus = "closed"
)

func (s AccountStatus) Valid() bool {
	return s == AccountStatusActive || s == AccountStatusSuspended || s == AccountStatusClosed
}

type AdminRole string

const (
	AdminRoleSuperAdmin AdminRole = "super_admin"
	AdminRoleAdmin      AdminRole = "admin"
)

func (r AdminRole) Valid() bool {
	return r == AdminRoleSuperAdmin || r == AdminRoleAdmin
}

type WorkspaceStatus string

const (
	WorkspaceStatusActive    WorkspaceStatus = "active"
	WorkspaceStatusSuspended WorkspaceStatus = "suspended"
	WorkspaceStatusClosed    WorkspaceStatus = "closed"
)

func (s WorkspaceStatus) Valid() bool {
	return s == WorkspaceStatusActive || s == WorkspaceStatusSuspended || s == WorkspaceStatusClosed
}

type MemberRole string

const (
	MemberRoleOwner  MemberRole = "owner"
	MemberRoleAdmin  MemberRole = "admin"
	MemberRoleMember MemberRole = "member"
)

func (r MemberRole) Valid() bool {
	return r == MemberRoleOwner || r == MemberRoleAdmin || r == MemberRoleMember
}

// Rank orders workspace roles for minimum-role checks.
func (r MemberRole) Rank() int {
	switch r {
	case MemberRoleOwner:
		return 3
	case MemberRoleAdmin:
		return 2
	case MemberRoleMember:
		return 1
	default:
		return 0
	}
}

type ProjectStatus string

const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusArchived ProjectStatus = "archived"
)

func (s ProjectStatus) Valid() bool {
	return s == ProjectStatusActive || s == ProjectStatusArchived
}

type APIKeyStatus string

const (
	APIKeyStatusActive  APIKeyStatus = "active"
	APIKeyStatusRevoked APIKeyStatus = "revoked"
)

type CatalogStatus string

const (
	CatalogStatusActive   CatalogStatus = "active"
	CatalogStatusDisabled CatalogStatus = "disabled"
	CatalogStatusArchived CatalogStatus = "archived"
)

func (s CatalogStatus) Valid() bool {
	return s == CatalogStatusActive || s == CatalogStatusDisabled || s == CatalogStatusArchived
}

type RoutingStrategy string

const (
	RoutingPriorityWeighted RoutingStrategy = "priority_weighted"
	RoutingLeastInflight    RoutingStrategy = "least_inflight"
	RoutingLeastLatency     RoutingStrategy = "least_latency"
	RoutingCostFirst        RoutingStrategy = "cost_first"
	RoutingStickyCache      RoutingStrategy = "sticky_cache"
)

func (s RoutingStrategy) Valid() bool {
	switch s {
	case RoutingPriorityWeighted, RoutingLeastInflight, RoutingLeastLatency, RoutingCostFirst, RoutingStickyCache:
		return true
	default:
		return false
	}
}

type PriceScope string

const (
	PriceScopeDownstream PriceScope = "downstream"
	PriceScopeProvider   PriceScope = "provider"
)

func (s PriceScope) Valid() bool {
	return s == PriceScopeDownstream || s == PriceScopeProvider
}

type WalletStatus string

const (
	WalletStatusActive    WalletStatus = "active"
	WalletStatusSuspended WalletStatus = "suspended"
	WalletStatusClosed    WalletStatus = "closed"
)

func (s WalletStatus) Valid() bool {
	return s == WalletStatusActive || s == WalletStatusSuspended || s == WalletStatusClosed
}

type AdjustmentDirection string

const (
	AdjustmentCredit AdjustmentDirection = "credit"
	AdjustmentDebit  AdjustmentDirection = "debit"
)

func (d AdjustmentDirection) Valid() bool {
	return d == AdjustmentCredit || d == AdjustmentDebit
}

type RetentionTier string

const (
	RetentionStandard   RetentionTier = "standard"
	RetentionZDR        RetentionTier = "zdr"
	RetentionZDRFlagged RetentionTier = "zdr_flagged"
)

type UsageSource string

const (
	UsageSourceUpstream         UsageSource = "upstream"
	UsageSourceEstimatedPartial UsageSource = "estimated_partial"
	UsageSourceEstimated        UsageSource = "estimated"
)

type RequestOutcome string

const (
	OutcomeSuccess  RequestOutcome = "success"
	OutcomeError    RequestOutcome = "error"
	OutcomeTimeout  RequestOutcome = "timeout"
	OutcomeCanceled RequestOutcome = "canceled"
)

type UserAccount struct {
	ID          uuid.UUID
	Email       string
	DisplayName *string
	Status      AccountStatus
	TOTPEnabled bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type AdminAccount struct {
	ID          uuid.UUID
	Email       string
	DisplayName *string
	Role        AdminRole
	Status      AccountStatus
	TOTPEnabled bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Credential struct {
	AccountID            uuid.UUID
	PasswordHash         string
	TOTPSecretCiphertext *string
	TOTPKeyVersion       *string
	TOTPEnabled          bool
	RecoveryCodes        []string
	FailedAttempts       int
	LockedUntil          *time.Time
}

type Session struct {
	ID               uuid.UUID
	AccountID        uuid.UUID
	AccessTokenHash  string
	RefreshTokenHash string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	CreatedAt        time.Time
	LastUsedAt       *time.Time
	RevokedAt        *time.Time
}

type Workspace struct {
	ID         uuid.UUID
	Name       string
	Slug       string
	Status     WorkspaceStatus
	ZDREnabled bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type WorkspaceMember struct {
	WorkspaceID   uuid.UUID
	UserAccountID uuid.UUID
	Role          MemberRole
	Email         string
	DisplayName   *string
	CreatedAt     time.Time
}

type Project struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	Slug        string
	Status      ProjectStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type APIKey struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	KeyPrefix   string
	KeyHash     string
	Status      APIKeyStatus
	ExpiresAt   *time.Time
	LastUsedAt  *time.Time
	CreatedAt   time.Time
	RevokedAt   *time.Time
}

// CachedAPIKey mirrors the snake_case JSON cached in Redis for gateway auth.
type CachedAPIKey struct {
	APIKeyID        uuid.UUID       `json:"api_key_id"`
	WorkspaceID     uuid.UUID       `json:"workspace_id"`
	ProjectID       uuid.UUID       `json:"project_id"`
	WalletID        uuid.UUID       `json:"wallet_id"`
	Currency        string          `json:"currency"`
	Status          APIKeyStatus    `json:"status"`
	ProjectStatus   ProjectStatus   `json:"project_status"`
	WorkspaceStatus WorkspaceStatus `json:"workspace_status"`
	WalletStatus    WalletStatus    `json:"wallet_status"`
	ExpiresAt       *time.Time      `json:"expires_at"`
	ZDREnabled      bool            `json:"zdr_enabled"`
}

type Provider struct {
	ID                   uuid.UUID
	Name                 string
	BaseURL              string
	CredentialCiphertext *string
	CredentialKeyVersion *string
	HasCredential        bool
	Status               CatalogStatus
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type ProviderModel struct {
	ID               uuid.UUID
	ProviderID       uuid.UUID
	UpstreamModel    string
	Protocol         string
	CapabilitiesJSON []byte
	Status           CatalogStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type ModelGroup struct {
	ID              uuid.UUID
	Name            string
	Description     *string
	RoutingStrategy RoutingStrategy
	Status          CatalogStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type DownstreamModel struct {
	ID               uuid.UUID
	ModelGroupID     uuid.UUID
	ModelGroupName   string
	Name             string
	DisplayName      *string
	CapabilitiesJSON []byte
	Status           CatalogStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type Route struct {
	ID                uuid.UUID
	DownstreamModelID uuid.UUID
	ProviderModelID   uuid.UUID
	Priority          int
	Weight            int
	MaxConcurrency    *int
	Status            CatalogStatus
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type PriceVersion struct {
	ID                   uuid.UUID
	Scope                PriceScope
	DownstreamModelID    *uuid.UUID
	ProviderModelID      *uuid.UUID
	Currency             string
	InputPerMillion      Money
	OutputPerMillion     Money
	CacheReadPerMillion  Money
	CacheWritePerMillion Money
	EffectiveAt          time.Time
	CreatedAt            time.Time
}

type Wallet struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Currency    string
	Status      WalletStatus
	Balance     Money
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type WalletAdjustment struct {
	ID             uuid.UUID
	WalletID       uuid.UUID
	WorkspaceID    uuid.UUID
	ActorAdminID   *uuid.UUID
	IdempotencyKey *string
	Direction      AdjustmentDirection
	Amount         Money
	BalanceAfter   Money
	Reason         *string
	CreatedAt      time.Time
}

type AuditLog struct {
	ID           uuid.UUID
	WorkspaceID  *uuid.UUID
	ActorAdminID *uuid.UUID
	ActorUserID  *uuid.UUID
	Action       string
	ObjectType   string
	ObjectID     string
	BeforeJSON   []byte
	AfterJSON    []byte
	IP           *netip.Addr
	CreatedAt    time.Time
}

// NormalizeEmail lowercases and trims an email address and validates basic syntax.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || strings.ContainsAny(email, " \t\r\n") {
		return "", NewError(ErrValidation, "invalid email address")
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 || at != strings.LastIndexByte(email, '@') || at == len(email)-1 {
		return "", NewError(ErrValidation, "invalid email address")
	}
	return email, nil
}

// ValidateCurrency verifies a 3-letter uppercase ISO currency code.
func ValidateCurrency(raw string) (string, error) {
	currency := strings.TrimSpace(raw)
	if len(currency) != 3 {
		return "", NewError(ErrValidation, "currency must be a 3-letter uppercase ISO code")
	}
	for i := 0; i < 3; i++ {
		if currency[i] < 'A' || currency[i] > 'Z' {
			return "", NewError(ErrValidation, "currency must be a 3-letter uppercase ISO code")
		}
	}
	return currency, nil
}

// NormalizeProviderBaseURL validates an upstream base_url, trims trailing
// slashes, and appends /v1 when the URL has no path or only "/".
func NormalizeProviderBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", NewError(ErrValidation, "base_url is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", NewError(ErrValidation, "base_url must be a valid http or https URL")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	cleanPath := strings.TrimRight(parsed.Path, "/")
	if cleanPath == "" {
		parsed.Path = "/v1"
	} else {
		parsed.Path = cleanPath
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}
