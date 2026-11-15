// Package consolehttp exposes the tenant self-service HTTP API on Gin.
// It must never import internal/infra/archive or internal/service/payload.
package consolehttp

import (
	"log/slog"
	"net/http"

	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func NewHandler(logger *slog.Logger) http.Handler {
	return ginx.NewRouter(logger)
}
