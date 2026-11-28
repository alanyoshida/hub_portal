package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

type issuedKey struct {
	registrationKey
	Value string `json:"value"`
}

func (h *harness) issueKey(name string) issuedKey {
	h.t.Helper()
	r := h.call(http.MethodPost, "/api/admin/registration-keys", ana, map[string]string{"name": name})
	h.mustCode(r, http.StatusCreated)
	var k issuedKey
	r.decode(h.t, &k)
	return k
}

func (h *harness) listKeys() []registrationKey {
	h.t.Helper()
	r := h.call(http.MethodGet, "/api/admin/registration-keys", ana, nil)
	h.mustCode(r, http.StatusOK)
	var body struct {
		Keys []registrationKey `json:"keys"`
	}
	r.decode(h.t, &body)
	return body.Keys
}

func TestIssueKeyShowsValueOnlyOnce(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline-pets")

	if !strings.HasPrefix(k.Value, keyPrefix) || len(k.Value) < 40 || k.Name != "pipeline-pets" || k.ID == "" {
		t.Fatalf("emissão inesperada: %+v", k)
	}

	keys := h.listKeys()
	if len(keys) != 1 || keys[0].ID != k.ID || keys[0].CreatedByName != "Ana Admin" || keys[0].RevokedAt != nil {
		t.Fatalf("lista de chaves inesperada: %+v", keys)
	}
	r := h.call(http.MethodGet, "/api/admin/registration-keys", ana, nil)
	if strings.Contains(string(r.Body), k.Value) || strings.Contains(string(r.Body), `"value"`) {
		t.Fatal("consultas posteriores não podem devolver o valor da chave")
	}
	if n := h.count(`SELECT count(*) FROM registration_keys WHERE key_hash = $1`, hashKey(k.Value)); n != 1 {
		t.Fatal("a chave deveria estar guardada como hash")
	}
	if n := h.count(`SELECT count(*) FROM registration_keys WHERE key_hash = $1 OR name = $2`, []byte(k.Value), k.Value); n != 0 {
		t.Fatal("o valor não pode ser guardado em claro")
	}
}

func TestIssueKeyIsAuditedWithoutItsValue(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline-pets")

	entries, err := audit.Query(context.Background(), h.pool, audit.Filter{})
	if err != nil || len(entries) != 1 {
		t.Fatalf("esperava um registro de auditoria, veio %d (%v)", len(entries), err)
	}
	e := entries[0]
	if e.Action != "emitir_chave" || e.TargetID != k.ID || e.ActorID != ana.Subject {
		t.Fatalf("registro inesperado: %+v", e)
	}
	if !strings.Contains(string(e.After), "pipeline-pets") {
		t.Errorf("o registro deveria trazer o nome da chave: %s", e.After)
	}
	var all string
	_ = h.pool.QueryRow(context.Background(), `SELECT string_agg(coalesce(before::text,'') || coalesce(after::text,''), '') FROM audit_log`).Scan(&all)
	if strings.Contains(all, k.Value) || strings.Contains(all, k.Value[len(keyPrefix):]) {
		t.Fatal("o valor da chave não pode chegar à auditoria")
	}
}

func TestIssueKeyValidatesName(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", ana, map[string]string{"name": "  "}), http.StatusBadRequest)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", ana, []byte("{")), http.StatusBadRequest)
	if n := h.count(`SELECT count(*) FROM audit_log`); n != 0 {
		t.Fatal("operação recusada não pode gerar auditoria")
	}
}

func TestKeyOperationsAreAdminOnly(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline-pets")
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", carla, map[string]string{"name": "x"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodGet, "/api/admin/registration-keys", bruno, nil), http.StatusForbidden)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys/"+k.ID+"/revoke", carla, nil), http.StatusForbidden)
	if n := h.count(`SELECT count(*) FROM registration_keys`); n != 1 {
		t.Fatal("operações recusadas não podem criar chaves")
	}
}

// callWithKey runs the registration-key check in front of a handler that
// reports which key it saw.
func (h *harness) callWithKey(value string) (int, keyHolder) {
	var seen keyHolder
	handler := h.srv.requireRegistrationKey(func(w http.ResponseWriter, r *http.Request) {
		seen = keyHolderFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPut, "/api/registration/system", nil)
	if value != "" {
		req.Header.Set("Authorization", "Bearer "+value)
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec.Code, seen
}

func TestRevokedKeyIsRefusedAndSystemKeepsItsState(t *testing.T) {
	h := newHarness(t)
	k := h.issueKey("pipeline-pets")
	sys := h.insertSystem("Pets", "pets", "approved", "time-pets")
	if _, err := h.pool.Exec(context.Background(), `UPDATE registration_keys SET system_id = $1 WHERE id = $2`, sys, k.ID); err != nil {
		t.Fatal(err)
	}

	code, seen := h.callWithKey(k.Value)
	if code != http.StatusNoContent || seen.ID != k.ID || seen.SystemID == nil || *seen.SystemID != sys {
		t.Fatalf("chave válida deveria ser aceita e identificada, veio %d %+v", code, seen)
	}

	r := h.call(http.MethodPost, "/api/admin/registration-keys/"+k.ID+"/revoke", ana, nil)
	h.mustCode(r, http.StatusOK)
	if code, _ := h.callWithKey(k.Value); code != http.StatusUnauthorized {
		t.Fatalf("chave revogada deveria ser recusada com 401, veio %d", code)
	}
	if n := h.count(`SELECT count(*) FROM systems WHERE id = $1 AND status = 'approved'`, sys); n != 1 {
		t.Fatal("revogar a chave não pode mudar o estado do sistema")
	}

	keys := h.listKeys()
	if keys[0].RevokedAt == nil || keys[0].System == nil || keys[0].System.Route != "pets" {
		t.Fatalf("lista deveria mostrar a chave revogada e o sistema ligado: %+v", keys[0])
	}
	entries, _ := audit.Query(context.Background(), h.pool, audit.Filter{SystemID: sys})
	if len(entries) != 1 || entries[0].Action != "revogar_chave" {
		t.Fatalf("revogação deveria ser auditada e ligada ao sistema: %+v", entries)
	}

	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys/"+k.ID+"/revoke", ana, nil), http.StatusConflict)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys/00000000-0000-0000-0000-000000000000/revoke", ana, nil), http.StatusNotFound)
}

func TestUnknownOrMissingKeyIsRefused(t *testing.T) {
	h := newHarness(t)
	for _, v := range []string{"", "hubk_inexistente", "qualquer-coisa"} {
		if code, _ := h.callWithKey(v); code != http.StatusUnauthorized {
			t.Errorf("chave %q: esperava 401, veio %d", v, code)
		}
	}
}

func TestKeyForExistingSystem(t *testing.T) {
	h := newHarness(t)
	old, sys := h.registerPets()
	h.mustCode(h.approve(sys.ID, "time-pets"), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys/"+old.ID+"/revoke", ana, nil), http.StatusOK)

	r := h.call(http.MethodPost, "/api/admin/registration-keys", ana, map[string]string{"name": "pipeline-pets-2", "system_id": sys.ID})
	h.mustCode(r, http.StatusCreated)
	var k issuedKey
	r.decode(t, &k)
	if k.Value == "" || k.System == nil || k.System.ID != sys.ID {
		t.Fatalf("a chave deveria nascer ligada ao sistema: %+v", k)
	}

	update := petsRegistration()
	update["description"] = "Atualizado com a chave nova"
	h.mustCode(h.register(k.Value, update), http.StatusOK)
	h.mustCode(h.publish(k.Value, petsModuleV1), http.StatusOK)
	other := petsRegistration()
	other["route"] = "outro"
	h.mustCode(h.register(k.Value, other), http.StatusForbidden)

	r = h.call(http.MethodGet, "/api/admin/registration-keys", ana, nil)
	if strings.Contains(string(r.Body), k.Value) {
		t.Fatal("o valor só aparece na emissão")
	}
	entries, _ := audit.Query(context.Background(), h.pool, audit.Filter{SystemID: sys.ID})
	found := false
	for _, e := range entries {
		found = found || (e.Action == "emitir_chave" && e.TargetID == k.ID)
	}
	if !found {
		t.Fatal("a emissão ligada ao sistema deveria aparecer na auditoria do sistema")
	}

	k2 := h.issueKey("outro")
	b := petsRegistration()
	b["route"] = "recusado"
	var refused system
	h.register(k2.Value, b).decode(t, &refused)
	h.mustCode(h.call(http.MethodPost, "/api/admin/systems/"+refused.ID+"/refuse", ana, map[string]string{"reason": "teste"}), http.StatusOK)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", ana, map[string]string{"name": "x", "system_id": refused.ID}), http.StatusConflict)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", ana, map[string]string{"name": "x", "system_id": "00000000-0000-0000-0000-000000000000"}), http.StatusNotFound)
	h.mustCode(h.call(http.MethodPost, "/api/admin/registration-keys", bruno, map[string]string{"name": "x", "system_id": sys.ID}), http.StatusForbidden)
}
