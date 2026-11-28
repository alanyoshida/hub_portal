package conformance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/devhub"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

const module = `module pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_excluir: [role#assignee]
`

const conformanceYAML = `dev_config: hub-dev.yaml
person: carla
checks:
  - name: listar pets
    path: /pets/api/pets
    permission: pets_ler
  - name: excluir pet
    method: DELETE
    path: /pets/api/pets/1
    permission: pets_excluir
    expect: 204
`

// flaw is what a test system gets wrong.
type flaw string

const (
	none           flaw = ""
	acceptsNoToken flaw = "sem token"
	anyAudience    flaw = "qualquer audiência"
	ignoresPerm    flaw = "ignora permissão"
	noPrefix       flaw = "sem prefixo"
	strictCSP      flaw = "CSP sem self"
)

// system is a small system that follows the contract except for one flaw.
func system(verifier *identity.Verifier, f flaw) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if f == noPrefix {
			if strings.HasPrefix(path, "/pets/") {
				http.NotFound(w, r)
				return
			}
			path = "/pets" + path
		}
		raw := r.Header.Get(identity.Header)
		var claims identity.Claims
		switch {
		case raw == "" && f == acceptsNoToken:
		case f == anyAudience:
			c, err := verifier.VerifyAny(r.Context(), raw)
			if err != nil {
				http.Error(w, "", http.StatusUnauthorized)
				return
			}
			claims = c
		default:
			c, err := verifier.Verify(r.Context(), raw, "pets")
			if err != nil {
				http.Error(w, "", http.StatusUnauthorized)
				return
			}
			claims = c
		}
		need := map[string]string{"GET /pets/api/pets": "pets_ler", "DELETE /pets/api/pets/1": "pets_excluir"}[r.Method+" "+path]
		if need != "" && f != ignoresPerm && raw != "" && !slices.Contains(claims.Permissions, need) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		if f == strictCSP {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'nonce-abc'")
		}
		switch r.Method + " " + path {
		case "GET /pets/", "GET /pets/api/pets":
			w.WriteHeader(http.StatusOK)
		case "DELETE /pets/api/pets/1":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
}

func runAgainst(t *testing.T, f flaw) []Result {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "model.fga"), []byte(module), 0o644)
	os.WriteFile(filepath.Join(dir, "hub-dev.yaml"), []byte("route: pets\nupstream: http://localhost:1\nmodel: model.fga\npeople:\n  - id: carla\n    groups: [veterinarios]\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "conformance.yaml"), []byte(conformanceYAML), 0o644)

	cfg, err := LoadConfig(filepath.Join(dir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dev, err := devhub.LoadConfig(cfg.DevConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	hub, err := devhub.New(context.Background(), dev)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hub.Close)
	keys := httptest.NewServer(hub.AuthzHandler())
	t.Cleanup(keys.Close)
	sys := httptest.NewServer(system(identity.NewVerifier(keys.URL+devhub.JWKSPath, keys.Client()), f))
	t.Cleanup(sys.Close)

	s := &Suite{Config: cfg, Hub: hub, Base: sys.URL, Client: sys.Client()}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitReady(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s.Run(context.Background())
}

func failed(results []Result) []string {
	var out []string
	for _, r := range results {
		if !r.OK {
			out = append(out, r.Check+": "+r.Name)
		}
	}
	return out
}

func TestConformingSystemPasses(t *testing.T) {
	results := runAgainst(t, none)
	if f := failed(results); len(f) != 0 {
		t.Fatalf("o sistema conforme deveria passar: %v", f)
	}
	// rota + menu + (5 recusas de token + 1 de permissão + 1 aceitação) por rota.
	if len(results) != 2+2*7 {
		t.Fatalf("verificações = %d", len(results))
	}
}

func TestEachFlawIsCaught(t *testing.T) {
	cases := map[flaw][]string{
		acceptsNoToken: {"listar pets: recusa sem token", "excluir pet: recusa sem token"},
		// The admin's token has no permissions, so even this system refuses it.
		anyAudience: {"listar pets: recusa token de outro sistema", "excluir pet: recusa token de outro sistema"},
		ignoresPerm: {"listar pets: recusa sem pets_ler", "excluir pet: recusa sem pets_excluir"},
	}
	for f, want := range cases {
		t.Run(string(f), func(t *testing.T) {
			if got := failed(runAgainst(t, f)); !slices.Equal(got, want) {
				t.Fatalf("falhas = %v, esperava %v", got, want)
			}
		})
	}
	t.Run(string(noPrefix), func(t *testing.T) {
		got := failed(runAgainst(t, noPrefix))
		if len(got) == 0 || got[0] != "rota: responde sob /pets/" {
			t.Fatalf("falhas = %v", got)
		}
	})
}

func TestResultNamesTheRouteAndReason(t *testing.T) {
	r := Result{Check: "listar pets", Name: "recusa sem token", Method: "GET", Path: "/pets/api/pets", Detail: "esperava recusa (401 ou 403), veio 200"}
	if s := r.String(); !strings.Contains(s, "FALHOU") || !strings.Contains(s, "GET /pets/api/pets") || !strings.Contains(s, "veio 200") {
		t.Fatalf("saída = %q", s)
	}
}

func TestValidateCatchesBadConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "model.fga"), []byte(module), 0o644)
	os.WriteFile(filepath.Join(dir, "hub-dev.yaml"), []byte("route: pets\nupstream: http://localhost:1\nmodel: model.fga\npeople:\n  - id: carla\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "conformance.yaml"), []byte("person: bruno\nchecks:\n  - path: /outra/x\n    permission: pets_voar\n"), 0o644)
	cfg, _ := LoadConfig(filepath.Join(dir, "conformance.yaml"))
	dev, _ := devhub.LoadConfig(cfg.DevConfigPath())
	hub, err := devhub.New(context.Background(), dev)
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	err = (&Suite{Config: cfg, Hub: hub}).Validate()
	for _, want := range []string{"person", "/pets/", "pets_voar"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("validação deveria citar %q: %v", want, err)
		}
	}
}

func TestMenuCSP(t *testing.T) {
	cases := map[string]struct {
		policies []string
		blocked  string
	}{
		"sem CSP":                 {nil, ""},
		"default-src self":        {[]string{"default-src 'self'"}, ""},
		"asterisco":               {[]string{"script-src *; connect-src *"}, ""},
		"só nonce":                {[]string{"script-src 'nonce-abc'"}, "script-src sem 'self'"},
		"connect-src fechado":     {[]string{"default-src 'self'; connect-src https://api.exemplo"}, "connect-src sem 'self'"},
		"default-src none":        {[]string{"default-src 'none'"}, "default-src sem 'self'"},
		"script-src-elem decide":  {[]string{"script-src 'self'; script-src-elem 'nonce-x'"}, "script-src-elem sem 'self'"},
		"segunda política fecha":  {[]string{"default-src 'self'", "script-src 'unsafe-inline'"}, "script-src sem 'self'"},
		"políticas por vírgula":   {[]string{"default-src 'self', connect-src 'none'"}, "connect-src sem 'self'"},
		"maiúsculas":              {[]string{"Default-Src 'SELF'"}, ""},
		"só estilos restringidos": {[]string{"style-src 'none'"}, ""},
	}
	for name, c := range cases {
		got := menuBlockedBy(c.policies)
		if (c.blocked == "") != (got == "") || (c.blocked != "" && !strings.HasPrefix(got, strings.Fields(c.blocked)[0])) {
			t.Errorf("%s: %q, esperava %q", name, got, c.blocked)
		}
	}
}
