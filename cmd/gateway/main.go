package main

import (
	"context"
	"fmt"
	"os"

	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/db"
	"github.com/alanyoshida/hub_portal/internal/gateway"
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
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	gw, err := gateway.New(ctx, cfg, pool, gateway.Options{})
	if err != nil {
		return err
	}
	return server.Run("gateway", cfg.Addr, gw.Handler())
}
