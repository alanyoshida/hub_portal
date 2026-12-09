package devhub

import (
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/hubmenu"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// Person selection, by cookie from the browser page or by header from
// scripts and tests.
const (
	PersonCookie = "hub_dev_pessoa"
	PersonHeader = "X-Hub-Dev-Pessoa"
	DevPage      = "/_hub/dev"
)

// PublicHandler is the emulator's public side, laid out as a system's origin
// behind the Hub: the system at the root with the chosen person's token, and
// /_hub/ reserved for the Hub (the menu, the keys, the logout and the person
// switcher).
func (h *Hub) PublicHandler() http.Handler {
	target, _ := url.Parse(h.Config.Upstream)
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// SetURL joins paths; the system receives the path as asked, as
			// behind the Hub.
			pr.Out.URL.Path, pr.Out.URL.RawPath = joinPath(target.Path, pr.In.URL.Path), ""
			pr.SetXForwarded()
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del(identity.Header)
			pr.Out.Header.Del(PersonHeader)
			stripHubCookies(pr.Out)
			tok, err := h.Token(h.current(pr.In))
			if err != nil {
				slog.Error("emitir token local", "erro", err)
				return
			}
			pr.Out.Header.Set(identity.Header, tok)
			hubmenu.PrepareRequest(pr.Out)
		},
		// The Hub menu goes on the pages as the gateway puts it.
		ModifyResponse: func(resp *http.Response) error {
			if hubmenu.Rewrite(resp.Request, resp) == hubmenu.Unsupported {
				slog.Warn("página sem o menu do Hub: codificação não suportada", "codificacao", resp.Header.Get("Content-Encoding"))
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			slog.Error("encaminhar ao sistema", "upstream", h.Config.Upstream, "erro", err)
			http.Error(w, "O sistema em "+h.Config.Upstream+" não respondeu. Ele está rodando?", http.StatusBadGateway)
		},
	}

	hub := http.NewServeMux()
	hub.Handle("GET "+JWKSPath, h.Signer.JWKSHandler())
	hub.HandleFunc("GET "+DevPage, h.handleDevPage)
	hub.HandleFunc("POST "+DevPage, h.handleChoosePerson)
	// What the menu asks the Hub, answered for the chosen person.
	hub.Handle("GET "+hubmenu.Path, hubmenu.Handler())
	(&notify.MenuAPI{Store: h.Notes, Request: h.menuRequest, URL: func(n notify.Notification) string { return n.Link }}).Register(hub, "/_hub/menu")
	hub.HandleFunc("POST /_hub/sair", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, DevPage, http.StatusSeeOther)
	})
	hub.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "O caminho /_hub/ é reservado ao Hub e este endereço não existe nele. O sistema não serve nada sob /_hub/.", http.StatusNotFound)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_hub" || strings.HasPrefix(r.URL.Path, "/_hub/") {
			hub.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// menuRequest is the menu's view in the emulator: the chosen person, the one
// system, and the switcher standing in for the Hub's screens.
func (h *Hub) menuRequest(r *http.Request) (notify.MenuRequest, error) {
	p := h.current(r)
	v, _ := h.viewer(r)
	origin := "http://" + r.Host
	return notify.MenuRequest{
		Viewer:   v,
		SystemID: localSystem,
		Menu: notify.Menu{
			Person:           notify.MenuPerson{Subject: p.ID, Name: personName(p)},
			Current:          h.Config.Route,
			Systems:          []notify.MenuSystem{{Route: h.Config.Route, Name: h.Config.systemName(), URL: origin + "/"}},
			HubHome:          origin + DevPage,
			HubNotifications: origin + DevPage,
		},
	}, nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func personName(p Person) string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

func joinPath(base, p string) string {
	if base == "" || base == "/" {
		return p
	}
	return strings.TrimSuffix(base, "/") + p
}

func stripHubCookies(r *http.Request) {
	cookies := r.Cookies()
	r.Header.Del("Cookie")
	for _, c := range cookies {
		if !strings.HasPrefix(c.Name, "hub_") {
			r.AddCookie(c)
		}
	}
}

// current is the person of this request: header, then cookie, then the first.
func (h *Hub) current(r *http.Request) Person {
	if id := r.Header.Get(PersonHeader); id != "" {
		return h.Config.Person(id)
	}
	if c, err := r.Cookie(PersonCookie); err == nil {
		return h.Config.Person(c.Value)
	}
	return h.Config.People[0]
}

func (h *Hub) handleChoosePerson(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("pessoa")
	if !slices.ContainsFunc(h.Config.People, func(p Person) bool { return p.ID == id }) {
		http.Error(w, "Pessoa desconhecida.", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: PersonCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

var devPage = template.Must(template.New("dev").Parse(`<!doctype html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Hub local · {{.Route}}</title>
<style>
  body { font: 16px/1.5 system-ui, sans-serif; background: #f2f3ef; color: #1d1f24; margin: 0; padding: 32px 24px; }
  main { max-width: 720px; margin: 0 auto; }
  h1 { font-size: 24px; margin: 0 0 4px; }
  p { margin: 0 0 24px; color: #4a4d55; }
  form { display: grid; gap: 12px; }
  label { display: block; border: 1px solid #c9cbc4; background: #fafaf7; padding: 12px 16px; cursor: pointer; }
  label:has(input:checked) { border-color: #5b3fa0; box-shadow: inset 4px 0 0 #5b3fa0; }
  input { margin-right: 8px; }
  small { display: block; color: #4a4d55; margin-left: 24px; }
  code { font-family: ui-monospace, monospace; font-size: 14px; }
  button { justify-self: start; font: inherit; font-weight: 600; background: #1f3fa6; color: #fff; border: 0; padding: 10px 18px; cursor: pointer; }
  button:focus-visible, label:focus-within { outline: 2px solid #1f3fa6; outline-offset: 2px; }
</style>
</head>
<body>
<main>
  <h1>Hub local: quem está usando o sistema?</h1>
  <p>As requisições a este endereço, fora de <code>/_hub/</code>, chegam ao sistema <code>{{.Route}}</code> com o token da pessoa escolhida, como no Hub. <a href="/">Abrir o sistema</a></p>
  <form method="post">
    {{range .People}}
    <label>
      <input type="radio" name="pessoa" value="{{.ID}}" {{if eq .ID $.Current}}checked{{end}}>
      <strong>{{if .Name}}{{.Name}}{{else}}{{.ID}}{{end}}</strong> <code>{{.ID}}</code>
      <small>Grupos: {{range $i, $g := .Groups}}{{if $i}}, {{end}}{{$g}}{{else}}nenhum{{end}}</small>
      <small>Permissões: {{range $i, $p := .Permissions}}{{if $i}}, {{end}}<code>{{$p}}</code>{{else}}nenhuma{{end}}</small>
    </label>
    {{end}}
    <button type="submit">Usar o sistema como esta pessoa</button>
  </form>
</main>
</body>
</html>`))

func (h *Hub) handleDevPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = devPage.Execute(w, map[string]any{"Route": h.Config.Route, "People": h.Config.People, "Current": h.current(r).ID})
}
