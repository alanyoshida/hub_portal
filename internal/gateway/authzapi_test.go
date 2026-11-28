package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/authzapi"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/testutil/fgatest"
)

const clinicModule = petsModule + `
type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
`

const agendaModule = `module agenda

extend type system
  relations
    define agenda_ler: [role#assignee]

type consulta
  relations
    define dono: [user]
`

// recordSystem creates a system with the given status and module; live
// systems get a store with the model. It returns the system id and a runtime
// credential for it.
func (h *harness) recordSystem(route, status, module string) (string, string) {
	h.t.Helper()
	ctx := context.Background()
	var store any
	if status == "approved" || status == "disabled" {
		model, _, err := authz.Compile(module)
		if err != nil {
			h.t.Fatal(err)
		}
		s := fgatest.Store(h.t, h.fga)
		if _, err := h.fga.WriteModel(ctx, s, model); err != nil {
			h.t.Fatal(err)
		}
		store = s
	}
	var id string
	if err := h.pool.QueryRow(ctx, `
		INSERT INTO systems (name, route, internal_address, status, owner_group, fga_store_id)
		VALUES ($1, $1, 'sistema.ns.svc:8080', $2, 'time-pets', $3) RETURNING id`, route, status, store).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	cred := "hubrt_" + route
	sum := sha256.Sum256([]byte(cred))
	if _, err := h.pool.Exec(ctx, `
		INSERT INTO runtime_credentials (system_id, name, credential_hash, created_by_id, created_by_name)
		VALUES ($1, 'pod', $2, 'sub-bruno', 'Bruno')`, id, sum[:]); err != nil {
		h.t.Fatal(err)
	}
	return id, cred
}

func (h *harness) authz(path string, body any, header ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.gw.AuthzHandler().ServeHTTP(rec, req)
	return rec
}

func (h *harness) personToken(route string, groups ...string) string {
	h.t.Helper()
	raw, err := h.signer.Issue(identity.Claims{Subject: "sub-carla", Name: "Carla", Groups: groups, Permissions: []string{}}, route)
	if err != nil {
		h.t.Fatal(err)
	}
	return raw
}

func (h *harness) writeRelations(cred string, writes, deletes []authzapi.Relation) *httptest.ResponseRecorder {
	return h.authz(authzapi.WritePath, map[string]any{"writes": writes, "deletes": deletes}, "Authorization", "Bearer "+cred)
}

func (h *harness) allowed(token string, fresh bool, objects ...string) []bool {
	h.t.Helper()
	checks := []map[string]any{}
	for _, id := range objects {
		checks = append(checks, map[string]any{"relation": "editor", "object": authzapi.Object{Type: "pet", ID: id}})
	}
	rec := h.authz(authzapi.CheckPath, map[string]any{"checks": checks, "fresh": fresh}, identity.Header, token)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("checagem = %d %s", rec.Code, rec.Body)
	}
	var res struct {
		Results []authzapi.CheckResult `json:"results"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	out := make([]bool, len(res.Results))
	for i, r := range res.Results {
		out[i] = r.Allowed
	}
	return out
}

func rel(objType, objID, relation, subType, subID, subRel string) authzapi.Relation {
	return authzapi.Relation{
		Object:   authzapi.Object{Type: objType, ID: objID},
		Relation: relation,
		Subject:  authzapi.Subject{Type: subType, ID: subID, Relation: subRel},
	}
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, esperava %d: %s", rec.Code, want, rec.Body)
	}
}

// TestRecordRulesThroughTheAPI: the system links pets to clinics with its
// credential, and a person's group membership makes her an editor of the
// pets of her clinic only.
func TestRecordRulesThroughTheAPI(t *testing.T) {
	h := newHarness(t)
	_, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	carla := h.personToken("cadastro-pets", "veterinarios", "financeiro")

	mustStatus(t, h.writeRelations(cred, []authzapi.Relation{
		rel("pet", "7", "clinic", "clinic", "centro", ""),
		rel("pet", "8", "clinic", "clinic", "norte", ""),
		rel("pet", "pet com espaço", "clinic", "clinic", "centro", ""),
	}, nil), http.StatusOK)
	if got := h.allowed(carla, false, "7"); got[0] {
		t.Fatal("sem membros na clínica ninguém edita")
	}

	mustStatus(t, h.writeRelations(cred, []authzapi.Relation{
		rel("clinic", "centro", "member", "group", "veterinarios", "member"),
		rel("clinic", "norte", "member", "user", "sub-outra", ""),
	}, nil), http.StatusOK)
	if got := h.allowed(carla, true, "7", "8", "pet com espaço"); !slices.Equal(got, []bool{true, false, true}) {
		t.Fatalf("editor de 7, 8, espaço = %v", got)
	}

	rec := h.authz(authzapi.ListObjectsPath, map[string]any{"type": "pet", "relation": "editor"}, identity.Header, carla)
	mustStatus(t, rec, http.StatusOK)
	var list struct {
		Objects []string `json:"objects"`
	}
	json.Unmarshal(rec.Body.Bytes(), &list)
	slices.Sort(list.Objects)
	if !slices.Equal(list.Objects, []string{"7", "pet com espaço"}) {
		t.Fatalf("pets que carla edita = %v", list.Objects)
	}

	// Without the group in her token she is not a member.
	if got := h.allowed(h.personToken("cadastro-pets", "financeiro"), false, "7"); got[0] {
		t.Fatal("quem não é de veterinarios não edita")
	}
}

// TestFreshCheckSeesTheLatestWrite: moving a pet to another clinic and
// checking with fresh reflects it at once.
func TestFreshCheckSeesTheLatestWrite(t *testing.T) {
	h := newHarness(t)
	_, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	carla := h.personToken("cadastro-pets", "veterinarios")
	mustStatus(t, h.writeRelations(cred, []authzapi.Relation{
		rel("clinic", "centro", "member", "group", "veterinarios", "member"),
		rel("pet", "7", "clinic", "clinic", "centro", ""),
	}, nil), http.StatusOK)
	if !h.allowed(carla, false, "7")[0] {
		t.Fatal("carla deveria editar o pet 7")
	}
	mustStatus(t, h.writeRelations(cred,
		[]authzapi.Relation{rel("pet", "7", "clinic", "clinic", "norte", "")},
		[]authzapi.Relation{rel("pet", "7", "clinic", "clinic", "centro", "")}), http.StatusOK)
	if h.allowed(carla, true, "7")[0] {
		t.Fatal("depois da mudança de clínica a leitura sem atraso deveria negar")
	}
}

func TestRevokedCredentialChangesNothing(t *testing.T) {
	h := newHarness(t)
	id, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	h.pool.Exec(context.Background(), `UPDATE runtime_credentials SET revoked_at = now() WHERE system_id = $1`, id)
	mustStatus(t, h.writeRelations(cred, []authzapi.Relation{rel("pet", "7", "clinic", "clinic", "centro", "")}, nil), http.StatusUnauthorized)
	mustStatus(t, h.writeRelations("hubrt_inventada", []authzapi.Relation{rel("pet", "7", "clinic", "clinic", "centro", "")}, nil), http.StatusUnauthorized)
	var store string
	h.pool.QueryRow(context.Background(), `SELECT fga_store_id FROM systems WHERE id = $1`, id).Scan(&store)
	if tuples, _ := h.fga.Read(context.Background(), store); len(tuples) != 0 {
		t.Fatalf("nada deveria ter sido gravado: %v", tuples)
	}
}

// TestSystemsAreIsolated: a system's credential and tokens only reach its own
// store, so another system's types do not exist for it.
func TestSystemsAreIsolated(t *testing.T) {
	h := newHarness(t)
	_, pets := h.recordSystem("cadastro-pets", "approved", clinicModule)
	_, agenda := h.recordSystem("agenda", "approved", agendaModule)

	rec := h.writeRelations(pets, []authzapi.Relation{rel("consulta", "1", "dono", "user", "sub-carla", "")}, nil)
	mustStatus(t, rec, http.StatusBadRequest)
	mustStatus(t, h.writeRelations(agenda, []authzapi.Relation{rel("consulta", "1", "dono", "user", "sub-carla", "")}, nil), http.StatusOK)

	check := map[string]any{"checks": []map[string]any{{"relation": "dono", "object": authzapi.Object{Type: "consulta", ID: "1"}}}}
	mustStatus(t, h.authz(authzapi.CheckPath, check, identity.Header, h.personToken("cadastro-pets")), http.StatusBadRequest)
	mustStatus(t, h.authz(authzapi.CheckPath, check, identity.Header, h.personToken("agenda")), http.StatusOK)
}

func TestSystemWithoutAuthorizationSpace(t *testing.T) {
	h := newHarness(t)
	_, pending := h.recordSystem("pendente", "pending", clinicModule)
	_, disabled := h.recordSystem("desativado", "disabled", clinicModule)
	// Approved before stores existed: no store yet.
	id, noStore := h.recordSystem("sem-store", "pending", clinicModule)
	h.pool.Exec(context.Background(), `UPDATE systems SET status = 'approved' WHERE id = $1`, id)

	write := []authzapi.Relation{rel("pet", "7", "clinic", "clinic", "centro", "")}
	for name, cred := range map[string]string{"pendente": pending, "desativado": disabled, "sem store": noStore} {
		t.Run(name, func(t *testing.T) {
			mustStatus(t, h.writeRelations(cred, write, nil), http.StatusConflict)
		})
	}
	check := map[string]any{"checks": []map[string]any{{"relation": "editor", "object": authzapi.Object{Type: "pet", ID: "7"}}}}
	mustStatus(t, h.authz(authzapi.CheckPath, check, identity.Header, h.personToken("desativado")), http.StatusConflict)
	mustStatus(t, h.authz(authzapi.CheckPath, check, identity.Header, h.personToken("sem-store")), http.StatusConflict)
}

// TestSystemWritesAreNotAudited: relations are the system's own data.
func TestSystemWritesAreNotAudited(t *testing.T) {
	h := newHarness(t)
	_, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	mustStatus(t, h.writeRelations(cred, []authzapi.Relation{
		rel("pet", "7", "clinic", "clinic", "centro", ""),
		rel("clinic", "centro", "member", "group", "veterinarios", "member"),
	}, nil), http.StatusOK)
	var n int
	h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log`).Scan(&n)
	if n != 0 {
		t.Fatalf("gravações de sistemas não geram auditoria, veio %d registros", n)
	}
	var used *string
	h.pool.QueryRow(context.Background(), `SELECT last_used_at::text FROM runtime_credentials`).Scan(&used)
	if used == nil {
		t.Fatal("o uso da credencial deveria ficar registrado")
	}
}

// TestDocumentedExamples runs the examples of docs/authz-api.md, in order,
// against the gateway and compares the answers.
func TestDocumentedExamples(t *testing.T) {
	doc, err := os.ReadFile("../../docs/authz-api.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := map[string]string{}
	for _, m := range regexp.MustCompile("(?s)<!-- exemplo (pedido|resposta)=(\\w+) -->\\s*```json\\n(.*?)```").FindAllSubmatch(doc, -1) {
		blocks[string(m[1])+"="+string(m[2])] = string(m[3])
	}
	h := newHarness(t)
	_, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	carla := h.personToken("cadastro-pets", "veterinarios")
	paths := map[string]string{"write": authzapi.WritePath, "check": authzapi.CheckPath, "list": authzapi.ListObjectsPath}
	for _, name := range []string{"write", "check", "list"} {
		req, resp := blocks["pedido="+name], blocks["resposta="+name]
		if req == "" || resp == "" {
			t.Fatalf("exemplo %s incompleto no documento", name)
		}
		header := []string{identity.Header, carla}
		if name == "write" {
			header = []string{"Authorization", "Bearer " + cred}
		}
		rec := h.authz(paths[name], json.RawMessage(req), header...)
		mustStatus(t, rec, http.StatusOK)
		var got, want any
		json.Unmarshal(rec.Body.Bytes(), &got)
		if err := json.Unmarshal([]byte(resp), &want); err != nil {
			t.Fatalf("resposta do exemplo %s inválida: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("exemplo %s: veio %s, o documento diz %s", name, rec.Body, resp)
		}
	}
}
