package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Listener is one address a service serves.
type Listener struct {
	Name    string
	Addr    string
	Handler http.Handler
}

// Run serves h on addr until SIGINT/SIGTERM, then shuts down gracefully.
func Run(name, addr string, h http.Handler) error {
	return RunAll(Listener{Name: name, Addr: addr, Handler: h})
}

// RunAll serves every listener until SIGINT/SIGTERM or until one of them
// fails, then shuts all of them down gracefully.
func RunAll(listeners ...Listener) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, len(listeners))
	servers := make([]*http.Server, 0, len(listeners))
	for _, l := range listeners {
		srv := &http.Server{Addr: l.Addr, Handler: l.Handler, ReadHeaderTimeout: 10 * time.Second}
		servers = append(servers, srv)
		go func() { errc <- srv.ListenAndServe() }()
		slog.Info(l.Name+" no ar", "addr", l.Addr)
	}

	var runErr error
	select {
	case runErr = <-errc:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) && runErr == nil {
			runErr = err
		}
	}
	if errors.Is(runErr, http.ErrServerClosed) {
		return nil
	}
	return runErr
}
