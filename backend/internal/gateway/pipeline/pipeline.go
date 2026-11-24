package pipeline

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/router"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/upstream"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
)

const (
	defaultMaxRequestBodyBytes = 2 << 20
	defaultMaxUpstreamAttempts = 3
	maxSyncResponseBytes       = 32 << 20
	maxErrorBodyBytes          = 64 << 10
	maxArchivedTextBytes       = 4 << 20
	maxPooledOutReqBytes       = 256 << 10
	downstreamWriteTimeout     = 30 * time.Second
)

// BillingService abstracts wallet reserve, settlement, and release for the pipeline.
type BillingService interface {
	Reserve(ctx context.Context, workspaceID, requestID uuid.UUID, estimatedCost domain.Money) error
	Settle(ctx context.Context, in billing.SettlementInput) domain.Money
	Release(ctx context.Context, workspaceID, requestID uuid.UUID)
}

// UsageProducer publishes completed RequestLogEvents asynchronously to Kafka.
type UsageProducer interface {
	ProduceUsageAsync(ctx context.Context, event kafka.RequestLogEvent, onFailure func(error))
}

// Config configures pipeline sizing and retry ceilings.
type Config struct {
	MaxRequestBodyBytes int64
	MaxUpstreamAttempts int
	ArchiveBucket       string
}

// Dependencies wires all runtime collaborators required by the gateway pipeline.
type Dependencies struct {
	Snapshot *snapshot.Store
	Selector *router.Selector
	Auth     *Authenticator
	Billing  BillingService
	Upstream *upstream.Client
	Archiver *archive.Archiver
	Producer UsageProducer
	Risk     RiskDetector
	Metrics  *Metrics
	Config   Config
	Logger   *slog.Logger
}

// Pipeline executes inbound OpenAI Chat, OpenAI Responses, and Anthropic Messages
// requests end-to-end inside a single goroutine per HTTP request.
type Pipeline struct {
	snap       *snapshot.Store
	selector   *router.Selector
	auth       *Authenticator
	billing    BillingService
	upstream   *upstream.Client
	archiver   *archive.Archiver
	producer   UsageProducer
	risk       RiskDetector
	metrics    *Metrics
	estimator  domain.BillingEstimator
	maxBody    int64
	maxTry     int
	archBucket string
	logger     *slog.Logger

	outReqPool sync.Pool
	readPool   sync.Pool
	outSSEPool sync.Pool
}

func New(d Dependencies) *Pipeline {
	maxBody := d.Config.MaxRequestBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxRequestBodyBytes
	}
	maxTry := d.Config.MaxUpstreamAttempts
	if maxTry <= 0 {
		maxTry = defaultMaxUpstreamAttempts
	}
	risk := d.Risk
	if risk == nil {
		risk = NoopRiskDetector{}
	}
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	up := d.Upstream
	if up == nil {
		up = upstream.NewClient(upstream.Config{})
	}
	sel := d.Selector
	if sel == nil {
		sel = router.NewSelector(nil, nil, nil)
	}

	return &Pipeline{
		snap:       d.Snapshot,
		selector:   sel,
		auth:       d.Auth,
		billing:    d.Billing,
		upstream:   up,
		archiver:   d.Archiver,
		producer:   d.Producer,
		risk:       risk,
		metrics:    d.Metrics,
		estimator:  domain.NewBillingEstimator(domain.DefaultEstimatorConfig()),
		maxBody:    maxBody,
		maxTry:     maxTry,
		archBucket: d.Config.ArchiveBucket,
		logger:     logger,
		outReqPool: sync.Pool{New: func() any { return make([]byte, 0, 16*1024) }},
		readPool:   sync.Pool{New: func() any { return make([]byte, 8192) }},
		outSSEPool: sync.Pool{New: func() any { return make([]byte, 0, 4096) }},
	}
}

type preparedUpstreamCall struct {
	chosen         *router.SelectedRoute
	upResp         *http.Response
	upCancel       context.CancelCauseFunc
	upCtx          context.Context
	attemptStarted time.Time
	reqMeta        RequestMeta
	authKey        domain.CachedAPIKey
	modelView      *snapshot.DownstreamModelView
	estUsage       domain.TokenUsage
	estCost        domain.Money
	stream         bool
	streamCtx      protocol.StreamWriteContext
	preFlagged     bool
	reqPtrCh       <-chan *archive.ArchivePointer
}

// ServeHTTP executes the 8-stage inference pipeline for one inbound protocol endpoint.
func (p *Pipeline) ServeHTTP(inboundProto protocol.Protocol, w http.ResponseWriter, r *http.Request) {
	startedAt := time.Now()
	reqID := resolveRequestUUID(w, r)

	call, ok := p.prepareAndDial(inboundProto, reqID, startedAt, w, r)
	if !ok {
		return
	}
	defer call.chosen.Release()
	defer call.upCancel(nil)

	// Stage 6: Execute sync or streaming response forwarding.
	if call.stream {
		p.handleStreaming(w, r, call.upCtx, call.upCancel, call.upResp, streamExecution{
			reqMeta:         call.reqMeta,
			authKey:         call.authKey,
			modelView:       call.modelView,
			route:           call.chosen.Route,
			estUsage:        call.estUsage,
			estCost:         call.estCost,
			streamCtx:       call.streamCtx,
			startedAt:       startedAt,
			attemptStarted:  call.attemptStarted,
			preFlagged:      call.preFlagged,
			reqPtrCh:        call.reqPtrCh,
			upstreamHeaders: call.upResp,
		})
		return
	}

	p.handleSync(w, r, call.upCtx, call.upCancel, call.upResp, syncExecution{
		reqMeta:        call.reqMeta,
		authKey:        call.authKey,
		modelView:      call.modelView,
		route:          call.chosen.Route,
		estUsage:       call.estUsage,
		estCost:        call.estCost,
		startedAt:      startedAt,
		attemptStarted: call.attemptStarted,
		preFlagged:     call.preFlagged,
		reqPtrCh:       call.reqPtrCh,
	})
}

func (p *Pipeline) prepareAndDial(inboundProto protocol.Protocol, reqID uuid.UUID, startedAt time.Time, w http.ResponseWriter, r *http.Request) (preparedUpstreamCall, bool) {
	// Stage 1: API key authentication (cache + singleflight PG).
	if p.auth == nil || p.snap == nil {
		p.writeProtocolError(w, inboundProto, protocol.ErrorEnvelope{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "service_unavailable",
			Message:    "gateway dependencies not initialized",
		})
		return preparedUpstreamCall{}, false
	}
	authKey, err := p.auth.Authenticate(r.Context(), r)
	if err != nil {
		var ae *AuthError
		if errors.As(err, &ae) {
			p.writeProtocolError(w, inboundProto, protocol.ErrorEnvelope{
				StatusCode: ae.StatusCode,
				Code:       ae.Code,
				Message:    ae.Message,
			})
			return preparedUpstreamCall{}, false
		}
		p.writeProtocolError(w, inboundProto, protocol.ErrorEnvelope{
			StatusCode: http.StatusUnauthorized,
			Code:       "unauthenticated",
			Message:    "authentication failed",
		})
		return preparedUpstreamCall{}, false
	}

	// Stage 2: Bounded body read + zero-alloc Utf8Cursor request decode.
	r.Body = http.MaxBytesReader(w, r.Body, p.maxBody)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			p.writeProtocolError(w, inboundProto, protocol.ErrorEnvelope{
				StatusCode: http.StatusRequestEntityTooLarge,
				Code:       "payload_too_large",
				Message:    "request body exceeds maximum allowed size",
			})
			return preparedUpstreamCall{}, false
		}
		p.writeProtocolError(w, inboundProto, protocol.ErrorEnvelope{
			StatusCode: http.StatusBadRequest,
			Code:       "invalid_request",
			Message:    "failed to read request body",
		})
		return preparedUpstreamCall{}, false
	}

	irReq, err := protocol.DecodeRequest(inboundProto, rawBody)
	if err != nil {
		p.writeProtocolError(w, inboundProto, envelopeFromProtocolError(err))
		return preparedUpstreamCall{}, false
	}

	// Stage 3: Extract features + sticky seed + initial lock-free route selection.
	reqFeatures := extractRequiredCapabilities(irReq)
	stickySeed := computeStickySeed(authKey.WorkspaceID, irReq)
	estUsage := p.estimator.EstimateReserveUsage(rawBody)

	currentSnap := p.snap.Current()
	selected, err := p.selector.Select(currentSnap, router.SelectInput{
		ModelName:  irReq.Model,
		ReqCaps:    reqFeatures,
		EstUsage:   estUsage,
		StickySeed: stickySeed,
	})
	if err != nil {
		p.writeRouteSelectError(w, inboundProto, err)
		return preparedUpstreamCall{}, false
	}

	// Stage 4: Pre-reserve hold in Redis before calling upstream.
	modelView := selected.Model
	estCost := domain.CalculateCost(modelView.Price, estUsage)
	if p.billing != nil {
		if resErr := p.billing.Reserve(r.Context(), authKey.WorkspaceID, reqID, estCost); resErr != nil {
			selected.Release()
			p.writeBillingReserveError(w, inboundProto, resErr)
			return preparedUpstreamCall{}, false
		}
	}

	// Stage 5: Pre-header failover attempts across eligible routes.
	downstreamModel := irReq.Model
	isStream := irReq.Stream
	streamCtx := protocol.StreamWriteContext{
		Model:        irReq.Model,
		IncludeUsage: irReq.IncludeUsage,
	}
	reqMeta := RequestMeta{
		RequestID:       reqID,
		WorkspaceID:     authKey.WorkspaceID,
		ProjectID:       authKey.ProjectID,
		Model:           downstreamModel,
		InboundProtocol: inboundProto,
		ZDREnabled:      authKey.ZDREnabled,
	}

	chosen, upResp, upCancel, upCtx, attemptStarted, attemptErr := p.dialWithFailover(
		r.Context(),
		currentSnap,
		selected,
		irReq,
		router.SelectInput{
			ModelName:  downstreamModel,
			ReqCaps:    reqFeatures,
			EstUsage:   estUsage,
			StickySeed: stickySeed,
		},
	)
	if attemptErr != nil {
		if p.billing != nil {
			p.billing.Release(context.Background(), authKey.WorkspaceID, reqID)
		}
		errType := attemptErr.Code
		outcome := domain.OutcomeError
		if attemptErr.StatusCode == http.StatusGatewayTimeout {
			outcome = domain.OutcomeTimeout
		} else if errors.Is(r.Context().Err(), context.Canceled) {
			outcome = domain.OutcomeCanceled
		}
		p.writeProtocolError(w, inboundProto, *attemptErr)
		dur := time.Since(startedAt)
		p.metrics.ObserveCompletion(inboundProto, downstreamModel, isStream, outcome, attemptErr.StatusCode, dur, domain.TokenUsage{})
		p.emitUsageEvent(authKey, reqMeta, chosenRouteView(chosen), modelView, isStream, outcome, attemptErr.StatusCode, &errType, 0, dur, domain.TokenUsage{}, "", 0, false, domain.RetentionStandard, nil, nil)
		return preparedUpstreamCall{}, false
	}

	// Committed to this route: evaluate pre-archive risk and hand rawBody to archive.
	// Returning drops irReq and rawBody from stack scope before streaming begins.
	preFlagged := p.risk.EvaluateRequest(reqMeta, rawBody)
	reqTier := retentionTier(authKey.ZDREnabled, preFlagged)
	var reqPtrCh <-chan *archive.ArchivePointer
	if p.archiver != nil {
		reqPtrCh = p.archiver.ArchiveRequestBody(reqTier, rawBody)
	}

	return preparedUpstreamCall{
		chosen:         chosen,
		upResp:         upResp,
		upCancel:       upCancel,
		upCtx:          upCtx,
		attemptStarted: attemptStarted,
		reqMeta:        reqMeta,
		authKey:        authKey,
		modelView:      modelView,
		estUsage:       estUsage,
		estCost:        estCost,
		stream:         isStream,
		streamCtx:      streamCtx,
		preFlagged:     preFlagged,
		reqPtrCh:       reqPtrCh,
	}, true
}

func (p *Pipeline) dialWithFailover(
	parentCtx context.Context,
	snap *snapshot.GatewaySnapshot,
	initial *router.SelectedRoute,
	irReq *protocol.Request,
	selectBase router.SelectInput,
) (
	chosen *router.SelectedRoute,
	resp *http.Response,
	cancelCause context.CancelCauseFunc,
	reqCtx context.Context,
	attemptStart time.Time,
	errEnv *protocol.ErrorEnvelope,
) {
	excluded := make(map[uuid.UUID]bool, p.maxTry)
	current := initial

	var lastProto protocol.Protocol
	var cachedBody []byte

	releaseCached := func() {
		if len(cachedBody) > 0 && cap(cachedBody) <= maxPooledOutReqBytes {
			p.outReqPool.Put(cachedBody[:0]) //nolint:staticcheck // Pooling backing array slice cleanly resets len=0.
		}
		cachedBody = nil
	}
	defer releaseCached()

	for attempt := 1; attempt <= p.maxTry; attempt++ {
		if current == nil {
			selectBase.Excluded = excluded
			next, selErr := p.selector.Select(snap, selectBase)
			if selErr != nil {
				if errEnv != nil {
					return nil, nil, nil, nil, time.Time{}, errEnv
				}
				return nil, nil, nil, nil, time.Time{}, envelopeForRouteError(selErr)
			}
			current = next
		}

		// Re-encode when protocol changes or model name differs between routes.
		if cachedBody == nil || current.Route.UpstreamProtocol != lastProto || current.Route.UpstreamModel != "" {
			buf := p.outReqPool.Get().([]byte)[:0]
			outReq := *irReq
			outReq.Model = current.Route.UpstreamModel
			encoded, encErr := protocol.EncodeRequest(current.Route.UpstreamProtocol, &outReq, buf)
			if encErr != nil {
				if cap(buf) <= maxPooledOutReqBytes {
					p.outReqPool.Put(buf[:0]) //nolint:staticcheck // Return unused buffer on error.
				}
				current.Release()
				env := envelopeFromProtocolError(encErr)
				return nil, nil, nil, nil, time.Time{}, &env
			}
			releaseCached()
			cachedBody = encoded
			lastProto = current.Route.UpstreamProtocol
		}

		targetURL := upstream.JoinEndpoint(current.Route.BaseURL, current.Route.UpstreamProtocol.UpstreamPath())
		attemptStart = time.Now()
		attemptCtx, attemptCancel := context.WithCancelCause(parentCtx)

		upReq, reqErr := http.NewRequestWithContext(attemptCtx, http.MethodPost, targetURL, bytes.NewReader(cachedBody))
		if reqErr != nil {
			attemptCancel(nil)
			current.Release()
			env := protocol.ErrorEnvelope{StatusCode: http.StatusBadGateway, Code: "upstream_request_error", Message: "invalid upstream endpoint"}
			return nil, nil, nil, nil, time.Time{}, &env
		}
		upReq.Header.Set("Content-Type", "application/json")
		if current.Route.UpstreamProtocol == protocol.ProtocolAnthropicMessages {
			upReq.Header.Set("anthropic-version", "2023-06-01")
		}
		if current.Route.AuthHeaderName != "" && current.Route.AuthHeaderValue != "" {
			upReq.Header.Set(current.Route.AuthHeaderName, current.Route.AuthHeaderValue)
		}

		upResp, doErr := p.upstream.HTTP.Do(upReq)
		if doErr != nil {
			attemptCancel(nil)
			cErr := upstream.ClassifyTransportError(parentCtx, attemptCtx, doErr)
			p.metrics.ObserveAttempt(current.Route.UpstreamProtocol, "transport_error")
			if cErr.CountsTowardHealth() {
				p.selector.Health.RecordFailure(current.Route.RouteID)
			}
			excluded[current.Route.RouteID] = true
			current.Release()
			current = nil

			status := http.StatusBadGateway
			code := "upstream_error"
			msg := "upstream connection failed"
			switch cErr.Kind {
			case upstream.KindTimeout:
				status = http.StatusGatewayTimeout
				code = "upstream_timeout"
				msg = "upstream response header timeout"
			case upstream.KindCanceled:
				return nil, nil, nil, nil, time.Time{}, &protocol.ErrorEnvelope{
					StatusCode: 499,
					Code:       "client_canceled",
					Message:    "request canceled by client",
				}
			}
			errEnv = &protocol.ErrorEnvelope{StatusCode: status, Code: code, Message: msg}
			if !cErr.IsRetryable() || attempt == p.maxTry {
				return nil, nil, nil, nil, time.Time{}, errEnv
			}
			continue
		}

		if upResp.StatusCode == http.StatusOK {
			p.metrics.ObserveAttempt(current.Route.UpstreamProtocol, "ok")
			return current, upResp, attemptCancel, attemptCtx, attemptStart, nil
		}

		// Non-200 HTTP response before writing downstream headers.
		errBody, _ := io.ReadAll(io.LimitReader(upResp.Body, maxErrorBodyBytes))
		_ = upResp.Body.Close()
		attemptCancel(nil)

		cErr := upstream.ClassifyHTTPStatus(upResp.StatusCode, errBody)
		p.metrics.ObserveAttempt(current.Route.UpstreamProtocol, "http_error")
		if cErr.CountsTowardHealth() {
			p.selector.Health.RecordFailure(current.Route.RouteID)
		}
		decoded := protocol.DecodeError(current.Route.UpstreamProtocol, upResp.StatusCode, errBody)
		errEnv = &decoded

		excluded[current.Route.RouteID] = true
		current.Release()
		current = nil

		if !cErr.IsRetryable() || attempt == p.maxTry {
			return nil, nil, nil, nil, time.Time{}, errEnv
		}
	}

	if errEnv == nil {
		errEnv = &protocol.ErrorEnvelope{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "overloaded",
			Message:    "no healthy upstream capacity",
		}
	}
	return nil, nil, nil, nil, time.Time{}, errEnv
}

type syncExecution struct {
	reqMeta        RequestMeta
	authKey        domain.CachedAPIKey
	modelView      *snapshot.DownstreamModelView
	route          *snapshot.CandidateRoute
	estUsage       domain.TokenUsage
	estCost        domain.Money
	startedAt      time.Time
	attemptStarted time.Time
	preFlagged     bool
	reqPtrCh       <-chan *archive.ArchivePointer
}

func (p *Pipeline) handleSync(
	w http.ResponseWriter,
	r *http.Request,
	upCtx context.Context,
	upCancel context.CancelCauseFunc,
	upResp *http.Response,
	st syncExecution,
) {
	defer func() {
		_ = upResp.Body.Close()
	}()

	var bodyBuf bytes.Buffer
	readBuf := p.readPool.Get().([]byte)
	defer p.readPool.Put(readBuf) //nolint:staticcheck // Pooling fixed-size read slice.

	readErr := upstream.ReadWithIdleTimeout(upCancel, upResp.Body, p.upstream.IdleReadTimeout, readBuf, func(chunk []byte) error {
		if bodyBuf.Len()+len(chunk) > maxSyncResponseBytes {
			return protocol.NewProtocolViolationError("upstream sync response exceeded maximum allowed size")
		}
		bodyBuf.Write(chunk)
		return nil
	})
	if readErr != nil {
		cErr := upstream.ClassifyTransportError(r.Context(), upCtx, readErr)
		if p.billing != nil {
			p.billing.Release(context.Background(), st.authKey.WorkspaceID, st.reqMeta.RequestID)
		}
		outcome := domain.OutcomeError
		status := http.StatusBadGateway
		errCode := "upstream_error"
		switch cErr.Kind {
		case upstream.KindCanceled:
			outcome = domain.OutcomeCanceled
			status = 499
			errCode = "client_canceled"
		case upstream.KindTimeout:
			outcome = domain.OutcomeTimeout
			status = http.StatusGatewayTimeout
			errCode = "upstream_timeout"
		}
		if cErr.CountsTowardHealth() {
			p.selector.Health.RecordFailure(st.route.RouteID)
		}
		if cErr.Kind != upstream.KindCanceled {
			p.writeProtocolError(w, st.reqMeta.InboundProtocol, protocol.ErrorEnvelope{
				StatusCode: status,
				Code:       errCode,
				Message:    "upstream response failed",
			})
		}
		dur := time.Since(st.startedAt)
		p.metrics.ObserveCompletion(st.reqMeta.InboundProtocol, st.reqMeta.Model, false, outcome, status, dur, domain.TokenUsage{})
		p.emitUsageEvent(st.authKey, st.reqMeta, st.route, st.modelView, false, outcome, status, &errCode, 0, dur, domain.TokenUsage{}, "", 0, st.preFlagged, retentionTier(st.authKey.ZDREnabled, st.preFlagged), st.reqPtrCh, nil)
		return
	}

	ttft := time.Since(st.attemptStarted)
	p.selector.Latency.ObserveTTFT(st.route.RouteID, ttft)
	p.metrics.ObserveTTFT(st.reqMeta.Model, st.route.UpstreamProtocol, ttft)

	irResp, decErr := protocol.DecodeResponse(st.route.UpstreamProtocol, bodyBuf.Bytes())
	if decErr != nil {
		p.selector.Health.RecordFailure(st.route.RouteID)
		if p.billing != nil {
			p.billing.Release(context.Background(), st.authKey.WorkspaceID, st.reqMeta.RequestID)
		}
		errCode := "protocol_violation"
		p.writeProtocolError(w, st.reqMeta.InboundProtocol, protocol.ErrorEnvelope{
			StatusCode: http.StatusBadGateway,
			Code:       errCode,
			Message:    decErr.Error(),
		})
		dur := time.Since(st.startedAt)
		p.metrics.ObserveCompletion(st.reqMeta.InboundProtocol, st.reqMeta.Model, false, domain.OutcomeError, http.StatusBadGateway, dur, domain.TokenUsage{})
		p.emitUsageEvent(st.authKey, st.reqMeta, st.route, st.modelView, false, domain.OutcomeError, http.StatusBadGateway, &errCode, 0, dur, domain.TokenUsage{}, "", 0, st.preFlagged, retentionTier(st.authKey.ZDREnabled, st.preFlagged), st.reqPtrCh, nil)
		return
	}
	if irResp.Error != nil {
		env := *irResp.Error
		if env.StatusCode < 400 || env.StatusCode > 599 {
			env.StatusCode = http.StatusBadGateway
		}
		errCode := env.Code
		if errCode == "" {
			errCode = "upstream_response_failed"
		}
		p.selector.Health.RecordFailure(st.route.RouteID)
		if p.billing != nil {
			p.billing.Release(context.Background(), st.authKey.WorkspaceID, st.reqMeta.RequestID)
		}
		p.writeProtocolError(w, st.reqMeta.InboundProtocol, env)
		dur := time.Since(st.startedAt)
		p.metrics.ObserveCompletion(st.reqMeta.InboundProtocol, st.reqMeta.Model, false, domain.OutcomeError, env.StatusCode, dur, domain.TokenUsage{})
		p.emitUsageEvent(st.authKey, st.reqMeta, st.route, st.modelView, false, domain.OutcomeError, env.StatusCode, &errCode, 0, dur, domain.TokenUsage{}, "", 0, st.preFlagged, retentionTier(st.authKey.ZDREnabled, st.preFlagged), st.reqPtrCh, nil)
		return
	}
	p.selector.Health.RecordSuccess(st.route.RouteID)
	irResp.Model = st.reqMeta.Model

	downBytes, encErr := protocol.EncodeResponse(st.reqMeta.InboundProtocol, irResp, nil)
	if encErr != nil {
		if p.billing != nil {
			p.billing.Release(context.Background(), st.authKey.WorkspaceID, st.reqMeta.RequestID)
		}
		p.writeProtocolError(w, st.reqMeta.InboundProtocol, envelopeFromProtocolError(encErr))
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(downBytes)
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.Flush()
	}

	usage, usageSource := resolveSyncUsage(irResp, st.estUsage)
	var actualCost domain.Money
	if p.billing != nil {
		actualCost = p.billing.Settle(context.Background(), billing.SettlementInput{
			RequestID:   st.reqMeta.RequestID,
			WalletID:    st.authKey.WalletID,
			WorkspaceID: st.authKey.WorkspaceID,
			Price:       st.modelView.Price,
			Usage:       usage,
			UsageSource: usageSource,
			HeldAmount:  st.estCost,
			OccurredAt:  time.Now().UTC(),
		})
	} else {
		actualCost = domain.CalculateCost(st.modelView.Price, usage)
	}

	archResp := buildArchivedResponseFromIR(irResp)
	postFlagged := p.risk.EvaluateResponse(st.reqMeta, &archResp)
	flagged := st.preFlagged || postFlagged
	metaTier := retentionTier(st.authKey.ZDREnabled, flagged)

	var metaPtrCh <-chan *archive.ArchivePointer
	if p.archiver != nil {
		metaPtrCh = p.archiver.ArchiveMetadata(metaTier, archive.RequestArchivePayload{
			RequestID:        st.reqMeta.RequestID,
			InboundProtocol:  string(st.reqMeta.InboundProtocol),
			UpstreamProtocol: string(st.route.UpstreamProtocol),
			Model:            st.reqMeta.Model,
			Response:         archResp,
		})
	}

	dur := time.Since(st.startedAt)
	ttftMs := uint32(max(0, ttft.Milliseconds()))
	p.metrics.ObserveCompletion(st.reqMeta.InboundProtocol, st.reqMeta.Model, false, domain.OutcomeSuccess, http.StatusOK, dur, usage)
	p.emitUsageEvent(st.authKey, st.reqMeta, st.route, st.modelView, false, domain.OutcomeSuccess, http.StatusOK, nil, ttftMs, dur, usage, usageSource, actualCost, flagged, metaTier, st.reqPtrCh, metaPtrCh)
}

type streamExecution struct {
	reqMeta         RequestMeta
	authKey         domain.CachedAPIKey
	modelView       *snapshot.DownstreamModelView
	route           *snapshot.CandidateRoute
	estUsage        domain.TokenUsage
	estCost         domain.Money
	streamCtx       protocol.StreamWriteContext
	startedAt       time.Time
	attemptStarted  time.Time
	preFlagged      bool
	reqPtrCh        <-chan *archive.ArchivePointer
	upstreamHeaders *http.Response
}

func (p *Pipeline) handleStreaming(
	w http.ResponseWriter,
	r *http.Request,
	upCtx context.Context,
	upCancel context.CancelCauseFunc,
	upResp *http.Response,
	st streamExecution,
) {
	defer func() {
		_ = upResp.Body.Close()
	}()

	reader, err := protocol.NewStreamReader(st.route.UpstreamProtocol)
	if err != nil {
		p.billingRelease(st.authKey.WorkspaceID, st.reqMeta.RequestID)
		p.writeProtocolError(w, st.reqMeta.InboundProtocol, envelopeFromProtocolError(err))
		return
	}
	writer, err := protocol.NewStreamWriter(st.reqMeta.InboundProtocol, st.streamCtx)
	if err != nil {
		p.billingRelease(st.authKey.WorkspaceID, st.reqMeta.RequestID)
		p.writeProtocolError(w, st.reqMeta.InboundProtocol, envelopeFromProtocolError(err))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	_ = rc.Flush()

	readBuf := p.readPool.Get().([]byte)
	defer p.readPool.Put(readBuf) //nolint:staticcheck // Pooling fixed-size read buffer.
	outBuf := p.outSSEPool.Get().([]byte)[:0]
	defer func() {
		if cap(outBuf) <= maxPooledOutReqBytes {
			p.outSSEPool.Put(outBuf[:0]) //nolint:staticcheck // Pooling reusable SSE output buffer.
		}
	}()

	var validator protocol.StreamEventValidator
	assembler := protocol.NewStreamResponseAssembler()
	var firstTokenRecorded bool
	var ttft time.Duration
	var writeErr error
	var upstreamErrorEvent *protocol.ErrorEnvelope
	upstreamErrorEventSeen := false
	upstreamTerminalError := errors.New("upstream emitted terminal SSE error")

	emit := func(ev protocol.StreamEvent) error {
		if valErr := validator.Accept(ev); valErr != nil {
			return valErr
		}
		assembler.Observe(ev)
		var wErr error
		outBuf, wErr = writer.WriteEvent(ev, outBuf)
		if wErr != nil {
			return wErr
		}
		if ev.Kind == protocol.EventError {
			upstreamErrorEventSeen = true
			if ev.Error != nil {
				env := *ev.Error
				upstreamErrorEvent = &env
			}
			return upstreamTerminalError
		}
		return nil
	}

	flushOut := func() error {
		if len(outBuf) == 0 {
			return nil
		}
		if !firstTokenRecorded {
			firstTokenRecorded = true
			ttft = time.Since(st.attemptStarted)
			p.selector.Latency.ObserveTTFT(st.route.RouteID, ttft)
			p.metrics.ObserveTTFT(st.reqMeta.Model, st.route.UpstreamProtocol, ttft)
		}
		_ = rc.SetWriteDeadline(time.Now().Add(downstreamWriteTimeout))
		_, err := w.Write(outBuf)
		outBuf = outBuf[:0]
		if err != nil {
			writeErr = err
			return err
		}
		_ = rc.Flush()
		return nil
	}

	readErr := upstream.ReadWithIdleTimeout(upCancel, upResp.Body, p.upstream.IdleReadTimeout, readBuf, func(chunk []byte) error {
		outBuf = outBuf[:0]
		if feedErr := reader.Feed(chunk, emit); feedErr != nil {
			if errors.Is(feedErr, upstreamTerminalError) {
				if flushErr := flushOut(); flushErr != nil {
					return flushErr
				}
			}
			return feedErr
		}
		return flushOut()
	})
	if readErr == nil {
		if finErr := reader.Finish(emit); finErr != nil {
			readErr = finErr
		} else if chkErr := validator.CheckFinished(); chkErr != nil {
			readErr = chkErr
		}
		_ = flushOut()
	}

	outcome := domain.OutcomeSuccess
	var errType *string
	var usage domain.TokenUsage
	var usageSource domain.UsageSource
	var settled bool
	var errTextPtr *string

	if readErr != nil || writeErr != nil {
		clientCanceled := errors.Is(r.Context().Err(), context.Canceled) || writeErr != nil
		asmPartial := assembler.Finalize(true)

		if clientCanceled {
			outcome = domain.OutcomeCanceled
			msg := "client disconnected"
			errType = &msg
			partialOutLen := len(asmPartial.Text) + len(asmPartial.Thinking) + totalToolArgLen(asmPartial.ToolCalls)
			if partialOutLen > 0 {
				partialOutBytes := make([]byte, 0, min(partialOutLen, 64*1024))
				partialOutBytes = appendCappedText(partialOutBytes, asmPartial.Text, 64*1024)
				partialOutBytes = appendCappedText(partialOutBytes, asmPartial.Thinking, 64*1024-len(partialOutBytes))
				for _, tc := range asmPartial.ToolCalls {
					partialOutBytes = appendCappedText(partialOutBytes, tc.Arguments, 64*1024-len(partialOutBytes))
				}
				usage = st.estUsage
				outTokens := p.estimator.EstimateInputTokens(partialOutBytes)
				usage.OutputTokens = outTokens
				usageSource = domain.UsageSourceEstimatedPartial
				settled = true
			} else {
				p.billingRelease(st.authKey.WorkspaceID, st.reqMeta.RequestID)
			}
		} else {
			cErr := upstream.ClassifyTransportError(r.Context(), upCtx, readErr)
			errMsg := readErr.Error()
			if upstreamErrorEventSeen {
				statusCode := http.StatusBadGateway
				errMsg = "upstream response failed"
				if upstreamErrorEvent != nil {
					if upstreamErrorEvent.StatusCode >= 400 && upstreamErrorEvent.StatusCode <= 599 {
						statusCode = upstreamErrorEvent.StatusCode
					}
					if upstreamErrorEvent.Message != "" {
						errMsg = upstreamErrorEvent.Message
					}
				}
				cErr = upstream.ClassifyHTTPStatus(statusCode, nil)
			}
			if cErr.Kind == upstream.KindTimeout {
				outcome = domain.OutcomeTimeout
				t := "stream_idle_timeout"
				errType = &t
			} else {
				outcome = domain.OutcomeError
				t := "stream_upstream_error"
				if upstreamErrorEvent != nil {
					if upstreamErrorEvent.Code != "" {
						t = upstreamErrorEvent.Code
					} else if upstreamErrorEvent.Type != "" {
						t = upstreamErrorEvent.Type
					}
				}
				errType = &t
			}
			errTextPtr = &errMsg
			if cErr.CountsTowardHealth() {
				p.selector.Health.RecordFailure(st.route.RouteID)
			}
			p.billingRelease(st.authKey.WorkspaceID, st.reqMeta.RequestID)

			if !upstreamErrorEventSeen {
				// Emit protocol-compliant SSE terminal error event to downstream client.
				errBuf, _ := writer.WriteEvent(protocol.StreamEvent{
					Kind: protocol.EventError,
					Error: &protocol.ErrorEnvelope{
						StatusCode: http.StatusBadGateway,
						Code:       *errType,
						Message:    errMsg,
					},
				}, outBuf[:0])
				if len(errBuf) > 0 {
					_ = rc.SetWriteDeadline(time.Now().Add(downstreamWriteTimeout))
					_, _ = w.Write(errBuf)
					_ = rc.Flush()
				}
			}
		}
	} else {
		p.selector.Health.RecordSuccess(st.route.RouteID)
		asmDone := assembler.Finalize(false)
		if asmDone.Usage != nil {
			usage = domain.TokenUsage{
				InputTokens:      asmDone.Usage.InputTokens,
				OutputTokens:     asmDone.Usage.OutputTokens,
				CacheReadTokens:  asmDone.Usage.CacheReadTokens,
				CacheWriteTokens: asmDone.Usage.CacheWriteTokens,
			}
			usageSource = domain.UsageSourceUpstream
		} else {
			fallbackBytes := make([]byte, 0, min(len(asmDone.Text)+len(asmDone.Thinking)+256, 64*1024))
			fallbackBytes = appendCappedText(fallbackBytes, asmDone.Text, 64*1024)
			fallbackBytes = appendCappedText(fallbackBytes, asmDone.Thinking, 64*1024-len(fallbackBytes))
			usage = st.estUsage
			if len(fallbackBytes) > 0 {
				usage.OutputTokens = p.estimator.EstimateInputTokens(fallbackBytes)
			}
			usageSource = domain.UsageSourceEstimated
		}
		settled = true
	}

	var actualCost domain.Money
	if settled {
		if p.billing != nil {
			actualCost = p.billing.Settle(context.Background(), billing.SettlementInput{
				RequestID:   st.reqMeta.RequestID,
				WalletID:    st.authKey.WalletID,
				WorkspaceID: st.authKey.WorkspaceID,
				Price:       st.modelView.Price,
				Usage:       usage,
				UsageSource: usageSource,
				HeldAmount:  st.estCost,
				OccurredAt:  time.Now().UTC(),
			})
		} else {
			actualCost = domain.CalculateCost(st.modelView.Price, usage)
		}
	}

	asmFinal := assembler.Finalize(outcome != domain.OutcomeSuccess)
	archResp := buildArchivedResponseFromAssembler(asmFinal, errTextPtr)
	postFlagged := p.risk.EvaluateResponse(st.reqMeta, &archResp)
	flagged := st.preFlagged || postFlagged
	metaTier := retentionTier(st.authKey.ZDREnabled, flagged)

	var metaPtrCh <-chan *archive.ArchivePointer
	if p.archiver != nil {
		metaPtrCh = p.archiver.ArchiveMetadata(metaTier, archive.RequestArchivePayload{
			RequestID:        st.reqMeta.RequestID,
			InboundProtocol:  string(st.reqMeta.InboundProtocol),
			UpstreamProtocol: string(st.route.UpstreamProtocol),
			Model:            st.reqMeta.Model,
			Response:         archResp,
		})
	}

	dur := time.Since(st.startedAt)
	ttftMs := uint32(max(0, ttft.Milliseconds()))
	p.metrics.ObserveCompletion(st.reqMeta.InboundProtocol, st.reqMeta.Model, true, outcome, http.StatusOK, dur, usage)
	p.emitUsageEvent(st.authKey, st.reqMeta, st.route, st.modelView, true, outcome, http.StatusOK, errType, ttftMs, dur, usage, usageSource, actualCost, flagged, metaTier, st.reqPtrCh, metaPtrCh)
}

func (p *Pipeline) billingRelease(wsID, reqID uuid.UUID) {
	if p.billing != nil {
		p.billing.Release(context.Background(), wsID, reqID)
	}
}

func (p *Pipeline) emitUsageEvent(
	authKey domain.CachedAPIKey,
	meta RequestMeta,
	route *snapshot.CandidateRoute,
	modelView *snapshot.DownstreamModelView,
	stream bool,
	outcome domain.RequestOutcome,
	statusCode int,
	errType *string,
	ttftMs uint32,
	duration time.Duration,
	usage domain.TokenUsage,
	usageSource domain.UsageSource,
	amount domain.Money,
	riskFlagged bool,
	tier domain.RetentionTier,
	reqPtrCh <-chan *archive.ArchivePointer,
	metaPtrCh <-chan *archive.ArchivePointer,
) {
	if p.producer == nil {
		drainPtrChan(reqPtrCh)
		drainPtrChan(metaPtrCh)
		return
	}

	var reqPtr, metaPtr *archive.ArchivePointer
	if reqPtrCh != nil {
		reqPtr = <-reqPtrCh
	}
	if metaPtrCh != nil {
		metaPtr = <-metaPtrCh
	}

	ev := kafka.RequestLogEvent{
		RequestID:        meta.RequestID,
		OccurredAt:       time.Now().UTC(),
		WorkspaceID:      authKey.WorkspaceID,
		ProjectID:        &authKey.ProjectID,
		APIKeyID:         &authKey.APIKeyID,
		WalletID:         &authKey.WalletID,
		InboundProtocol:  string(meta.InboundProtocol),
		Model:            meta.Model,
		Stream:           stream,
		StatusCode:       uint16(min(max(statusCode, 0), 65535)),
		Outcome:          string(outcome),
		ErrorType:        errType,
		TTFTMs:           ttftMs,
		DurationMs:       uint32(max(0, duration.Milliseconds())),
		InputTokens:      usage.InputTokens,
		OutputTokens:     usage.OutputTokens,
		CacheReadTokens:  usage.CacheReadTokens,
		CacheWriteTokens: usage.CacheWriteTokens,
		Amount:           amount.String(),
		ZDR:              authKey.ZDREnabled,
		RiskFlagged:      riskFlagged,
		RetentionTier:    string(tier),
	}
	if usageSource != "" {
		s := string(usageSource)
		ev.UsageSource = &s
	}
	if modelView != nil && modelView.Price.Currency != "" {
		c := modelView.Price.Currency
		ev.Currency = &c
	} else if authKey.Currency != "" {
		c := authKey.Currency
		ev.Currency = &c
	}
	if route != nil {
		up := string(route.UpstreamProtocol)
		ev.UpstreamProtocol = &up
		pid := route.ProviderID
		ev.ProviderID = &pid
		pm := route.UpstreamModel
		ev.ProviderModel = &pm
	}
	if metaPtr != nil && metaPtr.Key != "" {
		bucket := p.archBucket
		if metaPtr.Bucket != "" {
			bucket = metaPtr.Bucket
		}
		ev.ArchiveBucket = &bucket
		key := metaPtr.Key
		ev.ArchiveKey = &key
		ev.ArchiveOffset = uint64(metaPtr.Offset)
		ev.ArchiveLength = metaPtr.Length
		ev.ArchiveRecordOffset = metaPtr.RecordOffset
		ev.ArchiveRecordLength = metaPtr.RecordLength
	}
	if reqPtr != nil && reqPtr.Key != "" {
		key := reqPtr.Key
		ev.RequestArchiveKey = &key
		ev.RequestArchiveOffset = uint64(reqPtr.Offset)
		ev.RequestArchiveLength = reqPtr.Length
		ev.RequestArchiveRecordOffset = reqPtr.RecordOffset
		ev.RequestArchiveRecordLength = reqPtr.RecordLength
	}

	p.producer.ProduceUsageAsync(context.Background(), ev, func(prodErr error) {
		p.logger.Error("kafka usage produce failed", "request_id", meta.RequestID, "error", prodErr)
	})
}

func drainPtrChan(ch <-chan *archive.ArchivePointer) {
	if ch != nil {
		<-ch
	}
}

func chosenRouteView(c *router.SelectedRoute) *snapshot.CandidateRoute {
	if c == nil {
		return nil
	}
	return c.Route
}

func resolveSyncUsage(resp *protocol.Response, estUsage domain.TokenUsage) (domain.TokenUsage, domain.UsageSource) {
	if resp != nil && resp.Usage != nil {
		return domain.TokenUsage{
			InputTokens:      resp.Usage.InputTokens,
			OutputTokens:     resp.Usage.OutputTokens,
			CacheReadTokens:  resp.Usage.CacheReadTokens,
			CacheWriteTokens: resp.Usage.CacheWriteTokens,
		}, domain.UsageSourceUpstream
	}
	return estUsage, domain.UsageSourceEstimated
}

func buildArchivedResponseFromIR(resp *protocol.Response) archive.ArchivedResponse {
	if resp == nil {
		return archive.ArchivedResponse{}
	}
	var textB, thinkB strings.Builder
	var toolCalls []archive.ArchivedToolCall
	for _, b := range resp.Message.Content {
		switch b.Type {
		case protocol.ContentText, protocol.ContentRefusal:
			appendBoundedBuilder(&textB, b.Text.String(), maxArchivedTextBytes)
		case protocol.ContentThinking:
			appendBoundedBuilder(&thinkB, b.Thinking, maxArchivedTextBytes)
		case protocol.ContentToolCall:
			toolCalls = append(toolCalls, archive.ArchivedToolCall{
				ID:        b.ToolCallID,
				Name:      b.ToolName,
				Arguments: string(b.Arguments),
			})
		}
	}
	return archive.ArchivedResponse{
		Text:         textB.String(),
		Thinking:     thinkB.String(),
		ToolCalls:    toolCalls,
		FinishReason: string(resp.FinishReason),
		Truncated:    textB.Len() >= maxArchivedTextBytes || thinkB.Len() >= maxArchivedTextBytes,
	}
}

func buildArchivedResponseFromAssembler(asm protocol.AssembledResponse, errText *string) archive.ArchivedResponse {
	calls := make([]archive.ArchivedToolCall, 0, len(asm.ToolCalls))
	for _, tc := range asm.ToolCalls {
		calls = append(calls, archive.ArchivedToolCall{
			ID:        tc.ID,
			Name:      tc.Name,
			Arguments: tc.Arguments,
		})
	}
	text := asm.Text
	truncated := asm.Truncated
	if len(text) > maxArchivedTextBytes {
		text = text[:maxArchivedTextBytes]
		truncated = true
	}
	thinking := asm.Thinking
	if len(thinking) > maxArchivedTextBytes {
		thinking = thinking[:maxArchivedTextBytes]
		truncated = true
	}
	if errText == nil && asm.Error != nil {
		errText = asm.Error
	}
	return archive.ArchivedResponse{
		Text:         text,
		Thinking:     thinking,
		ToolCalls:    calls,
		FinishReason: asm.FinishReason,
		Truncated:    truncated,
		Error:        errText,
	}
}

func appendBoundedBuilder(b *strings.Builder, s string, limit int) {
	rem := limit - b.Len()
	if rem <= 0 {
		return
	}
	if len(s) > rem {
		s = s[:rem]
	}
	b.WriteString(s)
}

func totalToolArgLen(calls []protocol.AssembledToolCall) int {
	n := 0
	for _, c := range calls {
		n += len(c.Arguments)
	}
	return n
}

func appendCappedText(dst []byte, s string, rem int) []byte {
	if rem <= 0 || len(s) == 0 {
		return dst
	}
	if len(s) > rem {
		s = s[:rem]
	}
	return append(dst, s...)
}

func resolveRequestUUID(w http.ResponseWriter, r *http.Request) uuid.UUID {
	for _, candidate := range []string{w.Header().Get("X-Request-Id"), r.Header.Get("X-Request-Id")} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			if parsed, err := uuid.Parse(trimmed); err == nil {
				return parsed
			}
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func extractRequiredCapabilities(req *protocol.Request) protocol.CapabilitySet {
	var caps protocol.CapabilitySet
	if req.Stream {
		caps = caps.With(protocol.CapStreaming)
	}
	if req.ParallelToolCalls != nil && *req.ParallelToolCalls {
		caps = caps.With(protocol.CapParallelToolCalls)
	}
	if req.ToolChoice.Mode == protocol.ToolChoiceRequired {
		caps = caps.With(protocol.CapToolChoiceRequired)
	}
	if req.State.PreviousResponseID != "" {
		caps = caps.With(protocol.CapStatePrevResponseID)
	}
	if req.State.Store != nil {
		caps = caps.With(protocol.CapStateStore)
	}
	if req.State.Background != nil {
		caps = caps.With(protocol.CapStateBackground)
	}
	for _, t := range req.Tools {
		switch t.Type {
		case protocol.ToolFunction:
			caps = caps.With(protocol.CapToolCall)
		case protocol.ToolWebSearch:
			caps = caps.With(protocol.CapHostedWebSearch)
		case protocol.ToolFileSearch:
			caps = caps.With(protocol.CapHostedFileSearch)
		case protocol.ToolComputerUse:
			caps = caps.With(protocol.CapHostedComputerUse)
		case protocol.ToolCodeInterpreter:
			caps = caps.With(protocol.CapHostedCodeInterpreter)
		}
	}
	for _, msg := range req.Messages {
		if msg.Role == protocol.RoleDeveloper {
			caps = caps.With(protocol.CapDeveloperRole)
		}
		for _, b := range msg.Content {
			caps |= capsForBlock(b)
		}
	}
	return caps
}

func capsForBlock(b protocol.ContentBlock) protocol.CapabilitySet {
	var caps protocol.CapabilitySet
	switch b.Type {
	case protocol.ContentText:
		caps = caps.With(protocol.CapText)
	case protocol.ContentImage:
		caps = caps.With(protocol.CapImage)
	case protocol.ContentFile:
		caps = caps.With(protocol.CapFile)
	case protocol.ContentToolCall:
		caps = caps.With(protocol.CapToolCall)
	case protocol.ContentToolResult:
		caps = caps.With(protocol.CapToolResult)
		for _, sub := range b.SubBlocks {
			caps |= capsForBlock(sub)
		}
	case protocol.ContentThinking:
		caps = caps.With(protocol.CapThinking)
	case protocol.ContentRefusal:
		caps = caps.With(protocol.CapRefusal)
	}
	return caps
}

func computeStickySeed(wsID uuid.UUID, req *protocol.Request) uint64 {
	var sys, usr string
	for _, m := range req.Messages {
		if (m.Role == protocol.RoleSystem || m.Role == protocol.RoleDeveloper) && sys == "" {
			for _, b := range m.Content {
				if b.Type == protocol.ContentText {
					sys = b.Text.String()
					break
				}
			}
		} else if m.Role == protocol.RoleUser && usr == "" {
			for _, b := range m.Content {
				if b.Type == protocol.ContentText {
					usr = b.Text.String()
					break
				}
			}
		}
		if sys != "" && usr != "" {
			break
		}
	}
	if sys == "" && req.Instructions != nil {
		sys = *req.Instructions
	}
	return router.ComputeStickySeed(wsID, req.Model, []byte(sys), []byte(usr))
}

func (p *Pipeline) writeProtocolError(w http.ResponseWriter, inbound protocol.Protocol, env protocol.ErrorEnvelope) {
	status, payload, encodeErr := protocol.EncodeError(inbound, env, nil)
	if encodeErr != nil {
		fallback := protocol.ErrorEnvelope{
			StatusCode: env.StatusCode,
			Type:       "invalid_request_error",
			Message:    encodeErr.Error(),
		}
		if inbound == protocol.ProtocolAnthropicMessages {
			fallback.Type = "invalid_request_error"
			fallback.AnthropicDetails = []byte(`{"error_code":"unsupported_capability"}`)
		} else {
			fallback.Code = "unsupported_capability"
		}
		status, payload, _ = protocol.EncodeError(inbound, fallback, nil)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

func (p *Pipeline) writeRouteSelectError(w http.ResponseWriter, inbound protocol.Protocol, err error) {
	p.writeProtocolError(w, inbound, *envelopeForRouteError(err))
}

func (p *Pipeline) writeBillingReserveError(w http.ResponseWriter, inbound protocol.Protocol, err error) {
	switch {
	case errors.Is(err, domain.ErrInsufficientBalance):
		p.writeProtocolError(w, inbound, protocol.ErrorEnvelope{
			StatusCode: http.StatusPaymentRequired,
			Type:       "insufficient_quota",
			Code:       "insufficient_balance",
			Message:    err.Error(),
		})
	case errors.Is(err, domain.ErrOverloaded):
		p.writeProtocolError(w, inbound, protocol.ErrorEnvelope{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "overloaded",
			Message:    err.Error(),
		})
	default:
		p.writeProtocolError(w, inbound, protocol.ErrorEnvelope{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "billing_unavailable",
			Message:    "billing reservation unavailable",
		})
	}
}

func envelopeFromProtocolError(err error) protocol.ErrorEnvelope {
	var pe *protocol.Error
	if errors.As(err, &pe) {
		status := http.StatusBadRequest
		if errors.Is(err, protocol.ErrProtocolViolation) {
			status = http.StatusBadGateway
		}
		return protocol.ErrorEnvelope{
			StatusCode: status,
			Type:       "invalid_request_error",
			Code:       pe.Code,
			Message:    pe.Message,
			Param:      pe.Param,
		}
	}
	return protocol.ErrorEnvelope{
		StatusCode: http.StatusBadRequest,
		Type:       "invalid_request_error",
		Code:       "invalid_request",
		Message:    err.Error(),
	}
}

func envelopeForRouteError(err error) *protocol.ErrorEnvelope {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return &protocol.ErrorEnvelope{
			StatusCode: http.StatusNotFound,
			Type:       "not_found_error",
			Code:       "model_not_found",
			Message:    err.Error(),
		}
	case errors.Is(err, protocol.ErrUnsupportedCapability):
		env := envelopeFromProtocolError(err)
		return &env
	default:
		return &protocol.ErrorEnvelope{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "service_unavailable",
			Message:    err.Error(),
		}
	}
}
