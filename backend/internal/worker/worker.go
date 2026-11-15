// Package worker contains asynchronous billing and request-log processing.
package worker

import (
	"context"
	"log/slog"
)

func Run(ctx context.Context, logger *slog.Logger) {
	logger.InfoContext(ctx, "worker scaffold started")
	<-ctx.Done()
	logger.Info("worker stopped")
}
