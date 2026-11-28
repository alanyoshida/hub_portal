package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

func fixture(t *testing.T) (http.Handler, func(perms ...string) string) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := identity.NewSigner(key)
	jwks := httptest.NewServer(signer.JWKSHandler())
	t.Cleanup(jwks.Close)
	a := &app{route: "cadastro-pets", verifier: identity.NewVerifier(jwks.URL, jwks.Client()), pets: newStore()}
	token := func(perms ...string) string {
		if perms == nil {
			perms = []string{}
		}
		tok, _ := signer.Issue(identity.Claims{Subject: "sub-carla", Name: "Carla", Permissions: perms}, "cadastro-pets")
		return tok
	}
	return a.handler(), token
}

func do(h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set(identity.Header, token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOnlyRequestsFromTheHubAreServed(t *testing.T) {
	h, _ := fixture(t)
	if rec := do(h, http.MethodGet, "/cadastro-pets/api/pets", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: esperava 401, veio %d", rec.Code)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := identity.NewSigner(key)
	forged, _ := other.Issue(identity.Claims{Subject: "x", Permissions: []string{"pets_ler"}}, "cadastro-pets")
	if rec := do(h, http.MethodGet, "/cadastro-pets/api/pets", forged, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token de outra chave: esperava 401, veio %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/healthz", "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("checagem de saúde: esperava 204, veio %d", rec.Code)
	}
}

func TestPermissionsGateEachAction(t *testing.T) {
	h, token := fixture(t)

	if rec := do(h, http.MethodGet, "/cadastro-pets/api/pets", token(), ""); rec.Code != http.StatusForbidden {
		t.Fatalf("sem pets_ler: esperava 403, veio %d", rec.Code)
	}
	rec := do(h, http.MethodGet, "/cadastro-pets/api/pets", token("pets_ler"), "")
	var pets []pet
	json.NewDecoder(rec.Body).Decode(&pets)
	if rec.Code != http.StatusOK || len(pets) != 2 {
		t.Fatalf("com pets_ler: %d %v", rec.Code, pets)
	}

	if rec := do(h, http.MethodPost, "/cadastro-pets/api/pets", token("pets_ler"), `{"nome":"Bob","especie":"cão"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("sem pets_criar: esperava 403, veio %d", rec.Code)
	}
	if rec := do(h, http.MethodPost, "/cadastro-pets/api/pets", token("pets_criar"), `{"nome":"Bob","especie":"cão"}`); rec.Code != http.StatusCreated {
		t.Fatalf("com pets_criar: esperava 201, veio %d", rec.Code)
	}
	if rec := do(h, http.MethodDelete, "/cadastro-pets/api/pets/1", token("pets_ler", "pets_criar"), ""); rec.Code != http.StatusForbidden {
		t.Fatalf("sem pets_excluir: esperava 403, veio %d", rec.Code)
	}
	if rec := do(h, http.MethodDelete, "/cadastro-pets/api/pets/1", token("pets_excluir"), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("com pets_excluir: esperava 204, veio %d", rec.Code)
	}
}

func TestPageShowsPersonAndPermissions(t *testing.T) {
	h, token := fixture(t)
	rec := do(h, http.MethodGet, "/cadastro-pets/", token("pets_ler"), "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Carla") || !strings.Contains(body, "<code>pets_ler</code>") || !strings.Contains(body, "Rex") {
		t.Fatalf("página: %d %s", rec.Code, body)
	}
	if strings.Contains(body, "Novo pet") || strings.Contains(body, "Excluir") {
		t.Fatal("sem pets_criar e pets_excluir a página não oferece essas ações")
	}
}

// TestHubBaseModuleCopyIsCurrent keeps the copy of the Hub's base module, used
// by the model tests, identical to the one the Hub joins with this module.
func TestHubBaseModuleCopyIsCurrent(t *testing.T) {
	copy, err := os.ReadFile("authz/hub.fga")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile("../../internal/authz/hub.fga")
	if err != nil {
		t.Fatal(err)
	}
	if string(copy) != string(original) {
		t.Fatal("authz/hub.fga está diferente do módulo base do Hub; copie internal/authz/hub.fga de novo")
	}
}
