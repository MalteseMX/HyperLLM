package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/postgres/sqlcdb"
)

// WorkerProcessor applies Kafka billing settlement batches into PostgreSQL with
// strict Exactly-Once idempotency via billing_offset_checkpoint.
type WorkerProcessor struct {
	tx *postgres.TxManager
}

func NewWorkerProcessor(tx *postgres.TxManager) *WorkerProcessor {
	return &WorkerProcessor{tx: tx}
}

func (p *WorkerProcessor) ProcessBatch(ctx context.Context, records []*kgo.Record) error {
	if len(records) == 0 {
		return nil
	}

	partSet := make(map[int32]struct{})
	for _, rec := range records {
		partSet[rec.Partition] = struct{}{}
	}
	partitions := make([]int32, 0, len(partSet))
	for part := range partSet {
		partitions = append(partitions, part)
	}
	sort.Slice(partitions, func(i, j int) bool { return partitions[i] < partitions[j] })

	return p.tx.WithinTx(ctx, func(qtx *sqlcdb.Queries) error {
		checkpoints, err := qtx.LockBillingOffsetCheckpoints(ctx, sqlcdb.LockBillingOffsetCheckpointsParams{
			Topic:      kafka.TopicBillingV1,
			Partitions: partitions,
		})
		if err != nil {
			return fmt.Errorf("lock billing offset checkpoints: %w", err)
		}

		lastOffset := make(map[int32]int64, len(partitions))
		for _, part := range partitions {
			lastOffset[part] = -1
		}
		for _, cp := range checkpoints {
			lastOffset[cp.Partition] = cp.LastOffset
		}

		newMaxOffset := make(map[int32]int64, len(partitions))
		deltas := make(map[uuid.UUID]domain.Money)

		for _, rec := range records {
			if rec.Offset <= lastOffset[rec.Partition] {
				continue
			}
			if cur, exists := newMaxOffset[rec.Partition]; !exists || rec.Offset > cur {
				newMaxOffset[rec.Partition] = rec.Offset
			}

			var ev kafka.BillingSettlementEvent
			if unmErr := json.Unmarshal(rec.Value, &ev); unmErr != nil {
				return fmt.Errorf("unmarshal billing event (partition=%d offset=%d): %w", rec.Partition, rec.Offset, unmErr)
			}
			amount, parseErr := domain.ParseMoney(ev.Amount)
			if parseErr != nil {
				return fmt.Errorf("parse billing amount %q (request=%s): %w", ev.Amount, ev.RequestID, parseErr)
			}
			if amount > 0 {
				deltas[ev.WalletID] -= amount
			}
		}

		if len(deltas) > 0 {
			walletIDs := make([]uuid.UUID, 0, len(deltas))
			for id, d := range deltas {
				if d != 0 {
					walletIDs = append(walletIDs, id)
				}
			}
			// Lock wallets in deterministic UUID byte order to avoid deadlocks.
			sort.Slice(walletIDs, func(i, j int) bool {
				return bytes.Compare(walletIDs[i][:], walletIDs[j][:]) < 0
			})

			if len(walletIDs) > 0 {
				walletParams := make([]sqlcdb.ApplyWalletBalanceDeltasParams, 0, len(walletIDs))
				for _, id := range walletIDs {
					walletParams = append(walletParams, sqlcdb.ApplyWalletBalanceDeltasParams{
						DeltaUnits: int64(deltas[id]),
						WalletID:   id,
					})
				}
				var batchErr error
				qtx.ApplyWalletBalanceDeltas(ctx, walletParams).Exec(func(_ int, execErr error) {
					if execErr != nil && batchErr == nil {
						batchErr = execErr
					}
				})
				if batchErr != nil {
					return fmt.Errorf("apply wallet balance deltas: %w", batchErr)
				}
			}
		}

		if len(newMaxOffset) > 0 {
			cpParams := make([]sqlcdb.UpsertBillingOffsetCheckpointsParams, 0, len(newMaxOffset))
			for _, part := range partitions {
				if maxOff, ok := newMaxOffset[part]; ok {
					cpParams = append(cpParams, sqlcdb.UpsertBillingOffsetCheckpointsParams{
						Topic:      kafka.TopicBillingV1,
						Partition:  part,
						LastOffset: maxOff,
					})
				}
			}
			if len(cpParams) > 0 {
				var cpErr error
				qtx.UpsertBillingOffsetCheckpoints(ctx, cpParams).Exec(func(_ int, execErr error) {
					if execErr != nil && cpErr == nil {
						cpErr = execErr
					}
				})
				if cpErr != nil {
					return fmt.Errorf("upsert billing offset checkpoints: %w", cpErr)
				}
			}
		}

		return nil
	})
}
