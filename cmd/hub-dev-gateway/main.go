// hub-dev-gateway runs in front of a system on the developer's machine and
// behaves like the Hub's gateway: the system receives requests under its
// route with a signed identity token of a chosen person, and can use the
// Hub's authorization API against its own permission model.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/devhub"
	"github.com/alanyoshida/hub_portal/internal/server"
)

const help = `hub-dev-gateway: o Hub local para desenvolver um sistema.

Uso:
  hub-dev-gateway [-config hub/hub-dev.yaml]

Lê o hub-dev.yaml (rota, endereço do sistema, pessoas, modelo de permissões e
relações iniciais) e serve:
  - em listen (padrão :18400): o sistema na raiz, com o token da pessoa
    escolhida e o menu do Hub; sob /_hub/, o que é do Hub: /_hub/dev para
    trocar de pessoa, o menu e as chaves públicas.
  - em authz_listen (padrão :18402): a API de autorização e as chaves
    públicas, como o endereço interno do Hub.

Rode o sistema com:
  HUB_ROUTE=<rota>
  HUB_JWKS_URL=http://localhost:18402/_hub/.well-known/jwks.json
  HUB_AUTHZ_URL=http://localhost:18402
  HUB_RUNTIME_CREDENTIAL=<credential do hub-dev.yaml, padrão hubrt_local>

Scripts escolhem a pessoa com o cabeçalho X-Hub-Dev-Pessoa: <id>.
`

func main() {
	fs := flag.NewFlagSet("hub-dev-gateway", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), help) }
	path := fs.String("config", "hub/hub-dev.yaml", "arquivo de configuração")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}
	if err := run(*path); err != nil {
		fmt.Fprintln(os.Stderr, "hub-dev-gateway:", err)
		os.Exit(1)
	}
}

func run(path string) error {
	cfg, err := devhub.LoadConfig(path)
	if err != nil {
		return err
	}
	h, err := devhub.New(context.Background(), cfg)
	if err != nil {
		return err
	}
	defer h.Close()

	authzURL := "http://localhost" + portOf(cfg.AuthzListen)
	fmt.Printf(`Hub local para %s
  sistema:        http://localhost%s/  (encaminha para %s; /_hub/ é do Hub)
  trocar pessoa:  http://localhost%s/_hub/dev
  variáveis do sistema:
    HUB_ROUTE=%s
    HUB_JWKS_URL=%s/_hub/.well-known/jwks.json
    HUB_AUTHZ_URL=%s
    HUB_RUNTIME_CREDENTIAL=%s
  permissões do modelo: %s
`, cfg.Route, portOf(cfg.Listen), cfg.Upstream, portOf(cfg.Listen),
		cfg.Route, authzURL, authzURL, cfg.Credential, strings.Join(h.Permissions, ", "))

	return server.RunAll(
		server.Listener{Name: "hub-dev-gateway", Addr: cfg.Listen, Handler: h.PublicHandler()},
		server.Listener{Name: "api de autorização local", Addr: cfg.AuthzListen, Handler: h.AuthzHandler()},
	)
}

func portOf(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return addr
}
