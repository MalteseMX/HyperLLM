package gatewayhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperationalEndpoints(t *testing.T) {
	handler := NewHandler()
	cases := []struct {
		path   string
		status int
	}{
		{path: "/healthz", status: http.StatusOK},
		{path: "/readyz", status: http.StatusServiceUnavailable},
		{path: "/metrics", status: http.StatusOK},
		{path: "/healthz/extra", status: http.StatusNotFound},
	}
	for _, test := range cases {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if response.Header().Get("X-Request-Id") == "" {
				t.Fatal("missing response request ID")
			}
			if test.path == "/metrics" && !strings.Contains(response.Body.String(), "go_goroutines") {
				t.Fatal("Go runtime metrics are missing")
			}
		})
	}
}

func TestHandlersHaveIndependentMetricRegistries(t *testing.T) {
	NewHandler()
	NewHandler()
}
