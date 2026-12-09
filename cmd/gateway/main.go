package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"

	"github.com/alanyoshida/hub_portal/internal/admin"
	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/db"
	"github.com/alanyoshida/hub_portal/internal/gateway"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/server"
)

const usage = `uso: gateway [serve | genkey]`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gateway:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 0 || args[0] == "serve":
		return serve()
	case args[0] == "genkey":
		pem, err := identity.GenerateKeyPEM()
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(pem)
		return err
	}
	return errors.New(usage)
}

func serve() error {
	cfg, err := config.LoadGateway(config.Env())
	if err != nil {
		return err
	}
	signer, err := identity.LoadSigner(cfg.SigningKeyFile)
	if err != nil {
		return err
	}
	adminURL, err := url.Parse(cfg.AdminURL)
	if err != nil || adminURL.Host == "" {
		return fmt.Errorf("HUB_ADMIN_URL inválida: %q", cfg.AdminURL)
	}

	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	gw, err := gateway.New(ctx, cfg, pool, gateway.Options{
		Forward:     gateway.NewForwarder(adminURL, signer, admin.Audience),
		MenuForward: gateway.NewForwarder(adminURL, signer, admin.MenuAudience),
		JWKS:        signer.JWKSHandler(),
		Signer:      signer,
		FGA:         authz.New(cfg.OpenFGA, nil),
	})
	if err != nil {
		return err
	}
	return server.RunAll(
		server.Listener{Name: "gateway", Addr: cfg.Addr, Handler: gw.Handler()},
		server.Listener{Name: "api de autorização", Addr: cfg.InternalAddr, Handler: gw.AuthzHandler()},
	)
}
