package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// CatalogRepo provides PostgreSQL persistence for providers, models, routes, and pricing.
type CatalogRepo struct {
	tx *TxManager
}

func NewCatalogRepo(tx *TxManager) *CatalogRepo {
	return &CatalogRepo{tx: tx}
}

func (r *CatalogRepo) CreateProvider(ctx context.Context, q *sqlcdb.Queries, name, baseURL string, ciphertext, keyVersion *string) (domain.Provider, error) {
	row, err := q.CreateProvider(ctx, sqlcdb.CreateProviderParams{
		Name:                 name,
		BaseUrl:              baseURL,
		CredentialCiphertext: ciphertext,
		CredentialKeyVersion: keyVersion,
	})
	if err != nil {
		return domain.Provider{}, MapError(err, "", "provider name already exists")
	}
	return mapProvider(row), nil
}

func (r *CatalogRepo) GetProviderByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Provider, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetProviderByID(ctx, id)
	if err != nil {
		return domain.Provider{}, MapError(err, "provider not found", "")
	}
	return mapProvider(row), nil
}

func (r *CatalogRepo) ListProviders(ctx context.Context, limit, offset int) ([]domain.Provider, bool, error) {
	rows, err := r.tx.Queries().ListProviders(ctx, sqlcdb.ListProvidersParams{
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]domain.Provider, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapProvider(row))
	}
	return out, hasMore, nil
}

func (r *CatalogRepo) UpdateProvider(ctx context.Context, q *sqlcdb.Queries, p domain.Provider) (domain.Provider, error) {
	row, err := q.UpdateProvider(ctx, sqlcdb.UpdateProviderParams{
		Name:    p.Name,
		BaseUrl: p.BaseURL,
		Status:  string(p.Status),
		ID:      p.ID,
	})
	if err != nil {
		return domain.Provider{}, MapError(err, "provider not found", "provider name already exists")
	}
	return mapProvider(row), nil
}

func (r *CatalogRepo) UpdateProviderCredential(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID, ciphertext, keyVersion string) (domain.Provider, error) {
	row, err := q.UpdateProviderCredential(ctx, sqlcdb.UpdateProviderCredentialParams{
		CredentialCiphertext: &ciphertext,
		CredentialKeyVersion: &keyVersion,
		ID:                   id,
	})
	if err != nil {
		return domain.Provider{}, MapError(err, "provider not found", "")
	}
	return mapProvider(row), nil
}

func (r *CatalogRepo) ClearProviderCredential(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Provider, error) {
	row, err := q.ClearProviderCredential(ctx, id)
	if err != nil {
		return domain.Provider{}, MapError(err, "provider not found", "")
	}
	return mapProvider(row), nil
}

func (r *CatalogRepo) CreateProviderModel(ctx context.Context, q *sqlcdb.Queries, pm domain.ProviderModel) (domain.ProviderModel, error) {
	caps := normalizeJSONObject(pm.CapabilitiesJSON)
	row, err := q.CreateProviderModel(ctx, sqlcdb.CreateProviderModelParams{
		ProviderID:       pm.ProviderID,
		UpstreamModel:    pm.UpstreamModel,
		Protocol:         pm.Protocol,
		CapabilitiesJson: caps,
	})
	if err != nil {
		return domain.ProviderModel{}, MapError(err, "provider not found", "provider model already exists")
	}
	return mapProviderModel(row), nil
}

func (r *CatalogRepo) GetProviderModelByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.ProviderModel, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetProviderModelByID(ctx, id)
	if err != nil {
		return domain.ProviderModel{}, MapError(err, "provider model not found", "")
	}
	return mapProviderModel(row), nil
}

func (r *CatalogRepo) ListProviderModelsByProviderID(ctx context.Context, providerID uuid.UUID) ([]domain.ProviderModel, error) {
	rows, err := r.tx.Queries().ListProviderModelsByProviderID(ctx, providerID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.ProviderModel, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapProviderModel(row))
	}
	return out, nil
}

func (r *CatalogRepo) UpdateProviderModel(ctx context.Context, q *sqlcdb.Queries, pm domain.ProviderModel) (domain.ProviderModel, error) {
	row, err := q.UpdateProviderModel(ctx, sqlcdb.UpdateProviderModelParams{
		UpstreamModel:    pm.UpstreamModel,
		Protocol:         pm.Protocol,
		CapabilitiesJson: normalizeJSONObject(pm.CapabilitiesJSON),
		Status:           string(pm.Status),
		ID:               pm.ID,
	})
	if err != nil {
		return domain.ProviderModel{}, MapError(err, "provider model not found", "provider model already exists")
	}
	return mapProviderModel(row), nil
}

func (r *CatalogRepo) CreateModelGroup(ctx context.Context, q *sqlcdb.Queries, name string, desc *string, strategy domain.RoutingStrategy) (domain.ModelGroup, error) {
	row, err := q.CreateModelGroup(ctx, sqlcdb.CreateModelGroupParams{
		Name:            name,
		Description:     desc,
		RoutingStrategy: string(strategy),
	})
	if err != nil {
		return domain.ModelGroup{}, MapError(err, "", "model group name already exists")
	}
	return mapModelGroup(row), nil
}

func (r *CatalogRepo) GetModelGroupByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.ModelGroup, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetModelGroupByID(ctx, id)
	if err != nil {
		return domain.ModelGroup{}, MapError(err, "model group not found", "")
	}
	return mapModelGroup(row), nil
}

func (r *CatalogRepo) ListModelGroups(ctx context.Context, limit, offset int) ([]domain.ModelGroup, bool, error) {
	rows, err := r.tx.Queries().ListModelGroups(ctx, sqlcdb.ListModelGroupsParams{
		LimitPlusOne: int32(limit + 1),
		RowOffset:    int32(offset),
	})
	if err != nil {
		return nil, false, MapError(err, "", "")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]domain.ModelGroup, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapModelGroup(row))
	}
	return out, hasMore, nil
}

func (r *CatalogRepo) UpdateModelGroup(ctx context.Context, q *sqlcdb.Queries, mg domain.ModelGroup) (domain.ModelGroup, error) {
	row, err := q.UpdateModelGroup(ctx, sqlcdb.UpdateModelGroupParams{
		Name:            mg.Name,
		Description:     mg.Description,
		RoutingStrategy: string(mg.RoutingStrategy),
		Status:          string(mg.Status),
		ID:              mg.ID,
	})
	if err != nil {
		return domain.ModelGroup{}, MapError(err, "model group not found", "model group name already exists")
	}
	return mapModelGroup(row), nil
}

func (r *CatalogRepo) CreateDownstreamModel(ctx context.Context, q *sqlcdb.Queries, dm domain.DownstreamModel) (domain.DownstreamModel, error) {
	row, err := q.CreateDownstreamModel(ctx, sqlcdb.CreateDownstreamModelParams{
		ModelGroupID:     dm.ModelGroupID,
		Name:             dm.Name,
		DisplayName:      dm.DisplayName,
		CapabilitiesJson: normalizeJSONObject(dm.CapabilitiesJSON),
	})
	if err != nil {
		return domain.DownstreamModel{}, MapError(err, "model group not found", "downstream model name already exists")
	}
	return r.GetDownstreamModelByID(ctx, q, row.ID)
}

func (r *CatalogRepo) GetDownstreamModelByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.DownstreamModel, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetDownstreamModelByID(ctx, id)
	if err != nil {
		return domain.DownstreamModel{}, MapError(err, "downstream model not found", "")
	}
	return domain.DownstreamModel{
		ID:               row.ID,
		ModelGroupID:     row.ModelGroupID,
		ModelGroupName:   row.ModelGroupName,
		Name:             row.Name,
		DisplayName:      row.DisplayName,
		CapabilitiesJSON: row.CapabilitiesJson,
		Status:           domain.CatalogStatus(row.Status),
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}, nil
}

func (r *CatalogRepo) ListDownstreamModelsByGroupID(ctx context.Context, groupID uuid.UUID) ([]domain.DownstreamModel, error) {
	rows, err := r.tx.Queries().ListDownstreamModelsByGroupID(ctx, groupID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.DownstreamModel, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.DownstreamModel{
			ID:               row.ID,
			ModelGroupID:     row.ModelGroupID,
			ModelGroupName:   row.ModelGroupName,
			Name:             row.Name,
			DisplayName:      row.DisplayName,
			CapabilitiesJSON: row.CapabilitiesJson,
			Status:           domain.CatalogStatus(row.Status),
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *CatalogRepo) ListActiveDownstreamModels(ctx context.Context) ([]domain.DownstreamModel, error) {
	rows, err := r.tx.Queries().ListActiveDownstreamModels(ctx)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.DownstreamModel, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.DownstreamModel{
			ID:               row.ID,
			ModelGroupID:     row.ModelGroupID,
			ModelGroupName:   row.ModelGroupName,
			Name:             row.Name,
			DisplayName:      row.DisplayName,
			CapabilitiesJSON: row.CapabilitiesJson,
			Status:           domain.CatalogStatus(row.Status),
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *CatalogRepo) GetActiveDownstreamModelByName(ctx context.Context, name string) (domain.DownstreamModel, error) {
	row, err := r.tx.Queries().GetActiveDownstreamModelByName(ctx, name)
	if err != nil {
		return domain.DownstreamModel{}, MapError(err, "model not found", "")
	}
	return domain.DownstreamModel{
		ID:               row.ID,
		ModelGroupID:     row.ModelGroupID,
		ModelGroupName:   row.ModelGroupName,
		Name:             row.Name,
		DisplayName:      row.DisplayName,
		CapabilitiesJSON: row.CapabilitiesJson,
		Status:           domain.CatalogStatus(row.Status),
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}, nil
}

func (r *CatalogRepo) UpdateDownstreamModel(ctx context.Context, q *sqlcdb.Queries, dm domain.DownstreamModel) (domain.DownstreamModel, error) {
	if _, err := q.UpdateDownstreamModel(ctx, sqlcdb.UpdateDownstreamModelParams{
		Name:             dm.Name,
		DisplayName:      dm.DisplayName,
		CapabilitiesJson: normalizeJSONObject(dm.CapabilitiesJSON),
		Status:           string(dm.Status),
		ID:               dm.ID,
	}); err != nil {
		return domain.DownstreamModel{}, MapError(err, "downstream model not found", "downstream model name already exists")
	}
	return r.GetDownstreamModelByID(ctx, q, dm.ID)
}

func (r *CatalogRepo) CreateRoute(ctx context.Context, q *sqlcdb.Queries, rt domain.Route) (domain.Route, error) {
	var maxConc *int32
	if rt.MaxConcurrency != nil {
		v := int32(*rt.MaxConcurrency)
		maxConc = &v
	}
	row, err := q.CreateRoute(ctx, sqlcdb.CreateRouteParams{
		DownstreamModelID: rt.DownstreamModelID,
		ProviderModelID:   rt.ProviderModelID,
		Priority:          int32(rt.Priority),
		Weight:            int32(rt.Weight),
		MaxConcurrency:    maxConc,
	})
	if err != nil {
		return domain.Route{}, MapError(err, "downstream model or provider model not found", "route already exists")
	}
	return mapRoute(row), nil
}

func (r *CatalogRepo) GetRouteByID(ctx context.Context, q *sqlcdb.Queries, id uuid.UUID) (domain.Route, error) {
	if q == nil {
		q = r.tx.Queries()
	}
	row, err := q.GetRouteByID(ctx, id)
	if err != nil {
		return domain.Route{}, MapError(err, "route not found", "")
	}
	return mapRoute(row), nil
}

func (r *CatalogRepo) ListRoutesByDownstreamModelID(ctx context.Context, downstreamModelID uuid.UUID) ([]domain.Route, error) {
	rows, err := r.tx.Queries().ListRoutesByDownstreamModelID(ctx, downstreamModelID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.Route, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRoute(row))
	}
	return out, nil
}

func (r *CatalogRepo) UpdateRoute(ctx context.Context, q *sqlcdb.Queries, rt domain.Route) (domain.Route, error) {
	var maxConc *int32
	if rt.MaxConcurrency != nil {
		v := int32(*rt.MaxConcurrency)
		maxConc = &v
	}
	row, err := q.UpdateRoute(ctx, sqlcdb.UpdateRouteParams{
		Priority:       int32(rt.Priority),
		Weight:         int32(rt.Weight),
		MaxConcurrency: maxConc,
		Status:         string(rt.Status),
		ID:             rt.ID,
	})
	if err != nil {
		return domain.Route{}, MapError(err, "route not found", "")
	}
	return mapRoute(row), nil
}

func (r *CatalogRepo) CreatePriceVersion(ctx context.Context, q *sqlcdb.Queries, pv domain.PriceVersion) (domain.PriceVersion, error) {
	row, err := q.CreatePriceVersion(ctx, sqlcdb.CreatePriceVersionParams{
		Scope:                     string(pv.Scope),
		DownstreamModelID:         pv.DownstreamModelID,
		ProviderModelID:           pv.ProviderModelID,
		Currency:                  pv.Currency,
		InputPerMillionUnits:      int64(pv.InputPerMillion),
		OutputPerMillionUnits:     int64(pv.OutputPerMillion),
		CacheReadPerMillionUnits:  int64(pv.CacheReadPerMillion),
		CacheWritePerMillionUnits: int64(pv.CacheWritePerMillion),
		EffectiveAt:               pv.EffectiveAt,
	})
	if err != nil {
		return domain.PriceVersion{}, MapError(err, "target model not found", "")
	}
	return domain.PriceVersion{
		ID:                   row.ID,
		Scope:                domain.PriceScope(row.Scope),
		DownstreamModelID:    row.DownstreamModelID,
		ProviderModelID:      row.ProviderModelID,
		Currency:             row.Currency,
		InputPerMillion:      domain.Money(row.InputPerMillionUnits),
		OutputPerMillion:     domain.Money(row.OutputPerMillionUnits),
		CacheReadPerMillion:  domain.Money(row.CacheReadPerMillionUnits),
		CacheWritePerMillion: domain.Money(row.CacheWritePerMillionUnits),
		EffectiveAt:          row.EffectiveAt,
		CreatedAt:            row.CreatedAt,
	}, nil
}

func (r *CatalogRepo) GetPriceVersionByID(ctx context.Context, id uuid.UUID) (domain.PriceVersion, error) {
	row, err := r.tx.Queries().GetPriceVersionByID(ctx, id)
	if err != nil {
		return domain.PriceVersion{}, MapError(err, "price version not found", "")
	}
	return domain.PriceVersion{
		ID:                   row.ID,
		Scope:                domain.PriceScope(row.Scope),
		DownstreamModelID:    row.DownstreamModelID,
		ProviderModelID:      row.ProviderModelID,
		Currency:             row.Currency,
		InputPerMillion:      domain.Money(row.InputPerMillionUnits),
		OutputPerMillion:     domain.Money(row.OutputPerMillionUnits),
		CacheReadPerMillion:  domain.Money(row.CacheReadPerMillionUnits),
		CacheWritePerMillion: domain.Money(row.CacheWritePerMillionUnits),
		EffectiveAt:          row.EffectiveAt,
		CreatedAt:            row.CreatedAt,
	}, nil
}

func (r *CatalogRepo) ListPriceVersions(ctx context.Context, scope domain.PriceScope, targetID uuid.UUID) ([]domain.PriceVersion, error) {
	if scope == domain.PriceScopeDownstream {
		rows, err := r.tx.Queries().ListPriceVersionsByDownstreamModelID(ctx, targetID)
		if err != nil {
			return nil, MapError(err, "", "")
		}
		out := make([]domain.PriceVersion, 0, len(rows))
		for _, row := range rows {
			out = append(out, mapPriceFields(row.ID, row.Scope, row.DownstreamModelID, row.ProviderModelID, row.Currency,
				row.InputPerMillionUnits, row.OutputPerMillionUnits, row.CacheReadPerMillionUnits, row.CacheWritePerMillionUnits,
				row.EffectiveAt, row.CreatedAt))
		}
		return out, nil
	}

	rows, err := r.tx.Queries().ListPriceVersionsByProviderModelID(ctx, targetID)
	if err != nil {
		return nil, MapError(err, "", "")
	}
	out := make([]domain.PriceVersion, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapPriceFields(row.ID, row.Scope, row.DownstreamModelID, row.ProviderModelID, row.Currency,
			row.InputPerMillionUnits, row.OutputPerMillionUnits, row.CacheReadPerMillionUnits, row.CacheWritePerMillionUnits,
			row.EffectiveAt, row.CreatedAt))
	}
	return out, nil
}

func mapPriceFields(
	id uuid.UUID,
	scope string,
	downstreamModelID, providerModelID *uuid.UUID,
	currency string,
	inUnits, outUnits, cacheReadUnits, cacheWriteUnits int64,
	effectiveAt, createdAt time.Time,
) domain.PriceVersion {
	return domain.PriceVersion{
		ID:                   id,
		Scope:                domain.PriceScope(scope),
		DownstreamModelID:    downstreamModelID,
		ProviderModelID:      providerModelID,
		Currency:             currency,
		InputPerMillion:      domain.Money(inUnits),
		OutputPerMillion:     domain.Money(outUnits),
		CacheReadPerMillion:  domain.Money(cacheReadUnits),
		CacheWritePerMillion: domain.Money(cacheWriteUnits),
		EffectiveAt:          effectiveAt,
		CreatedAt:            createdAt,
	}
}

func normalizeJSONObject(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

func mapProvider(row sqlcdb.Provider) domain.Provider {
	return domain.Provider{
		ID:                   row.ID,
		Name:                 row.Name,
		BaseURL:              row.BaseUrl,
		CredentialCiphertext: row.CredentialCiphertext,
		CredentialKeyVersion: row.CredentialKeyVersion,
		HasCredential:        row.CredentialCiphertext != nil && *row.CredentialCiphertext != "",
		Status:               domain.CatalogStatus(row.Status),
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}
}

func mapProviderModel(row sqlcdb.ProviderModel) domain.ProviderModel {
	return domain.ProviderModel{
		ID:               row.ID,
		ProviderID:       row.ProviderID,
		UpstreamModel:    row.UpstreamModel,
		Protocol:         row.Protocol,
		CapabilitiesJSON: row.CapabilitiesJson,
		Status:           domain.CatalogStatus(row.Status),
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}
}

func mapModelGroup(row sqlcdb.ModelGroup) domain.ModelGroup {
	return domain.ModelGroup{
		ID:              row.ID,
		Name:            row.Name,
		Description:     row.Description,
		RoutingStrategy: domain.RoutingStrategy(row.RoutingStrategy),
		Status:          domain.CatalogStatus(row.Status),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func mapRoute(row sqlcdb.Route) domain.Route {
	var maxConc *int
	if row.MaxConcurrency != nil {
		v := int(*row.MaxConcurrency)
		maxConc = &v
	}
	return domain.Route{
		ID:                row.ID,
		DownstreamModelID: row.DownstreamModelID,
		ProviderModelID:   row.ProviderModelID,
		Priority:          int(row.Priority),
		Weight:            int(row.Weight),
		MaxConcurrency:    maxConc,
		Status:            domain.CatalogStatus(row.Status),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}
