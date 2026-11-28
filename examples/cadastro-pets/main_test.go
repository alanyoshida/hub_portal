package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/devhub"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// fixture runs the example against the local Hub (the same core as
// hub-dev-gateway), loaded from hub/hub-dev.yaml with the example's model.
type fixture struct {
	t   *testing.T
	hub *devhub.Hub
	app *app
	h   http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := devhub.LoadConfig("hub/hub-dev.yaml")
	if err != nil {
		t.Fatal(err)
	}
	hub, err := devhub.New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hub.Close)
	srv := httptest.NewServer(hub.AuthzHandler())
	t.Cleanup(srv.Close)
	a := &app{
		route:    cfg.Route,
		verifier: identity.NewVerifier(srv.URL+devhub.JWKSPath, srv.Client()),
		authz:    newHubAuthz(srv.URL, cfg.Credential),
		pets:     newStore(),
	}
	f := &fixture{t: t, hub: hub, app: a, h: a.handler()}
	if rec := f.do(http.MethodGet, "/healthz", "", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("antes de gravar as clínicas o sistema não está pronto: %d", rec.Code)
	}
	if err := a.seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	return f
}

// token is the person's token from hub-dev.yaml, with perms instead of hers
// when given.
func (f *fixture) token(id string, perms ...string) string {
	p := f.hub.Config.Person(id)
	if perms != nil {
		p.Permissions = perms
	}
	tok, err := f.hub.Token(p)
	if err != nil {
		f.t.Fatal(err)
	}
	return tok
}

func (f *fixture) do(method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set(identity.Header, token)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) want(rec *httptest.ResponseRecorder, status int, contains ...string) {
	f.t.Helper()
	if rec.Code != status {
		f.t.Fatalf("status = %d, esperava %d: %s", rec.Code, status, rec.Body)
	}
	for _, c := range contains {
		if !strings.Contains(rec.Body.String(), c) {
			f.t.Fatalf("resposta deveria conter %q: %s", c, rec.Body)
		}
	}
}

func TestOnlyRequestsFromTheHubAreServed(t *testing.T) {
	f := newFixture(t)
	f.want(f.do(http.MethodGet, "/cadastro-pets/api/pets", "", ""), http.StatusUnauthorized)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := identity.NewSigner(key)
	forged, _ := other.Issue(identity.Claims{Subject: "carla", Permissions: []string{"pets_ler"}}, "cadastro-pets")
	f.want(f.do(http.MethodGet, "/cadastro-pets/api/pets", forged, ""), http.StatusUnauthorized)
	f.want(f.do(http.MethodGet, "/healthz", "", ""), http.StatusNoContent)
}

func TestGeneralPermissionsGateEachAction(t *testing.T) {
	f := newFixture(t)
	f.want(f.do(http.MethodGet, "/cadastro-pets/api/pets", f.token("carla", []string{}...), ""), http.StatusForbidden, "pets_ler")
	f.want(f.do(http.MethodPost, "/cadastro-pets/api/pets", f.token("carla", "pets_ler"), `{"nome":"Bob","especie":"cão","clinica":"centro"}`), http.StatusForbidden, "pets_criar")
	f.want(f.do(http.MethodPatch, "/cadastro-pets/api/pets/1", f.token("carla", "pets_ler"), `{"nome":"Rex"}`), http.StatusForbidden, "pets_editar")
	f.want(f.do(http.MethodDelete, "/cadastro-pets/api/pets/1", f.token("carla", "pets_ler"), ""), http.StatusForbidden, "pets_excluir")
}

// TestClinicRule: with every general permission, people still only change
// the pets of their own clinic.
func TestClinicRule(t *testing.T) {
	f := newFixture(t)
	carla, bruno := f.token("carla"), f.token("bruno")

	rec := f.do(http.MethodGet, "/cadastro-pets/api/pets", carla, "")
	f.want(rec, http.StatusOK)
	var pets []listedPet
	json.Unmarshal(rec.Body.Bytes(), &pets)
	if len(pets) != 2 || !pets[0].Editavel || pets[1].Editavel {
		t.Fatalf("carla vê todos e edita só os do Centro: %+v", pets)
	}

	rec = f.do(http.MethodPost, "/cadastro-pets/api/pets", carla, `{"nome":"Toby","especie":"cão","clinica":"centro"}`)
	f.want(rec, http.StatusCreated)
	var toby pet
	json.Unmarshal(rec.Body.Bytes(), &toby)
	f.want(f.do(http.MethodPost, "/cadastro-pets/api/pets", carla, `{"nome":"Nina","especie":"gata","clinica":"norte"}`), http.StatusForbidden, "fora_da_clinica")
	// Carla got a receipt in her Hub notifications; bruno did not.
	notes, _ := f.hub.Notes.List(context.Background(), notify.Viewer{Subject: "carla", Systems: []string{"local"}}, 10)
	if len(notes) != 1 || notes[0].Title != "Toby cadastrado na Clínica Centro" || notes[0].Link != "/cadastro-pets/" {
		t.Fatalf("notificações de carla = %+v", notes)
	}
	if others, _ := f.hub.Notes.List(context.Background(), notify.Viewer{Subject: "bruno", Systems: []string{"local"}}, 10); len(others) != 0 {
		t.Fatalf("bruno não deveria receber: %+v", others)
	}
	if len(f.app.pets.list()) != 3 {
		t.Fatal("o cadastro recusado não pode ficar guardado")
	}

	f.want(f.do(http.MethodPatch, "/cadastro-pets/api/pets/3", carla, `{"nome":"Toby II"}`), http.StatusOK, "Toby II")
	f.want(f.do(http.MethodPatch, "/cadastro-pets/api/pets/2", carla, `{"nome":"Mia II"}`), http.StatusForbidden, "fora_da_clinica")
	f.want(f.do(http.MethodPatch, "/cadastro-pets/api/pets/2", bruno, `{"nome":"Mia II"}`), http.StatusOK, "Mia II")
	f.want(f.do(http.MethodPatch, "/cadastro-pets/api/pets/3", bruno, `{"nome":"Toby III"}`), http.StatusForbidden)

	f.want(f.do(http.MethodDelete, "/cadastro-pets/api/pets/2", carla, ""), http.StatusForbidden, "fora_da_clinica")
	f.want(f.do(http.MethodDelete, "/cadastro-pets/api/pets/3", carla, ""), http.StatusNoContent)
	f.want(f.do(http.MethodDelete, "/cadastro-pets/api/pets/3", carla, ""), http.StatusNotFound)

	// The deleted pet's relation left the Hub too.
	tuples := f.hubTuples()
	if slices.ContainsFunc(tuples, func(t authz.Tuple) bool { return t.Object == "pet:3" }) {
		t.Fatalf("a relação do pet excluído deveria ter saído: %v", tuples)
	}
}

func (f *fixture) hubTuples() []authz.Tuple {
	f.t.Helper()
	var out []authz.Tuple
	for _, id := range []string{"1", "2", "3"} {
		ok, err := f.hub.Engine.Check(context.Background(), "", []authz.Tuple{{User: "clinic:centro", Relation: "clinic", Object: "pet:" + id}}, nil, true)
		if err != nil {
			f.t.Fatal(err)
		}
		if ok[0] {
			out = append(out, authz.Tuple{User: "clinic:centro", Relation: "clinic", Object: "pet:" + id})
		}
	}
	return out
}

func TestAuthorizationDownDenies(t *testing.T) {
	f := newFixture(t)
	f.app.authz = newHubAuthz("http://127.0.0.1:1", "x")
	f.want(f.do(http.MethodGet, "/cadastro-pets/api/pets", f.token("carla"), ""), http.StatusServiceUnavailable)
	f.want(f.do(http.MethodDelete, "/cadastro-pets/api/pets/1", f.token("carla"), ""), http.StatusServiceUnavailable)
	if _, ok := f.app.pets.get(1); !ok {
		t.Fatal("sem resposta do Hub nada pode ser excluído")
	}
}

func TestPageShowsPersonClinicsAndRule(t *testing.T) {
	f := newFixture(t)
	rec := f.do(http.MethodGet, "/cadastro-pets/", f.token("carla", "pets_ler", "pets_excluir"), "")
	f.want(rec, http.StatusOK, "Carla Usuária", "<code>pets_ler</code>", "Suas clínicas: Clínica Centro", "Rex", "de outra clínica")
	if strings.Contains(rec.Body.String(), "Novo pet") {
		t.Fatal("sem pets_criar a página não oferece o cadastro")
	}
	rec = f.do(http.MethodGet, "/cadastro-pets/", f.token("davi"), "")
	f.want(rec, http.StatusOK, "Suas clínicas: nenhuma")
}

// TestHubBaseModuleCopyIsCurrent keeps the copy of the Hub's base module, used
// by the model tests, identical to the one the Hub joins with this module.
func TestHubBaseModuleCopyIsCurrent(t *testing.T) {
	copy, err := os.ReadFile("hub/authz/hub.fga")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile("../../internal/authz/hub.fga")
	if err != nil {
		t.Fatal(err)
	}
	if string(copy) != string(original) {
		t.Fatal("hub/authz/hub.fga está diferente do módulo base do Hub; copie internal/authz/hub.fga de novo")
	}
}

// TestModelIsAcceptedByTheHub: the module the pipeline publishes passes the
// Hub's validation.
func TestModelIsAcceptedByTheHub(t *testing.T) {
	module, err := os.ReadFile("hub/authz/model.fga")
	if err != nil {
		t.Fatal(err)
	}
	model, perms, err := authz.Compile(string(module))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(perms, []string{"pets_criar", "pets_editar", "pets_excluir", "pets_ler"}) || !slices.Equal(authz.OwnTypes(model), []string{"clinic", "pet"}) {
		t.Fatalf("permissões %v, tipos %v", perms, authz.OwnTypes(model))
	}
}
