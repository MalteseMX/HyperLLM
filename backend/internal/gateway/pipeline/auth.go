package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/MalteseMX/HyperLLM/backend/internal/crypto"
	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

// AuthCacheStore abstracts Redis auth cache lookups and writes.
type AuthCacheStore interface {
	Get(ctx context.Context, keyHash string) (*domain.CachedAPIKey, bool, error)
	Set(ctx context.Context, keyHash string, item domain.CachedAPIKey) error
}

// AuthPGStore abstracts PostgreSQL API key lookup on cache miss.
type AuthPGStore interface {
	LookupAuthByKeyHash(ctx context.Context, keyHash string) (domain.CachedAPIKey, error)
}

// AuthError distinguishes HTTP 401 authentication errors from HTTP 403 policy suspensions.
type AuthError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *AuthError) Error() string {
	return e.Message
}

// ExtractAPIKey parses Bearer tokens (Authorization) or x-api-key headers cleanly.
func ExtractAPIKey(r *http.Request) (string, bool) {
	if authHdr := strings.TrimSpace(r.Header.Get("Authorization")); len(authHdr) >= 7 && strings.EqualFold(authHdr[:7], "Bearer ") {
		token := strings.TrimSpace(authHdr[7:])
		if isPlausibleAPIKey(token) {
			return token, true
		}
		return "", false
	}
	if xKey := strings.TrimSpace(r.Header.Get("x-api-key")); xKey != "" {
		if isPlausibleAPIKey(xKey) {
			return xKey, true
		}
		return "", false
	}
	return "", false
}

func isPlausibleAPIKey(token string) bool {
	return strings.HasPrefix(token, "sk-") && len(token) >= 16 && !strings.ContainsAny(token, " \t\r\n")
}

// Authenticator performs SHA-256 Redis auth caching backed by singleflight PostgreSQL fallback.
type Authenticator struct {
	cache  AuthCacheStore
	pg     AuthPGStore
	sf     singleflight.Group
	now    func() time.Time
	logger *slog.Logger
}

func NewAuthenticator(cache AuthCacheStore, pg AuthPGStore, logger *slog.Logger) *Authenticator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Authenticator{
		cache:  cache,
		pg:     pg,
		now:    func() time.Time { return time.Now().UTC() },
		logger: logger,
	}
}

func (a *Authenticator) Authenticate(ctx context.Context, r *http.Request) (domain.CachedAPIKey, error) {
	plaintext, ok := ExtractAPIKey(r)
	if !ok {
		return domain.CachedAPIKey{}, &AuthError{
			StatusCode: http.StatusUnauthorized,
			Code:       "unauthenticated",
			Message:    "missing or invalid API key",
		}
	}

	keyHash := crypto.HashToken(plaintext)
	if a.cache != nil {
		cached, hit, err := a.cache.Get(ctx, keyHash)
		if err != nil {
			a.logger.WarnContext(ctx, "redis auth cache read failed; falling back to postgres", "error", err)
		} else if hit && cached != nil {
			if valErr := a.validateCached(*cached); valErr != nil {
				return domain.CachedAPIKey{}, valErr
			}
			return *cached, nil
		}
	}

	if a.pg == nil {
		return domain.CachedAPIKey{}, &AuthError{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "service_unavailable",
			Message:    "authentication store unavailable",
		}
	}

	v, err, _ := a.sf.Do(keyHash, func() (any, error) {
		lookupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		rec, pgErr := a.pg.LookupAuthByKeyHash(lookupCtx, keyHash)
		if pgErr != nil {
			return domain.CachedAPIKey{}, pgErr
		}
		if a.cache != nil {
			if setErr := a.cache.Set(lookupCtx, keyHash, rec); setErr != nil {
				a.logger.Warn("redis auth cache write failed", "error", setErr)
			}
		}
		return rec, nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.CachedAPIKey{}, &AuthError{
				StatusCode: http.StatusUnauthorized,
				Code:       "unauthenticated",
				Message:    "invalid API key",
			}
		}
		a.logger.ErrorContext(ctx, "postgres auth lookup failed", "error", err)
		return domain.CachedAPIKey{}, &AuthError{
			StatusCode: http.StatusServiceUnavailable,
			Code:       "service_unavailable",
			Message:    "authentication service temporarily unavailable",
		}
	}

	rec := v.(domain.CachedAPIKey)
	if valErr := a.validateCached(rec); valErr != nil {
		return domain.CachedAPIKey{}, valErr
	}
	return rec, nil
}

func (a *Authenticator) validateCached(rec domain.CachedAPIKey) error {
	now := a.now()
	if rec.Status != domain.APIKeyStatusActive {
		return &AuthError{
			StatusCode: http.StatusUnauthorized,
			Code:       "unauthenticated",
			Message:    "api key is revoked or inactive",
		}
	}
	if rec.ExpiresAt != nil && !rec.ExpiresAt.After(now) {
		return &AuthError{
			StatusCode: http.StatusUnauthorized,
			Code:       "unauthenticated",
			Message:    "api key has expired",
		}
	}
	if rec.ProjectStatus != domain.ProjectStatusActive {
		return &AuthError{
			StatusCode: http.StatusForbidden,
			Code:       "forbidden",
			Message:    "project is not active",
		}
	}
	if rec.WorkspaceStatus != domain.WorkspaceStatusActive {
		return &AuthError{
			StatusCode: http.StatusForbidden,
			Code:       "forbidden",
			Message:    "workspace is not active",
		}
	}
	if rec.WalletStatus != domain.WalletStatusActive {
		return &AuthError{
			StatusCode: http.StatusForbidden,
			Code:       "wallet_inactive",
			Message:    "workspace wallet is not active",
		}
	}
	return nil
}
