package admin

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

func identityFixture(t *testing.T) (http.Handler, *identity.Signer) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, err := identity.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(signer.JWKSHandler())
	t.Cleanup(jwks.Close)
	srv := New(config.Admin{AdminGroup: "hub-admins"}, nil, identity.NewVerifier(jwks.URL, jwks.Client()))
	return srv.Handler(), signer
}

func callWithToken(h http.Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	if token != "" {
		req.Header.Set(identity.Header, token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var ana = identity.Claims{Subject: "sub-ana", Name: "Ana Admin", Groups: []string{"hub-admins"}}

func TestAdminRequiresGatewayIdentity(t *testing.T) {
	h, signer := identityFixture(t)

	expired, _ := signer.IssueAt(ana, Audience, time.Now().Add(-2*identity.TTL))
	otherAudience, _ := signer.Issue(ana, "cadastro-pets")
	valid, _ := signer.Issue(ana, Audience)
	parts := strings.Split(valid, ".")
	tampered := parts[0] + ".eyJpc3MiOiJodWIiLCJhdWQiOlsiaHViLWFkbWluIl0sInN1YiI6Im1hbGxvcnkiLCJleHAiOjk5OTk5OTk5OTl9." + parts[2]

	for name, tok := range map[string]string{
		"sem token":      "",
		"expirado":       expired,
		"adulterado":     tampered,
		"outro destino":  otherAudience,
		"texto qualquer": "abc",
	} {
		t.Run(name, func(t *testing.T) {
			if rec := callWithToken(h, tok); rec.Code != http.StatusUnauthorized {
				t.Fatalf("esperava 401, veio %d", rec.Code)
			}
		})
	}

	if rec := callWithToken(h, valid); rec.Code != http.StatusOK {
		t.Fatalf("token válido deveria passar, veio %d: %s", rec.Code, rec.Body)
	}
}

func TestHealthCheckNeedsNoIdentity(t *testing.T) {
	h, _ := identityFixture(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("checagem de saúde deveria responder 204, veio %d", rec.Code)
	}
}

// TestDocumentedExampleIsAccepted keeps docs/identity-token.md honest: a token
// carrying the documented example claims must be accepted by this service.
func TestDocumentedExampleIsAccepted(t *testing.T) {
	doc, err := os.ReadFile("../../docs/identity-token.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Exemplo de conteúdo\\s+```json\\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("exemplo de conteúdo não encontrado no documento")
	}
	var ex struct {
		Iss    string   `json:"iss"`
		Aud    []string `json:"aud"`
		Sub    string   `json:"sub"`
		Name   string   `json:"name"`
		Groups []string `json:"groups"`
		Iat    int64    `json:"iat"`
		Exp    int64    `json:"exp"`
	}
	if err := json.Unmarshal(m[1], &ex); err != nil {
		t.Fatalf("exemplo do documento não é JSON válido: %v", err)
	}
	if ex.Iss != identity.Issuer || len(ex.Aud) != 1 || ex.Aud[0] != Audience {
		t.Fatalf("exemplo documenta iss/aud diferentes dos usados: %q %q", ex.Iss, ex.Aud)
	}
	if time.Duration(ex.Exp-ex.Iat)*time.Second != identity.TTL {
		t.Fatalf("exemplo documenta validade de %ds, o gateway usa %s", ex.Exp-ex.Iat, identity.TTL)
	}

	h, signer := identityFixture(t)
	tok, _ := signer.Issue(identity.Claims{Subject: ex.Sub, Name: ex.Name, Groups: ex.Groups}, ex.Aud[0])
	rec := callWithToken(h, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("token com o conteúdo do exemplo deveria ser aceito, veio %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), ex.Name) {
		t.Errorf("identidade do exemplo não chegou ao serviço: %s", rec.Body)
	}
}
