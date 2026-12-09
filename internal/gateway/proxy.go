package gateway

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

// NewForwarder proxies requests to target. Requests from a logged-in person
// carry an identity token for audience; the browser's own cookies for the Hub
// never leave the gateway.
func NewForwarder(target *url.URL, signer *identity.Signer, audience string) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del(identity.Header)
			stripHubCookies(pr.Out)

			p, ok := PrincipalFrom(pr.In.Context())
			if !ok {
				return
			}
			tok, err := signer.Issue(identity.Claims{Subject: p.Subject, Name: p.Name, Groups: p.Groups}, audience)
			if err != nil {
				slog.Error("emitir token de identidade", "erro", err)
				return
			}
			pr.Out.Header.Set(identity.Header, tok)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Error("encaminhar requisição", "destino", target.String(), "caminho", r.URL.Path, "erro", err)
			http.Error(w, "Serviço indisponível no momento.", http.StatusBadGateway)
		},
	}
}

// stripHubCookies removes the gateway's own cookies, the Hub's and the system
// sessions alike, so nobody behind the gateway ever sees them.
func stripHubCookies(r *http.Request) {
	cookies := r.Cookies()
	r.Header.Del("Cookie")
	for _, c := range cookies {
		if strings.HasPrefix(c.Name, "hub_") || strings.HasPrefix(c.Name, "__Host-hub_") {
			continue
		}
		r.AddCookie(c)
	}
}
