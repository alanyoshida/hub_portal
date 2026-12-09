package config

import (
	"strings"
	"testing"
)

func lookupFrom(m map[string]string) LookupFunc {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func fullGatewayEnv() map[string]string {
	return map[string]string{
		"HUB_DATABASE_URL":       "postgres://x",
		"HUB_PUBLIC_URL":         "http://localhost:18000/",
		"HUB_OIDC_ISSUER":        "http://kc/realms/hub",
		"HUB_OIDC_CLIENT_ID":     "hub-gateway",
		"HUB_OIDC_CLIENT_SECRET": "s",
		"HUB_ADMIN_URL":          "http://admin:18001",
		"HUB_SIGNING_KEY_FILE":   "/k.pem",
		"HUB_OPENFGA_URL":        "http://openfga:8080/",
		"HUB_SYSTEMS_URL":        "http://{rota}.localhost:18000",
	}
}

func TestLoadGatewayComplete(t *testing.T) {
	c, err := LoadGateway(lookupFrom(fullGatewayEnv()))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if c.InternalAddr != ":18002" {
		t.Errorf("InternalAddr padrão = %q", c.InternalAddr)
	}
	if c.Addr != ":18000" {
		t.Errorf("Addr padrão = %q", c.Addr)
	}
	if c.PublicURL != "http://localhost:18000" {
		t.Errorf("PublicURL deveria perder a barra final: %q", c.PublicURL)
	}
	if c.OIDCDiscoveryURL != c.OIDCIssuer {
		t.Errorf("DiscoveryURL deveria usar o issuer por padrão: %q", c.OIDCDiscoveryURL)
	}
	if c.OpenFGA.URL != "http://openfga:8080" || c.OpenFGA.Token != "" {
		t.Errorf("OpenFGA = %+v", c.OpenFGA)
	}
}

func TestLoadGatewayListsEveryMissingValue(t *testing.T) {
	env := fullGatewayEnv()
	delete(env, "HUB_DATABASE_URL")
	env["HUB_OIDC_ISSUER"] = "   "
	_, err := LoadGateway(lookupFrom(env))
	if err == nil {
		t.Fatal("esperava erro de configuração incompleta")
	}
	for _, name := range []string{"HUB_DATABASE_URL", "HUB_OIDC_ISSUER"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("mensagem deveria citar %s: %v", name, err)
		}
	}
}

func TestLoadAdminDefaultsAndMissing(t *testing.T) {
	c, err := LoadAdmin(lookupFrom(map[string]string{
		"HUB_DATABASE_URL":     "postgres://x",
		"HUB_GATEWAY_JWKS_URL": "http://gw/_hub/.well-known/jwks.json",
		"HUB_OPENFGA_URL":      "http://openfga:8080",
		"HUB_OPENFGA_TOKEN":    "segredo",
		"HUB_PUBLIC_URL":       "https://hub.empresa/",
		"HUB_SYSTEMS_URL":      "https://{rota}.sistemas.empresa",
	}))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if c.AdminGroup != "hub-admins" {
		t.Errorf("grupo de admin padrão = %q", c.AdminGroup)
	}
	if c.Namespace != "hub" {
		t.Errorf("namespace padrão = %q", c.Namespace)
	}
	if c.OpenFGA.URL != "http://openfga:8080" || c.OpenFGA.Token != "segredo" {
		t.Errorf("OpenFGA = %+v", c.OpenFGA)
	}
	if c.PublicURL != "https://hub.empresa" || c.Origins.System("agenda") != "https://agenda.sistemas.empresa" {
		t.Errorf("endereços do admin = %q, %q", c.PublicURL, c.Origins.System("agenda"))
	}

	c, _ = LoadAdmin(lookupFrom(map[string]string{
		"HUB_DATABASE_URL":     "postgres://x",
		"HUB_GATEWAY_JWKS_URL": "http://gw",
		"HUB_OPENFGA_URL":      "http://openfga:8080",
		"HUB_ADMIN_GROUP":      "/ti/admins-portal",
		"HUB_PUBLIC_URL":       "https://hub.empresa",
		"HUB_SYSTEMS_URL":      "https://{rota}.sistemas.empresa",
	}))
	if c.AdminGroup != "ti/admins-portal" {
		t.Errorf("grupo configurado deveria ser normalizado: %q", c.AdminGroup)
	}

	_, err = LoadAdmin(lookupFrom(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "HUB_DATABASE_URL") || !strings.Contains(err.Error(), "HUB_GATEWAY_JWKS_URL") || !strings.Contains(err.Error(), "HUB_OPENFGA_URL") {
		t.Fatalf("esperava erro citando as duas variáveis, veio: %v", err)
	}
}

func TestSystemsURL(t *testing.T) {
	c, err := LoadGateway(lookupFrom(fullGatewayEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Origins.System("cadastro-pets"); got != "http://cadastro-pets.localhost:18000" {
		t.Errorf("endereço do sistema = %q", got)
	}

	env := fullGatewayEnv()
	delete(env, "HUB_SYSTEMS_URL")
	if _, err := LoadGateway(lookupFrom(env)); err == nil || !strings.Contains(err.Error(), "HUB_SYSTEMS_URL") {
		t.Errorf("esperava erro citando HUB_SYSTEMS_URL, veio %v", err)
	}

	env["HUB_SYSTEMS_URL"] = "http://sistemas.localhost:18000/app"
	if _, err := LoadGateway(lookupFrom(env)); err == nil || !strings.Contains(err.Error(), "inválida") {
		t.Errorf("esperava configuração inválida, veio %v", err)
	}
}
