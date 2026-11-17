//go:build integration

package kafka

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func testKafkaBrokers() []string {
	if raw := strings.TrimSpace(os.Getenv("HYPERLLM_KAFKA_BROKERS")); raw != "" {
		return strings.Split(raw, ",")
	}
	return []string{"127.0.0.1:29092"}
}

func TestKafkaProduceAndConsumeBatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	brokers := testKafkaBrokers()
	producer, err := NewProducer(brokers)
	if err != nil {
		t.Fatalf("NewProducer: %v", err)
	}
	defer producer.Close()

	topic := "hyperllm.it." + uuid.NewString()
	group := "hyperllm.it.group." + uuid.NewString()
	consumer, err := NewBatchConsumer(brokers, group, topic)
	if err != nil {
		t.Fatalf("NewBatchConsumer: %v", err)
	}
	defer consumer.Close()

	ev := BillingSettlementEvent{
		RequestID:      uuid.New(),
		WalletID:       uuid.New(),
		WorkspaceID:    uuid.New(),
		PriceVersionID: uuid.New(),
		InputTokens:    120,
		OutputTokens:   30,
		UsageSource:    "upstream",
		HeldAmount:     "0.05000000",
		Amount:         "0.01200000",
		OccurredAt:     time.Now().UTC(),
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if err := producer.produceSync(ctx, topic, []byte(ev.WalletID.String()), payload); err != nil {
		t.Fatalf("produceSync: %v", err)
	}

	batch, err := consumer.PollBatch(ctx, 10, 2*time.Second)
	if err != nil {
		t.Fatalf("PollBatch: %v", err)
	}
	defer consumer.AllowRebalance()

	if len(batch) != 1 {
		t.Fatalf("expected 1 record, got %d", len(batch))
	}
	var got BillingSettlementEvent
	if err := json.Unmarshal(batch[0].Value, &got); err != nil {
		t.Fatalf("Unmarshal consumed record: %v", err)
	}
	if got.RequestID != ev.RequestID || got.Amount != ev.Amount {
		t.Fatalf("consumed event mismatch: %+v vs %+v", got, ev)
	}
	if err := consumer.CommitRecords(ctx, batch...); err != nil {
		t.Fatalf("CommitRecords: %v", err)
	}
}
