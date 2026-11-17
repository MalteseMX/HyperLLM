package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// SnapshotModelRecord holds raw active downstream model metadata for gateway snapshots.
type SnapshotModelRecord struct {
	ID               uuid.UUID
	Name             string
	RoutingStrategy  domain.RoutingStrategy
	CapabilitiesJSON []byte
}

// SnapshotRouteRecord holds raw active route metadata for gateway snapshots.
type SnapshotRouteRecord struct {
	RouteID              uuid.UUID
	DownstreamModelID    uuid.UUID
	ProviderModelID      uuid.UUID
	Priority             int
	Weight               int
	MaxConcurrency       int
	UpstreamModel        string
	Protocol             string
	ProviderModelCaps    []byte
	ProviderID           uuid.UUID
	BaseURL              string
	CredentialCiphertext *string
	CredentialKeyVersion *string
}

// SnapshotDataset contains the full point-in-time read needed to build a GatewaySnapshot.
type SnapshotDataset struct {
	Models           []SnapshotModelRecord
	Routes           []SnapshotRouteRecord
	DownstreamPrices map[uuid.UUID]domain.PriceVersion
	ProviderPrices   map[uuid.UUID]domain.PriceVersion
	LoadedAt         time.Time
}

// GatewayRepo provides read-only PostgreSQL access for gateway auth fallback and snapshot builds.
type GatewayRepo struct {
	queries *sqlcdb.Queries
}

func NewGatewayRepo(tx *TxManager) *GatewayRepo {
	return &GatewayRepo{queries: tx.Queries()}
}

func (r *GatewayRepo) LookupAuthByKeyHash(ctx context.Context, keyHash string) (domain.CachedAPIKey, error) {
	row, err := r.queries.LookupGatewayAuthByKeyHash(ctx, keyHash)
	if err != nil {
		return domain.CachedAPIKey{}, MapError(err, "api key not found", "")
	}
	return domain.CachedAPIKey{
		APIKeyID:        row.ApiKeyID,
		WorkspaceID:     row.WorkspaceID,
		ProjectID:       row.ProjectID,
		WalletID:        row.WalletID,
		Currency:        row.Currency,
		Status:          domain.APIKeyStatus(row.ApiKeyStatus),
		ProjectStatus:   domain.ProjectStatus(row.ProjectStatus),
		WorkspaceStatus: domain.WorkspaceStatus(row.WorkspaceStatus),
		WalletStatus:    domain.WalletStatus(row.WalletStatus),
		ExpiresAt:       row.ExpiresAt,
		ZDREnabled:      row.ZdrEnabled,
	}, nil
}

func (r *GatewayRepo) LoadSnapshotDataset(ctx context.Context) (SnapshotDataset, error) {
	modelRows, err := r.queries.ListSnapshotDownstreamModels(ctx)
	if err != nil {
		return SnapshotDataset{}, err
	}
	routeRows, err := r.queries.ListSnapshotRoutes(ctx)
	if err != nil {
		return SnapshotDataset{}, err
	}
	dsPriceRows, err := r.queries.ListEffectiveDownstreamPrices(ctx)
	if err != nil {
		return SnapshotDataset{}, err
	}
	pmPriceRows, err := r.queries.ListEffectiveProviderPrices(ctx)
	if err != nil {
		return SnapshotDataset{}, err
	}

	models := make([]SnapshotModelRecord, 0, len(modelRows))
	for _, m := range modelRows {
		models = append(models, SnapshotModelRecord{
			ID:               m.ID,
			Name:             m.Name,
			RoutingStrategy:  domain.RoutingStrategy(m.RoutingStrategy),
			CapabilitiesJSON: m.CapabilitiesJson,
		})
	}

	routes := make([]SnapshotRouteRecord, 0, len(routeRows))
	for _, rt := range routeRows {
		maxConc := 0
		if rt.MaxConcurrency != nil && *rt.MaxConcurrency > 0 {
			maxConc = int(*rt.MaxConcurrency)
		}
		routes = append(routes, SnapshotRouteRecord{
			RouteID:              rt.RouteID,
			DownstreamModelID:    rt.DownstreamModelID,
			ProviderModelID:      rt.ProviderModelID,
			Priority:             int(rt.Priority),
			Weight:               int(rt.Weight),
			MaxConcurrency:       maxConc,
			UpstreamModel:        rt.UpstreamModel,
			Protocol:             rt.Protocol,
			ProviderModelCaps:    rt.ProviderModelCapabilitiesJson,
			ProviderID:           rt.ProviderID,
			BaseURL:              rt.BaseUrl,
			CredentialCiphertext: rt.CredentialCiphertext,
			CredentialKeyVersion: rt.CredentialKeyVersion,
		})
	}

	dsPrices := make(map[uuid.UUID]domain.PriceVersion, len(dsPriceRows))
	for _, p := range dsPriceRows {
		if p.DownstreamModelID == nil {
			continue
		}
		dsPrices[*p.DownstreamModelID] = domain.PriceVersion{
			ID:                   p.ID,
			Scope:                domain.PriceScopeDownstream,
			DownstreamModelID:    p.DownstreamModelID,
			Currency:             p.Currency,
			InputPerMillion:      domain.Money(p.InputPerMillionUnits),
			OutputPerMillion:     domain.Money(p.OutputPerMillionUnits),
			CacheReadPerMillion:  domain.Money(p.CacheReadPerMillionUnits),
			CacheWritePerMillion: domain.Money(p.CacheWritePerMillionUnits),
			EffectiveAt:          p.EffectiveAt,
			CreatedAt:            p.CreatedAt,
		}
	}

	pmPrices := make(map[uuid.UUID]domain.PriceVersion, len(pmPriceRows))
	for _, p := range pmPriceRows {
		if p.ProviderModelID == nil {
			continue
		}
		pmPrices[*p.ProviderModelID] = domain.PriceVersion{
			ID:                   p.ID,
			Scope:                domain.PriceScopeProvider,
			ProviderModelID:      p.ProviderModelID,
			Currency:             p.Currency,
			InputPerMillion:      domain.Money(p.InputPerMillionUnits),
			OutputPerMillion:     domain.Money(p.OutputPerMillionUnits),
			CacheReadPerMillion:  domain.Money(p.CacheReadPerMillionUnits),
			CacheWritePerMillion: domain.Money(p.CacheWritePerMillionUnits),
			EffectiveAt:          p.EffectiveAt,
			CreatedAt:            p.CreatedAt,
		}
	}

	return SnapshotDataset{
		Models:           models,
		Routes:           routes,
		DownstreamPrices: dsPrices,
		ProviderPrices:   pmPrices,
		LoadedAt:         time.Now().UTC(),
	}, nil
}
