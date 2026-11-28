//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type sysInfo struct {
	ID     string `json:"id"`
	Route  string `json:"route"`
	Status string `json:"status"`
}

// examplePets makes sure cadastro-pets is registered, published and approved
// in the Hub, using its own pipeline script, and returns its id. It works on a
// fresh cluster and on one where an earlier run already registered it.
func examplePets(t *testing.T, admin *browser) sysInfo {
	t.Helper()
	var list struct {
		Systems []sysInfo `json:"systems"`
	}
	admin.getJSON("/api/admin/systems", &list)
	var existing *sysInfo
	for i, s := range list.Systems {
		if s.Route == "cadastro-pets" && s.Status != "refused" {
			existing = &list.Systems[i]
		}
	}

	body := map[string]string{"name": "pipeline-cadastro-pets-e2e"}
	if existing != nil {
		body["system_id"] = existing.ID
	}
	code, out := admin.send(http.MethodPost, "/api/admin/registration-keys", body)
	if code != http.StatusCreated {
		t.Fatalf("emitir chave: %d %s", code, out)
	}
	var key struct {
		Value string `json:"value"`
	}
	json.Unmarshal(out, &key)

	for _, step := range []string{"register", "publish"} {
		cmd := exec.Command("bash", "../examples/cadastro-pets/hub/pipeline.sh", step)
		cmd.Env = append(os.Environ(), "HUB_URL="+hubURL(), "HUB_REGISTRATION_KEY="+key.Value)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("pipeline do exemplo (%s) falhou: %v\n%s", step, err, out)
		}
	}

	admin.getJSON("/api/admin/systems", &list)
	var sys sysInfo
	for _, s := range list.Systems {
		if s.Route == "cadastro-pets" && s.Status != "refused" {
			sys = s
		}
	}
	if existing == nil && sys.Status != "pending" {
		t.Fatalf("um sistema registrado pela primeira vez fica pendente, veio %+v", sys)
	}
	if sys.Status == "pending" {
		code, out := admin.send(http.MethodPost, "/api/admin/systems/"+sys.ID+"/approve", map[string]string{"owner_group": "time-pets"})
		if code != http.StatusOK {
			t.Fatalf("aprovar: %d %s", code, out)
		}
	}
	return sys
}

type accessInfo struct {
	Roles []struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Groups []string `json:"groups"`
	} `json:"roles"`
}

// grantAtendimento has the owner give veterinarios a role with pets_ler,
// pets_criar and pets_editar, creating the role when it does not exist yet.
func grantAtendimento(t *testing.T, owner *browser, sysID string) string {
	t.Helper()
	var access accessInfo
	owner.getJSON("/api/systems/"+sysID+"/access", &access)
	roleID := ""
	for _, r := range access.Roles {
		if r.Name == "Atendimento" {
			roleID = r.ID
		}
	}
	if roleID == "" {
		code, out := owner.send(http.MethodPost, "/api/systems/"+sysID+"/roles", map[string]string{"name": "Atendimento"})
		if code != http.StatusOK {
			t.Fatalf("criar role: %d %s", code, out)
		}
		json.Unmarshal(out, &access)
		for _, r := range access.Roles {
			if r.Name == "Atendimento" {
				roleID = r.ID
			}
		}
	}
	base := "/api/systems/" + sysID + "/roles/" + roleID
	if code, out := owner.send(http.MethodPut, base+"/permissions", map[string]any{"permissions": []string{"pets_ler", "pets_criar", "pets_editar"}}); code != http.StatusOK {
		t.Fatalf("permissões da role: %d %s", code, out)
	}
	if code, out := owner.send(http.MethodPost, base+"/grants", map[string]string{"group": "veterinarios"}); code != http.StatusOK {
		t.Fatalf("conceder role: %d %s", code, out)
	}
	return roleID
}

// waitForRoute waits until the gateway's catalog serves cadastro-pets, which
// takes up to a few seconds after approval. Until then the route still falls
// through to the Hub, which answers with its own page.
func waitForRoute(t *testing.T, b *browser) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		req, _ := http.NewRequest(http.MethodGet, hubURL()+"/cadastro-pets/api/pets", nil)
		req.Header.Set("Accept", "application/json")
		resp, err := b.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("o gateway não passou a rotear /cadastro-pets em 10 segundos")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func requireExample(t *testing.T) {
	if os.Getenv("HUB_E2E_EXAMPLE") == "" {
		t.Skip("HUB_E2E_EXAMPLE não definido: teste roda contra o cluster com o exemplo implantado (scripts/kind-check.sh)")
	}
}

func TestExampleSystemThroughTheHub(t *testing.T) {
	requireExample(t)
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	sys := examplePets(t, admin)

	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	exampleCredential(t, owner, sys.ID)
	grantAtendimento(t, owner, sys.ID)

	user := newBrowser(t)
	user.login("/", "carla.usuaria").Body.Close()
	if routes := launcherRoutes(t, user); !contains(routes, "cadastro-pets") {
		t.Fatalf("carla deveria ver o card do cadastro-pets, viu %v", routes)
	}
	waitForRoute(t, user)

	req, _ := http.NewRequest(http.MethodGet, hubURL()+"/cadastro-pets/", nil)
	req.Header.Set("Accept", "text/html")
	resp, err := user.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page := readAll(resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(page, "Carla Usuaria") || !strings.Contains(page, "<code>pets_criar</code>") || strings.Contains(page, "<code>pets_excluir</code>") {
		t.Fatalf("a página do sistema deveria mostrar carla e as permissões dela (%d):\n%s", resp.StatusCode, page)
	}
	if !strings.Contains(page, `<script src="/_hub/menu.js" defer data-hub-menu></script>`) {
		t.Fatalf("a página do sistema deveria trazer o menu do Hub:\n%s", page)
	}
	menu, err := user.c.Get(hubURL() + "/_hub/menu.js")
	if err != nil {
		t.Fatal(err)
	}
	if script := readAll(menu); menu.StatusCode != http.StatusOK || !strings.Contains(script, "attachShadow") {
		t.Fatalf("o gateway deveria servir o script do menu: %d", menu.StatusCode)
	}
	if _, out := user.send(http.MethodGet, "/cadastro-pets/api/pets", nil); strings.Contains(string(out), "menu.js") {
		t.Fatal("respostas de API não recebem o menu")
	}

	// carla is of veterinarios, which works at the Centro clinic.
	code, out := user.send(http.MethodPost, "/cadastro-pets/api/pets", map[string]string{"nome": "Toby", "especie": "cão", "clinica": "centro"})
	if code != http.StatusCreated {
		t.Fatalf("com pets_criar o sistema aceita o cadastro na clínica dela: %d %s", code, out)
	}
	var created struct {
		ID int `json:"id"`
	}
	json.Unmarshal(out, &created)
	if code, out := user.send(http.MethodPost, "/cadastro-pets/api/pets", map[string]string{"nome": "Nina", "especie": "gata", "clinica": "norte"}); code != http.StatusForbidden || !strings.Contains(string(out), "fora_da_clinica") {
		t.Fatalf("cadastro em outra clínica deveria ser recusado: %d %s", code, out)
	}
	if code, out := user.send(http.MethodPatch, "/cadastro-pets/api/pets/"+itoa(created.ID), map[string]string{"nome": "Toby II"}); code != http.StatusOK {
		t.Fatalf("carla edita o pet da clínica dela: %d %s", code, out)
	}
	// Mia (id 2) is of the Norte clinic.
	if code, out := user.send(http.MethodPatch, "/cadastro-pets/api/pets/2", map[string]string{"nome": "Mia II"}); code != http.StatusForbidden || !strings.Contains(string(out), "fora_da_clinica") {
		t.Fatalf("pet de outra clínica deveria ser recusado: %d %s", code, out)
	}
	code, out = user.send(http.MethodDelete, "/cadastro-pets/api/pets/"+itoa(created.ID), nil)
	if code != http.StatusForbidden || !strings.Contains(string(out), "pets_excluir") {
		t.Fatalf("sem pets_excluir o próprio sistema recusa: %d %s", code, out)
	}
}

func TestExampleRefusalsAndRevocation(t *testing.T) {
	requireExample(t)
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	sys := examplePets(t, admin)
	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	exampleCredential(t, owner, sys.ID)
	roleID := grantAtendimento(t, owner, sys.ID)

	refusals := func() int {
		var page struct {
			Entries []struct {
				Action string `json:"action"`
			} `json:"entries"`
		}
		admin.getJSON("/api/admin/audit?limit=200&actor=Ana+Admin&system_id="+sys.ID, &page)
		n := 0
		for _, e := range page.Entries {
			if e.Action == "acesso_recusado" {
				n++
			}
		}
		return n
	}

	waitForRoute(t, admin)
	// Waiting already spent this session's first refusal, so the count runs
	// on a session of its own.
	visitor := newBrowser(t)
	visitor.login("/", "ana.admin").Body.Close()
	before := refusals()
	for range 3 {
		req, _ := http.NewRequest(http.MethodGet, hubURL()+"/cadastro-pets/", nil)
		req.Header.Set("Accept", "text/html")
		resp, err := visitor.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body := readAll(resp)
		if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "Você não tem acesso a Cadastro de Pets") {
			t.Fatalf("admin sem role deveria ver a página de recusa (403), veio %d", resp.StatusCode)
		}
	}
	if after := refusals(); after != before+1 {
		t.Fatalf("três recusas na mesma sessão deveriam gerar um registro, foram %d", after-before)
	}

	user := newBrowser(t)
	user.login("/", "carla.usuaria").Body.Close()
	if code, _ := user.send(http.MethodGet, "/cadastro-pets/api/pets", nil); code != http.StatusOK {
		t.Fatalf("antes da retirada carla entra, veio %d", code)
	}
	code, out := owner.send(http.MethodDelete, "/api/systems/"+sys.ID+"/roles/"+roleID+"/grants?group=veterinarios", nil)
	if code != http.StatusOK {
		t.Fatalf("retirar concessão: %d %s", code, out)
	}
	start := time.Now()
	for {
		code, _ := user.send(http.MethodGet, "/cadastro-pets/api/pets", nil)
		if code == http.StatusForbidden {
			break
		}
		if time.Since(start) > 10*time.Second {
			t.Fatalf("a retirada deveria valer em até 10 segundos; ainda %d", code)
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Logf("retirada passou a valer em %s", time.Since(start).Round(100*time.Millisecond))
}

func readAll(resp *http.Response) string {
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return b.String()
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
