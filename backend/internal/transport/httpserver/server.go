package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// Serve owns the listener and waits for the server to stop after cancellation.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	defer func() {
		_ = listener.Close()
	}()

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
		// SSE requests use per-write deadlines via http.ResponseController.
	}

	stopped := make(chan error, 1)
	go func() {
		stopped <- server.Serve(listener)
	}()

	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownContext)
	var closeErr error
	if shutdownErr != nil {
		closeErr = server.Close()
	}

	serveErr := <-stopped
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(shutdownErr, closeErr, serveErr)
}
