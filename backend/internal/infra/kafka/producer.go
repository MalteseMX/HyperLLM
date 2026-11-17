package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Producer publishes idempotent LZ4-compressed events to Kafka.
type Producer struct {
	client *kgo.Client
}

// NewProducer constructs an idempotent Producer (acks=all, LZ4 compression).
func NewProducer(brokers []string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, errors.New("at least one kafka broker is required")
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchCompression(kgo.Lz4Compression()),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}
	return &Producer{client: client}, nil
}

// ProduceBillingSync synchronously produces an already-encoded BillingSettlementEvent
// JSON line (used by BillingWAL replay).
func (p *Producer) ProduceBillingSync(ctx context.Context, walletID uuid.UUID, payload []byte) error {
	return p.produceSync(ctx, TopicBillingV1, []byte(walletID.String()), payload)
}

// ProduceUsageSync synchronously produces a RequestLogEvent (primarily for tests/tools).
func (p *Producer) ProduceUsageSync(ctx context.Context, event RequestLogEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return p.produceSync(ctx, TopicUsageV1, []byte(event.WorkspaceID.String()), payload)
}

func (p *Producer) produceSync(ctx context.Context, topic string, key, value []byte) error {
	rec := &kgo.Record{
		Topic: topic,
		Key:   key,
		Value: value,
	}
	return p.client.ProduceSync(ctx, rec).FirstErr()
}

// ProduceBillingAsync enqueues a BillingSettlementEvent asynchronously.
// If encoding or Kafka delivery fails, onFailure receives the serialized payload
// so callers can persist it to the local BillingWAL.
func (p *Producer) ProduceBillingAsync(ctx context.Context, event BillingSettlementEvent, onFailure func(payload []byte, err error)) {
	payload, err := json.Marshal(event)
	if err != nil {
		if onFailure != nil {
			onFailure(nil, err)
		}
		return
	}
	rec := &kgo.Record{
		Topic: TopicBillingV1,
		Key:   []byte(event.WalletID.String()),
		Value: payload,
	}
	p.client.Produce(ctx, rec, func(_ *kgo.Record, prodErr error) {
		if prodErr != nil && onFailure != nil {
			onFailure(payload, prodErr)
		}
	})
}

// ProduceUsageAsync enqueues a RequestLogEvent asynchronously partitioned by workspace_id.
func (p *Producer) ProduceUsageAsync(ctx context.Context, event RequestLogEvent, onFailure func(error)) {
	payload, err := json.Marshal(event)
	if err != nil {
		if onFailure != nil {
			onFailure(err)
		}
		return
	}
	rec := &kgo.Record{
		Topic: TopicUsageV1,
		Key:   []byte(event.WorkspaceID.String()),
		Value: payload,
	}
	p.client.Produce(ctx, rec, func(_ *kgo.Record, prodErr error) {
		if prodErr != nil && onFailure != nil {
			onFailure(prodErr)
		}
	})
}

func (p *Producer) Flush(ctx context.Context) error {
	return p.client.Flush(ctx)
}

func (p *Producer) Close() {
	if p != nil && p.client != nil {
		p.client.Close()
	}
}
