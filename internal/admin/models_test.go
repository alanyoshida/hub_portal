package admin

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

const petsModuleV1 = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]
`

const petsModuleV2 = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
`

func (h *harness) publish(key, module string) result {
	h.t.Helper()
	return h.call(http.MethodPut, "/api/registration/system/permissions", identity.Claims{}, map[string]string{"module": module}, "Authorization", "Bearer "+key)
}

func (h *harness) storeOf(systemID string) string {
	h.t.Helper()
	var store *string
	_ = h.pool.QueryRow(context.Background(), `SELECT fga_store_id FROM systems WHERE id = $1`, systemID).Scan(&store)
	if store == nil {
		return ""
	}
	return *store
}

// checkRelations asks the system's store which relations a member of group has.
func (h *harness) checkRelations(systemID, route, group string, relations ...string) map[string]bool {
	h.t.Helper()
	got, err := h.fga.BatchCheck(context.Background(), h.storeOf(systemID), authz.User("sub-x"), authz.SystemObject(route), relations,
		[]authz.Tuple{authz.Membership("sub-x", group)})
	if err != nil {
		h.t.Fatalf("checar no OpenFGA: %v", err)
	}
	return got
}

func TestPublishModelNeedsLinkedKey(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodPut, "/api/registration/system/permissions", identity.Claims{}, map[string]string{"module": petsModuleV1}), http.StatusUnauthorized)
	k := h.issueKey("sem sistema")
	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusForbidden)
	if n := h.count(`SELECT count(*) FROM permission_models`); n != 0 {
		t.Fatal("nada deveria ser guardado")
	}
}

func TestPublishModelVersions(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()

	r := h.publish(k.Value, petsModuleV1)
	h.mustCode(r, http.StatusOK)
	var res publishResult
	r.decode(t, &res)
	if res.Version != 1 || !res.Changed || !slices.Equal(res.Permissions, []string{"pets_criar", "pets_excluir", "pets_ler"}) {
		t.Fatalf("primeira publicação = %+v", res)
	}

	r = h.publish(k.Value, petsModuleV1)
	r.decode(t, &res)
	if res.Version != 1 || res.Changed {
		t.Fatalf("republicação idêntica não deveria criar versão: %+v", res)
	}
	if got := h.auditActions(sys.ID); countOf(got, "publicar_modelo") != 1 {
		t.Fatalf("republicação idêntica não deveria gerar auditoria: %v", got)
	}

	r = h.publish(k.Value, petsModuleV2)
	r.decode(t, &res)
	if res.Version != 2 || !res.Changed || len(res.Permissions) != 2 {
		t.Fatalf("nova versão = %+v", res)
	}
	if n := h.count(`SELECT count(*) FROM permission_models WHERE system_id = $1`, sys.ID); n != 2 {
		t.Fatalf("esperava 2 versões guardadas, há %d", n)
	}
}

func TestPublishModelRefusesInvalidModule(t *testing.T) {
	h := newHarness(t)
	k, _ := h.registerPets()
	r := h.publish(k.Value, "module x\n\nextend type system\n  relations\n    define ler [role#assignee]\n")
	h.mustCode(r, http.StatusBadRequest)
	var body struct {
		Error string `json:"error"`
		Linha int    `json:"linha"`
	}
	r.decode(t, &body)
	if body.Error != "modelo_invalido" || body.Linha != 5 {
		t.Fatalf("resposta = %s", r.Body)
	}
	h.mustCode(h.publish(k.Value, "module x\n\ntype pet\n  relations\n    define dono: [role#assignee]\n"), http.StatusBadRequest)
	if n := h.count(`SELECT count(*) FROM permission_models`); n != 0 {
		t.Fatal("modelos inválidos não podem ser guardados")
	}
}

func TestStoreIsCreatedWithTheModel(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()
	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	if h.storeOf(sys.ID) != "" {
		t.Fatal("sistema pendente não deveria ter store")
	}

	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	if h.storeOf(sys.ID) == "" {
		t.Fatal("a aprovação deveria criar o store")
	}
	// Relations from the system module exist in the store's model; an unknown
	// relation would make the check fail.
	got := h.checkRelations(sys.ID, sys.Route, "time-pets", "access", "pets_ler", "pets_excluir")
	if got["access"] || got["pets_ler"] {
		t.Fatalf("sem roles ninguém tem acesso: %v", got)
	}
}

func TestPublishCreatesStoreForSystemApprovedBefore(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	// A system approved before stores existed has none.
	old := h.storeOf(sys.ID)
	h.pool.Exec(context.Background(), `UPDATE systems SET fga_store_id = NULL WHERE id = $1`, sys.ID)
	_ = h.fga.DeleteStore(context.Background(), old)

	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	if h.storeOf(sys.ID) == "" {
		t.Fatal("a primeira publicação de um sistema aprovado deveria criar o store")
	}
	h.checkRelations(sys.ID, sys.Route, "time-pets", "pets_criar")
}

func TestRemovedPermissionLeavesRoles(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	k, sys := h.registerPets()
	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)

	var roleID string
	h.pool.QueryRow(ctx, `INSERT INTO roles (system_id, name) VALUES ($1, 'Operador') RETURNING id`, sys.ID).Scan(&roleID)
	h.pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission) VALUES ($1, 'pets_ler'), ($1, 'pets_excluir')`, roleID)
	h.pool.Exec(ctx, `INSERT INTO role_grants (role_id, group_name) VALUES ($1, 'veterinarios')`, roleID)
	store := h.storeOf(sys.ID)
	if err := h.fga.Write(ctx, store, []authz.Tuple{
		authz.RoleAccess(roleID, sys.Route),
		authz.RolePermission(roleID, "pets_ler", sys.Route),
		authz.RolePermission(roleID, "pets_excluir", sys.Route),
		authz.RoleGrant("veterinarios", roleID),
	}, nil); err != nil {
		t.Fatal(err)
	}
	if got := h.checkRelations(sys.ID, sys.Route, "veterinarios", "pets_excluir"); !got["pets_excluir"] {
		t.Fatal("antes da nova versão a role deveria ter pets_excluir")
	}

	r := h.publish(k.Value, petsModuleV2)
	h.mustCode(r, http.StatusOK)
	var res publishResult
	r.decode(t, &res)
	if !slices.Equal(res.AffectedRoles, []string{"Operador"}) {
		t.Fatalf("roles afetadas = %v", res.AffectedRoles)
	}
	if n := h.count(`SELECT count(*) FROM role_permissions WHERE role_id = $1 AND permission = 'pets_excluir'`, roleID); n != 0 {
		t.Fatal("a permissão removida deveria sair da role")
	}
	tuples, _ := h.fga.Read(ctx, store)
	for _, tp := range tuples {
		if tp.Relation == "pets_excluir" {
			t.Fatalf("a tupla da permissão removida deveria ter sido apagada: %v", tp)
		}
	}
	if got := h.checkRelations(sys.ID, sys.Route, "veterinarios", "pets_ler", "access"); !got["pets_ler"] || !got["access"] {
		t.Fatalf("as demais permissões continuam: %v", got)
	}
}

const petsClinicModule = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]

type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
`

// TestPublishModelWithRecordTypes: own types reach the store, while the
// general permissions stay the relations of system only.
func TestPublishModelWithRecordTypes(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	k, sys := h.registerPets()
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)

	r := h.publish(k.Value, petsClinicModule)
	h.mustCode(r, http.StatusOK)
	var res publishResult
	r.decode(t, &res)
	if !slices.Equal(res.Permissions, []string{"pets_criar", "pets_excluir", "pets_ler"}) {
		t.Fatalf("permissões gerais = %v", res.Permissions)
	}
	var v permissionsView
	h.call(http.MethodGet, "/api/systems/"+sys.ID+"/permissions", ana, nil).decode(t, &v)
	if len(v.Permissions) != 3 {
		t.Fatalf("a consulta só mostra permissões gerais: %+v", v)
	}

	store := h.storeOf(sys.ID)
	if err := h.fga.Write(ctx, store, []authz.Tuple{
		{User: "group:veterinarios#member", Relation: "member", Object: "clinic:centro"},
		{User: "clinic:centro", Relation: "clinic", Object: "pet:7"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := h.fga.BatchCheck(ctx, store, authz.User("sub-x"), "pet:7", []string{"editor"}, []authz.Tuple{authz.Membership("sub-x", "veterinarios")})
	if err != nil || !got["editor"] {
		t.Fatalf("membro da clínica deveria editar o pet: %v %v", got, err)
	}

	// Dropping a general permission still works with own types around.
	h.mustCode(h.publish(k.Value, strings.Replace(petsClinicModule, "    define pets_excluir: [role#assignee]\n", "", 1)), http.StatusOK)
	h.call(http.MethodGet, "/api/systems/"+sys.ID+"/permissions", ana, nil).decode(t, &v)
	if len(v.Permissions) != 2 || v.Version != 2 {
		t.Fatalf("depois de retirar pets_excluir: %+v", v)
	}
}

func TestPermissionsView(t *testing.T) {
	h := newHarness(t)
	k, sys := h.registerPets()
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)

	r := h.call(http.MethodGet, "/api/systems/"+sys.ID+"/permissions", bruno, nil)
	h.mustCode(r, http.StatusOK)
	var v permissionsView
	r.decode(t, &v)
	if v.Published || len(v.Permissions) != 0 || v.Permissions == nil {
		t.Fatalf("sem modelo = %+v", v)
	}

	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	h.call(http.MethodGet, "/api/systems/"+sys.ID+"/permissions", ana, nil).decode(t, &v)
	if !v.Published || v.Version != 1 || len(v.Permissions) != 3 || v.PublishedAt == nil || v.PublishedBy != "pipeline-pets" {
		t.Fatalf("com modelo = %+v", v)
	}
	h.mustCode(h.call(http.MethodGet, "/api/systems/"+sys.ID+"/permissions", carla, nil), http.StatusForbidden)
}

func countOf(list []string, v string) int {
	n := 0
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}
