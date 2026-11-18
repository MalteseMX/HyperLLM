package catalog

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
)

// ReloadPublisher broadcasts config reload signals to gateways after catalog mutations.
type ReloadPublisher interface {
	PublishReload(ctx context.Context) error
}

// Actor identifies the admin operator for audit logging.
type Actor struct {
	AdminID *uuid.UUID
	IP      *netip.Addr
}

// Service implements provider, model catalog, routing, and pricing management.
type Service struct {
	tx       *postgres.TxManager
	catalog  *postgres.CatalogRepo
	audit    *audit.Recorder
	cipher   *crypto.CredentialCipher
	reloader ReloadPublisher
	logger   *slog.Logger
}

func NewService(
	tx *postgres.TxManager,
	catalog *postgres.CatalogRepo,
	auditRec *audit.Recorder,
	cipher *crypto.CredentialCipher,
	reloader ReloadPublisher,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		tx:       tx,
		catalog:  catalog,
		audit:    auditRec,
		cipher:   cipher,
		reloader: reloader,
		logger:   logger,
	}
}

// --- Providers ---

func (s *Service) ListProviders(ctx context.Context, limit, offset int) ([]domain.Provider, bool, error) {
	limit, offset, err := normalizePage(limit, offset)
	if err != nil {
		return nil, false, err
	}
	return s.catalog.ListProviders(ctx, limit, offset)
}

func (s *Service) GetProvider(ctx context.Context, id uuid.UUID) (domain.Provider, error) {
	return s.catalog.GetProviderByID(ctx, nil, id)
}

func (s *Service) CreateProvider(ctx context.Context, actor Actor, name, baseURL string, credential *string) (domain.Provider, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return domain.Provider{}, domain.NewError(domain.ErrValidation, "name is required")
	}
	normURL, err := domain.NormalizeProviderBaseURL(baseURL)
	if err != nil {
		return domain.Provider{}, err
	}

	var ciphertext, keyVer *string
	if credential != nil && *credential != "" {
		ct, ver, encErr := s.cipher.Encrypt(*credential)
		if encErr != nil {
			return domain.Provider{}, encErr
		}
		ciphertext = &ct
		keyVer = &ver
	}

	var out domain.Provider
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		created, cErr := s.catalog.CreateProvider(ctx, qtx, cleanName, normURL, ciphertext, keyVer)
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "provider",
			ObjectID:     created.ID.String(),
			After:        providerAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Provider{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

type ProviderUpdateInput struct {
	Name    *string
	BaseURL *string
	Status  *domain.CatalogStatus
}

func (s *Service) UpdateProvider(ctx context.Context, actor Actor, id uuid.UUID, in ProviderUpdateInput) (domain.Provider, error) {
	var out domain.Provider
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetProviderByID(ctx, qtx, id)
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
		if in.BaseURL != nil {
			normURL, uErr := domain.NormalizeProviderBaseURL(*in.BaseURL)
			if uErr != nil {
				return uErr
			}
			after.BaseURL = normURL
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid status")
			}
			after.Status = *in.Status
		}
		updated, uErr := s.catalog.UpdateProvider(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "provider",
			ObjectID:     updated.ID.String(),
			Before:       providerAudit(before),
			After:        providerAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Provider{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

func (s *Service) RotateProviderCredential(ctx context.Context, actor Actor, id uuid.UUID, credential string) (domain.Provider, error) {
	if credential == "" {
		return domain.Provider{}, domain.NewError(domain.ErrValidation, "credential is required")
	}
	ct, ver, err := s.cipher.Encrypt(credential)
	if err != nil {
		return domain.Provider{}, err
	}

	var out domain.Provider
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetProviderByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		updated, uErr := s.catalog.UpdateProviderCredential(ctx, qtx, id, ct, ver)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "rotate",
			ObjectType:   "provider",
			ObjectID:     updated.ID.String(),
			Before:       providerAudit(before),
			After:        providerAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Provider{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

func (s *Service) DeleteProviderCredential(ctx context.Context, actor Actor, id uuid.UUID) (domain.Provider, error) {
	var out domain.Provider
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetProviderByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		updated, uErr := s.catalog.ClearProviderCredential(ctx, qtx, id)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "delete",
			ObjectType:   "provider",
			ObjectID:     updated.ID.String(),
			Before:       providerAudit(before),
			After:        providerAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Provider{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

// --- Provider Models ---

func (s *Service) ListProviderModels(ctx context.Context, providerID uuid.UUID) ([]domain.ProviderModel, error) {
	if _, err := s.catalog.GetProviderByID(ctx, nil, providerID); err != nil {
		return nil, err
	}
	return s.catalog.ListProviderModelsByProviderID(ctx, providerID)
}

func (s *Service) GetProviderModel(ctx context.Context, id uuid.UUID) (domain.ProviderModel, error) {
	return s.catalog.GetProviderModelByID(ctx, nil, id)
}

func (s *Service) CreateProviderModel(ctx context.Context, actor Actor, providerID uuid.UUID, upstreamModel, protoStr string, capabilities []byte) (domain.ProviderModel, error) {
	cleanModel := strings.TrimSpace(upstreamModel)
	if cleanModel == "" {
		return domain.ProviderModel{}, domain.NewError(domain.ErrValidation, "upstream_model is required")
	}
	if !isSupportedProtocol(protoStr) {
		return domain.ProviderModel{}, domain.NewError(domain.ErrValidation, "invalid protocol")
	}
	caps, err := validateCapabilitiesJSON(capabilities)
	if err != nil {
		return domain.ProviderModel{}, err
	}

	var out domain.ProviderModel
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, gErr := s.catalog.GetProviderByID(ctx, qtx, providerID); gErr != nil {
			return gErr
		}
		created, cErr := s.catalog.CreateProviderModel(ctx, qtx, domain.ProviderModel{
			ProviderID:       providerID,
			UpstreamModel:    cleanModel,
			Protocol:         protoStr,
			CapabilitiesJSON: caps,
		})
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "provider_model",
			ObjectID:     created.ID.String(),
			After:        providerModelAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.ProviderModel{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

type ProviderModelUpdateInput struct {
	UpstreamModel *string
	Protocol      *string
	Capabilities  []byte
	Status        *domain.CatalogStatus
}

func (s *Service) UpdateProviderModel(ctx context.Context, actor Actor, id uuid.UUID, in ProviderModelUpdateInput) (domain.ProviderModel, error) {
	var out domain.ProviderModel
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetProviderModelByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		after := before
		if in.UpstreamModel != nil {
			v := strings.TrimSpace(*in.UpstreamModel)
			if v == "" {
				return domain.NewError(domain.ErrValidation, "upstream_model must not be empty")
			}
			after.UpstreamModel = v
		}
		if in.Protocol != nil {
			if !isSupportedProtocol(*in.Protocol) {
				return domain.NewError(domain.ErrValidation, "invalid protocol")
			}
			after.Protocol = *in.Protocol
		}
		if in.Capabilities != nil {
			caps, cErr := validateCapabilitiesJSON(in.Capabilities)
			if cErr != nil {
				return cErr
			}
			after.CapabilitiesJSON = caps
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid status")
			}
			after.Status = *in.Status
		}

		updated, uErr := s.catalog.UpdateProviderModel(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "provider_model",
			ObjectID:     updated.ID.String(),
			Before:       providerModelAudit(before),
			After:        providerModelAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.ProviderModel{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

// --- Model Groups ---

func (s *Service) ListModelGroups(ctx context.Context, limit, offset int) ([]domain.ModelGroup, bool, error) {
	limit, offset, err := normalizePage(limit, offset)
	if err != nil {
		return nil, false, err
	}
	return s.catalog.ListModelGroups(ctx, limit, offset)
}

func (s *Service) GetModelGroup(ctx context.Context, id uuid.UUID) (domain.ModelGroup, error) {
	return s.catalog.GetModelGroupByID(ctx, nil, id)
}

func (s *Service) CreateModelGroup(ctx context.Context, actor Actor, name string, desc *string, strategy domain.RoutingStrategy) (domain.ModelGroup, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return domain.ModelGroup{}, domain.NewError(domain.ErrValidation, "name is required")
	}
	if strategy == "" {
		strategy = domain.RoutingPriorityWeighted
	}
	if !strategy.Valid() {
		return domain.ModelGroup{}, domain.NewError(domain.ErrValidation, "invalid routing_strategy")
	}

	var out domain.ModelGroup
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		created, cErr := s.catalog.CreateModelGroup(ctx, qtx, cleanName, desc, strategy)
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "model_group",
			ObjectID:     created.ID.String(),
			After:        modelGroupAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.ModelGroup{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

type ModelGroupUpdateInput struct {
	Name            *string
	Description     *string
	RoutingStrategy *domain.RoutingStrategy
	Status          *domain.CatalogStatus
}

func (s *Service) UpdateModelGroup(ctx context.Context, actor Actor, id uuid.UUID, in ModelGroupUpdateInput) (domain.ModelGroup, error) {
	var out domain.ModelGroup
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetModelGroupByID(ctx, qtx, id)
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
		if in.Description != nil {
			after.Description = in.Description
		}
		if in.RoutingStrategy != nil {
			if !in.RoutingStrategy.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid routing_strategy")
			}
			after.RoutingStrategy = *in.RoutingStrategy
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid status")
			}
			after.Status = *in.Status
		}
		updated, uErr := s.catalog.UpdateModelGroup(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "model_group",
			ObjectID:     updated.ID.String(),
			Before:       modelGroupAudit(before),
			After:        modelGroupAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.ModelGroup{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

// --- Downstream Models ---

func (s *Service) ListDownstreamModelsByGroup(ctx context.Context, groupID uuid.UUID) ([]domain.DownstreamModel, error) {
	if _, err := s.catalog.GetModelGroupByID(ctx, nil, groupID); err != nil {
		return nil, err
	}
	return s.catalog.ListDownstreamModelsByGroupID(ctx, groupID)
}

func (s *Service) ListActiveDownstreamModels(ctx context.Context) ([]domain.DownstreamModel, error) {
	return s.catalog.ListActiveDownstreamModels(ctx)
}

func (s *Service) GetActiveDownstreamModelByName(ctx context.Context, name string) (domain.DownstreamModel, error) {
	return s.catalog.GetActiveDownstreamModelByName(ctx, strings.TrimSpace(name))
}

func (s *Service) GetDownstreamModel(ctx context.Context, id uuid.UUID) (domain.DownstreamModel, error) {
	return s.catalog.GetDownstreamModelByID(ctx, nil, id)
}

func (s *Service) CreateDownstreamModel(ctx context.Context, actor Actor, groupID uuid.UUID, name string, displayName *string, capabilities []byte) (domain.DownstreamModel, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return domain.DownstreamModel{}, domain.NewError(domain.ErrValidation, "name is required")
	}
	caps, err := validateCapabilitiesJSON(capabilities)
	if err != nil {
		return domain.DownstreamModel{}, err
	}

	var out domain.DownstreamModel
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, gErr := s.catalog.GetModelGroupByID(ctx, qtx, groupID); gErr != nil {
			return gErr
		}
		created, cErr := s.catalog.CreateDownstreamModel(ctx, qtx, domain.DownstreamModel{
			ModelGroupID:     groupID,
			Name:             cleanName,
			DisplayName:      displayName,
			CapabilitiesJSON: caps,
		})
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "downstream_model",
			ObjectID:     created.ID.String(),
			After:        downstreamModelAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.DownstreamModel{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

type DownstreamModelUpdateInput struct {
	Name         *string
	DisplayName  *string
	Capabilities []byte
	Status       *domain.CatalogStatus
}

func (s *Service) UpdateDownstreamModel(ctx context.Context, actor Actor, id uuid.UUID, in DownstreamModelUpdateInput) (domain.DownstreamModel, error) {
	var out domain.DownstreamModel
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetDownstreamModelByID(ctx, qtx, id)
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
		if in.DisplayName != nil {
			after.DisplayName = in.DisplayName
		}
		if in.Capabilities != nil {
			caps, cErr := validateCapabilitiesJSON(in.Capabilities)
			if cErr != nil {
				return cErr
			}
			after.CapabilitiesJSON = caps
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid status")
			}
			after.Status = *in.Status
		}
		updated, uErr := s.catalog.UpdateDownstreamModel(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "downstream_model",
			ObjectID:     updated.ID.String(),
			Before:       downstreamModelAudit(before),
			After:        downstreamModelAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.DownstreamModel{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

// --- Routes ---

func (s *Service) ListRoutesByDownstreamModel(ctx context.Context, downstreamModelID uuid.UUID) ([]domain.Route, error) {
	if _, err := s.catalog.GetDownstreamModelByID(ctx, nil, downstreamModelID); err != nil {
		return nil, err
	}
	return s.catalog.ListRoutesByDownstreamModelID(ctx, downstreamModelID)
}

func (s *Service) GetRoute(ctx context.Context, id uuid.UUID) (domain.Route, error) {
	return s.catalog.GetRouteByID(ctx, nil, id)
}

func (s *Service) CreateRoute(ctx context.Context, actor Actor, downstreamModelID, providerModelID uuid.UUID, priority, weight int, maxConcurrency *int) (domain.Route, error) {
	if weight < 0 {
		return domain.Route{}, domain.NewError(domain.ErrValidation, "weight must be >= 0")
	}
	if maxConcurrency != nil && *maxConcurrency <= 0 {
		return domain.Route{}, domain.NewError(domain.ErrValidation, "max_concurrency must be > 0")
	}

	var out domain.Route
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if _, gErr := s.catalog.GetDownstreamModelByID(ctx, qtx, downstreamModelID); gErr != nil {
			return gErr
		}
		if _, pErr := s.catalog.GetProviderModelByID(ctx, qtx, providerModelID); pErr != nil {
			return pErr
		}
		created, cErr := s.catalog.CreateRoute(ctx, qtx, domain.Route{
			DownstreamModelID: downstreamModelID,
			ProviderModelID:   providerModelID,
			Priority:          priority,
			Weight:            weight,
			MaxConcurrency:    maxConcurrency,
		})
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "route",
			ObjectID:     created.ID.String(),
			After:        routeAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Route{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

type RouteUpdateInput struct {
	Priority          *int
	Weight            *int
	MaxConcurrencySet bool
	MaxConcurrency    *int
	Status            *domain.CatalogStatus
}

func (s *Service) UpdateRoute(ctx context.Context, actor Actor, id uuid.UUID, in RouteUpdateInput) (domain.Route, error) {
	var out domain.Route
	err := s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		before, err := s.catalog.GetRouteByID(ctx, qtx, id)
		if err != nil {
			return err
		}
		after := before
		if in.Priority != nil {
			after.Priority = *in.Priority
		}
		if in.Weight != nil {
			if *in.Weight < 0 {
				return domain.NewError(domain.ErrValidation, "weight must be >= 0")
			}
			after.Weight = *in.Weight
		}
		if in.MaxConcurrencySet {
			if in.MaxConcurrency != nil && *in.MaxConcurrency <= 0 {
				return domain.NewError(domain.ErrValidation, "max_concurrency must be > 0")
			}
			after.MaxConcurrency = in.MaxConcurrency
		}
		if in.Status != nil {
			if !in.Status.Valid() {
				return domain.NewError(domain.ErrValidation, "invalid status")
			}
			after.Status = *in.Status
		}

		updated, uErr := s.catalog.UpdateRoute(ctx, qtx, after)
		if uErr != nil {
			return uErr
		}
		out = updated
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "update",
			ObjectType:   "route",
			ObjectID:     updated.ID.String(),
			Before:       routeAudit(before),
			After:        routeAudit(updated),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.Route{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

// --- Price Versions ---

type CreatePriceInput struct {
	Scope                domain.PriceScope
	DownstreamModelID    *uuid.UUID
	ProviderModelID      *uuid.UUID
	Currency             string
	InputPerMillion      string
	OutputPerMillion     string
	CacheReadPerMillion  string
	CacheWritePerMillion string
	EffectiveAt          time.Time
}

func (s *Service) ListPriceVersions(ctx context.Context, scope domain.PriceScope, targetID uuid.UUID) ([]domain.PriceVersion, error) {
	if !scope.Valid() {
		return nil, domain.NewError(domain.ErrValidation, "scope must be downstream or provider")
	}
	return s.catalog.ListPriceVersions(ctx, scope, targetID)
}

func (s *Service) GetPriceVersion(ctx context.Context, id uuid.UUID) (domain.PriceVersion, error) {
	return s.catalog.GetPriceVersionByID(ctx, id)
}

func (s *Service) CreatePriceVersion(ctx context.Context, actor Actor, in CreatePriceInput) (domain.PriceVersion, error) {
	if !in.Scope.Valid() {
		return domain.PriceVersion{}, domain.NewError(domain.ErrValidation, "scope must be downstream or provider")
	}
	switch in.Scope {
	case domain.PriceScopeDownstream:
		if in.DownstreamModelID == nil || in.ProviderModelID != nil {
			return domain.PriceVersion{}, domain.NewError(domain.ErrValidation, "downstream price requires downstream_model_id only")
		}
	case domain.PriceScopeProvider:
		if in.ProviderModelID == nil || in.DownstreamModelID != nil {
			return domain.PriceVersion{}, domain.NewError(domain.ErrValidation, "provider price requires provider_model_id only")
		}
	}

	currency, err := domain.ValidateCurrency(in.Currency)
	if err != nil {
		return domain.PriceVersion{}, err
	}
	inCost, err := parseNonNegativeMoney(in.InputPerMillion)
	if err != nil {
		return domain.PriceVersion{}, err
	}
	outCost, err := parseNonNegativeMoney(in.OutputPerMillion)
	if err != nil {
		return domain.PriceVersion{}, err
	}
	crCost, err := parseNonNegativeMoney(in.CacheReadPerMillion)
	if err != nil {
		return domain.PriceVersion{}, err
	}
	cwCost, err := parseNonNegativeMoney(in.CacheWritePerMillion)
	if err != nil {
		return domain.PriceVersion{}, err
	}
	if in.EffectiveAt.IsZero() {
		return domain.PriceVersion{}, domain.NewError(domain.ErrValidation, "effective_at is required")
	}

	var out domain.PriceVersion
	err = s.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		if in.Scope == domain.PriceScopeDownstream {
			if _, gErr := s.catalog.GetDownstreamModelByID(ctx, qtx, *in.DownstreamModelID); gErr != nil {
				return gErr
			}
		} else {
			if _, gErr := s.catalog.GetProviderModelByID(ctx, qtx, *in.ProviderModelID); gErr != nil {
				return gErr
			}
		}
		created, cErr := s.catalog.CreatePriceVersion(ctx, qtx, domain.PriceVersion{
			Scope:                in.Scope,
			DownstreamModelID:    in.DownstreamModelID,
			ProviderModelID:      in.ProviderModelID,
			Currency:             currency,
			InputPerMillion:      inCost,
			OutputPerMillion:     outCost,
			CacheReadPerMillion:  crCost,
			CacheWritePerMillion: cwCost,
			EffectiveAt:          in.EffectiveAt.UTC(),
		})
		if cErr != nil {
			return cErr
		}
		out = created
		return s.audit.RecordTx(ctx, qtx, audit.Entry{
			ActorAdminID: actor.AdminID,
			Action:       "create",
			ObjectType:   "price_version",
			ObjectID:     created.ID.String(),
			After:        priceAudit(created),
			IP:           actor.IP,
		})
	})
	if err != nil {
		return domain.PriceVersion{}, err
	}
	s.publishReload(ctx)
	return out, nil
}

func (s *Service) publishReload(ctx context.Context) {
	if s.reloader == nil {
		return
	}
	if err := s.reloader.PublishReload(ctx); err != nil {
		s.logger.WarnContext(ctx, "failed to publish config reload signal", "error", err)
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

func isSupportedProtocol(p string) bool {
	switch protocol.Protocol(p) {
	case protocol.ProtocolOpenAIChat, protocol.ProtocolOpenAIResponses, protocol.ProtocolAnthropicMessages:
		return true
	default:
		return false
	}
}

func validateCapabilitiesJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return []byte("{}"), nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, domain.NewError(domain.ErrValidation, "capabilities must be a JSON object")
	}
	return raw, nil
}

func parseNonNegativeMoney(raw string) (domain.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	m, err := domain.ParseMoney(raw)
	if err != nil {
		return 0, err
	}
	if m < 0 {
		return 0, domain.NewError(domain.ErrValidation, "price must be non-negative")
	}
	return m, nil
}

func providerAudit(p domain.Provider) map[string]any {
	return map[string]any{
		"id":             p.ID,
		"name":           p.Name,
		"base_url":       p.BaseURL,
		"has_credential": p.HasCredential,
		"status":         p.Status,
	}
}

func providerModelAudit(pm domain.ProviderModel) map[string]any {
	return map[string]any{
		"id":             pm.ID,
		"provider_id":    pm.ProviderID,
		"upstream_model": pm.UpstreamModel,
		"protocol":       pm.Protocol,
		"status":         pm.Status,
	}
}

func modelGroupAudit(mg domain.ModelGroup) map[string]any {
	return map[string]any{
		"id":               mg.ID,
		"name":             mg.Name,
		"routing_strategy": mg.RoutingStrategy,
		"status":           mg.Status,
	}
}

func downstreamModelAudit(dm domain.DownstreamModel) map[string]any {
	return map[string]any{
		"id":             dm.ID,
		"model_group_id": dm.ModelGroupID,
		"name":           dm.Name,
		"display_name":   dm.DisplayName,
		"status":         dm.Status,
	}
}

func routeAudit(r domain.Route) map[string]any {
	return map[string]any{
		"id":                  r.ID,
		"downstream_model_id": r.DownstreamModelID,
		"provider_model_id":   r.ProviderModelID,
		"priority":            r.Priority,
		"weight":              r.Weight,
		"max_concurrency":     r.MaxConcurrency,
		"status":              r.Status,
	}
}

func priceAudit(p domain.PriceVersion) map[string]any {
	return map[string]any{
		"id":                      p.ID,
		"scope":                   p.Scope,
		"downstream_model_id":     p.DownstreamModelID,
		"provider_model_id":       p.ProviderModelID,
		"currency":                p.Currency,
		"input_per_million":       p.InputPerMillion.String(),
		"output_per_million":      p.OutputPerMillion.String(),
		"cache_read_per_million":  p.CacheReadPerMillion.String(),
		"cache_write_per_million": p.CacheWritePerMillion.String(),
		"effective_at":            p.EffectiveAt,
	}
}
