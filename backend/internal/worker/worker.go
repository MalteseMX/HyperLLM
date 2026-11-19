// Package worker runs the asynchronous Kafka billing and usage ingestion loops.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
)

const (
	DefaultBatchSize     = 2000
	DefaultBatchWait     = 500 * time.Millisecond
	defaultRetryBackoff  = 500 * time.Millisecond
	defaultBatchTimeout  = 30 * time.Second
	defaultCommitTimeout = 10 * time.Second
)

// RecordBatchConsumer abstracts manual-commit batched Kafka consumption.
type RecordBatchConsumer interface {
	PollBatch(ctx context.Context, maxRecords int, maxWait time.Duration) ([]*kgo.Record, error)
	CommitRecords(ctx context.Context, records ...*kgo.Record) error
	AllowRebalance()
	Close()
}

// BillingBatchProcessor persists billing settlement batches atomically in PostgreSQL.
type BillingBatchProcessor interface {
	ProcessBatch(ctx context.Context, records []*kgo.Record) error
}

// UsageBatchWriter persists RequestLogEvent batches to ClickHouse.
type UsageBatchWriter interface {
	InsertRequestLogs(ctx context.Context, events []kafka.RequestLogEvent) error
}

// Dependencies supplies Kafka consumers and downstream storage sinks for worker loops.
type Dependencies struct {
	BillingConsumer RecordBatchConsumer
	BillingSink     BillingBatchProcessor
	UsageConsumer   RecordBatchConsumer
	UsageSink       UsageBatchWriter
	BatchSize       int
	BatchWait       time.Duration
	RetryBackoff    time.Duration
	Logger          *slog.Logger
}

// Run preserves scaffold compatibility and blocks until ctx is canceled.
func Run(ctx context.Context, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.InfoContext(ctx, "worker started")
	<-ctx.Done()
	logger.Info("worker stopped")
}

// RunEngine executes configured billing and usage consumer loops concurrently
// until ctx is canceled, finishing any active batch before shutting down.
func RunEngine(ctx context.Context, deps Dependencies) error {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	batchSize := deps.BatchSize
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	batchWait := deps.BatchWait
	if batchWait <= 0 {
		batchWait = DefaultBatchWait
	}
	backoff := deps.RetryBackoff
	if backoff <= 0 {
		backoff = defaultRetryBackoff
	}

	var wg sync.WaitGroup

	if deps.BillingConsumer != nil && deps.BillingSink != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer deps.BillingConsumer.Close()
			runConsumerLoop(
				ctx,
				"billing",
				deps.BillingConsumer,
				batchSize,
				batchWait,
				backoff,
				deps.BillingSink.ProcessBatch,
				logger,
			)
		}()
	}

	if deps.UsageConsumer != nil && deps.UsageSink != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer deps.UsageConsumer.Close()
			runConsumerLoop(
				ctx,
				"usage",
				deps.UsageConsumer,
				batchSize,
				batchWait,
				backoff,
				func(pCtx context.Context, recs []*kgo.Record) error {
					return processUsageBatch(pCtx, recs, deps.UsageSink, logger)
				},
				logger,
			)
		}()
	}

	wg.Wait()
	return nil
}

func runConsumerLoop(
	ctx context.Context,
	name string,
	consumer RecordBatchConsumer,
	batchSize int,
	batchWait time.Duration,
	retryBackoff time.Duration,
	process func(context.Context, []*kgo.Record) error,
	logger *slog.Logger,
) {
	logger.InfoContext(ctx, "worker consumer loop started", "stream", name, "batch_size", batchSize)
	defer logger.Info("worker consumer loop stopped", "stream", name)

	for {
		if ctx.Err() != nil {
			return
		}
		batch, err := consumer.PollBatch(ctx, batchSize, batchWait)
		if err != nil {
			consumer.AllowRebalance()
			if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, kgo.ErrClientClosed) {
				return
			}
			logger.ErrorContext(ctx, "kafka poll failed", "stream", name, "error", err)
			sleepContext(ctx, retryBackoff)
			continue
		}
		if len(batch) == 0 {
			consumer.AllowRebalance()
			continue
		}

		// Use non-canceled bounded contexts so an in-flight DB/ClickHouse batch
		// can commit safely during SIGTERM shutdown instead of creating duplicates.
		procCtx, procCancel := context.WithTimeout(context.Background(), defaultBatchTimeout)
		procErr := process(procCtx, batch)
		procCancel()
		if procErr != nil {
			logger.ErrorContext(ctx, "batch processing failed; retrying without offset commit",
				"stream", name,
				"count", len(batch),
				"error", procErr,
			)
			consumer.AllowRebalance()
			sleepContext(ctx, retryBackoff)
			continue
		}

		commitCtx, commitCancel := context.WithTimeout(context.Background(), defaultCommitTimeout)
		if commitErr := consumer.CommitRecords(commitCtx, batch...); commitErr != nil {
			logger.ErrorContext(ctx, "offset commit failed", "stream", name, "count", len(batch), "error", commitErr)
		}
		commitCancel()
		consumer.AllowRebalance()
	}
}

func processUsageBatch(
	ctx context.Context,
	records []*kgo.Record,
	sink UsageBatchWriter,
	logger *slog.Logger,
) error {
	events := make([]kafka.RequestLogEvent, 0, len(records))
	for _, rec := range records {
		var ev kafka.RequestLogEvent
		if err := json.Unmarshal(rec.Value, &ev); err != nil {
			logger.Error("skipping malformed usage kafka record",
				"topic", rec.Topic,
				"partition", rec.Partition,
				"offset", rec.Offset,
				"error", err,
			)
			continue
		}
		events = append(events, ev)
	}
	if len(events) == 0 {
		return nil
	}
	return sink.InsertRequestLogs(ctx, events)
}

func sleepContext(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
