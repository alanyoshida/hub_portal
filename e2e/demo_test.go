//go:build e2e && demo

package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// TestDemoSeed fills a fresh kind cluster (make kind-up, make kind-example)
// with the demonstration data used for the site's screenshots: systems in
// every state, roles granted to the realm's groups, registration keys,
// a runtime credential and notifications. The systems other than
// cadastro-pets are demonstration records only; nothing runs behind them.
//
//	./scripts/screenshots.sh   (port-forwards the cluster and runs this)
func TestDemoSeed(t *testing.T) {
	requireExample(t)
	authzURL := envOr("HUB_E2E_AUTHZ_URL", "")
	if authzURL == "" {
		t.Skip("HUB_E2E_AUTHZ_URL não definido (scripts/screenshots.sh)")
	}
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()

	// The example, through its own pipeline, with a credential in its Secret.
	pets := examplePets(t, admin)
	cred := issueCredential(t, owner, pets.ID, "producao")
	secret := kubectl(t, "", "-n", "pets", "create", "secret", "generic", "cadastro-pets-hub",
		"--from-literal=runtime-credential="+cred.Value, "--dry-run=client", "-o", "yaml")
	kubectl(t, secret, "apply", "-f", "-")
	kubectl(t, "", "-n", "pets", "rollout", "restart", "deploy/cadastro-pets")
	kubectl(t, "", "-n", "pets", "rollout", "status", "deploy/cadastro-pets", "--timeout=150s")
	role(t, owner, pets.ID, "Atendimento", "Recepção e consultas: ver, cadastrar e editar pets.",
		[]string{"pets_ler", "pets_criar", "pets_editar"}, "veterinarios")
	role(t, owner, pets.ID, "Coordenação", "Tudo do atendimento, mais excluir cadastros.",
		[]string{"pets_ler", "pets_criar", "pets_editar", "pets_excluir"}, "time-pets")

	agenda := register(t, admin, demoSystem{
		Name: "Agenda Clínica", Route: "agenda", Address: "agenda.agenda.svc.cluster.local:8000",
		Description: "Consultas e retornos das clínicas, por profissional e por sala.",
		Permissions: []string{"agenda_ver", "agenda_marcar", "agenda_cancelar"},
	})
	approve(t, admin, agenda, "time-pets")
	role(t, owner, agenda, "Recepção", "Ver a agenda, marcar e cancelar consultas.",
		[]string{"agenda_ver", "agenda_marcar", "agenda_cancelar"}, "veterinarios")

	prontuario := register(t, admin, demoSystem{
		Name: "Prontuário Veterinário", Route: "prontuario", Address: "prontuario.clinica.svc.cluster.local:8080",
		Description: "Histórico clínico, vacinas e exames de cada pet atendido.",
		Permissions: []string{"prontuario_ler", "prontuario_escrever"},
	})
	approve(t, admin, prontuario, "time-pets")
	role(t, owner, prontuario, "Equipe clínica", "Ler e registrar atendimentos.",
		[]string{"prontuario_ler", "prontuario_escrever"}, "veterinarios")

	legado := register(t, admin, demoSystem{
		Name: "Carteira de Vacinas (antiga)", Route: "vacinas-legado", Address: "vacinas.legado.svc.cluster.local:8080",
		Description: "Substituída pelo Prontuário Veterinário.",
	})
	approve(t, admin, legado, "time-pets")
	if code, out := admin.send(http.MethodPost, "/api/admin/systems/"+legado+"/disable", nil); code != http.StatusOK {
		t.Fatalf("desativar: %d %s", code, out)
	}

	faturamento := register(t, admin, demoSystem{
		Name: "Faturamento", Route: "faturamento", Address: "faturamento.financeiro.svc.cluster.local:8080",
		Description: "Notas e cobranças das clínicas.",
	})
	if code, out := admin.send(http.MethodPost, "/api/admin/systems/"+faturamento+"/refuse",
		map[string]string{"reason": "A rota faturamento é do sistema financeiro corporativo. Registre como faturamento-clinicas."}); code != http.StatusOK {
		t.Fatalf("recusar: %d %s", code, out)
	}
	register(t, admin, demoSystem{
		Name: "Estoque da Farmácia", Route: "estoque", Address: "estoque.farmacia.svc.cluster.local:8080",
		Description: "Entrada e saída de medicamentos, com lote e validade.",
	})
	register(t, admin, demoSystem{
		Name: "Escala de Plantões", Route: "plantoes", Address: "plantoes.clinica.svc.cluster.local:8080",
		Description: "Plantões de fim de semana e feriados das equipes.",
	})

	// A key issued and revoked, for the keys page.
	code, out := admin.send(http.MethodPost, "/api/admin/registration-keys", map[string]string{"name": "pipeline-teste-carga"})
	if code != http.StatusCreated {
		t.Fatalf("emitir chave: %d %s", code, out)
	}
	var key struct {
		ID string `json:"id"`
	}
	json.Unmarshal(out, &key)
	if code, out := admin.send(http.MethodPost, "/api/admin/registration-keys/"+key.ID+"/revoke", nil); code != http.StatusOK {
		t.Fatalf("revogar chave: %d %s", code, out)
	}

	notify(t, admin, map[string]any{
		"title": "Manutenção programada no sábado", "audience": "all",
		"body": "O Hub e os sistemas ficam fora do ar no sábado, das 22h às 23h, para atualização.",
	})
	notify(t, admin, map[string]any{
		"title": "Novo protocolo de vacinas", "audience": "groups", "groups": []string{"veterinarios"}, "urgent": true,
		"body": "A partir de segunda, a V10 passa a ter reforço anual. Confira no Prontuário antes de agendar.",
		"link": "/prontuario/",
	})

	// The example system notifies carla through the internal API.
	carla := newBrowser(t)
	carla.login("/", "carla.usuaria").Body.Close()
	var me struct {
		Subject string `json:"subject"`
	}
	carla.getJSON("/api/me", &me)
	body, _ := json.Marshal(map[string]any{
		"title": "Rex precisa da vacina anual", "audience": "people", "subjects": []string{me.Subject},
		"body": "A última dose foi há 11 meses. Marque o retorno com o tutor.", "link": "/cadastro-pets/",
	})
	req, _ := http.NewRequest(http.MethodPost, authzURL+"/_hub/notifications", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+cred.Value)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("notificação do sistema: %d", resp.StatusCode)
	}
}

type demoSystem struct {
	Name, Route, Address, Description string
	Permissions                       []string
}

// register issues a key, registers the system with it and publishes a model
// with the given permissions, as a pipeline would. It returns the system id.
func register(t *testing.T, admin *browser, s demoSystem) string {
	t.Helper()
	code, out := admin.send(http.MethodPost, "/api/admin/registration-keys", map[string]string{"name": "pipeline-" + s.Route})
	if code != http.StatusCreated {
		t.Fatalf("emitir chave: %d %s", code, out)
	}
	var key struct {
		Value string `json:"value"`
	}
	json.Unmarshal(out, &key)
	put := func(path string, v any) []byte {
		body, _ := json.Marshal(v)
		req, _ := http.NewRequest(http.MethodPut, hubURL()+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key.Value)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out := readAll(resp)
		if resp.StatusCode >= 300 {
			t.Fatalf("PUT %s: %d %s", path, resp.StatusCode, out)
		}
		return []byte(out)
	}
	var sys struct {
		ID string `json:"id"`
	}
	json.Unmarshal(put("/api/registration/system", map[string]string{
		"name": s.Name, "route": s.Route, "internal_address": s.Address, "description": s.Description,
	}), &sys)
	if len(s.Permissions) > 0 {
		module := "module " + s.Route + "\n\nextend type system\n  relations\n"
		for _, p := range s.Permissions {
			module += "    define " + p + ": [role#assignee]\n"
		}
		put("/api/registration/system/permissions", map[string]string{"module": module})
	}
	return sys.ID
}

func approve(t *testing.T, admin *browser, id, owner string) {
	t.Helper()
	if code, out := admin.send(http.MethodPost, "/api/admin/systems/"+id+"/approve", map[string]string{"owner_group": owner}); code != http.StatusOK {
		t.Fatalf("aprovar: %d %s", code, out)
	}
}

// role creates a role with its permissions and grants it to a group.
func role(t *testing.T, owner *browser, sysID, name, description string, perms []string, group string) {
	t.Helper()
	code, out := owner.send(http.MethodPost, "/api/systems/"+sysID+"/roles", map[string]string{"name": name, "description": description})
	if code != http.StatusOK {
		t.Fatalf("criar role %s: %d %s", name, code, out)
	}
	var access accessInfo
	json.Unmarshal(out, &access)
	id := ""
	for _, r := range access.Roles {
		if r.Name == name {
			id = r.ID
		}
	}
	base := "/api/systems/" + sysID + "/roles/" + id
	if code, out := owner.send(http.MethodPut, base+"/permissions", map[string]any{"permissions": perms}); code != http.StatusOK {
		t.Fatalf("permissões da role %s: %d %s", name, code, out)
	}
	if code, out := owner.send(http.MethodPost, base+"/grants", map[string]string{"group": group}); code != http.StatusOK {
		t.Fatalf("conceder role %s: %d %s", name, code, out)
	}
}

func notify(t *testing.T, admin *browser, body map[string]any) {
	t.Helper()
	if code, out := admin.send(http.MethodPost, "/api/admin/notifications", body); code != http.StatusCreated {
		t.Fatalf("notificação: %d %s", code, out)
	}
}
