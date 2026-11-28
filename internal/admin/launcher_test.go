package admin

import (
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

func TestLauncherVisibility(t *testing.T) {
	h := newHarness(t)
	h.insertSystem("Agenda", "agenda", "approved", "time-agenda")
	h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.insertSystem("Desativado", "antigo", "disabled", "time-pets")
	h.insertSystem("Pendente", "novo", "pending", "")
	h.insertSystem("Recusado", "recusado", "refused", "")

	if got := h.launcherRoutes(ana); !slices.Equal(got, []string{"agenda", "cadastro-pets"}) {
		t.Errorf("admin deveria ver todos os aprovados, viu %v", got)
	}
	if got := h.launcherRoutes(bruno); !slices.Equal(got, []string{"cadastro-pets"}) {
		t.Errorf("dono deveria ver só o próprio sistema aprovado, viu %v", got)
	}
	if got := h.launcherRoutes(carla); len(got) != 0 {
		t.Errorf("usuário comum não deveria ver sistemas nesta etapa, viu %v", got)
	}
	r := h.call(http.MethodGet, "/api/launcher", carla, nil)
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
