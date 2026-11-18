package adminhttp

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

type createProviderRequest struct {
	Name       string  `json:"name" binding:"required"`
	BaseURL    string  `json:"base_url" binding:"required"`
	Credential *string `json:"credential"`
}

type updateProviderRequest struct {
	Name    *string               `json:"name"`
	BaseURL *string               `json:"base_url"`
	Status  *domain.CatalogStatus `json:"status"`
}

type putCredentialRequest struct {
	Credential string `json:"credential" binding:"required"`
}

type createProviderModelRequest struct {
	UpstreamModel string          `json:"upstream_model" binding:"required"`
	Protocol      string          `json:"protocol" binding:"required"`
	Capabilities  json.RawMessage `json:"capabilities"`
}

type updateProviderModelRequest struct {
	UpstreamModel *string               `json:"upstream_model"`
	Protocol      *string               `json:"protocol"`
	Capabilities  json.RawMessage       `json:"capabilities"`
	Status        *domain.CatalogStatus `json:"status"`
}

type createModelGroupRequest struct {
	Name            string                 `json:"name" binding:"required"`
	Description     *string                `json:"description"`
	RoutingStrategy domain.RoutingStrategy `json:"routing_strategy"`
}

type updateModelGroupRequest struct {
	Name            *string                 `json:"name"`
	Description     *string                 `json:"description"`
	RoutingStrategy *domain.RoutingStrategy `json:"routing_strategy"`
	Status          *domain.CatalogStatus   `json:"status"`
}

type createDownstreamModelRequest struct {
	Name         string          `json:"name" binding:"required"`
	DisplayName  *string         `json:"display_name"`
	Capabilities json.RawMessage `json:"capabilities"`
}

type updateDownstreamModelRequest struct {
	Name         *string               `json:"name"`
	DisplayName  *string               `json:"display_name"`
	Capabilities json.RawMessage       `json:"capabilities"`
	Status       *domain.CatalogStatus `json:"status"`
}

type createRouteRequest struct {
	ProviderModelID uuid.UUID `json:"provider_model_id" binding:"required"`
	Priority        int       `json:"priority"`
	Weight          int       `json:"weight"`
	MaxConcurrency  *int      `json:"max_concurrency"`
}

type updateRouteRequest struct {
	Priority       *int                  `json:"priority"`
	Weight         *int                  `json:"weight"`
	MaxConcurrency OptionalInt           `json:"max_concurrency"`
	Status         *domain.CatalogStatus `json:"status"`
}

func (s *server) listProviders(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.catalog.ListProviders(c.Request.Context(), limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[ProviderDTO]{
		Items:   mapSlice(items, mapProvider),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) createProvider(c *gin.Context) {
	var body createProviderRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	p, err := s.catalog.CreateProvider(c.Request.Context(), s.catalogActor(c), body.Name, body.BaseURL, body.Credential)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapProvider(p))
}

func (s *server) getProvider(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	p, err := s.catalog.GetProvider(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProvider(p))
}

func (s *server) updateProvider(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateProviderRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	p, err := s.catalog.UpdateProvider(c.Request.Context(), s.catalogActor(c), id, catalog.ProviderUpdateInput{
		Name:    body.Name,
		BaseURL: body.BaseURL,
		Status:  body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProvider(p))
}

func (s *server) putProviderCredential(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body putCredentialRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	p, err := s.catalog.RotateProviderCredential(c.Request.Context(), s.catalogActor(c), id, body.Credential)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProvider(p))
}

func (s *server) deleteProviderCredential(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	p, err := s.catalog.DeleteProviderCredential(c.Request.Context(), s.catalogActor(c), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProvider(p))
}

func (s *server) listProviderModels(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.catalog.ListProviderModels(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapProviderModel))
}

func (s *server) createProviderModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body createProviderModelRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	pm, err := s.catalog.CreateProviderModel(c.Request.Context(), s.catalogActor(c), id, body.UpstreamModel, body.Protocol, body.Capabilities)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapProviderModel(pm))
}

func (s *server) getProviderModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	pm, err := s.catalog.GetProviderModel(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProviderModel(pm))
}

func (s *server) updateProviderModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateProviderModelRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	pm, err := s.catalog.UpdateProviderModel(c.Request.Context(), s.catalogActor(c), id, catalog.ProviderModelUpdateInput{
		UpstreamModel: body.UpstreamModel,
		Protocol:      body.Protocol,
		Capabilities:  body.Capabilities,
		Status:        body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapProviderModel(pm))
}

func (s *server) listModelGroups(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.catalog.ListModelGroups(c.Request.Context(), limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[ModelGroupDTO]{
		Items:   mapSlice(items, mapModelGroup),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) createModelGroup(c *gin.Context) {
	var body createModelGroupRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	mg, err := s.catalog.CreateModelGroup(c.Request.Context(), s.catalogActor(c), body.Name, body.Description, body.RoutingStrategy)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapModelGroup(mg))
}

func (s *server) getModelGroup(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	mg, err := s.catalog.GetModelGroup(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapModelGroup(mg))
}

func (s *server) updateModelGroup(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateModelGroupRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	mg, err := s.catalog.UpdateModelGroup(c.Request.Context(), s.catalogActor(c), id, catalog.ModelGroupUpdateInput{
		Name:            body.Name,
		Description:     body.Description,
		RoutingStrategy: body.RoutingStrategy,
		Status:          body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapModelGroup(mg))
}

func (s *server) listDownstreamModels(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.catalog.ListDownstreamModelsByGroup(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapDownstreamModel))
}

func (s *server) createDownstreamModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body createDownstreamModelRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	dm, err := s.catalog.CreateDownstreamModel(c.Request.Context(), s.catalogActor(c), id, body.Name, body.DisplayName, body.Capabilities)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapDownstreamModel(dm))
}

func (s *server) getDownstreamModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	dm, err := s.catalog.GetDownstreamModel(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapDownstreamModel(dm))
}

func (s *server) updateDownstreamModel(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateDownstreamModelRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	dm, err := s.catalog.UpdateDownstreamModel(c.Request.Context(), s.catalogActor(c), id, catalog.DownstreamModelUpdateInput{
		Name:         body.Name,
		DisplayName:  body.DisplayName,
		Capabilities: body.Capabilities,
		Status:       body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapDownstreamModel(dm))
}

func (s *server) listRoutes(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	items, err := s.catalog.ListRoutesByDownstreamModel(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapRoute))
}

func (s *server) createRoute(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body createRouteRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	rt, err := s.catalog.CreateRoute(c.Request.Context(), s.catalogActor(c), id, body.ProviderModelID, body.Priority, body.Weight, body.MaxConcurrency)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapRoute(rt))
}

func (s *server) getRoute(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	rt, err := s.catalog.GetRoute(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapRoute(rt))
}

func (s *server) updateRoute(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateRouteRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	rt, err := s.catalog.UpdateRoute(c.Request.Context(), s.catalogActor(c), id, catalog.RouteUpdateInput{
		Priority:          body.Priority,
		Weight:            body.Weight,
		MaxConcurrencySet: body.MaxConcurrency.Set,
		MaxConcurrency:    body.MaxConcurrency.Val,
		Status:            body.Status,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapRoute(rt))
}
