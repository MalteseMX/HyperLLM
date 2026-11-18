package requestlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/clickhouse"
)

type fakeQueryStore struct {
	rows    []clickhouse.RequestLogRow
	hasMore bool
}

func (f *fakeQueryStore) QueryRequestLogs(_ context.Context, _ clickhouse.RequestLogFilter) ([]clickhouse.RequestLogRow, bool, error) {
	return f.rows, f.hasMore, nil
}

func TestRequestLogAdminVsConsoleScrubbing(t *testing.T) {
	wsID := uuid.New()
	provID := uuid.New()
	walletID := uuid.New()
	pm := "upstream-secret-model"
	key := "standard/dt=2026-12-30/gw-1.seg"

	svc := NewService(nil, &fakeQueryStore{
		rows: []clickhouse.RequestLogRow{{
			RequestID:       uuid.New(),
			OccurredAt:      time.Now().UTC(),
			WorkspaceID:     wsID,
			WalletID:        &walletID,
			ProviderID:      &provID,
			ProviderModel:   &pm,
			InboundProtocol: "openai_chat",
			Model:           "gpt-5",
			Outcome:         "success",
			Amount:          "0.05000000",
			RetentionTier:   "standard",
			ArchiveKey:      &key,
			ArchiveLength:   128,
		}},
		hasMore: true,
	})

	adminItems, hasMore, err := svc.ListAdmin(context.Background(), clickhouse.RequestLogFilter{WorkspaceID: wsID})
	if err != nil || !hasMore || len(adminItems) != 1 || !adminItems[0].HasArchive || adminItems[0].ProviderID == nil {
		t.Fatalf("unexpected ListAdmin result: items=%+v hasMore=%v err=%v", adminItems, hasMore, err)
	}

	consoleItems, hasMore, err := svc.ListConsole(context.Background(), clickhouse.RequestLogFilter{WorkspaceID: wsID})
	if err != nil || !hasMore || len(consoleItems) != 1 || consoleItems[0].Model != "gpt-5" {
		t.Fatalf("unexpected ListConsole result: items=%+v hasMore=%v err=%v", consoleItems, hasMore, err)
	}

	from := time.Now().UTC()
	to := from.Add(-time.Minute)
	if _, _, err := svc.ListConsole(context.Background(), clickhouse.RequestLogFilter{
		WorkspaceID: wsID,
		From:        &from,
		To:          &to,
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for from > to, got %v", err)
	}
}
