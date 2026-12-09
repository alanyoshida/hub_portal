package gateway

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/hubmenu"
)

const systemPage = "<!doctype html><html><head><title>Pets</title></head><body><h1>Pets</h1></body></html>"

// pageBackend answers HTML pages, a JSON API and an HTML fragment, and
// compresses with gzip or brotli when the path asks for it.
func pageBackend(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/pets"):
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[{"nome":"Rex"}]`)
		case strings.HasSuffix(r.URL.Path, "/gzip"):
			if r.Header.Get("Accept-Encoding") != "gzip" {
				http.Error(w, "esperava Accept-Encoding: gzip, veio "+r.Header.Get("Accept-Encoding"), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			io.WriteString(zw, systemPage)
			zw.Close()
		case strings.HasSuffix(r.URL.Path, "/brotli"):
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "br")
			io.WriteString(w, "bytes-em-brotli")
		case strings.HasSuffix(r.URL.Path, "/inexistente"):
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "<html><head></head><body>não achei</body></html>")
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, systemPage)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

var document = http.Header{"Accept": {"text/html"}, "Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"document"}}

func TestMenuOnSystemPages(t *testing.T) {
	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.enter("cadastro-pets", h.login("carla", "/"))
	withMenu := strings.Replace(systemPage, "<head>", "<head>"+hubmenu.Tag, 1)

	cases := []struct {
		name   string
		path   string
		header http.Header
		want   string
		status int
	}{
		{"página", petsURL + "/", document, withMenu, 200},
		{"página com gzip", petsURL + "/gzip", document, withMenu, 200},
		{"página de erro do sistema", petsURL + "/inexistente", document, "<html><head>" + hubmenu.Tag + "</head><body>não achei</body></html>", 404},
		{"api", petsURL + "/api/pets", apiCall, `[{"nome":"Rex"}]`, 200},
		{"fragmento por fetch", petsURL + "/", http.Header{"Accept": {"text/html"}, "Sec-Fetch-Mode": {"cors"}, "Sec-Fetch-Dest": {"empty"}}, systemPage, 200},
		{"iframe", petsURL + "/", http.Header{"Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"iframe"}}, systemPage, 200},
		{"brotli passa sem menu", petsURL + "/brotli", document, "bytes-em-brotli", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := h.send(http.MethodGet, c.path, "", c.header, sess)
			body := bodyString(resp)
			if resp.StatusCode != c.status || body != c.want {
				t.Fatalf("%d %q\nesperava %d %q", resp.StatusCode, body, c.status, c.want)
			}
			if resp.Header.Get("Content-Encoding") == "gzip" {
				t.Fatal("a página reescrita segue sem compressão")
			}
		})
	}
}

func TestHubPagesHaveNoInjectedMenu(t *testing.T) {
	h := newHarness(t)
	sess := h.login("carla", "/")
	resp := h.send(http.MethodGet, "/", "", document, sess)
	if strings.Contains(bodyString(resp), "_hub/menu.js") {
		t.Fatal("as telas do Hub não recebem o menu dos sistemas")
	}
}

func TestMenuScriptIsServed(t *testing.T) {
	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	resp := h.send(http.MethodGet, petsURL+hubmenu.Path, "", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("script do menu = %d %v", resp.StatusCode, resp.Header)
	}
}

// TestStreamedPageWithMenu: the start of a page reaches the browser, with the
// menu, before the system finishes it.
func TestStreamedPageWithMenu(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><head><title>t</title></head><body>\n<p>primeiro</p>\n")
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprint(w, "<p>segundo</p></body></html>")
	}))
	defer backend.Close()
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.enter("cadastro-pets", h.login("carla", "/"))
	front := httptest.NewServer(h.h)
	defer front.Close()

	req, _ := http.NewRequest(http.MethodGet, front.URL+"/relatorio", nil)
	req.Host = "cadastro-pets.sistemas.test"
	req.Header = document.Clone()
	req.AddCookie(&http.Cookie{Name: systemSessionCookie, Value: sess.Value})
	resp, err := front.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(resp.Body)
	head, _ := r.ReadString('\n')
	first, _ := r.ReadString('\n')
	if !strings.Contains(head, hubmenu.Tag) || first != "<p>primeiro</p>\n" {
		t.Fatalf("o começo deveria chegar antes do fim, com o menu: %q %q", head, first)
	}
	close(release)
	rest, _ := io.ReadAll(r)
	resp.Body.Close()
	if string(rest) != "<p>segundo</p></body></html>" {
		t.Fatalf("resto = %q", rest)
	}
}

// TestUnsupportedEncodingIsLoggedOnce: one warning per system, not one per page.
func TestUnsupportedEncodingIsLoggedOnce(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.enter("cadastro-pets", h.login("carla", "/"))
	for range 3 {
		bodyString(h.send(http.MethodGet, petsURL+"/brotli", "", document, sess))
	}
	if n := strings.Count(buf.String(), "sem o menu do Hub"); n != 1 {
		t.Fatalf("avisos = %d:\n%s", n, buf.String())
	}
}

// TestSystemOriginReachesOnlyTheMenu: at a system's origin the Hub answers
// only the closed list under /_hub/, and the menu's calls go to the admin as
// /api/menu/<route>/..., for the person behind the system session.
func TestSystemOriginReachesOnlyTheMenu(t *testing.T) {
	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	hub := h.login("carla", "/")
	sys := h.enter("cadastro-pets", hub)

	for _, p := range []string{"/_hub/auth/callback", "/_hub/admin", "/_hub/.well-known/jwks.json", "/_hub/healthz", "/_hub/entrar/cadastro-pets", "/_hub/menu/outra-coisa", "/_hub"} {
		if resp := h.send(http.MethodGet, petsURL+p, "", apiCall, sys, hub); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s no endereço do sistema deveria ser 404, veio %d", p, resp.StatusCode)
		}
	}

	sameOrigin := http.Header{"Accept": {"application/json"}, "Sec-Fetch-Site": {"same-origin"}}
	for _, c := range []struct{ method, path, want string }{
		{http.MethodGet, "/_hub/menu/estado", "/api/menu/cadastro-pets/estado"},
		{http.MethodGet, "/_hub/menu/fluxo", "/api/menu/cadastro-pets/fluxo"},
		{http.MethodPost, "/_hub/menu/notificacoes/42/lida", "/api/menu/cadastro-pets/notificacoes/42/lida"},
		{http.MethodPost, "/_hub/menu/notificacoes/lidas", "/api/menu/cadastro-pets/notificacoes/lidas"},
	} {
		resp := h.send(c.method, petsURL+c.path, "", sameOrigin, sys)
		var got struct {
			Path      string
			Principal Principal
		}
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: %d %v", c.method, c.path, resp.StatusCode, err)
		}
		if got.Path != c.want || got.Principal.Subject != "sub-carla" {
			t.Errorf("%s %s chegou ao admin como %+v", c.method, c.path, got)
		}
	}

	before := len(h.menuCalls)
	if resp := h.send(http.MethodGet, petsURL+"/_hub/menu/estado", "", apiCall, hub); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("o menu sem sessão do sistema deveria receber 401, veio %d", resp.StatusCode)
	}
	crossSite := http.Header{"Accept": {"application/json"}, "Sec-Fetch-Site": {"same-site"}}
	if resp := h.send(http.MethodPost, petsURL+"/_hub/menu/notificacoes/lidas", "", crossSite, sys); resp.StatusCode != http.StatusForbidden {
		t.Errorf("leitura vinda de outra origem deveria ser recusada, veio %d", resp.StatusCode)
	}
	if len(h.menuCalls) != before {
		t.Error("chamadas recusadas não podem chegar ao admin")
	}
}

func TestLogoutFromASystem(t *testing.T) {
	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	h.liveSystem("agenda", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	hub := h.login("carla", "/")
	sys := h.enter("cadastro-pets", hub)
	agenda := h.enter("agenda", hub)

	forced := http.Header{"Sec-Fetch-Site": {"same-site"}, "Origin": {"http://agenda.sistemas.test"}}
	if resp := h.send(http.MethodPost, petsURL+"/_hub/sair", "", forced, sys); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("saída enviada por outro sistema deveria ser recusada, veio %d", resp.StatusCode)
	}
	decodePrincipal(t, h.send(http.MethodGet, "/api/me", "", apiCall, hub))

	resp := h.send(http.MethodPost, petsURL+"/_hub/sair", "", http.Header{"Sec-Fetch-Site": {"same-origin"}}, sys)
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), h.idp.Issuer()) {
		t.Fatalf("saída pelo menu deveria terminar no provedor, veio %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if c := cookieNamed(resp, systemSessionCookie); c == nil || c.MaxAge >= 0 {
		t.Error("a saída apaga o cookie do sistema")
	}
	if resp := h.send(http.MethodGet, "/api/me", "", apiCall, hub); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a saída por um sistema encerra a sessão do Hub, veio %d", resp.StatusCode)
	}
	if resp := h.send(http.MethodGet, petsURL+"/api/pets", "", apiCall, sys); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("e a do sistema, veio %d", resp.StatusCode)
	}
	if resp := h.send(http.MethodGet, "http://agenda.sistemas.test/api/pets", "", apiCall, agenda); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("e a de qualquer outro sistema aberto, veio %d", resp.StatusCode)
	}
}

func TestHubRefusesWritesFromOtherOrigins(t *testing.T) {
	h := newHarness(t)
	hub := h.login("ana", "/")
	cases := []struct {
		name   string
		method string
		path   string
		header http.Header
		status int
	}{
		{"formulário de outro site", http.MethodPost, "/api/admin/systems/x/approve", http.Header{"Sec-Fetch-Site": {"cross-site"}}, 403},
		{"página de um sistema", http.MethodPost, "/api/admin/systems/x/approve", http.Header{"Sec-Fetch-Site": {"same-site"}}, 403},
		{"Origin de um sistema", http.MethodDelete, "/api/admin/grants/1", http.Header{"Origin": {petsURL}}, 403},
		{"saída forçada", http.MethodPost, "/_hub/auth/logout", http.Header{"Sec-Fetch-Site": {"cross-site"}}, 403},
		{"tela do Hub", http.MethodPost, "/api/admin/systems/x/approve", http.Header{"Sec-Fetch-Site": {"same-origin"}, "Origin": {publicURL}}, 200},
		{"Origin do Hub", http.MethodPost, "/api/admin/systems/x/approve", http.Header{"Origin": {publicURL}}, 200},
		{"sem cabeçalhos de navegador", http.MethodPost, "/api/admin/systems/x/approve", nil, 200},
		{"leitura de outro site", http.MethodGet, "/api/me", http.Header{"Sec-Fetch-Site": {"cross-site"}}, 200},
		{"pipeline registra", http.MethodPost, "/api/registration/systems", http.Header{"Sec-Fetch-Site": {"cross-site"}}, 200},
	}
	for _, c := range cases {
		before := len(h.forwarded)
		resp := h.send(c.method, c.path, "", c.header, hub)
		if resp.StatusCode != c.status {
			t.Errorf("%s: esperava %d, veio %d", c.name, c.status, resp.StatusCode)
		}
		if c.status == 403 && len(h.forwarded) != before {
			t.Errorf("%s: a escrita recusada não pode chegar ao admin", c.name)
		}
	}
	decodePrincipal(t, h.send(http.MethodGet, "/api/me", "", apiCall, hub))
}

// TestSystemOriginRefusesWritesFromOtherOrigins: at a system's origin the
// gateway refuses every write that comes from another origin, the system's
// own paths included, before it reaches the system.
func TestSystemOriginRefusesWritesFromOtherOrigins(t *testing.T) {
	h := newHarness(t)
	backend, calls := echoBackend(t)
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_criar"}})
	hub := h.login("carla", "/")
	sys := h.enter("cadastro-pets", hub)
	agenda := "http://agenda.sistemas.test"
	cases := []struct {
		name   string
		method string
		header http.Header
		status int
	}{
		{"página de outro sistema", http.MethodPost, http.Header{"Sec-Fetch-Site": {"same-site"}}, 403},
		{"formulário de outro site", http.MethodPost, http.Header{"Sec-Fetch-Site": {"cross-site"}}, 403},
		{"Origin de outro sistema", http.MethodDelete, http.Header{"Origin": {agenda}}, 403},
		{"Origin do Hub", http.MethodPatch, http.Header{"Origin": {publicURL}}, 403},
		{"página do próprio sistema", http.MethodPost, http.Header{"Sec-Fetch-Site": {"same-origin"}, "Origin": {petsURL}}, 200},
		{"Origin do próprio sistema", http.MethodPost, http.Header{"Origin": {petsURL}}, 200},
		{"sem cabeçalhos de navegador", http.MethodPost, nil, 200},
		{"leitura de outro sistema", http.MethodGet, http.Header{"Sec-Fetch-Site": {"same-site"}}, 200},
		{"/api/registration/ é do sistema aqui", http.MethodPost, http.Header{"Sec-Fetch-Site": {"cross-site"}}, 403},
	}
	for _, c := range cases {
		path := "/api/pets"
		if strings.HasPrefix(c.name, "/api/registration/") {
			path = "/api/registration/system"
		}
		hdr := http.Header{"Accept": {"application/json"}}
		for k, v := range c.header {
			hdr[k] = v
		}
		before := *calls
		resp := h.send(c.method, petsURL+path, "{}", hdr, sys)
		resp.Body.Close()
		if resp.StatusCode != c.status {
			t.Errorf("%s: esperava %d, veio %d", c.name, c.status, resp.StatusCode)
		}
		if reached := *calls != before; reached != (c.status == 200) {
			t.Errorf("%s: chegou ao sistema = %v", c.name, reached)
		}
	}
}
