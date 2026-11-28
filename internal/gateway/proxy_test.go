package gateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

type seen struct {
	identity string
	cookie   string
	host     string
	path     string
}

func backend(t *testing.T) (*url.URL, chan seen) {
	t.Helper()
	ch := make(chan seen, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ch <- seen{identity: r.Header.Get(identity.Header), cookie: r.Header.Get("Cookie"), host: r.Host, path: r.URL.RequestURI()}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u, ch
}

func forwarderFixture(t *testing.T) (http.Handler, *identity.Verifier, chan seen) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, err := identity.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(signer.JWKSHandler())
	t.Cleanup(jwks.Close)
	target, ch := backend(t)
	return NewForwarder(target, signer, "hub-admin"), identity.NewVerifier(jwks.URL, jwks.Client()), ch
}

func TestForwarderReplacesForgedIdentity(t *testing.T) {
	fwd, verifier, ch := forwarderFixture(t)

	req := httptest.NewRequest(http.MethodGet, "http://hub.test/api/me?x=1", nil)
	req.Header.Set(identity.Header, "token-forjado")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "segredo"})
	req.AddCookie(&http.Cookie{Name: loginStateCookie, Value: "estado"})
	req.AddCookie(&http.Cookie{Name: "preferencia", Value: "escuro"})
	p := Principal{Subject: "sub-ana", Name: "Ana", Groups: []string{"hub-admins"}}
	req = req.WithContext(context.WithValue(req.Context(), principalKey{}, p))

	fwd.ServeHTTP(httptest.NewRecorder(), req)
	got := <-ch

	if got.identity == "token-forjado" || got.identity == "" {
		t.Fatalf("o cabeçalho de identidade deveria ser o emitido pelo gateway, veio %q", got.identity)
	}
	c, err := verifier.Verify(context.Background(), got.identity, "hub-admin")
	if err != nil {
		t.Fatalf("token encaminhado inválido: %v", err)
	}
	if c.Subject != "sub-ana" || !slices.Equal(c.Groups, []string{"hub-admins"}) {
		t.Errorf("token encaminhado com identidade errada: %+v", c)
	}
	if got.cookie != "preferencia=escuro" {
		t.Errorf("cookies do Hub não podem ser encaminhados; chegou %q", got.cookie)
	}
	if got.host != "hub.test" || got.path != "/api/me?x=1" {
		t.Errorf("host ou caminho alterados: %q %q", got.host, got.path)
	}
}

func TestForwarderWithoutPersonDropsIdentity(t *testing.T) {
	fwd, _, ch := forwarderFixture(t)
	req := httptest.NewRequest(http.MethodPut, "http://hub.test/api/registration/system", nil)
	req.Header.Set(identity.Header, "token-forjado")

	fwd.ServeHTTP(httptest.NewRecorder(), req)
	if got := <-ch; got.identity != "" {
		t.Fatalf("sem pessoa logada não pode haver identidade, chegou %q", got.identity)
	}
}

func TestForwarderReportsUnavailableBackend(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := identity.NewSigner(key)
	dead, _ := url.Parse("http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	NewForwarder(dead, signer, "hub-admin").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://hub.test/", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("esperava 502, veio %d", rec.Code)
	}
}
