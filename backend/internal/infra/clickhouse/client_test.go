package clickhouse

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
)

func TestNewClientValidation(t *testing.T) {
	if _, err := NewClient("", "hyperllm", "", ""); err == nil {
		t.Fatal("expected error for empty url")
	}
	if _, err := NewClient("ftp://localhost", "hyperllm", "", ""); err == nil {
		t.Fatal("expected error for invalid scheme")
	}
	if _, err := NewClient("http://127.0.0.1:8123", "bad;db", "", ""); err == nil {
		t.Fatal("expected error for unsafe database identifier")
	}
}

func TestClientInsertAndParameterizedQueryHTTP(t *testing.T) {
	wsID := uuid.New()
	reqID := uuid.New()
	now := time.Date(2026, 12, 30, 4, 0, 5, 0, time.UTC)

	var gotInsertPayload string
	var gotQuery string
	var gotParamWS string
	var gotLimit string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/ping":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Ok.\n"))
		case r.Method == http.MethodPost:
			if r.Header.Get("Content-Encoding") != "gzip" {
				t.Fatalf("expected gzip Content-Encoding, got %q", r.Header.Get("Content-Encoding"))
			}
			gz, err := gzip.NewReader(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(gz)
			_ = gz.Close()
			if err != nil {
				t.Fatal(err)
			}
			gotInsertPayload = string(raw)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet:
			q := r.URL.Query()
			gotQuery = q.Get("query")
			gotParamWS = q.Get("param_workspace_id")
			gotLimit = q.Get("param_limit_plus_one")
			if q.Get("output_format_json_quote_decimals") != "1" || q.Get("date_time_output_format") != "iso" {
				t.Fatalf("missing clickhouse formatting params: %v", q)
			}
			w.WriteHeader(http.StatusOK)
			enc := json.NewEncoder(w)
			_ = enc.Encode(RequestLogRow{
				RequestID:       reqID,
				OccurredAt:      now,
				WorkspaceID:     wsID,
				InboundProtocol: "openai_chat",
				Model:           "gpt-5",
				Stream:          true,
				StatusCode:      200,
				Outcome:         "success",
				Amount:          "0.12345678",
				RetentionTier:   "standard",
			})
			_ = enc.Encode(RequestLogRow{
				RequestID:       uuid.New(),
				OccurredAt:      now.Add(-time.Second),
				WorkspaceID:     wsID,
				InboundProtocol: "openai_chat",
				Model:           "gpt-5",
				Stream:          false,
				StatusCode:      200,
				Outcome:         "success",
				Amount:          "0.01000000",
				RetentionTier:   "standard",
			})
		}
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "hyperllm", "hyperllm", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	err = client.InsertRequestLogs(context.Background(), []kafka.RequestLogEvent{{
		RequestID:       reqID,
		OccurredAt:      now,
		WorkspaceID:     wsID,
		InboundProtocol: "openai_chat",
		Model:           "gpt-5",
		Stream:          true,
		StatusCode:      200,
		Outcome:         "success",
		Amount:          "0.12345678",
		RetentionTier:   "standard",
	}})
	if err != nil {
		t.Fatalf("InsertRequestLogs: %v", err)
	}
	if !strings.Contains(gotInsertPayload, `"request_id":"`+reqID.String()+`"`) {
		t.Fatalf("unexpected insert payload: %s", gotInsertPayload)
	}

	rows, hasMore, err := client.QueryRequestLogs(context.Background(), RequestLogFilter{
		WorkspaceID: wsID,
		Limit:       1,
		Offset:      0,
	})
	if err != nil {
		t.Fatalf("QueryRequestLogs: %v", err)
	}
	if !hasMore || len(rows) != 1 || rows[0].RequestID != reqID || rows[0].Amount != "0.12345678" {
		t.Fatalf("unexpected query result: rows=%+v hasMore=%v", rows, hasMore)
	}
	if !strings.Contains(gotQuery, "{workspace_id:UUID}") || gotParamWS != wsID.String() || gotLimit != "2" {
		t.Fatalf("unexpected parameterized query: query=%q ws=%q limit=%q", gotQuery, gotParamWS, gotLimit)
	}
}

func TestGetRequestLogPointersNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "hyperllm", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetRequestLogPointers(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
