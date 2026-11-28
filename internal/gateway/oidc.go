package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/alanyoshida/hub_portal/internal/config"
)

type oidcClient struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
	httpClient *http.Client
}

type idClaims struct {
	Subject           string   `json:"sub"`
	Name              string   `json:"name"`
	PreferredUsername string   `json:"preferred_username"`
	Nonce             string   `json:"nonce"`
	Groups            []string `json:"groups"`
}

func (c idClaims) displayName() string {
	if c.Name != "" {
		return c.Name
	}
	if c.PreferredUsername != "" {
		return c.PreferredUsername
	}
	return c.Subject
}

func newOIDCClient(ctx context.Context, cfg config.Gateway, hc *http.Client) (*oidcClient, error) {
	if hc == nil {
		hc = http.DefaultClient
	}
	ctx = oidc.ClientContext(ctx, hc)
	if cfg.OIDCDiscoveryURL != cfg.OIDCIssuer {
		// Inside a cluster the gateway reaches Keycloak by an internal address,
		// while the tokens carry the public issuer.
		ctx = oidc.InsecureIssuerURLContext(ctx, cfg.OIDCIssuer)
	}
	provider, err := oidc.NewProvider(ctx, cfg.OIDCDiscoveryURL)
	if err != nil {
		return nil, fmt.Errorf("descobrir o provedor OIDC em %s: %w", cfg.OIDCDiscoveryURL, err)
	}
	var meta struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := provider.Claims(&meta); err != nil {
		return nil, err
	}
	return &oidcClient{
		oauth: oauth2.Config{
			ClientID:     cfg.OIDCClientID,
			ClientSecret: cfg.OIDCClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  cfg.PublicURL + "/_hub/auth/callback",
			Scopes:       []string{oidc.ScopeOpenID, "profile"},
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: cfg.OIDCClientID}),
		endSession: meta.EndSession,
		httpClient: hc,
	}, nil
}

func (c *oidcClient) ctx(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, c.httpClient)
}

func (c *oidcClient) verify(ctx context.Context, rawIDToken string) (idClaims, error) {
	var claims idClaims
	tok, err := c.verifier.Verify(oidc.ClientContext(ctx, c.httpClient), rawIDToken)
	if err != nil {
		return claims, err
	}
	err = tok.Claims(&claims)
	return claims, err
}

// isRefreshRejected tells a refresh the provider refused (the session there is
// over) apart from a failure to reach the provider.
func isRefreshRejected(err error) bool {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return false
	}
	if re.ErrorCode == "invalid_grant" {
		return true
	}
	return re.Response != nil && (re.Response.StatusCode == http.StatusBadRequest || re.Response.StatusCode == http.StatusUnauthorized)
}
