package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

const DefaultAuthCacheTTL = 5 * time.Minute

// AuthCache stores and invalidates CachedAPIKey records in Redis.
type AuthCache struct {
	client *goredis.Client
	keys   KeyBuilder
	ttl    time.Duration
}

func NewAuthCache(client *goredis.Client, keys KeyBuilder, ttl time.Duration) *AuthCache {
	if ttl <= 0 {
		ttl = DefaultAuthCacheTTL
	}
	return &AuthCache{
		client: client,
		keys:   keys,
		ttl:    ttl,
	}
}

func (c *AuthCache) Get(ctx context.Context, keyHash string) (*domain.CachedAPIKey, bool, error) {
	raw, err := c.client.Get(ctx, c.keys.AuthKey(keyHash)).Bytes()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var item domain.CachedAPIKey
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, false, err
	}
	return &item, true, nil
}

func (c *AuthCache) Set(ctx context.Context, keyHash string, item domain.CachedAPIKey) error {
	payload, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, c.keys.AuthKey(keyHash), payload, c.ttl).Err()
}

// Invalidate removes one or more auth cache entries using a pipeline.
func (c *AuthCache) Invalidate(ctx context.Context, keyHashes ...string) error {
	if len(keyHashes) == 0 {
		return nil
	}
	if len(keyHashes) == 1 {
		return c.client.Del(ctx, c.keys.AuthKey(keyHashes[0])).Err()
	}
	pipe := c.client.Pipeline()
	for _, h := range keyHashes {
		pipe.Del(ctx, c.keys.AuthKey(h))
	}
	_, err := pipe.Exec(ctx)
	return err
}
