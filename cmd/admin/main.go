package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/alanyoshida/hub_portal/internal/admin"
	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/db"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/server"
)

const usage = `uso: admin [serve | migrate up | migrate down | migrate status | authz sync]`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "admin:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "serve" {
		return runServe()
	}
	if args[0] == "migrate" && len(args) == 2 {
		return runMigrate(args[1])
	}
	if args[0] == "authz" && len(args) == 2 && args[1] == "sync" {
		return runSync()
	}
	return errors.New(usage)
}

func runMigrate(cmd string) error {
	url, ok := os.LookupEnv("HUB_DATABASE_URL")
	if !ok || url == "" {
		return errors.New("configuração incompleta: defina HUB_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	p, sqlDB, err := db.Migrator(pool)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	switch cmd {
	case "up":
		res, err := p.Up(ctx)
		for _, r := range res {
			slog.Info("migração aplicada", "versao", r.Source.Version, "arquivo", r.Source.Path)
		}
		return err
	case "down":
		r, err := p.Down(ctx)
		if r != nil {
			slog.Info("migração revertida", "versao", r.Source.Version)
		}
		return err
	case "status":
		st, err := p.Status(ctx)
		for _, s := range st {
			fmt.Printf("%5d  %-8s  %s\n", s.Source.Version, s.State, s.Source.Path)
		}
		return err
	}
	return errors.New(usage)
}

func runServe() error {
	cfg, err := config.LoadAdmin(config.Env())
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := admin.New(cfg, pool, identity.NewVerifier(cfg.GatewayJWKSURL, nil), authz.New(cfg.OpenFGA, nil))
	listen, stop := context.WithCancel(ctx)
	defer stop()
	go srv.ListenNotifications(listen)
	return server.Run("admin", cfg.Addr, srv.Handler())
}

// runSync rebuilds every system's OpenFGA mirror from the Hub's tables.
func runSync() error {
	cfg, err := config.LoadAdmin(config.Env())
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	srv := admin.New(cfg, pool, nil, authz.New(cfg.OpenFGA, nil))
	results, err := srv.SyncAll(ctx)
	for _, r := range results {
		fmt.Printf("%-30s +%d -%d\n", r.Route, r.Added, r.Removed)
	}
	return err
}
