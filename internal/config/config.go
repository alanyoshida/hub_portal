package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/origins"
)

type Gateway struct {
	Addr string
	// InternalAddr serves the authorization API to systems inside the
	// cluster, apart from the public listener.
	InternalAddr     string
	DatabaseURL      string
	PublicURL        string
	OIDCIssuer       string
	OIDCDiscoveryURL string
	OIDCClientID     string
	OIDCClientSecret string
	AdminURL         string
	SigningKeyFile   string
	OpenFGA          OpenFGA
	// SystemsURL is the pattern of the systems' origins, with {rota}.
	SystemsURL string
	Origins    origins.Origins
}

// OpenFGA is how the Hub reaches the authorization service.
type OpenFGA struct {
	URL   string
	Token string
}

type Admin struct {
	Addr           string
	DatabaseURL    string
	GatewayJWKSURL string
	AdminGroup     string
	WebDir         string
	// Namespace is where the Hub runs; systems may not point into it.
	Namespace string
	OpenFGA   OpenFGA
	// PublicURL and SystemsURL build the full addresses the admin returns.
	PublicURL  string
	SystemsURL string
	Origins    origins.Origins
}

type LookupFunc func(string) (string, bool)

func LoadGateway(lookup LookupFunc) (Gateway, error) {
	r := reader{lookup: lookup}
	c := Gateway{
		Addr:             r.optional("HUB_GATEWAY_ADDR", ":18000"),
		InternalAddr:     r.optional("HUB_GATEWAY_INTERNAL_ADDR", ":18002"),
		DatabaseURL:      r.required("HUB_DATABASE_URL"),
		PublicURL:        strings.TrimSuffix(r.required("HUB_PUBLIC_URL"), "/"),
		OIDCIssuer:       r.required("HUB_OIDC_ISSUER"),
		OIDCClientID:     r.required("HUB_OIDC_CLIENT_ID"),
		OIDCClientSecret: r.required("HUB_OIDC_CLIENT_SECRET"),
		AdminURL:         r.required("HUB_ADMIN_URL"),
		SigningKeyFile:   r.required("HUB_SIGNING_KEY_FILE"),
		OpenFGA:          r.openFGA(),
		SystemsURL:       r.required("HUB_SYSTEMS_URL"),
	}
	c.OIDCDiscoveryURL = r.optional("HUB_OIDC_DISCOVERY_URL", c.OIDCIssuer)
	c.Origins = r.origins(c.PublicURL, c.SystemsURL)
	return c, r.err()
}

func LoadAdmin(lookup LookupFunc) (Admin, error) {
	r := reader{lookup: lookup}
	c := Admin{
		Addr:           r.optional("HUB_ADMIN_ADDR", ":18001"),
		DatabaseURL:    r.required("HUB_DATABASE_URL"),
		GatewayJWKSURL: r.required("HUB_GATEWAY_JWKS_URL"),
		AdminGroup:     strings.TrimPrefix(r.optional("HUB_ADMIN_GROUP", "hub-admins"), "/"),
		WebDir:         r.optional("HUB_WEB_DIR", ""),
		Namespace:      r.optional("HUB_NAMESPACE", "hub"),
		OpenFGA:        r.openFGA(),
		PublicURL:      strings.TrimSuffix(r.required("HUB_PUBLIC_URL"), "/"),
		SystemsURL:     r.required("HUB_SYSTEMS_URL"),
	}
	c.Origins = r.origins(c.PublicURL, c.SystemsURL)
	return c, r.err()
}

func Env() LookupFunc { return os.LookupEnv }

func (r *reader) openFGA() OpenFGA {
	return OpenFGA{
		URL:   strings.TrimSuffix(r.required("HUB_OPENFGA_URL"), "/"),
		Token: r.optional("HUB_OPENFGA_TOKEN", ""),
	}
}

type reader struct {
	lookup  LookupFunc
	missing []string
	invalid []string
}

// origins parses the Hub's and the systems' addresses once both are present.
func (r *reader) origins(public, systems string) origins.Origins {
	if public == "" || systems == "" {
		return origins.Origins{}
	}
	o, err := origins.Parse(public, systems)
	if err != nil {
		r.invalid = append(r.invalid, err.Error())
	}
	return o
}

func (r *reader) required(name string) string {
	v, ok := r.lookup(name)
	v = strings.TrimSpace(v)
	if !ok || v == "" {
		r.missing = append(r.missing, name)
	}
	return v
}

func (r *reader) optional(name, def string) string {
	if v, ok := r.lookup(name); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func (r *reader) err() error {
	switch {
	case len(r.missing) > 0:
		return fmt.Errorf("configuração incompleta: defina %s", strings.Join(r.missing, ", "))
	case len(r.invalid) > 0:
		return fmt.Errorf("configuração inválida: %s", strings.Join(r.invalid, "; "))
	}
	return nil
}
