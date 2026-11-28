package main

import (
	"fmt"
	"net/http"
	"os"

	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateway:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadGateway(config.Env())
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /_hub/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	return server.Run("gateway", cfg.Addr, mux)
}
