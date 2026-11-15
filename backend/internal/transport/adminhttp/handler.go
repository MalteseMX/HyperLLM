// Package adminhttp exposes the platform-operator HTTP API on Gin.
package adminhttp

import (
	"log/slog"
	"net/http"

	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

func NewHandler(logger *slog.Logger) http.Handler {
	return ginx.NewRouter(logger)
}
