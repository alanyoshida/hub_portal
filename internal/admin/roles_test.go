package admin

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

// livePets registers, publishes and approves the pets system, owned by
// time-pets (bruno's group).
func (h *harness) livePets() system {
	h.t.Helper()
	k, sys := h.registerPets()
	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	return sys
}

func (h *harness) access(who identity.Claims, sysID string) accessView {
	h.t.Helper()
	r := h.call(http.MethodGet, "/api/systems/"+sysID+"/access", who, nil)
	h.mustCode(r, http.StatusOK)
	var v accessView
	r.decode(h.t, &v)
	return v
}

func (h *harness) createRole(who identity.Claims, sysID, name string) roleView {
	h.t.Helper()
	r := h.call(http.MethodPost, "/api/systems/"+sysID+"/roles", who, map[string]string{"name": name, "description": "Equipe " + name})
	h.mustCode(r, http.StatusOK)
	var v accessView
	r.decode(h.t, &v)
	for _, role := range v.Roles {
		if role.Name == name {
			return role
		}
	}
	h.t.Fatalf("role %s não voltou na resposta: %s", name, r.Body)
	return roleView{}
}

func rolePath(sysID, roleID string) string { return "/api/systems/" + sysID + "/roles/" + roleID }

func TestRolesLifecycle(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	ctx := context.Background()

	op := h.createRole(bruno, sys.ID, "Operador")
	tuples, _ := h.fga.Read(ctx, h.storeOf(sys.ID))
	if !slices.Contains(tuples, authz.RoleAccess(op.ID, sys.Route)) {
		t.Fatalf("criar a role deveria gravar a tupla de acesso: %v", tuples)
	}

	h.mustCode(h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", bruno, map[string]string{"name": "operador"}), http.StatusConflict)
	h.mustCode(h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", bruno, map[string]string{"name": " "}), http.StatusBadRequest)

	h.mustCode(h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_ler", "pets_voar"}}), http.StatusBadRequest)
	r := h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_ler", "pets_criar"}})
	h.mustCode(r, http.StatusOK)
	v := h.access(bruno, sys.ID)
	if len(v.Roles) != 1 || !slices.Equal(v.Roles[0].Permissions, []string{"pets_criar", "pets_ler"}) {
		t.Fatalf("permissões da role = %+v", v.Roles)
	}

	r = h.call(http.MethodPatch, rolePath(sys.ID, op.ID), bruno, map[string]string{"name": "Operação"})
	h.mustCode(r, http.StatusOK)
	if v := h.access(ana, sys.ID); v.Roles[0].Name != "Operação" || !v.CanSync {
		t.Fatalf("renomear: %+v", v)
	}

	h.mustCode(h.call(http.MethodDelete, rolePath(sys.ID, op.ID), bruno, nil), http.StatusOK)
	if tuples, _ := h.fga.Read(ctx, h.storeOf(sys.ID)); len(tuples) != 0 {
		t.Fatalf("excluir a role deveria apagar todas as suas tuplas: %v", tuples)
	}
	h.mustCode(h.call(http.MethodDelete, rolePath(sys.ID, op.ID), bruno, nil), http.StatusNotFound)
}

func TestGrantGivesAccessAndRevokeTakesIt(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	op := h.createRole(bruno, sys.ID, "Operador")
	h.mustCode(h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_ler"}}), http.StatusOK)

	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", bruno, map[string]string{"group": "/veterinarios"}), http.StatusOK)
	got := h.checkRelations(sys.ID, sys.Route, "veterinarios", "access", "pets_ler", "pets_excluir")
	if !got["access"] || !got["pets_ler"] || got["pets_excluir"] {
		t.Fatalf("depois da concessão = %v", got)
	}
	if v := h.access(bruno, sys.ID); !slices.Equal(v.Roles[0].Groups, []string{"veterinarios"}) {
		t.Fatalf("grupos da role = %v", v.Roles[0].Groups)
	}

	h.mustCode(h.call(http.MethodDelete, rolePath(sys.ID, op.ID)+"/grants?group="+url.QueryEscape("veterinarios"), bruno, nil), http.StatusOK)
	if got := h.checkRelations(sys.ID, sys.Route, "veterinarios", "access", "pets_ler"); got["access"] || got["pets_ler"] {
		t.Fatalf("depois da retirada = %v", got)
	}
}

func TestGroupNamesWithSpacesWork(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	op := h.createRole(ana, sys.ID, "Visitante")
	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", ana, map[string]string{"group": "TI Atendimento: Turno#2"}), http.StatusOK)
	if got := h.checkRelations(sys.ID, sys.Route, "TI Atendimento: Turno#2", "access"); !got["access"] {
		t.Fatal("grupos com espaço e símbolos deveriam funcionar")
	}
}

func TestFailedOpenFGAWriteUndoesTheChange(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	auditBefore := h.count(`SELECT count(*) FROM audit_log`)
	h.srv.fga = authz.New(config.OpenFGA{URL: "http://127.0.0.1:1"}, &http.Client{Timeout: time.Second})

	r := h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", bruno, map[string]string{"name": "Operador"})
	if r.Code != http.StatusInternalServerError {
		t.Fatalf("esperava erro com o OpenFGA fora, veio %d", r.Code)
	}
	if n := h.count(`SELECT count(*) FROM roles`); n != 0 {
		t.Fatal("a role não pode ser gravada sem o reflexo no OpenFGA")
	}
	if n := h.count(`SELECT count(*) FROM audit_log`); n != auditBefore {
		t.Fatal("falha no OpenFGA não pode gerar auditoria")
	}
}

func TestAccessManagementPermissions(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	agenda := h.insertSystem("Agenda", "agenda", "approved", "time-agenda")
	_, pending := func() (issuedKey, system) {
		k := h.issueKey("outro")
		b := petsRegistration()
		b["route"] = "pendente"
		var s system
		r := h.register(k.Value, b)
		h.mustCode(r, http.StatusCreated)
		r.decode(t, &s)
		return k, s
	}()

	h.mustCode(h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", ana, map[string]string{"name": "A"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", bruno, map[string]string{"name": "B"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/systems/"+agenda+"/roles", bruno, map[string]string{"name": "C"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodPost, "/api/systems/"+sys.ID+"/roles", carla, map[string]string{"name": "D"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodGet, "/api/systems/"+sys.ID+"/access", carla, nil), http.StatusForbidden)
	h.mustCode(h.call(http.MethodPost, "/api/systems/"+pending.ID+"/roles", ana, map[string]string{"name": "E"}), http.StatusConflict)
	if n := h.count(`SELECT count(*) FROM roles`); n != 2 {
		t.Fatalf("só as duas operações permitidas deveriam criar roles, há %d", n)
	}
}

func TestSyncRebuildsTheMirror(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	sys := h.livePets()
	op := h.createRole(bruno, sys.ID, "Operador")
	h.mustCode(h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_ler"}}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", bruno, map[string]string{"group": "veterinarios"}), http.StatusOK)

	store := h.storeOf(sys.ID)
	stray := authz.RoleGrant("intrusos", op.ID)
	h.fga.Write(ctx, store, []authz.Tuple{stray}, []authz.Tuple{authz.RolePermission(op.ID, "pets_ler", sys.Route)})

	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/authz-sync", bruno, nil), http.StatusForbidden)
	r := h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/authz-sync", ana, nil)
	h.mustCode(r, http.StatusOK)
	var res syncResult
	r.decode(t, &res)
	if res.Added != 1 || res.Removed != 1 {
		t.Fatalf("reconstrução = %+v", res)
	}
	tuples, _ := h.fga.Read(ctx, store)
	if slices.Contains(tuples, stray) || !slices.Contains(tuples, authz.RolePermission(op.ID, "pets_ler", sys.Route)) {
		t.Fatalf("o espelho deveria refletir só o Hub: %v", tuples)
	}

	h.fga.Write(ctx, store, nil, []authz.Tuple{authz.RoleGrant("veterinarios", op.ID)})
	all, err := h.srv.SyncAll(ctx)
	if err != nil || len(all) != 1 || all[0].Added != 1 {
		t.Fatalf("SyncAll = %+v %v", all, err)
	}
	entries, _ := h.pool.Query(ctx, `SELECT actor_kind FROM audit_log WHERE action = 'reconstruir_espelho' ORDER BY id`)
	defer entries.Close()
	var kinds []string
	for entries.Next() {
		var k string
		entries.Scan(&k)
		kinds = append(kinds, k)
	}
	if strings.Join(kinds, ",") != "pessoa,operacao" {
		t.Fatalf("autores das reconstruções = %v", kinds)
	}
}

func TestAccessChangesAreAudited(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	op := h.createRole(bruno, sys.ID, "Operador")
	h.mustCode(h.call(http.MethodPatch, rolePath(sys.ID, op.ID), bruno, map[string]string{"description": "Atende o balcão"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_ler"}}), http.StatusOK)
	h.mustCode(h.call(http.MethodPut, rolePath(sys.ID, op.ID)+"/permissions", bruno, map[string]any{"permissions": []string{"pets_voar"}}), http.StatusBadRequest)
	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", bruno, map[string]string{"group": "veterinarios"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", bruno, map[string]string{"group": "veterinarios"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, rolePath(sys.ID, op.ID)+"/grants", carla, map[string]string{"group": "x"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodDelete, rolePath(sys.ID, op.ID)+"/grants?group=veterinarios", bruno, nil), http.StatusOK)
	h.mustCode(h.call(http.MethodDelete, rolePath(sys.ID, op.ID), bruno, nil), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/authz-sync", ana, nil), http.StatusOK)

	got := h.auditActions(sys.ID)
	want := []string{"registrar", "publicar_modelo", "aprovar", "criar_role", "renomear_role", "alterar_permissoes_role", "conceder_role", "retirar_role", "excluir_role", "reconstruir_espelho"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("auditoria = %v\nesperava %v", got, want)
	}
}

// TestSyncKeepsSystemTuples: the rebuild only manages role and system tuples;
// what the system wrote on its own types survives.
func TestSyncKeepsSystemTuples(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	k, sys := h.registerPets()
	h.mustCode(h.publish(k.Value, petsClinicModule), http.StatusOK)
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	op := h.createRole(bruno, sys.ID, "Operador")

	store := h.storeOf(sys.ID)
	own := []authz.Tuple{
		{User: "clinic:centro", Relation: "clinic", Object: "pet:7"},
		{User: "group:veterinarios#member", Relation: "member", Object: "clinic:centro"},
	}
	stray := authz.RoleGrant("intrusos", op.ID)
	if err := h.fga.Write(ctx, store, append([]authz.Tuple{stray}, own...), nil); err != nil {
		t.Fatal(err)
	}

	r := h.call(http.MethodPost, "/api/admin/systems/"+sys.ID+"/authz-sync", ana, nil)
	h.mustCode(r, http.StatusOK)
	var res syncResult
	r.decode(t, &res)
	if res.Removed != 1 {
		t.Fatalf("só a concessão estranha deveria sair: %+v", res)
	}
	tuples, _ := h.fga.Read(ctx, store)
	if slices.Contains(tuples, stray) {
		t.Fatal("a concessão estranha deveria ter sido apagada")
	}
	for _, tp := range own {
		if !slices.Contains(tuples, tp) {
			t.Fatalf("a relação do sistema %v deveria continuar: %v", tp, tuples)
		}
	}
}
