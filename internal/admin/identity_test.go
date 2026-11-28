package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

func TestAdminRequiresGatewayIdentity(t *testing.T) {
	h := newHarness(t)

	expired, _ := h.signer.IssueAt(ana, Audience, time.Now().Add(-2*identity.TTL))
	otherAudience, _ := h.signer.Issue(ana, "cadastro-pets")
	valid := h.token(ana)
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
			var hdr []string
			if tok != "" {
				hdr = []string{identity.Header, tok}
			}
			h.mustCode(h.call(http.MethodGet, "/api/me", identity.Claims{}, nil, hdr...), http.StatusUnauthorized)
		})
	}

	h.mustCode(h.call(http.MethodGet, "/api/me", identity.Claims{}, nil, identity.Header, valid), http.StatusOK)
}

func TestHealthCheckNeedsNoIdentity(t *testing.T) {
	h := newHarness(t)
	r := h.call(http.MethodGet, "/healthz", identity.Claims{}, nil)
	h.mustCode(r, http.StatusNoContent)
	if len(r.Body) != 0 {
		t.Fatalf("checagem de saúde não deve expor dados: %s", r.Body)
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

	h := newHarness(t)
	r := h.call(http.MethodGet, "/api/me", identity.Claims{Subject: ex.Sub, Name: ex.Name, Groups: ex.Groups}, nil)
	h.mustCode(r, http.StatusOK)
	var me struct {
		Name    string `json:"name"`
		IsAdmin bool   `json:"is_admin"`
	}
	r.decode(t, &me)
	if me.Name != ex.Name || !me.IsAdmin {
		t.Errorf("identidade do exemplo não chegou ao serviço: %s", r.Body)
	}
}

// TestDocumentedSystemExampleIsValid checks the system token example in
// docs/identity-token.md against what the gateway issues.
func TestDocumentedSystemExampleIsValid(t *testing.T) {
	doc, err := os.ReadFile("../../docs/identity-token.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Exemplo de token para um sistema\\s+```json\\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("exemplo de token para sistema não encontrado no documento")
	}
	var ex struct {
		Aud         []string `json:"aud"`
		Sub         string   `json:"sub"`
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(m[1], &ex); err != nil {
		t.Fatalf("exemplo não é JSON válido: %v", err)
	}
	h := newHarness(t)
	claims := identity.Claims{Subject: ex.Sub, Permissions: ex.Permissions}
	tok, _ := h.signer.Issue(claims, ex.Aud[0])
	jwks := httptest.NewServer(h.signer.JWKSHandler())
	defer jwks.Close()
	got, err := identity.NewVerifier(jwks.URL, jwks.Client()).Verify(context.Background(), tok, ex.Aud[0])
	if err != nil || strings.Join(got.Permissions, ",") != strings.Join(ex.Permissions, ",") {
		t.Fatalf("o exemplo deveria valer para a audiência %q com as permissões documentadas: %v %v", ex.Aud[0], got.Permissions, err)
	}
}
