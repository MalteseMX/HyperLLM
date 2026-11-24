package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/router"
	"github.com/MalteseMX/HyperLLM/backend/internal/gateway/snapshot"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/archive"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
	"github.com/MalteseMX/HyperLLM/backend/internal/service/billing"
)

type memAuthCache struct {
	mu    sync.Mutex
	items map[string]domain.CachedAPIKey
}

func (m *memAuthCache) Get(_ context.Context, keyHash string) (*domain.CachedAPIKey, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[keyHash]
	if !ok {
		return nil, false, nil
	}
	return &v, true, nil
}

func (m *memAuthCache) Set(_ context.Context, keyHash string, item domain.CachedAPIKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = make(map[string]domain.CachedAPIKey)
	}
	m.items[keyHash] = item
	return nil
}

type spyPGAuth struct {
	calls atomic.Int32
	rec   domain.CachedAPIKey
	err   error
}

func (s *spyPGAuth) LookupAuthByKeyHash(_ context.Context, _ string) (domain.CachedAPIKey, error) {
	s.calls.Add(1)
	if s.err != nil {
		return domain.CachedAPIKey{}, s.err
	}
	return s.rec, nil
}

type spyBilling struct {
	mu       sync.Mutex
	reserved int
	settled  []billing.SettlementInput
	released int
	resErr   error
}

func (b *spyBilling) Reserve(_ context.Context, _, _ uuid.UUID, _ domain.Money) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.resErr != nil {
		return b.resErr
	}
	b.reserved++
	return nil
}

func (b *spyBilling) Settle(_ context.Context, in billing.SettlementInput) domain.Money {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.settled = append(b.settled, in)
	return domain.CalculateCost(in.Price, in.Usage)
}

func (b *spyBilling) Release(_ context.Context, _, _ uuid.UUID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.released++
}

type spyProducer struct {
	mu     sync.Mutex
	events []kafka.RequestLogEvent
}

func (p *spyProducer) ProduceUsageAsync(_ context.Context, ev kafka.RequestLogEvent, _ func(error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, ev)
}

type spyRisk struct {
	flagReq bool
}

func (r spyRisk) EvaluateRequest(_ RequestMeta, _ []byte) bool                     { return r.flagReq }
func (r spyRisk) EvaluateResponse(_ RequestMeta, _ *archive.ArchivedResponse) bool { return false }

// triggerWriter wraps httptest.ResponseRecorder to fire onText once a substring is written downstream.
type triggerWriter struct {
	*httptest.ResponseRecorder
	needle string
	onHit  func()
	once   sync.Once
}

func (t *triggerWriter) Write(b []byte) (int, error) {
	n, err := t.ResponseRecorder.Write(b)
	if strings.Contains(t.Body.String(), t.needle) {
		t.once.Do(t.onHit)
	}
	return n, err
}

func setupPipelineTest(t *testing.T, zdr bool, risk RiskDetector, up1, up2 http.HandlerFunc) (*Pipeline, *spyBilling, *spyProducer, string) {
	t.Helper()
	srv1 := httptest.NewServer(up1)
	t.Cleanup(srv1.Close)
	srv2 := httptest.NewServer(up2)
	t.Cleanup(srv2.Close)

	key := "sk-hyperllm-test-key-0123456789abcdef"
	wsID := uuid.New()
	projID := uuid.New()
	keyID := uuid.New()
	walID := uuid.New()

	cache := &memAuthCache{}
	pgAuth := &spyPGAuth{
		rec: domain.CachedAPIKey{
			APIKeyID:        keyID,
			WorkspaceID:     wsID,
			ProjectID:       projID,
			WalletID:        walID,
			Currency:        "USD",
			Status:          domain.APIKeyStatusActive,
			ProjectStatus:   domain.ProjectStatusActive,
			WorkspaceStatus: domain.WorkspaceStatusActive,
			WalletStatus:    domain.WalletStatusActive,
			ZDREnabled:      zdr,
		},
	}

	dmID := uuid.New()
	snap := &snapshot.GatewaySnapshot{
		LoadedAt: time.Now().UTC(),
		ModelsByName: map[string]*snapshot.DownstreamModelView{
			"gpt-5": {
				ID:              dmID,
				Name:            "gpt-5",
				RoutingStrategy: domain.RoutingPriorityWeighted,
				HasPrice:        true,
				Price: domain.PriceVersion{
					ID:               uuid.New(),
					Currency:         "USD",
					InputPerMillion:  100_000_000,
					OutputPerMillion: 200_000_000,
				},
				PriorityBuckets: []snapshot.PriorityBucket{
					{
						Priority: 1,
						Routes: []*snapshot.CandidateRoute{{
							RouteID:          uuid.New(),
							ProviderID:       uuid.New(),
							UpstreamModel:    "broken-upstream",
							UpstreamProtocol: protocol.ProtocolOpenAIChat,
							EffectiveCaps:    protocol.DefaultCapabilities(protocol.ProtocolOpenAIChat),
							BaseURL:          srv1.URL + "/v1",
							Weight:           10,
							Priority:         1,
						}},
					},
					{
						Priority: 2,
						Routes: []*snapshot.CandidateRoute{{
							RouteID:          uuid.New(),
							ProviderID:       uuid.New(),
							UpstreamModel:    "claude-sonnet-4-5",
							UpstreamProtocol: protocol.ProtocolAnthropicMessages,
							EffectiveCaps:    protocol.DefaultCapabilities(protocol.ProtocolAnthropicMessages),
							BaseURL:          srv2.URL + "/v1",
							Weight:           10,
							Priority:         2,
						}},
					},
				},
			},
		},
	}
	store := snapshot.NewStore(nil, nil, nil)
	store.Set(snap)

	bill := &spyBilling{}
	prod := &spyProducer{}
	reg := prometheus.NewRegistry()

	pl := New(Dependencies{
		Snapshot: store,
		Selector: router.NewSelector(nil, nil, nil),
		Auth:     NewAuthenticator(cache, pgAuth, nil),
		Billing:  bill,
		Producer: prod,
		Risk:     risk,
		Metrics:  NewMetrics(reg),
		Config: Config{
			MaxRequestBodyBytes: 512, // Small cap to test 413 cleanly
			MaxUpstreamAttempts: 3,
		},
	})
	return pl, bill, prod, key
}

func TestPipelinePreHeaderCrossProtocolFailoverStreamingAndSizeCap(t *testing.T) {
	// Upstream 1 returns 503 -> triggers failover to Upstream 2 (anthropic_messages SSE)!
	pl, bill, prod, apiKey := setupPipelineTest(
		t,
		true,
		spyRisk{flagReq: true},
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":{"message":"overloaded"}}`, http.StatusServiceUnavailable)
		},
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/messages" {
				t.Fatalf("unexpected upstream path %s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			fl := w.(http.Flusher)
			_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m1\",\"model\":\"claude\",\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Cross protocol ok\"}}\n\n"))
			fl.Flush()
			_, _ = w.Write([]byte("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"))
			_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}\n\n"))
			_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
			fl.Flush()
		},
	)

	// 1. Cross-protocol streaming OpenAI Chat -> Anthropic Messages with failover and ZDR risk_flagged tier.
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("x-api-key", apiKey)
	rec := httptest.NewRecorder()
	pl.ServeHTTP(protocol.ProtocolOpenAIChat, rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Cross protocol ok") || !strings.Contains(rec.Body.String(), "data: [DONE]") {
		t.Fatalf("streaming failover failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if bill.reserved != 1 || len(bill.settled) != 1 || bill.released != 0 {
		t.Fatalf("expected 1 reserve & 1 settle reusing hold on failover, got res=%d set=%d rel=%d", bill.reserved, len(bill.settled), bill.released)
	}
	if len(prod.events) != 1 || prod.events[0].RetentionTier != string(domain.RetentionZDRFlagged) || !prod.events[0].RiskFlagged {
		t.Fatalf("unexpected usage event tier/risk: %+v", prod.events)
	}

	// 2. Oversized body (> 512 bytes) triggers 413 payload_too_large.
	bigBody := `{"model":"gpt-5","messages":[{"role":"user","content":"` + strings.Repeat("x", 600) + `"}]}`
	reqBig := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(bigBody))
	reqBig.Header.Set("Authorization", "Bearer "+apiKey)
	recBig := httptest.NewRecorder()
	pl.ServeHTTP(protocol.ProtocolOpenAIChat, recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized request = %d, want 413", recBig.Code)
	}
}

func TestPipelineClientDisconnectPartialBillingAndEmptyDisconnectRelease(t *testing.T) {
	ctxPartial, cancelPartial := context.WithCancel(context.Background())
	pl, bill, prod, apiKey := setupPipelineTest(
		t,
		false,
		nil,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			fl := w.(http.Flusher)
			_, _ = w.Write([]byte("data: {\"id\":\"c1\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"partial words received\"}}]}\n\n"))
			fl.Flush()
			<-r.Context().Done()
		},
		func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "unused", 500) },
	)

	// Force Chat route only by dropping bucket 2.
	snap := pl.snap.Current()
	snap.ModelsByName["gpt-5"].PriorityBuckets = snap.ModelsByName["gpt-5"].PriorityBuckets[:1]

	// Cancel client context only AFTER downstream received the first partial output chunk.
	tw := &triggerWriter{
		ResponseRecorder: httptest.NewRecorder(),
		needle:           "partial words received",
		onHit:            cancelPartial,
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`)).WithContext(ctxPartial)
	req.Header.Set("Authorization", "Bearer "+apiKey)
	pl.ServeHTTP(protocol.ProtocolOpenAIChat, tw, req)

	if len(bill.settled) != 1 || bill.settled[0].UsageSource != domain.UsageSourceEstimatedPartial || bill.settled[0].Usage.OutputTokens == 0 {
		t.Fatalf("expected partial disconnect billing with estimated_partial, got settled=%+v released=%d", bill.settled, bill.released)
	}
	if len(prod.events) != 1 || prod.events[0].Outcome != string(domain.OutcomeCanceled) {
		t.Fatalf("expected canceled outcome logged, got %+v", prod.events)
	}

	// Empty disconnect (before any token chunk emitted) must release full hold.
	plEmpty, billEmpty, prodEmpty, keyEmpty := setupPipelineTest(
		t,
		false,
		nil,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		},
		func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "unused", 500) },
	)
	plEmpty.snap.Current().ModelsByName["gpt-5"].PriorityBuckets = plEmpty.snap.Current().ModelsByName["gpt-5"].PriorityBuckets[:1]

	ctxEmpty, cancelEmpty := context.WithCancel(context.Background())
	go func() {
		time.Sleep(25 * time.Millisecond)
		cancelEmpty()
	}()
	reqEmpty := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`)).WithContext(ctxEmpty)
	reqEmpty.Header.Set("Authorization", "Bearer "+keyEmpty)
	plEmpty.ServeHTTP(protocol.ProtocolOpenAIChat, httptest.NewRecorder(), reqEmpty)

	if billEmpty.released != 1 || len(billEmpty.settled) != 0 {
		t.Fatalf("empty disconnect should release hold without settlement: rel=%d settled=%+v", billEmpty.released, billEmpty.settled)
	}
	if len(prodEmpty.events) != 1 || prodEmpty.events[0].Outcome != string(domain.OutcomeCanceled) {
		t.Fatalf("expected canceled outcome on empty disconnect, got %+v", prodEmpty.events)
	}

	// Invalid key format rejected with 401 before touching Redis/PG.
	reqBad := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{}`))
	reqBad.Header.Set("x-api-key", "not-an-sk-token")
	recBad := httptest.NewRecorder()
	pl.ServeHTTP(protocol.ProtocolAnthropicMessages, recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized || !strings.Contains(recBad.Body.String(), `"type":"error"`) {
		t.Fatalf("bad key on anthropic endpoint = (%d, %s)", recBad.Code, recBad.Body.String())
	}
	_ = crypto.HashToken(apiKey)
}

func TestPipelineUpstreamSSEErrorReleasesHoldAndRecordsFailure(t *testing.T) {
	pl, bill, prod, apiKey := setupPipelineTest(
		t,
		false,
		nil,
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("data: {\"error\":{\"message\":\"model generation failed\",\"type\":\"server_error\",\"code\":\"inference_failed\"}}\n\n"))
		},
		func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "unused", http.StatusInternalServerError) },
	)
	model := pl.snap.Current().ModelsByName["gpt-5"]
	model.PriorityBuckets = model.PriorityBuckets[:1]
	routeID := model.PriorityBuckets[0].Routes[0].RouteID

	for attempt := 0; attempt < 3; attempt++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
		req.Header.Set("Authorization", "Bearer "+apiKey)
		rec := httptest.NewRecorder()
		pl.ServeHTTP(protocol.ProtocolOpenAIChat, rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "model generation failed") ||
			strings.Count(rec.Body.String(), `"type":"server_error"`) != 1 {
			t.Fatalf("upstream error SSE was not forwarded once: status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	if bill.reserved != 3 || bill.released != 3 || len(bill.settled) != 0 {
		t.Fatalf("upstream SSE errors must release every hold without settlement: reserved=%d released=%d settled=%d", bill.reserved, bill.released, len(bill.settled))
	}
	if len(prod.events) != 3 {
		t.Fatalf("expected one usage log per failed stream, got %d", len(prod.events))
	}
	for _, event := range prod.events {
		if event.Outcome != string(domain.OutcomeError) || event.StatusCode != http.StatusOK || event.ErrorType == nil {
			t.Fatalf("upstream SSE error was logged as successful or omitted its error type: %+v", event)
		}
	}
	if state := pl.selector.Health.StateString(routeID); state != "open" {
		t.Fatalf("three upstream SSE failures did not open the route circuit: state=%s", state)
	}
}

func TestPipelineOpenAIResponsesFailedReleasesHoldAndRecordsFailure(t *testing.T) {
	pl, bill, prod, apiKey := setupPipelineTest(
		t,
		false,
		nil,
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"resp_failed","model":"gpt-5","status":"failed","output":[],"error":{"code":"server_error","message":"model generation failed","type":"server_error"}}`))
		},
		func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "unused", http.StatusInternalServerError) },
	)
	model := pl.snap.Current().ModelsByName["gpt-5"]
	model.PriorityBuckets = model.PriorityBuckets[:1]
	route := model.PriorityBuckets[0].Routes[0]
	route.UpstreamProtocol = protocol.ProtocolOpenAIResponses
	route.EffectiveCaps = protocol.DefaultCapabilities(protocol.ProtocolOpenAIResponses)

	for attempt := 0; attempt < 3; attempt++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5","messages":[{"role":"user","content":"hi"}]}`))
		req.Header.Set("Authorization", "Bearer "+apiKey)
		rec := httptest.NewRecorder()
		pl.ServeHTTP(protocol.ProtocolOpenAIChat, rec, req)
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "model generation failed") ||
			!strings.Contains(rec.Body.String(), `"code":"server_error"`) {
			t.Fatalf("failed Responses body was returned as success: status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	if bill.reserved != 3 || bill.released != 3 || len(bill.settled) != 0 {
		t.Fatalf("failed Responses must release every hold without settlement: reserved=%d released=%d settled=%d", bill.reserved, bill.released, len(bill.settled))
	}
	if len(prod.events) != 3 {
		t.Fatalf("expected one usage log per failed response, got %d", len(prod.events))
	}
	for _, event := range prod.events {
		if event.Outcome != string(domain.OutcomeError) || event.StatusCode != http.StatusBadGateway || event.ErrorType == nil {
			t.Fatalf("failed Responses body was logged as successful: %+v", event)
		}
	}
	if state := pl.selector.Health.StateString(route.RouteID); state != "open" {
		t.Fatalf("three failed Responses did not open the route circuit: state=%s", state)
	}
}
