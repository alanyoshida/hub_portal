// hub-conformance checks a running system against the contract with the Hub,
// from the outside, over HTTP. Pipelines run it before registering a system.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/alanyoshida/hub_portal/internal/conformance"
	"github.com/alanyoshida/hub_portal/internal/devhub"
)

const help = `hub-conformance: verifica se um sistema cumpre o contrato com o Hub.

Uso:
  hub-conformance [-config hub/conformance.yaml] [-system http://localhost:8080]

Sobe as chaves públicas e a API de autorização locais (authz_listen do
hub-dev.yaml, padrão :18402), espera o sistema responder e verifica, em cada
rota do conformance.yaml:
  - recusa sem token, com token de outro sistema, do admin do Hub, expirado
    ou assinado por outra chave (401 ou 403);
  - recusa sem a permissão exigida (403) e atende com ela;
  - e que o sistema responde na raiz (/), deixando /_hub/ para o Hub.

O sistema deve estar rodando com:
  HUB_ROUTE=<rota>
  HUB_JWKS_URL=http://localhost:18402/_hub/.well-known/jwks.json
  HUB_AUTHZ_URL=http://localhost:18402
  HUB_RUNTIME_CREDENTIAL=<credential do hub-dev.yaml, padrão hubrt_local>

Sai com código 1 se alguma verificação falhar.
`

func main() {
	fs := flag.NewFlagSet("hub-conformance", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), help) }
	path := fs.String("config", "hub/conformance.yaml", "arquivo do roteiro de conformidade")
	base := fs.String("system", "", "endereço do sistema (padrão: upstream do hub-dev.yaml)")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}
	ok, err := run(*path, *base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hub-conformance:", err)
		os.Exit(2)
	}
	if !ok {
		os.Exit(1)
	}
}

func run(path, base string) (bool, error) {
	cfg, err := conformance.LoadConfig(path)
	if err != nil {
		return false, err
	}
	dev, err := devhub.LoadConfig(cfg.DevConfigPath())
	if err != nil {
		return false, err
	}
	hub, err := devhub.New(context.Background(), dev)
	if err != nil {
		return false, err
	}
	defer hub.Close()
	if base == "" {
		base = dev.Upstream
	}
	client := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	suite := &conformance.Suite{Config: cfg, Hub: hub, Base: base, Client: client}
	if err := suite.Validate(); err != nil {
		return false, fmt.Errorf("roteiro inválido:\n%v", err)
	}

	ln, err := net.Listen("tcp", dev.AuthzListen)
	if err != nil {
		return false, fmt.Errorf("abrir %s para as chaves e a API de autorização: %w", dev.AuthzListen, err)
	}
	srv := &http.Server{Handler: hub.AuthzHandler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()

	ctx := context.Background()
	fmt.Printf("hub-conformance: esperando %s responder…\n", base)
	if err := suite.WaitReady(ctx); err != nil {
		return false, err
	}
	results := suite.Run(ctx)
	failures := 0
	for _, r := range results {
		fmt.Println(r)
		if !r.OK {
			failures++
		}
	}
	if failures > 0 {
		fmt.Printf("\n%d de %d verificações falharam.\n", failures, len(results))
		return false, nil
	}
	fmt.Printf("\nTodas as %d verificações passaram.\n", len(results))
	return true, nil
}
