package adminhttp

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/audit"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/catalog"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

type createPriceVersionRequest struct {
	Scope                domain.PriceScope `json:"scope" binding:"required"`
	DownstreamModelID    *uuid.UUID        `json:"downstream_model_id"`
	ProviderModelID      *uuid.UUID        `json:"provider_model_id"`
	Currency             string            `json:"currency" binding:"required"`
	InputPerMillion      string            `json:"input_per_million"`
	OutputPerMillion     string            `json:"output_per_million"`
	CacheReadPerMillion  string            `json:"cache_read_per_million"`
	CacheWritePerMillion string            `json:"cache_write_per_million"`
	EffectiveAt          time.Time         `json:"effective_at" binding:"required"`
}

type createWalletRequest struct {
	Currency string `json:"currency" binding:"required"`
}

type updateWalletRequest struct {
	Status domain.WalletStatus `json:"status" binding:"required"`
}

type adjustWalletRequest struct {
	Direction      domain.AdjustmentDirection `json:"direction" binding:"required"`
	Amount         string                     `json:"amount" binding:"required"`
	IdempotencyKey *string                    `json:"idempotency_key"`
	Reason         *string                    `json:"reason"`
}

func (s *server) listPriceVersions(c *gin.Context) {
	scope := domain.PriceScope(strings.TrimSpace(c.Query("scope")))
	targetID, err := uuid.Parse(strings.TrimSpace(c.Query("target_id")))
	if !scope.Valid() || err != nil {
		ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "valid scope and target_id query parameters are required")
		return
	}
	items, err := s.catalog.ListPriceVersions(c.Request.Context(), scope, targetID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapSlice(items, mapPriceVersion))
}

func (s *server) createPriceVersion(c *gin.Context) {
	var body createPriceVersionRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	pv, err := s.catalog.CreatePriceVersion(c.Request.Context(), s.catalogActor(c), catalog.CreatePriceInput{
		Scope:                body.Scope,
		DownstreamModelID:    body.DownstreamModelID,
		ProviderModelID:      body.ProviderModelID,
		Currency:             body.Currency,
		InputPerMillion:      body.InputPerMillion,
		OutputPerMillion:     body.OutputPerMillion,
		CacheReadPerMillion:  body.CacheReadPerMillion,
		CacheWritePerMillion: body.CacheWritePerMillion,
		EffectiveAt:          body.EffectiveAt,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapPriceVersion(pv))
}

func (s *server) getPriceVersion(c *gin.Context) {
	id, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	pv, err := s.catalog.GetPriceVersion(c.Request.Context(), id)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapPriceVersion(pv))
}

func (s *server) getWallet(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	w, err := s.wallets.GetWallet(c.Request.Context(), wsID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWallet(w))
}

func (s *server) createWallet(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body createWalletRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	w, err := s.wallets.CreateWallet(c.Request.Context(), s.billingActor(c), wsID, body.Currency)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapWallet(w))
}

func (s *server) updateWallet(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body updateWalletRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	w, err := s.wallets.UpdateWalletStatus(c.Request.Context(), s.billingActor(c), wsID, body.Status)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapWallet(w))
}

func (s *server) listWalletAdjustments(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := s.wallets.ListAdjustments(c.Request.Context(), wsID, limit, offset)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[WalletAdjustmentDTO]{
		Items:   mapSlice(items, mapWalletAdjustment),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) adjustWallet(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	var body adjustWalletRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	adj, err := s.wallets.AdjustWallet(c.Request.Context(), s.billingActor(c), wsID, billing.AdjustWalletInput{
		Direction:      body.Direction,
		Amount:         body.Amount,
		IdempotencyKey: body.IdempotencyKey,
		Reason:         body.Reason,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusCreated, mapWalletAdjustment(adj))
}

func (s *server) listRequestLogs(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	filter, ok := parseRequestLogFilter(c, wsID, limit, offset)
	if !ok {
		return
	}
	items, hasMore, err := s.logs.ListAdmin(c.Request.Context(), filter)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[AdminRequestLogDTO]{
		Items:   mapSlice(items, mapAdminRequestLog),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func (s *server) getRequestPayload(c *gin.Context) {
	wsID, ok := ginx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}
	reqID, ok := ginx.ParseUUIDParam(c, "request_id")
	if !ok {
		return
	}
	adminAcc, _ := ginx.GetAdminPrincipal(c)
	payload, err := s.payloads.GetRequestPayload(c.Request.Context(), adminAcc.ID, ginx.ClientIP(c.Request), wsID, reqID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, payload)
}

func (s *server) listAuditLogs(c *gin.Context) {
	limit, offset, ok := ginx.ParsePagination(c)
	if !ok {
		return
	}
	var wsID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("workspace_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid workspace_id", ginx.FieldError{
				Field:   "workspace_id",
				Code:    "uuid",
				Message: "workspace_id must be a valid UUID",
			})
			return
		}
		wsID = &parsed
	}
	var actorID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("actor_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid actor_id", ginx.FieldError{
				Field:   "actor_id",
				Code:    "uuid",
				Message: "actor_id must be a valid UUID",
			})
			return
		}
		actorID = &parsed
	}

	items, hasMore, err := s.audit.List(c.Request.Context(), audit.QueryFilter{
		WorkspaceID: wsID,
		ActorType:   strings.TrimSpace(c.Query("actor_type")),
		ActorID:     actorID,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, ginx.PageResult[AuditLogDTO]{
		Items:   mapSlice(items, mapAuditLog),
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func parseRequestLogFilter(c *gin.Context, wsID uuid.UUID, limit, offset int) (clickhouse.RequestLogFilter, bool) {
	filter := clickhouse.RequestLogFilter{
		WorkspaceID: wsID,
		Model:       strings.TrimSpace(c.Query("model")),
		Outcome:     strings.TrimSpace(c.Query("outcome")),
		Limit:       limit,
		Offset:      offset,
	}
	if raw := strings.TrimSpace(c.Query("project_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "invalid project_id")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.ProjectID = &parsed
	}
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "from must be RFC3339 timestamp")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.From = &parsed
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			ginx.WriteError(c, http.StatusBadRequest, "validation_failed", "to must be RFC3339 timestamp")
			return clickhouse.RequestLogFilter{}, false
		}
		filter.To = &parsed
	}
	return filter, true
}
