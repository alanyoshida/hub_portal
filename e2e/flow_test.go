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

	if routes := launcherRoutes(t, owner); !contains(routes, "prontuario-e2e") {
		t.Fatalf("o dono deveria ver o card depois da aprovação, viu %v", routes)
	}
	if routes := launcherRoutes(t, admin); !contains(routes, "prontuario-e2e") {
		t.Fatalf("o admin deveria ver o card, viu %v", routes)
	}
	user := newBrowser(t)
	user.login("/", "carla.usuaria").Body.Close()
	if routes := launcherRoutes(t, user); len(routes) != 0 {
		t.Fatalf("usuário comum não vê sistemas nesta etapa, viu %v", routes)
	}

	var audit struct {
		Entries []struct {
			Action string `json:"action"`
		} `json:"entries"`
	}
	code, out = admin.send(http.MethodGet, "/api/admin/audit?system_id="+sys.ID, nil)
	json.Unmarshal(out, &audit)
	if code != http.StatusOK || len(audit.Entries) != 2 || audit.Entries[0].Action != "aprovar" || audit.Entries[1].Action != "registrar" {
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
