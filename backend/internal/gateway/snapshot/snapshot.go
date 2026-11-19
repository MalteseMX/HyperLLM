// Package snapshot builds and hot-reloads lock-free routing/pricing snapshots for the gateway.
package snapshot

import (
	"context"
	"log/slog"
	"sort"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol"
	"github.com/MalteseMX/HyperLLM/backend/internal/protocol/jsonx"
)

const (
	DefaultDebounceDelay    = 200 * time.Millisecond
	DefaultPeriodicInterval = 30 * time.Second
)

// GatewaySnapshot is an immutable point-in-time read model read lock-free by gateway requests.
type GatewaySnapshot struct {
	LoadedAt     time.Time
	ModelsByName map[string]*DownstreamModelView
}

// DownstreamModelView groups active pricing and sorted priority buckets for one downstream model.
type DownstreamModelView struct {
	ID              uuid.UUID
	Name            string
	RoutingStrategy domain.RoutingStrategy
	HasPrice        bool
	Price           domain.PriceVersion
	PriorityBuckets []PriorityBucket
}

// PriorityBucket contains active routes sharing the exact same integer priority.
type PriorityBucket struct {
	Priority int
	Routes   []*CandidateRoute
}

// CandidateRoute stores pre-resolved upstream routing, capability, auth header, and cost state.
type CandidateRoute struct {
	RouteID           uuid.UUID
	DownstreamModelID uuid.UUID
	ProviderModelID   uuid.UUID
	Priority          int
	Weight            int
	MaxConcurrency    int
	UpstreamModel     string
	UpstreamProtocol  protocol.Protocol
	EffectiveCaps     protocol.CapabilitySet
	ProviderID        uuid.UUID
	BaseURL           string
	AuthHeaderName    string
	AuthHeaderValue   string
	ProviderCost      *domain.PriceVersion
}

// DatasetLoader loads a consistent catalog + pricing dataset from PostgreSQL.
type DatasetLoader interface {
	LoadSnapshotDataset(ctx context.Context) (postgres.SnapshotDataset, error)
}

// ReloadSubscriber subscribes to real-time config reload signals (Redis Pub/Sub).
type ReloadSubscriber interface {
	SubscribeReload(ctx context.Context) (<-chan struct{}, func() error, error)
}

// BuildSnapshot compiles a raw PostgreSQL SnapshotDataset into an immutable GatewaySnapshot.
func BuildSnapshot(dataset postgres.SnapshotDataset, cipher *crypto.CredentialCipher, logger *slog.Logger) *GatewaySnapshot {
	if logger == nil {
		logger = slog.Default()
	}

	modelsByID := make(map[uuid.UUID]*DownstreamModelView, len(dataset.Models))
	modelsByName := make(map[string]*DownstreamModelView, len(dataset.Models))
	dmDisallowed := make(map[uuid.UUID]protocol.CapabilitySet, len(dataset.Models))

	for _, m := range dataset.Models {
		view := &DownstreamModelView{
			ID:              m.ID,
			Name:            m.Name,
			RoutingStrategy: m.RoutingStrategy,
		}
		if !view.RoutingStrategy.Valid() {
			view.RoutingStrategy = domain.RoutingPriorityWeighted
		}
		if p, ok := dataset.DownstreamPrices[m.ID]; ok {
			view.Price = p
			view.HasPrice = true
		}
		modelsByID[m.ID] = view
		modelsByName[m.Name] = view
		dmDisallowed[m.ID] = parseDisallowedCaps(m.CapabilitiesJSON)
	}

	bucketsByModel := make(map[uuid.UUID]map[int][]*CandidateRoute, len(dataset.Models))
	for _, rt := range dataset.Routes {
		if _, ok := modelsByID[rt.DownstreamModelID]; !ok {
			continue
		}
		proto := protocol.Protocol(rt.Protocol)
		effCaps, err := protocol.ResolveCapabilities(proto, rt.ProviderModelCaps)
		if err != nil {
			logger.Warn("skipping route with invalid provider model capabilities",
				"route_id", rt.RouteID,
				"error", err,
			)
			continue
		}
		effCaps = protocol.CapabilitySet(uint32(effCaps) &^ uint32(dmDisallowed[rt.DownstreamModelID]))

		authName, authVal, err := resolveAuthHeader(proto, rt, cipher)
		if err != nil {
			logger.Error("skipping route due to credential decrypt failure",
				"route_id", rt.RouteID,
				"provider_id", rt.ProviderID,
				"error", err,
			)
			continue
		}

		var provCost *domain.PriceVersion
		if pc, ok := dataset.ProviderPrices[rt.ProviderModelID]; ok {
			pcCopy := pc
			provCost = &pcCopy
		}

		cand := &CandidateRoute{
			RouteID:           rt.RouteID,
			DownstreamModelID: rt.DownstreamModelID,
			ProviderModelID:   rt.ProviderModelID,
			Priority:          rt.Priority,
			Weight:            rt.Weight,
			MaxConcurrency:    rt.MaxConcurrency,
			UpstreamModel:     rt.UpstreamModel,
			UpstreamProtocol:  proto,
			EffectiveCaps:     effCaps,
			ProviderID:        rt.ProviderID,
			BaseURL:           rt.BaseURL,
			AuthHeaderName:    authName,
			AuthHeaderValue:   authVal,
			ProviderCost:      provCost,
		}

		perPrio := bucketsByModel[rt.DownstreamModelID]
		if perPrio == nil {
			perPrio = make(map[int][]*CandidateRoute)
			bucketsByModel[rt.DownstreamModelID] = perPrio
		}
		perPrio[rt.Priority] = append(perPrio[rt.Priority], cand)
	}

	for modelID, perPrio := range bucketsByModel {
		view := modelsByID[modelID]
		priorities := make([]int, 0, len(perPrio))
		for p := range perPrio {
			priorities = append(priorities, p)
		}
		sort.Ints(priorities)
		view.PriorityBuckets = make([]PriorityBucket, 0, len(priorities))
		for _, p := range priorities {
			routes := perPrio[p]
			sort.Slice(routes, func(i, j int) bool {
				return routes[i].RouteID.String() < routes[j].RouteID.String()
			})
			view.PriorityBuckets = append(view.PriorityBuckets, PriorityBucket{
				Priority: p,
				Routes:   routes,
			})
		}
	}

	return &GatewaySnapshot{
		LoadedAt:     dataset.LoadedAt,
		ModelsByName: modelsByName,
	}
}

func resolveAuthHeader(proto protocol.Protocol, rt postgres.SnapshotRouteRecord, cipher *crypto.CredentialCipher) (string, string, error) {
	if rt.CredentialCiphertext == nil || *rt.CredentialCiphertext == "" {
		return "", "", nil
	}
	if cipher == nil {
		return "", "", crypto.ErrCipherUnavailable
	}
	ver := "v1"
	if rt.CredentialKeyVersion != nil && *rt.CredentialKeyVersion != "" {
		ver = *rt.CredentialKeyVersion
	}
	secret, err := cipher.Decrypt(*rt.CredentialCiphertext, ver)
	if err != nil {
		return "", "", err
	}
	if proto == protocol.ProtocolAnthropicMessages {
		return "x-api-key", secret, nil
	}
	return "Authorization", "Bearer " + secret, nil
}

func parseDisallowedCaps(raw []byte) protocol.CapabilitySet {
	if len(raw) == 0 {
		return 0
	}
	cur := jsonx.NewCursor(raw)
	if cur.TryConsumeNull() {
		return 0
	}
	full, err := protocol.ResolveCapabilities(protocol.ProtocolOpenAIResponses, raw)
	if err != nil {
		return 0
	}
	def := protocol.DefaultCapabilities(protocol.ProtocolOpenAIResponses)
	return protocol.CapabilitySet(uint32(def) &^ uint32(full))
}

// Store manages the active GatewaySnapshot via atomic.Pointer and hot-reloads on
// debounced Redis Pub/Sub events plus periodic ticks (for future effective_at prices).
type Store struct {
	ptr              atomic.Pointer[GatewaySnapshot]
	loader           DatasetLoader
	cipher           *crypto.CredentialCipher
	logger           *slog.Logger
	debounceDelay    time.Duration
	periodicInterval time.Duration
	onReloadFailure  func(error)
}

type StoreOption func(*Store)

func WithDebounceDelay(d time.Duration) StoreOption {
	return func(s *Store) {
		if d > 0 {
			s.debounceDelay = d
		}
	}
}

func WithPeriodicInterval(d time.Duration) StoreOption {
	return func(s *Store) {
		if d > 0 {
			s.periodicInterval = d
		}
	}
}

func WithOnReloadFailure(fn func(error)) StoreOption {
	return func(s *Store) {
		s.onReloadFailure = fn
	}
}

func NewStore(loader DatasetLoader, cipher *crypto.CredentialCipher, logger *slog.Logger, opts ...StoreOption) *Store {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Store{
		loader:           loader,
		cipher:           cipher,
		logger:           logger,
		debounceDelay:    DefaultDebounceDelay,
		periodicInterval: DefaultPeriodicInterval,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Set replaces the active snapshot pointer atomically (primarily for tests).
func (s *Store) Set(snap *GatewaySnapshot) {
	s.ptr.Store(snap)
}

// Current returns the active snapshot lock-free, or nil before the first load completes.
func (s *Store) Current() *GatewaySnapshot {
	return s.ptr.Load()
}

// LoadOnce queries the DatasetLoader, builds a new snapshot, and swaps it atomically.
func (s *Store) LoadOnce(ctx context.Context) error {
	dataset, err := s.loader.LoadSnapshotDataset(ctx)
	if err != nil {
		return err
	}
	snap := BuildSnapshot(dataset, s.cipher, s.logger)
	s.ptr.Store(snap)
	return nil
}

// Start runs the background snapshot reloader until ctx is canceled.
func (s *Store) Start(ctx context.Context, sub ReloadSubscriber) {
	var sigCh <-chan struct{}
	var closeSub func() error
	if sub != nil {
		ch, closer, err := sub.SubscribeReload(ctx)
		if err != nil {
			s.logger.WarnContext(ctx, "failed to subscribe to config reload pubsub; relying on periodic timer", "error", err)
		} else {
			sigCh = ch
			closeSub = closer
		}
	}

	ticker := time.NewTicker(s.periodicInterval)
	defer ticker.Stop()
	if closeSub != nil {
		defer func() {
			_ = closeSub()
		}()
	}

	var debounceTimer *time.Timer
	var debounceCh <-chan time.Time
	stopDebounce := func() {
		if debounceTimer != nil {
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceCh = nil
		}
	}
	defer stopDebounce()

	reload := func(reason string) {
		reloadCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := s.LoadOnce(reloadCtx); err != nil {
			s.logger.ErrorContext(ctx, "snapshot reload failed; retaining active snapshot",
				"reason", reason,
				"error", err,
			)
			if s.onReloadFailure != nil {
				s.onReloadFailure(err)
			}
			return
		}
		s.logger.DebugContext(ctx, "gateway snapshot reloaded", "reason", reason)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-sigCh:
			if !ok {
				sigCh = nil
				continue
			}
			if debounceTimer == nil {
				debounceTimer = time.NewTimer(s.debounceDelay)
			} else {
				if !debounceTimer.Stop() {
					select {
					case <-debounceTimer.C:
					default:
					}
				}
				debounceTimer.Reset(s.debounceDelay)
			}
			debounceCh = debounceTimer.C
		case <-debounceCh:
			debounceCh = nil
			reload("pubsub_debounce")
		case <-ticker.C:
			reload("periodic_timer")
		}
	}
}
