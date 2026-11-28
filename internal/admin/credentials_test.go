package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type issuedCredential struct {
	runtimeCredential
	Value string `json:"value"`
}

func credentialsPath(sysID string) string { return "/api/systems/" + sysID + "/credentials" }

func TestOwnerIssuesCredentialShownOnce(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()

	r := h.call(http.MethodPost, credentialsPath(sys.ID), bruno, map[string]string{"name": "pod cadastro-pets"})
	h.mustCode(r, http.StatusCreated)
	var c issuedCredential
	r.decode(t, &c)
	if !strings.HasPrefix(c.Value, CredentialPrefix) || len(c.Value) < 40 || c.Name != "pod cadastro-pets" || c.CreatedByName != "Bruno Dono" {
		t.Fatalf("emissão inesperada: %+v", c)
	}

	r = h.call(http.MethodGet, credentialsPath(sys.ID), bruno, nil)
	h.mustCode(r, http.StatusOK)
	if strings.Contains(string(r.Body), c.Value) || strings.Contains(string(r.Body), `"value"`) {
		t.Fatal("a lista não pode trazer o valor")
	}
	var list struct {
		Credentials []runtimeCredential `json:"credentials"`
	}
	r.decode(t, &list)
	if len(list.Credentials) != 1 || list.Credentials[0].ID != c.ID {
		t.Fatalf("lista = %+v", list)
	}
	if n := h.count(`SELECT count(*) FROM runtime_credentials WHERE credential_hash = $1`, hashKey(c.Value)); n != 1 {
		t.Fatal("a credencial deveria estar guardada como hash")
	}

	// The audit entry names the credential, never its value.
	var after []byte
	h.pool.QueryRow(t.Context(), `SELECT after FROM audit_log WHERE action = 'emitir_credencial' AND system_id = $1`, sys.ID).Scan(&after)
	var a map[string]any
	if err := json.Unmarshal(after, &a); err != nil || a["name"] != "pod cadastro-pets" || strings.Contains(string(after), c.Value) {
		t.Fatalf("auditoria da emissão = %s", after)
	}
}

func TestRevokeCredential(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	var c issuedCredential
	h.call(http.MethodPost, credentialsPath(sys.ID), ana, map[string]string{"name": "pod"}).decode(t, &c)

	path := credentialsPath(sys.ID) + "/" + c.ID + "/revoke"
	h.mustCode(h.call(http.MethodPost, path, carla, nil), http.StatusForbidden)
	r := h.call(http.MethodPost, path, bruno, nil)
	h.mustCode(r, http.StatusOK)
	var after runtimeCredential
	r.decode(t, &after)
	if after.RevokedAt == nil || after.RevokedByName == nil || *after.RevokedByName != "Bruno Dono" {
		t.Fatalf("revogação = %+v", after)
	}
	h.mustCode(h.call(http.MethodPost, path, bruno, nil), http.StatusConflict)
	if got := h.auditActions(sys.ID); countOf(got, "revogar_credencial") != 1 || countOf(got, "emitir_credencial") != 1 {
		t.Fatalf("auditoria = %v", got)
	}

	// A credential of another system is not found through this one.
	other := h.insertSystem("Agenda", "agenda", statusApproved, "time-pets")
	h.mustCode(h.call(http.MethodPost, credentialsPath(other)+"/"+c.ID+"/revoke", ana, nil), http.StatusNotFound)
}

func TestCredentialsNeedAdminOrOwner(t *testing.T) {
	h := newHarness(t)
	sys := h.livePets()
	h.mustCode(h.call(http.MethodPost, credentialsPath(sys.ID), carla, map[string]string{"name": "x"}), http.StatusForbidden)
	h.mustCode(h.call(http.MethodGet, credentialsPath(sys.ID), carla, nil), http.StatusForbidden)
	h.mustCode(h.call(http.MethodPost, credentialsPath(sys.ID), ana, map[string]string{"name": " "}), http.StatusBadRequest)
	if n := h.count(`SELECT count(*) FROM runtime_credentials`); n != 0 {
		t.Fatal("nada deveria ter sido emitido")
	}
}
