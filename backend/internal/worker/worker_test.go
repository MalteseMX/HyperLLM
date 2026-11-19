package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
)

type fakeConsumer struct {
	mu         sync.Mutex
	batches    [][]*kgo.Record
	committed  int
	rebalances int
	closed     atomic.Bool
}

func (f *fakeConsumer) PollBatch(ctx context.Context, _ int, _ time.Duration) ([]*kgo.Record, error) {
	f.mu.Lock()
	if len(f.batches) > 0 {
		b := f.batches[0]
		f.batches = f.batches[1:]
		f.mu.Unlock()
		return b, nil
	}
	f.mu.Unlock()
	<-ctx.Done()
	return nil, ctx.Err()
}

func (f *fakeConsumer) CommitRecords(_ context.Context, records ...*kgo.Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.committed += len(records)
	return nil
}

func (f *fakeConsumer) AllowRebalance() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rebalances++
}

func (f *fakeConsumer) Close() {
	f.closed.Store(true)
}

type fakeBillingSink struct {
	mu        sync.Mutex
	attempts  int
	failFirst bool
	processed int
}

func (b *fakeBillingSink) ProcessBatch(_ context.Context, records []*kgo.Record) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.attempts++
	if b.failFirst && b.attempts == 1 {
		return errors.New("transient pg deadlock")
	}
	b.processed += len(records)
	return nil
}

type fakeUsageSink struct {
	mu     sync.Mutex
	events []kafka.RequestLogEvent
}

func (u *fakeUsageSink) InsertRequestLogs(_ context.Context, events []kafka.RequestLogEvent) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.events = append(u.events, events...)
	return nil
}

func TestRunStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan struct{})
	go func() {
		Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
		close(stopped)
	}()

	cancel()

	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

func TestRunEngineRetriesOnFailureAndCommitsOnlySuccessfulBatches(t *testing.T) {
	rec := &kgo.Record{Topic: kafka.TopicBillingV1, Partition: 0, Offset: 1, Value: []byte(`{}`)}
	billConsumer := &fakeConsumer{
		batches: [][]*kgo.Record{{rec}, {rec}}, // First fails -> no commit; second succeeds -> commit!
	}
	billSink := &fakeBillingSink{failFirst: true}

	validUsage, _ := json.Marshal(kafka.RequestLogEvent{
		RequestID:       uuid.New(),
		OccurredAt:      time.Now().UTC(),
		WorkspaceID:     uuid.New(),
		InboundProtocol: "openai_chat",
		Model:           "gpt-5",
		StatusCode:      200,
		Outcome:         "success",
		Amount:          "0.00100000",
		RetentionTier:   "standard",
	})
	usageConsumer := &fakeConsumer{
		batches: [][]*kgo.Record{{
			{Topic: kafka.TopicUsageV1, Offset: 0, Value: []byte("{corrupt")}, // poison pill skipped cleanly
			{Topic: kafka.TopicUsageV1, Offset: 1, Value: validUsage},
		}},
	}
	usageSink := &fakeUsageSink{}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- RunEngine(ctx, Dependencies{
			BillingConsumer: billConsumer,
			BillingSink:     billSink,
			UsageConsumer:   usageConsumer,
			UsageSink:       usageSink,
			BatchSize:       100,
			BatchWait:       10 * time.Millisecond,
			RetryBackoff:    10 * time.Millisecond,
			Logger:          slog.New(slog.NewJSONHandler(io.Discard, nil)),
		})
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		billConsumer.mu.Lock()
		bc := billConsumer.committed
		billConsumer.mu.Unlock()
		usageConsumer.mu.Lock()
		uc := usageConsumer.committed
		usageConsumer.mu.Unlock()
		if bc == 1 && uc == 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("RunEngine returned error: %v", err)
	}
	if billConsumer.committed != 1 || billSink.attempts != 2 || billSink.processed != 1 || !billConsumer.closed.Load() {
		t.Fatalf("unexpected billing worker state: committed=%d attempts=%d processed=%d closed=%v",
			billConsumer.committed, billSink.attempts, billSink.processed, billConsumer.closed.Load())
	}
	if usageConsumer.committed != 2 || len(usageSink.events) != 1 || !usageConsumer.closed.Load() {
		t.Fatalf("unexpected usage worker state: committed=%d events=%d closed=%v",
			usageConsumer.committed, len(usageSink.events), usageConsumer.closed.Load())
	}
}
