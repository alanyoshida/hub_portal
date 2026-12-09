//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// isolated registers and approves two systems with routes of their own for
// this run, grants veterinarios a role in both and returns their routes and
// ids, with carla logged in to the Hub. Nothing runs behind them: what is
// under test is the gateway at their origins.
func isolated(t *testing.T) (admin, owner, carla *browser, routes, ids [2]string) {
	t.Helper()
	admin = newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	owner = newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	stamp := time.Now().UnixNano() % 1_000_000_000
	for i, name := range []string{"a", "b"} {
		routes[i] = fmt.Sprintf("iso-%s-%d", name, stamp)
		ids[i] = register(t, admin, demoSystem{
			Name: "Isolamento " + strings.ToUpper(name), Route: routes[i],
			Address: "isolamento.e2e.svc.cluster.local:8080", Permissions: []string{"ver"},
		})
		approve(t, admin, ids[i], "time-pets")
		role(t, owner, ids[i], "Uso", "Usar o sistema.", []string{"ver"}, "veterinarios")
	}
	for _, r := range routes {
		waitForRoute(t, r)
	}
	carla = newBrowser(t)
	carla.login("/", "carla.usuaria").Body.Close()
	return
}

// TestSystemOriginsAreIsolated checks the boundaries between the Hub and the
// systems' own origins, from outside, as a browser would meet them.
func TestSystemOriginsAreIsolated(t *testing.T) {
	_, _, carla, routes, _ := isolated(t)
	a, b := routes[0], routes[1]

	resp := carla.enter(a, "/pagina?x=1")
	resp.Body.Close()
	if got := resp.Request.URL.String(); got != systemURL(a)+"/pagina?x=1" {
		t.Fatalf("a entrada deveria voltar ao caminho pedido na origem do sistema, ficou em %s", got)
	}
	sysCookie := carla.cookie(systemURL(a), "__Host-hub_sistema")
	if sysCookie == "" {
		t.Fatal("a entrada deveria deixar a sessão do sistema na origem dele")
	}
	if carla.cookie(systemURL(a), "__Host-hub_session") != "" {
		t.Fatal("a sessão do Hub não pode chegar à origem do sistema")
	}

	t.Run("API do Hub inalcançável pela origem do sistema", func(t *testing.T) {
		for _, path := range []string{"/_hub/entrar/" + a, "/_hub/auth/logout", "/_hub/.well-known/jwks.json", "/_hub/dev", "/_hub/menu/outra-coisa"} {
			if code, _ := carla.at(a, http.MethodGet, path, nil, "Accept", "application/json"); code != http.StatusNotFound {
				t.Errorf("%s na origem do sistema deveria ser 404, veio %d", path, code)
			}
		}
		// /api/ at a system's origin is the system's own, never the Hub's.
		if code, out := carla.at(a, http.MethodGet, "/api/me", nil, "Accept", "application/json"); code == http.StatusOK || strings.Contains(string(out), `"subject"`) {
			t.Errorf("/api/me na origem do sistema não pode ser a API do Hub: %d %s", code, out)
		}
		var state struct {
			Current string `json:"current"`
		}
		code, out := carla.at(a, http.MethodGet, "/_hub/menu/estado", nil)
		json.Unmarshal(out, &state)
		if code != http.StatusOK || state.Current != a {
			t.Errorf("o menu responde na origem do sistema: %d %s", code, out)
		}
	})

	t.Run("cookie de um sistema recusado em outro e no Hub", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, systemURL(b)+"/_hub/menu/estado", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-hub_sistema", Value: sysCookie})
		resp, err := localClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("a sessão de %s em %s deveria ser recusada, veio %d", a, b, resp.StatusCode)
		}
		req, _ = http.NewRequest(http.MethodGet, hubURL()+"/api/me", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-hub_session", Value: sysCookie})
		resp, err = localClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("a sessão de um sistema não serve como sessão do Hub, veio %d", resp.StatusCode)
		}
	})

	t.Run("escrita de outra origem recusada", func(t *testing.T) {
		code, _ := carla.send(http.MethodPost, "/api/notifications/read-all", nil)
		if code != http.StatusOK {
			t.Fatalf("sem cabeçalhos de origem a escrita passa (pipelines e testes), veio %d", code)
		}
		for _, h := range [][]string{
			{"Sec-Fetch-Site", "same-site"},
			{"Sec-Fetch-Site", "cross-site"},
			{"Origin", systemURL(a)},
		} {
			req, _ := http.NewRequest(http.MethodPost, hubURL()+"/api/notifications/read-all", nil)
			req.Header.Set(h[0], h[1])
			resp, err := carla.c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("escrita no Hub com %s: %s deveria ser 403, veio %d", h[0], h[1], resp.StatusCode)
			}
		}
		if code, _ := carla.at(a, http.MethodPost, "/_hub/menu/notificacoes/lidas", nil, "Sec-Fetch-Site", "cross-site"); code != http.StatusForbidden {
			t.Errorf("escrita no menu do sistema vinda de outro site deveria ser 403, veio %d", code)
		}
		if code, _ := carla.at(a, http.MethodPost, "/_hub/menu/notificacoes/lidas", nil, "Sec-Fetch-Site", "same-origin"); code != http.StatusOK {
			t.Errorf("escrita no menu pela própria origem deveria passar, veio %d", code)
		}
		// The system's own paths too: another system is same-site. Nothing
		// runs behind these systems, so a forwarded write answers 502.
		for _, h := range [][]string{{"Sec-Fetch-Site", "same-site"}, {"Origin", systemURL(b)}} {
			if code, _ := carla.at(a, http.MethodPost, "/api/itens", map[string]string{"nome": "x"}, h[0], h[1]); code != http.StatusForbidden {
				t.Errorf("escrita num caminho do sistema com %s: %s deveria ser 403, veio %d", h[0], h[1], code)
			}
		}
		if code, _ := carla.at(a, http.MethodPost, "/api/itens", map[string]string{"nome": "x"}, "Sec-Fetch-Site", "same-origin"); code == http.StatusForbidden {
			t.Errorf("escrita da própria página do sistema deveria ser encaminhada, veio %d", code)
		}
	})

	t.Run("endereço antigo redirecionado", func(t *testing.T) {
		c := localClient()
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		req, _ := http.NewRequest(http.MethodGet, hubURL()+"/"+a+"/pets/7?aba=1", nil)
		req.Header.Set("Accept", "text/html")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != systemURL(a)+"/pets/7?aba=1" {
			t.Errorf("navegação no endereço antigo deveria ir para a origem do sistema: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		req, _ = http.NewRequest(http.MethodGet, hubURL()+"/"+a+"/api/pets", nil)
		req.Header.Set("Accept", "application/json")
		if resp, err = c.Do(req); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("chamada no endereço antigo deveria ser 404, veio %d", resp.StatusCode)
		}
	})

	t.Run("saída em cascata", func(t *testing.T) {
		carla.enter(b, "/").Body.Close()
		c := *carla.c
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		req, _ := http.NewRequest(http.MethodPost, systemURL(a)+"/_hub/sair", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("sair pelo sistema: esperava 303, veio %d", resp.StatusCode)
		}
		if code := carla.getJSON("/api/me", nil); code != http.StatusUnauthorized {
			t.Errorf("depois de sair por %s a sessão do Hub acaba, veio %d", a, code)
		}
		if code, _ := carla.at(b, http.MethodGet, "/_hub/menu/estado", nil); code != http.StatusUnauthorized {
			t.Errorf("depois de sair por %s a sessão em %s acaba, veio %d", a, b, code)
		}
	})
}

// TestMenuShowsOnlyThisSystem checks that a system's notification reaches the
// menu of that system only; elsewhere it counts as unread in other systems.
func TestMenuShowsOnlyThisSystem(t *testing.T) {
	authzURL := envOr("HUB_E2E_AUTHZ_URL", "")
	if authzURL == "" {
		t.Skip("HUB_E2E_AUTHZ_URL não definido (scripts/kind-check.sh)")
	}
	_, owner, carla, routes, ids := isolated(t)
	var me struct {
		Subject string `json:"subject"`
	}
	carla.getJSON("/api/me", &me)
	carla.send(http.MethodPost, "/api/notifications/read-all", nil)

	c := issueCredential(t, owner, ids[1], "menu-e2e")
	title := "Só no sistema B " + time.Now().Format("15:04:05.000")
	body, _ := json.Marshal(map[string]any{"title": title, "audience": "people", "subjects": []string{me.Subject}, "link": "/itens/7"})
	req, _ := http.NewRequest(http.MethodPost, authzURL+"/_hub/notifications", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.Value)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("envio do sistema B: %d", resp.StatusCode)
	}

	type state struct {
		Unread             int `json:"unread"`
		UnreadOtherSystems int `json:"unread_other_systems"`
		Recent             []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"recent"`
	}
	menu := func(route string) state {
		t.Helper()
		carla.enter(route, "/").Body.Close()
		var st state
		code, out := carla.at(route, http.MethodGet, "/_hub/menu/estado", nil)
		if code != http.StatusOK || json.Unmarshal(out, &st) != nil {
			t.Fatalf("estado do menu em %s: %d %s", route, code, out)
		}
		return st
	}
	inA := menu(routes[0])
	for _, n := range inA.Recent {
		if n.Title == title {
			t.Fatalf("a notificação de B não aparece no menu de A: %+v", inA)
		}
	}
	if inA.UnreadOtherSystems < 1 || inA.Unread < 1 {
		t.Fatalf("em A ela conta como não lida em outro sistema: %+v", inA)
	}
	inB := menu(routes[1])
	if len(inB.Recent) == 0 || inB.Recent[0].Title != title || inB.Recent[0].URL != systemURL(routes[1])+"/itens/7" {
		t.Fatalf("em B ela aparece com o endereço dela na origem de B: %+v", inB)
	}
	if inB.UnreadOtherSystems != 0 {
		t.Fatalf("em B não há não lidas de outros sistemas: %+v", inB)
	}
}

// localClient is a browser with no cookies of its own.
func localClient() *http.Client { return &http.Client{Transport: localTransport} }
