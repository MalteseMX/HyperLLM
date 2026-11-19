package kafka

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// BatchConsumer polls bounded batches with manual offset commits.
type BatchConsumer struct {
	client *kgo.Client
}

func NewBatchConsumer(brokers []string, group, topic string) (*BatchConsumer, error) {
	if len(brokers) == 0 {
		return nil, errors.New("at least one kafka broker is required")
	}
	if group == "" || topic == "" {
		return nil, errors.New("consumer group and topic are required")
	}

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer: %w", err)
	}
	return &BatchConsumer{client: client}, nil
}

// PollBatch waits for records up to maxWait and returns at most maxRecords.
// Callers must call AllowRebalance() after processing and committing the batch.
func (c *BatchConsumer) PollBatch(ctx context.Context, maxRecords int, maxWait time.Duration) ([]*kgo.Record, error) {
	if maxRecords <= 0 {
		maxRecords = 500
	}
	if maxWait <= 0 {
		maxWait = 500 * time.Millisecond
	}

	batch := make([]*kgo.Record, 0, maxRecords)
	deadline := time.Now().Add(maxWait)

	for len(batch) < maxRecords {
		remaining := time.Until(deadline)
		if len(batch) > 0 && remaining <= 0 {
			break
		}

		pollCtx := ctx
		var cancel context.CancelFunc
		if len(batch) > 0 {
			pollCtx, cancel = context.WithTimeout(ctx, remaining)
		}

		fetches := c.client.PollRecords(pollCtx, maxRecords-len(batch))
		if cancel != nil {
			cancel()
		}

		if fetches.IsClientClosed() {
			c.client.AllowRebalance()
			return nil, kgo.ErrClientClosed
		}

		var fatalErr error
		fetches.EachError(func(_ string, _ int32, err error) {
			if errors.Is(err, context.DeadlineExceeded) && len(batch) > 0 {
				return
			}
			if errors.Is(err, context.Canceled) && ctx.Err() != nil {
				fatalErr = ctx.Err()
				return
			}
			if fatalErr == nil {
				fatalErr = err
			}
		})
		if fatalErr != nil {
			if len(batch) == 0 {
				c.client.AllowRebalance()
				return nil, fatalErr
			}
			break
		}

		fetches.EachRecord(func(r *kgo.Record) {
			batch = append(batch, r)
		})

		if len(batch) == 0 {
			c.client.AllowRebalance()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
	}

	return batch, nil
}

func (c *BatchConsumer) CommitRecords(ctx context.Context, records ...*kgo.Record) error {
	if len(records) == 0 {
		return nil
	}
	return c.client.CommitRecords(ctx, records...)
}

func (c *BatchConsumer) AllowRebalance() {
	c.client.AllowRebalance()
}

func (c *BatchConsumer) Close() {
	if c != nil && c.client != nil {
		c.client.AllowRebalance()
		c.client.Close()
	}
}
