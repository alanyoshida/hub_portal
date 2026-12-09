package gateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/origins"
	"github.com/alanyoshida/hub_portal/internal/testutil/fakeoidc"
	"github.com/alanyoshida/hub_portal/internal/testutil/fgatest"
	"github.com/alanyoshida/hub_portal/internal/testutil/pgtest"
)

const (
	publicURL  = "http://hub.test"
	systemsURL = "http://{rota}.sistemas.test"
	petsURL    = "http://cadastro-pets.sistemas.test"
)

type harness struct {
	t      *testing.T
	idp    *fakeoidc.Provider
	pool   *pgxpool.Pool
	gw     *Gateway
	h      http.Handler
	signer *identity.Signer
	fga    *authz.Client

	mu        sync.Mutex
	forwarded []*http.Request
	menuCalls []*http.Request
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	idp := fakeoidc.New(t)
	idp.AddUser("ana", fakeoidc.User{Subject: "sub-ana", Name: "Ana Admin", Groups: []string{"/hub-admins"}})
	idp.AddUser("carla", fakeoidc.User{Subject: "sub-carla", Name: "Carla", Groups: []string{"veterinarios"}})

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, err := identity.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, idp: idp, pool: pgtest.New(t), signer: signer, fga: fgatest.Client(t)}
	o, err := origins.Parse(publicURL, systemsURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Gateway{
		PublicURL:        publicURL,
		SystemsURL:       systemsURL,
		Origins:          o,
		OIDCIssuer:       idp.Issuer(),
		OIDCDiscoveryURL: idp.Issuer(),
		OIDCClientID:     fakeoidc.ClientID,
		OIDCClientSecret: fakeoidc.ClientSecret,
	}
	gw, err := New(context.Background(), cfg, h.pool, Options{
		HTTPClient: idp.Server.Client(),
		Forward: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.mu.Lock()
			h.forwarded = append(h.forwarded, r)
			h.mu.Unlock()
			p, _ := PrincipalFrom(r.Context())
			writeJSON(w, http.StatusOK, p)
		}),
		MenuForward: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.mu.Lock()
			h.menuCalls = append(h.menuCalls, r)
			h.mu.Unlock()
			p, _ := PrincipalFrom(r.Context())
			writeJSON(w, http.StatusOK, map[string]any{"path": r.URL.Path, "principal": p})
		}),
		Signer: signer,
		FGA:    h.fga,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.gw, h.h = gw, gw.Handler()
	return h
}

// do sends a request through the gateway with the given cookies.
func (h *harness) do(method, target string, cookies ...*http.Cookie) *http.Response {
	h.t.Helper()
	req := httptest.NewRequest(method, absolute(target), nil)
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return rec.Result()
}

// absolute puts a path on the Hub's origin; full addresses are kept.
func absolute(target string) string {
	if strings.HasPrefix(target, "http://") {
		return target
	}
	return publicURL + target
}

// enter runs the entry into a system for someone with the Hub session hub,
// and returns the session cookie for the system's origin.
func (h *harness) enter(route string, hub *http.Cookie) *http.Cookie {
	h.t.Helper()
	origin := h.gw.cfg.Origins.System(route)
	resp := h.send(http.MethodGet, origin+"/", "", navigation)
	state := cookieNamed(resp, entryStateCookie)
	if resp.StatusCode != http.StatusSeeOther || state == nil {
		h.t.Fatalf("navegação sem sessão do sistema deveria ir ao Hub, veio %d", resp.StatusCode)
	}
	resp = h.send(http.MethodGet, resp.Header.Get("Location"), "", navigation, hub)
	if resp.StatusCode != http.StatusSeeOther {
		h.t.Fatalf("o Hub deveria devolver ao sistema com um código, veio %d: %s", resp.StatusCode, bodyString(resp))
	}
	resp = h.send(http.MethodGet, resp.Header.Get("Location"), "", navigation, state)
	sys := cookieNamed(resp, systemSessionCookie)
	if resp.StatusCode != http.StatusSeeOther || sys == nil {
		h.t.Fatalf("o código deveria virar sessão do sistema, veio %d: %s", resp.StatusCode, bodyString(resp))
	}
	return sys
}

func cookieNamed(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// startLogin opens target without a session and returns the redirect to the
// provider plus the login-state cookie the browser would keep.
func (h *harness) startLogin(target string) (authURL string, state *http.Cookie) {
	h.t.Helper()
	resp := h.do(http.MethodGet, target)
	if resp.StatusCode != http.StatusFound {
		h.t.Fatalf("esperava redirecionamento ao provedor, veio %d", resp.StatusCode)
	}
	state = cookieNamed(resp, loginStateCookie)
	if state == nil {
		h.t.Fatal("login iniciado sem cookie de estado")
	}
	return resp.Header.Get("Location"), state
}

// callbackPath strips the public host from the callback URL the provider returns.
func callbackPath(t *testing.T, cb string) string {
	t.Helper()
	u, err := url.Parse(cb)
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI()
}

// login runs the whole flow for user and returns the session cookie.
func (h *harness) login(user, target string) *http.Cookie {
	h.t.Helper()
	authURL, state := h.startLogin(target)
	resp := h.do(http.MethodGet, callbackPath(h.t, h.idp.Authorize(authURL, user)), state)
	if resp.StatusCode != http.StatusFound {
		body, _ := io.ReadAll(resp.Body)
		h.t.Fatalf("callback deveria redirecionar, veio %d: %s", resp.StatusCode, body)
	}
	sess := cookieNamed(resp, sessionCookie)
	if sess == nil || sess.Value == "" {
		h.t.Fatal("login concluído sem cookie de sessão")
	}
	return sess
}

func decodePrincipal(t *testing.T, resp *http.Response) Principal {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("esperava requisição encaminhada (200), veio %d: %s", resp.StatusCode, body)
	}
	var p Principal
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func bodyString(resp *http.Response) string {
	b, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(b))
}
