// Package httpserver provides framework-free net/http serving and request ID
// propagation shared by the data plane and control planes.
package httpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type requestIDKey struct{}

// RequestID returns the request ID stored on ctx, if any.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// RequestWithID extracts a valid X-Request-Id header or generates a UUIDv7 and
// attaches it to the request context.
func RequestWithID(r *http.Request) (*http.Request, error) {
	id := strings.TrimSpace(r.Header.Get("X-Request-Id"))
	if id == "" || len(id) > 128 {
		value, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		id = value.String()
	}
	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)), nil
}

// WithRequestID adds request tracing to standard-library HTTP handlers without
// wrapping http.ResponseWriter so http.ResponseController flushing is preserved.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, err := RequestWithID(r)
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-Request-Id", RequestID(request.Context()))
		next.ServeHTTP(w, request)
	})
}
