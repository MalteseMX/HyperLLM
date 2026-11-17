//go:build integration

package clickhouse

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
)

func testClickHouseClient(t *testing.T) *Client {
	t.Helper()
	urlStr := os.Getenv("HYPERLLM_CLICKHOUSE_URL")
	if urlStr == "" {
		urlStr = "http://127.0.0.1:8123"
	}
	db := os.Getenv("HYPERLLM_CLICKHOUSE_DATABASE")
	if db == "" {
		db = "hyperllm"
	}
	user := os.Getenv("HYPERLLM_CLICKHOUSE_USER")
	if user == "" {
		user = "hyperllm"
	}
	pass := os.Getenv("HYPERLLM_CLICKHOUSE_PASSWORD")
	if pass == "" {
		pass = "hyperllm"
	}
	client, err := NewClient(urlStr, db, user, pass)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestClickHouseInsertQueryAndPointers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := testClickHouseClient(t)
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	wsID := uuid.New()
	projID := uuid.New()
	req1 := uuid.New()
	req2 := uuid.New()
	now := time.Now().UTC().Truncate(time.Millisecond)

	bucket := "hyperllm-archive"
	archKey := "zdr/dt=2026-12-30/gateway-1-test.seg"
	reqArchKey := "zdr/dt=2026-12-30/gateway-1-req.seg"
	upProto := "openai_chat"
	src := "upstream"
	cur := "USD"

	events := []kafka.RequestLogEvent{
		{
			RequestID:                  req1,
			OccurredAt:                 now.Add(-time.Second),
			WorkspaceID:                wsID,
			ProjectID:                  &projID,
			InboundProtocol:            "anthropic_messages",
			UpstreamProtocol:           &upProto,
			Model:                      "claude-sonnet-4-5",
			Stream:                     true,
			StatusCode:                 200,
			Outcome:                    "success",
			TTFTMs:                     120,
			DurationMs:                 1500,
			InputTokens:                1000,
			OutputTokens:               200,
			UsageSource:                &src,
			Amount:                     "0.05000000",
			Currency:                   &cur,
			ZDR:                        true,
			RiskFlagged:                false,
			RetentionTier:              "zdr",
			ArchiveBucket:              &bucket,
			ArchiveKey:                 &archKey,
			ArchiveOffset:              1024,
			ArchiveLength:              512,
			ArchiveRecordOffset:        16,
			ArchiveRecordLength:        128,
			RequestArchiveKey:          &reqArchKey,
			RequestArchiveOffset:       2048,
			RequestArchiveLength:       256,
			RequestArchiveRecordOffset: 0,
			RequestArchiveRecordLength: 200,
		},
		{
			RequestID:       req2,
			OccurredAt:      now,
			WorkspaceID:     wsID,
			ProjectID:       &projID,
			InboundProtocol: "openai_responses",
			Model:           "claude-sonnet-4-5",
			Stream:          false,
			StatusCode:      200,
			Outcome:         "success",
			TTFTMs:          80,
			DurationMs:      400,
			InputTokens:     500,
			OutputTokens:    100,
			UsageSource:     &src,
			Amount:          "0.02500000",
			Currency:        &cur,
			ZDR:             true,
			RiskFlagged:     false,
			RetentionTier:   "zdr",
		},
	}

	if err := client.InsertRequestLogs(ctx, events); err != nil {
		t.Fatalf("InsertRequestLogs: %v", err)
	}

	rows, hasMore, err := client.QueryRequestLogs(ctx, RequestLogFilter{
		WorkspaceID: wsID,
		ProjectID:   &projID,
		Model:       "claude-sonnet-4-5",
		Outcome:     "success",
		Limit:       1,
		Offset:      0,
	})
	if err != nil {
		t.Fatalf("QueryRequestLogs: %v", err)
	}
	if !hasMore || len(rows) != 1 || rows[0].RequestID != req2 || !rows[0].ZDR {
		t.Fatalf("unexpected query page 1: rows=%+v hasMore=%v", rows, hasMore)
	}

	ptrs, err := client.GetRequestLogPointers(ctx, wsID, req1)
	if err != nil {
		t.Fatalf("GetRequestLogPointers: %v", err)
	}
	if ptrs.ArchiveKey == nil || *ptrs.ArchiveKey != archKey || ptrs.ArchiveOffset != 1024 ||
		ptrs.RequestArchiveKey == nil || *ptrs.RequestArchiveKey != reqArchKey {
		t.Fatalf("unexpected archive pointers: %+v", ptrs)
	}
}
