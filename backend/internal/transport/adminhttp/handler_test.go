package adminhttp

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func TestNewHandlerWithDependenciesRegistersAll63Routes(t *testing.T) {
	handler := NewHandler(slog.New(slog.NewJSONHandler(io.Discard, nil)), Dependencies{
		Auth: &auth.Service{},
	})
	engine, ok := handler.(*gin.Engine)
	if !ok {
		t.Fatalf("expected *gin.Engine, got %T", handler)
	}
	routes := engine.Routes()
	if len(routes) != 63 {
		t.Fatalf("registered route count = %d, want 63", len(routes))
	}

	server := httptest.NewServer(handler)
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second

	// Both static prefix by-user/:user_id and sibling wildcard :id must resolve to auth middleware (401), not 404.
	for _, path := range []string{
		"/v1/admin/admins/me",
		"/v1/admin/workspaces/by-user/00000000-0000-0000-0000-000000000001",
		"/v1/admin/workspaces/00000000-0000-0000-0000-000000000001",
	} {
		resp, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		var env ginx.APIEnvelope[any]
		_ = json.NewDecoder(resp.Body).Decode(&env)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || env.Code != "unauthenticated" {
			t.Fatalf("GET %s = (%d, %s), want (401, unauthenticated)", path, resp.StatusCode, env.Code)
		}
	}

	// Malformed login JSON triggers BindError 400 envelope.
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/v1/admin/auth/login", bytes.NewBufferString(`{"email":""}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var env ginx.APIEnvelope[any]
	_ = json.NewDecoder(resp.Body).Decode(&env)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || env.Code != "validation_failed" {
		t.Fatalf("POST invalid login = (%d, %s), want (400, validation_failed)", resp.StatusCode, env.Code)
	}
}

func TestHandlerServesHTTPWithTracingAndEnvelope(t *testing.T) {
	server := httptest.NewServer(NewHandler(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second

	request, err := http.NewRequest(http.MethodGet, server.URL+"/v1/admin/scaffold", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Request-Id", "admin-request")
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
	if envelope.Code != "not_found" || envelope.RequestID != "admin-request" {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if response.Header.Get("X-Request-Id") != envelope.RequestID {
		t.Fatal("response header and envelope request IDs differ")
	}
}
