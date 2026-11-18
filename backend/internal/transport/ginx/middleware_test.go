package ginx

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
)

func TestRouterReturnsSnakeCaseEnvelopeWithRequestID(t *testing.T) {
	cases := []struct {
		name string
		id   string
	}{
		{name: "missing"},
		{name: "provided", id: "client-request-123"},
		{name: "oversized", id: strings.Repeat("a", 129)},
		{name: "blank", id: "  "},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
			request := httptest.NewRequest(http.MethodGet, "/missing", nil)
			request.Header.Set("X-Request-Id", test.id)
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			if response.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", response.Code)
			}

			var raw map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if _, ok := raw["request_id"]; !ok {
				t.Fatalf("missing snake_case request_id field in envelope: %s", response.Body.String())
			}
			if _, exists := raw["requestId"]; exists {
				t.Fatalf("unexpected camelCase requestId field in envelope: %s", response.Body.String())
			}

			var envelope APIEnvelope[any]
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Code != "not_found" || envelope.Data != nil || envelope.Errors == nil || len(envelope.Errors) != 0 {
				t.Fatalf("unexpected envelope: %+v", envelope)
			}
			if envelope.RequestID != response.Header().Get("X-Request-Id") {
				t.Fatal("response header and envelope request IDs differ")
			}
			if test.name == "provided" {
				if envelope.RequestID != test.id {
					t.Fatalf("request ID = %q, want %q", envelope.RequestID, test.id)
				}
				return
			}
			id, err := uuid.Parse(envelope.RequestID)
			if err != nil || id.Version() != 7 {
				t.Fatalf("request ID = %q, want UUIDv7", envelope.RequestID)
			}
		})
	}
}

func TestBindErrorUsesSnakeCaseFieldNames(t *testing.T) {
	type sampleRequest struct {
		WorkspaceID string `json:"workspace_id" binding:"required"`
	}

	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
	router.POST("/sample", func(c *gin.Context) {
		var body sampleRequest
		if err := c.ShouldBindJSON(&body); err != nil {
			BindError(c, err)
			return
		}
		OK(c, http.StatusOK, body)
	})

	request := httptest.NewRequest(http.MethodPost, "/sample", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.Code)
	}
	var envelope APIEnvelope[any]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != "validation_failed" || len(envelope.Errors) != 1 || envelope.Errors[0].Field != "workspace_id" {
		t.Fatalf("unexpected validation envelope: %+v", envelope)
	}
}

func TestRecoveryReturnsSanitizedEnvelope(t *testing.T) {
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)))
	router.GET("/panic", func(c *gin.Context) {
		panic("private payload")
	})
	request := httptest.NewRequest(http.MethodGet, "/panic", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	var envelope APIEnvelope[any]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != "internal_error" || envelope.RequestID == "" {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if strings.Contains(response.Body.String(), "private payload") || strings.Contains(logs.String(), "private payload") {
		t.Fatal("panic payload leaked into the response or logs")
	}
}

func TestWriteDomainErrorPaginationAndHelpers(t *testing.T) {
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
	router.GET("/err/:kind", func(c *gin.Context) {
		switch c.Param("kind") {
		case "428":
			WriteDomainError(c, nil, domain.NewError(domain.ErrSecondFactorRequired, "2fa needed"))
		case "422":
			WriteDomainError(c, nil, domain.NewError(domain.ErrUnprocessable, "last owner"))
		case "409":
			WriteDomainError(c, nil, domain.NewError(domain.ErrConflict, "duplicate"))
		case "503":
			WriteDomainError(c, nil, domain.NewError(domain.ErrServiceUnavailable, "redis down"))
		}
	})
	router.GET("/page", func(c *gin.Context) {
		limit, offset, ok := ParsePagination(c)
		if !ok {
			return
		}
		OK(c, http.StatusOK, PageResult[int]{Items: []int{limit, offset}, Limit: limit, Offset: offset, HasMore: false})
	})

	cases := []struct {
		path       string
		wantStatus int
		wantCode   string
	}{
		{"/err/428", http.StatusPreconditionRequired, "second_factor_required"},
		{"/err/422", http.StatusUnprocessableEntity, "unprocessable_entity"},
		{"/err/409", http.StatusConflict, "conflict"},
		{"/err/503", http.StatusServiceUnavailable, "service_unavailable"},
		{"/page?limit=201", http.StatusBadRequest, "validation_failed"},
		{"/page?limit=25&offset=10", http.StatusOK, "ok"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		if resp.Code != tc.wantStatus {
			t.Fatalf("%s status = %d, want %d", tc.path, resp.Code, tc.wantStatus)
		}
		var env APIEnvelope[any]
		if err := json.Unmarshal(resp.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Code != tc.wantCode {
			t.Fatalf("%s code = %q, want %q", tc.path, env.Code, tc.wantCode)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "bearer tok-123")
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.1")
	if tok, ok := ExtractBearerToken(req); !ok || tok != "tok-123" {
		t.Fatalf("ExtractBearerToken = (%q, %v)", tok, ok)
	}
	if ip := ClientIP(req); ip == nil || ip.String() != "203.0.113.5" {
		t.Fatalf("ClientIP = %v", ip)
	}
}
