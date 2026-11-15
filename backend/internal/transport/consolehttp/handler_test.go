package consolehttp

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func TestHandlerServesHTTPWithTracingAndEnvelope(t *testing.T) {
	server := httptest.NewServer(NewHandler(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second

	request, err := http.NewRequest(http.MethodGet, server.URL+"/v1/console/scaffold", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Request-Id", "console-request")
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
	var envelope ginx.APIEnvelope[any]
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != "not_found" || envelope.RequestID != "console-request" {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if response.Header.Get("X-Request-Id") != envelope.RequestID {
		t.Fatal("response header and envelope request IDs differ")
	}
}
