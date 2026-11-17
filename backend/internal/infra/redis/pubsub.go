package redis

import (
	"context"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ConfigPubSub publishes and subscribes to snapshot reload signals.
type ConfigPubSub struct {
	client *goredis.Client
	keys   KeyBuilder
}

func NewConfigPubSub(client *goredis.Client, keys KeyBuilder) *ConfigPubSub {
	return &ConfigPubSub{
		client: client,
		keys:   keys,
	}
}

func (p *ConfigPubSub) PublishReload(ctx context.Context) error {
	payload := strconv.FormatInt(time.Now().UTC().UnixNano(), 10)
	return p.client.Publish(ctx, p.keys.ConfigReloadChannel(), payload).Err()
}

// SubscribeReload opens a Pub/Sub subscription and returns a trigger channel
// plus a Wait/Close cleanup function.
func (p *ConfigPubSub) SubscribeReload(ctx context.Context) (<-chan struct{}, func() error, error) {
	pubsub := p.client.Subscribe(ctx, p.keys.ConfigReloadChannel())
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, nil, err
	}

	signals := make(chan struct{}, 1)
	go func() {
		defer close(signals)
		msgCh := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-msgCh:
				if !ok {
					return
				}
				select {
				case signals <- struct{}{}:
				default:
				}
			}
		}
	}()

	return signals, pubsub.Close, nil
}
