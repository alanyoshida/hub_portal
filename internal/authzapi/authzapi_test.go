package authzapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

type fakeEngine struct {
	checks     []authz.Tuple
	contextual []authz.Tuple
	fresh      bool
	writes     []authz.Tuple
	deletes    []authz.Tuple
	objects    []string
	err        error
}

func (e *fakeEngine) Check(_ context.Context, _ string, checks, contextual []authz.Tuple, fresh bool) ([]bool, error) {
	e.checks, e.contextual, e.fresh = checks, contextual, fresh
	out := make([]bool, len(checks))
	for i := range out {
		out[i] = i%2 == 0
	}
	return out, e.err
}

func (e *fakeEngine) ListObjects(_ context.Context, _, _, _, _ string, contextual []authz.Tuple, fresh bool) ([]string, error) {
	e.contextual, e.fresh = contextual, fresh
	return e.objects, e.err
}

func (e *fakeEngine) Write(_ context.Context, _ string, writes, deletes []authz.Tuple) error {
	e.writes, e.deletes = writes, deletes
	return e.err
}

type fakeBackend struct {
	live     map[string]bool
	creds    map[string]string // value -> route
	inUse    []string
	recorded []string
}

func (b *fakeBackend) SystemByRoute(_ context.Context, route string) (System, error) {
	if !b.live[route] {
		return System{}, ErrNotLive
	}
	return System{ID: "id-" + route, Route: route, Store: "store-" + route}, nil
}

func (b *fakeBackend) SystemByCredential(ctx context.Context, value string) (System, error) {
	route, ok := b.creds[value]
	if !ok {
		return System{}, ErrUnknownCredential
	}
	return b.SystemByRoute(ctx, route)
}

func (b *fakeBackend) GroupsInUse(_ context.Context, _ string, groups []string) ([]string, error) {
	var out []string
	for _, g := range groups {
		if slices.Contains(b.inUse, g) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (b *fakeBackend) RecordGroups(_ context.Context, _ string, groups []string) error {
	b.recorded = append(b.recorded, groups...)
	return nil
}

type env struct {
	t       *testing.T
	signer  *identity.Signer
	engine  *fakeEngine
	backend *fakeBackend
	mux     *http.ServeMux
}

func newEnv(t *testing.T) *env {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s, _ := identity.NewSigner(key)
	e := &env{
		t:      t,
		signer: s,
		engine: &fakeEngine{},
		backend: &fakeBackend{
			live:  map[string]bool{"cadastro-pets": true},
			creds: map[string]string{"hubrt_pets": "cadastro-pets", "hubrt_pendente": "pendente"},
			inUse: []string{"veterinarios"},
		},
		mux: http.NewServeMux(),
	}
	(&Handler{Engine: e.engine, Backend: e.backend, Verifier: s.Verifier()}).Register(e.mux)
	return e
}

var carla = identity.Claims{Subject: "sub-carla", Name: "Carla", Groups: []string{"veterinarios", "outros"}, Permissions: []string{"pets_ler"}}

func (e *env) token(c identity.Claims, aud string) string {
	raw, err := e.signer.Issue(c, aud)
	if err != nil {
		e.t.Fatal(err)
	}
	return raw
}

func (e *env) do(path string, body any, header ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e *env) check(token string, body any) *httptest.ResponseRecorder {
	return e.do(CheckPath, body, identity.Header, token)
}

func (e *env) write(cred string, body any) *httptest.ResponseRecorder {
	return e.do(WritePath, body, "Authorization", "Bearer "+cred)
}

func want(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, esperava %d: %s", rec.Code, status, rec.Body)
	}
}

func checkBody(typ, id, rel string) map[string]any {
	return map[string]any{"checks": []map[string]any{{"relation": rel, "object": map[string]string{"type": typ, "id": id}}}}
}

func TestCheckUsesThePersonAndHerGroupsInUse(t *testing.T) {
	e := newEnv(t)
	body := map[string]any{"fresh": true, "checks": []map[string]any{
		{"relation": "editor", "object": map[string]string{"type": "pet", "id": "7"}},
		{"relation": "editor", "object": map[string]string{"type": "pet", "id": "clínica 8"}},
	}}
	rec := e.check(e.token(carla, "cadastro-pets"), body)
	want(t, rec, http.StatusOK)
	var res struct {
		Results []CheckResult `json:"results"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if len(res.Results) != 2 || !res.Results[0].Allowed || res.Results[1].Allowed {
		t.Fatalf("resultados = %+v", res)
	}
	if e.engine.checks[0] != (authz.Tuple{User: "user:sub-carla", Relation: "editor", Object: "pet:7"}) ||
		e.engine.checks[1].Object != "pet:cl%C3%ADnica%208" || !e.engine.fresh {
		t.Fatalf("checagens enviadas = %+v fresh=%v", e.engine.checks, e.engine.fresh)
	}
	if len(e.engine.contextual) != 1 || e.engine.contextual[0] != authz.Membership("sub-carla", "veterinarios") {
		t.Fatalf("só os grupos em uso pelo sistema entram: %+v", e.engine.contextual)
	}
}

func TestCheckRefusesInvalidTokens(t *testing.T) {
	e := newEnv(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := identity.NewSigner(key)
	otherKey, _ := other.Issue(carla, "cadastro-pets")
	expired, _ := e.signer.IssueAt(carla, "cadastro-pets", time.Now().Add(-2*identity.TTL))
	admin := e.token(identity.Claims{Subject: "sub-ana", Groups: []string{"hub-admins"}}, "hub-admin")
	for name, tok := range map[string]string{"sem token": "", "expirado": expired, "outra chave": otherKey, "token do admin": admin} {
		t.Run(name, func(t *testing.T) {
			want(t, e.check(tok, checkBody("pet", "7", "editor")), http.StatusUnauthorized)
		})
	}
}

func TestOnlyTheSystemsOwnTypes(t *testing.T) {
	e := newEnv(t)
	tok := e.token(carla, "cadastro-pets")
	for _, typ := range []string{"system", "role", "user", "group", "Pet", ""} {
		want(t, e.check(tok, checkBody(typ, "7", "editor")), http.StatusBadRequest)
		want(t, e.do(ListObjectsPath, map[string]any{"type": typ, "relation": "editor"}, identity.Header, tok), http.StatusBadRequest)
	}
	if e.engine.checks != nil {
		t.Fatal("nada deveria chegar ao motor")
	}
}

func TestCheckLimitsAndModelErrors(t *testing.T) {
	e := newEnv(t)
	tok := e.token(carla, "cadastro-pets")
	want(t, e.check(tok, map[string]any{"checks": []any{}}), http.StatusBadRequest)
	many := make([]map[string]any, MaxChecks+1)
	for i := range many {
		many[i] = map[string]any{"relation": "editor", "object": map[string]string{"type": "pet", "id": "1"}}
	}
	want(t, e.check(tok, map[string]any{"checks": many}), http.StatusBadRequest)
	want(t, e.check(tok, map[string]any{"checks": many[:1], "sistema": "outro"}), http.StatusBadRequest)

	e.engine.err = &InputError{Msg: "type 'vacina' not found"}
	rec := e.check(tok, checkBody("vacina", "1", "editor"))
	want(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), "fora_do_modelo") {
		t.Fatalf("erro do modelo = %s", rec.Body)
	}
}

func TestSystemNotLive(t *testing.T) {
	e := newEnv(t)
	want(t, e.check(e.token(carla, "pendente"), checkBody("pet", "7", "editor")), http.StatusConflict)
	want(t, e.write("hubrt_pendente", map[string]any{"writes": []Relation{petClinic}}), http.StatusConflict)
}

func TestListObjectsUnescapesIDs(t *testing.T) {
	e := newEnv(t)
	e.engine.objects = []string{"pet:7", "pet:cl%C3%ADnica%208"}
	rec := e.do(ListObjectsPath, map[string]any{"type": "pet", "relation": "editor"}, identity.Header, e.token(carla, "cadastro-pets"))
	want(t, rec, http.StatusOK)
	var res struct {
		Objects []string `json:"objects"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if !slices.Equal(res.Objects, []string{"7", "clínica 8"}) {
		t.Fatalf("objetos = %v", res.Objects)
	}
}

var petClinic = Relation{Object: Object{Type: "pet", ID: "7"}, Relation: "clinic", Subject: Subject{Type: "clinic", ID: "centro"}}

func TestWriteWithCredential(t *testing.T) {
	e := newEnv(t)
	member := Relation{Object: Object{Type: "clinic", ID: "centro"}, Relation: "member", Subject: Subject{Type: "group", ID: "time norte", Relation: "member"}}
	person := Relation{Object: Object{Type: "clinic", ID: "centro"}, Relation: "member", Subject: Subject{Type: "user", ID: "sub-carla"}}
	rec := e.write("hubrt_pets", map[string]any{"writes": []Relation{petClinic, member}, "deletes": []Relation{person}})
	want(t, rec, http.StatusOK)
	if !slices.Equal(e.engine.writes, []authz.Tuple{
		{User: "clinic:centro", Relation: "clinic", Object: "pet:7"},
		{User: "group:time%20norte#member", Relation: "member", Object: "clinic:centro"},
	}) || !slices.Equal(e.engine.deletes, []authz.Tuple{{User: "user:sub-carla", Relation: "member", Object: "clinic:centro"}}) {
		t.Fatalf("gravado = %+v / %+v", e.engine.writes, e.engine.deletes)
	}
	if !slices.Equal(e.backend.recorded, []string{"time norte"}) {
		t.Fatalf("grupos guardados = %v", e.backend.recorded)
	}
}

func TestWriteRefusals(t *testing.T) {
	e := newEnv(t)
	want(t, e.do(WritePath, map[string]any{"writes": []Relation{petClinic}}), http.StatusUnauthorized)
	want(t, e.write("hubrt_desconhecida", map[string]any{"writes": []Relation{petClinic}}), http.StatusUnauthorized)

	bad := map[string]Relation{
		"objeto system":            {Object: Object{Type: "system", ID: "cadastro-pets"}, Relation: "pets_ler", Subject: Subject{Type: "user", ID: "x"}},
		"objeto role":              {Object: Object{Type: "role", ID: "r1"}, Relation: "assignee", Subject: Subject{Type: "group", ID: "g", Relation: "member"}},
		"sujeito role":             {Object: Object{Type: "pet", ID: "7"}, Relation: "editor", Subject: Subject{Type: "role", ID: "r1", Relation: "assignee"}},
		"sujeito system":           {Object: Object{Type: "pet", ID: "7"}, Relation: "editor", Subject: Subject{Type: "system", ID: "s"}},
		"grupo sem member":         {Object: Object{Type: "pet", ID: "7"}, Relation: "editor", Subject: Subject{Type: "group", ID: "g"}},
		"user com relação":         {Object: Object{Type: "pet", ID: "7"}, Relation: "editor", Subject: Subject{Type: "user", ID: "x", Relation: "member"}},
		"id vazio":                 {Object: Object{Type: "pet", ID: ""}, Relation: "editor", Subject: Subject{Type: "user", ID: "x"}},
		"relação com maiúsculas":   {Object: Object{Type: "pet", ID: "7"}, Relation: "Editor", Subject: Subject{Type: "user", ID: "x"}},
		"sujeito de tipo inválido": {Object: Object{Type: "pet", ID: "7"}, Relation: "editor", Subject: Subject{Type: "Clinic", ID: "x"}},
	}
	for name, rel := range bad {
		t.Run(name, func(t *testing.T) {
			want(t, e.write("hubrt_pets", map[string]any{"writes": []Relation{rel}}), http.StatusBadRequest)
		})
	}
	many := make([]Relation, MaxWrites+1)
	for i := range many {
		many[i] = petClinic
	}
	want(t, e.write("hubrt_pets", map[string]any{"writes": many}), http.StatusBadRequest)
	want(t, e.write("hubrt_pets", map[string]any{}), http.StatusBadRequest)
	if e.engine.writes != nil {
		t.Fatal("nada deveria chegar ao motor")
	}
}
