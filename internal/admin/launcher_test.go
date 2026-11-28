package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

func (h *harness) launcherRoutes(who identity.Claims) []string {
	h.t.Helper()
	r := h.call(http.MethodGet, "/api/launcher", who, nil)
	h.mustCode(r, http.StatusOK)
	var body struct {
		Systems []launcherCard `json:"systems"`
	}
	r.decode(h.t, &body)
	if body.Systems == nil {
		h.t.Fatal("a lista deveria vir vazia, nunca nula")
	}
	routes := []string{}
	for _, c := range body.Systems {
		routes = append(routes, c.Route)
	}
	return routes
}

// grantRole gives group a role in the system, straight in the tables.
func (h *harness) grantRole(systemID, group string) {
	h.t.Helper()
	ctx := context.Background()
	var role string
	if err := h.pool.QueryRow(ctx, `INSERT INTO roles (system_id, name) VALUES ($1, $2) RETURNING id`, systemID, "role-"+group).Scan(&role); err != nil {
		h.t.Fatal(err)
	}
	h.pool.Exec(ctx, `INSERT INTO role_grants (role_id, group_name) VALUES ($1, $2)`, role, group)
}

func TestLauncherVisibility(t *testing.T) {
	h := newHarness(t)
	agenda := h.insertSystem("Agenda", "agenda", "approved", "time-agenda")
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	antigo := h.insertSystem("Desativado", "antigo", "disabled", "time-pets")
	h.insertSystem("Pendente", "novo", "pending", "")
	h.grantRole(agenda, "veterinarios")
	h.grantRole(pets, "veterinarios")
	h.grantRole(antigo, "veterinarios")

	if got := h.launcherRoutes(ana); len(got) != 0 {
		t.Errorf("admin sem role não vê cards, viu %v", got)
	}
	if got := h.launcherRoutes(bruno); len(got) != 0 {
		t.Errorf("dono sem role não vê o card do próprio sistema, viu %v", got)
	}
	if got := h.launcherRoutes(carla); !slices.Equal(got, []string{"agenda", "cadastro-pets"}) {
		t.Errorf("pessoa com role vê os sistemas aprovados em que tem acesso, viu %v", got)
	}

	h.grantRole(pets, "time-pets")
	if got := h.launcherRoutes(bruno); !slices.Equal(got, []string{"cadastro-pets"}) {
		t.Errorf("dono que também tem role vê o card, viu %v", got)
	}
	r := h.call(http.MethodGet, "/api/launcher", ana, nil)
	if strings.Contains(string(r.Body), "agenda") || strings.Contains(string(r.Body), "Pets") {
		t.Errorf("a resposta não pode expor nomes nem rotas: %s", r.Body)
	}
}

func TestWebAppIsServedWithFallback(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Hub</title>"), 0o644)
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "assets", "app-123.js"), []byte("console.log(1)"), 0o644)
	h := webHandler(dir)

	get := func(p string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		return rec
	}
	if rec := get("/admin/sistemas"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Hub") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("rotas da aplicação devem receber index.html sem cache: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec := get("/assets/app-123.js"); rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("arquivos compilados devem ser servidos com cache longo: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec := get("/api/nao-existe"); rec.Code != http.StatusNotFound {
		t.Errorf("API inexistente deve dar 404, veio %d", rec.Code)
	}
	if rec := get("/../../etc/passwd"); strings.Contains(rec.Body.String(), "root:") {
		t.Errorf("caminhos fora da pasta não podem ser servidos")
	}
}

func TestWebAppRequiresIdentity(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodGet, "/", identity.Claims{}, nil), http.StatusUnauthorized)
}
