//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

type sysResp struct {
	ID         string  `json:"id"`
	Route      string  `json:"route"`
	Status     string  `json:"status"`
	OwnerGroup *string `json:"owner_group"`
}

// TestMainPath walks the whole first stage: an admin issues a key, the
// pipeline registers its system, the admin approves it naming the owner
// group, and from then on the owner sees the card while others do not.
func TestMainPath(t *testing.T) {
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	key := admin.issueKey("pipeline-e2e-fluxo")

	body, _ := json.Marshal(map[string]string{
		"name":             "Prontuário",
		"description":      "Prontuário dos atendimentos.",
		"route":            "prontuario-e2e",
		"internal_address": "prontuario.clinica.svc:8080",
	})
	req, _ := http.NewRequest(http.MethodPut, hubURL()+"/api/registration/system", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var sys sysResp
	json.NewDecoder(resp.Body).Decode(&sys)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || sys.Status != "pending" {
		t.Fatalf("registro pelo pipeline: esperava 201 pendente, veio %d %+v", resp.StatusCode, sys)
	}

	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	if routes := launcherRoutes(t, owner); contains(routes, "prontuario-e2e") {
		t.Fatal("sistema pendente não pode aparecer para ninguém")
	}

	code, out := admin.send(http.MethodPost, "/api/admin/systems/"+sys.ID+"/approve", map[string]string{"owner_group": "time-pets"})
	if code != http.StatusOK {
		t.Fatalf("aprovação: esperava 200, veio %d: %s", code, out)
	}

	if routes := launcherRoutes(t, owner); contains(routes, "prontuario-e2e") {
		t.Fatalf("ser dono não faz o card aparecer, viu %v", routes)
	}
	user := newBrowser(t)
	user.login("/", "carla.usuaria").Body.Close()
	if routes := launcherRoutes(t, user); contains(routes, "prontuario-e2e") {
		t.Fatalf("sem role o card não aparece, viu %v", routes)
	}
	code, out = owner.send(http.MethodPost, "/api/systems/"+sys.ID+"/roles", map[string]string{"name": "Atendimento"})
	var access struct {
		Roles []struct {
			ID string `json:"id"`
		} `json:"roles"`
	}
	json.Unmarshal(out, &access)
	if code != http.StatusOK || len(access.Roles) != 1 {
		t.Fatalf("o dono deveria criar a role: %d %s", code, out)
	}
	code, out = owner.send(http.MethodPost, "/api/systems/"+sys.ID+"/roles/"+access.Roles[0].ID+"/grants", map[string]string{"group": "veterinarios"})
	if code != http.StatusOK {
		t.Fatalf("o dono deveria conceder a role: %d %s", code, out)
	}
	if routes := launcherRoutes(t, user); !contains(routes, "prontuario-e2e") {
		t.Fatalf("com a role concedida ao grupo o card aparece, viu %v", routes)
	}

	var audit struct {
		Entries []struct {
			Action string `json:"action"`
		} `json:"entries"`
	}
	code, out = admin.send(http.MethodGet, "/api/admin/audit?system_id="+sys.ID, nil)
	json.Unmarshal(out, &audit)
	if code != http.StatusOK || len(audit.Entries) != 4 || audit.Entries[2].Action != "aprovar" || audit.Entries[3].Action != "registrar" {
		t.Fatalf("auditoria do sistema inesperada (%d): %s", code, out)
	}
}

func launcherRoutes(t *testing.T, b *browser) []string {
	t.Helper()
	var body struct {
		Systems []struct {
			Route string `json:"route"`
		} `json:"systems"`
	}
	if code := b.getJSON("/api/launcher", &body); code != http.StatusOK {
		t.Fatalf("tela inicial: esperava 200, veio %d", code)
	}
	routes := []string{}
	for _, s := range body.Systems {
		routes = append(routes, s.Route)
	}
	return routes
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
