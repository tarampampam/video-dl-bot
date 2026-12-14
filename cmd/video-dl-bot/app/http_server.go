package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"
)

// runHealthServer serves HTTP health check probes on ln until ctx is canceled, then shuts the server down gracefully.
// Intended for Docker/k8s liveness probes.
func runHealthServer(ctx context.Context, log *slog.Logger, ln net.Listener) error {
	const (
		readHeaderTimeout = 5 * time.Second
		shutdownTimeout   = 5 * time.Second
	)

	mux := http.NewServeMux()
	healthResponse := []byte("OK")

	// returns 200 while the process is alive; GET also serves HEAD requests
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Content-Length", strconv.Itoa(len(healthResponse)))

		w.WriteHeader(http.StatusOK)

		_, _ = w.Write(healthResponse) //nolint:errcheck
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	errCh := make(chan error, 1)

	go func() {
		defer close(errCh)

		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		// fresh context on purpose: the inherited ctx is already canceled here
		shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()

		return srv.Shutdown(shutCtx) // graceful shutdown needs its own deadline
	}
}
