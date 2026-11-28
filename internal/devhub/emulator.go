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

// PublicHandler is the emulator's public side: the system under /<route>/
// with the chosen person's token, the keys and the person switcher.
func (h *Hub) PublicHandler() http.Handler {
	target, _ := url.Parse(h.Config.Upstream)
	prefix := "/" + h.Config.Route
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// SetURL joins paths; the system receives the whole path, prefix
			// included, as behind the Hub.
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

	mux := http.NewServeMux()
	mux.Handle("GET "+JWKSPath, h.Signer.JWKSHandler())
	mux.HandleFunc("GET "+DevPage, h.handleDevPage)
	mux.HandleFunc("POST "+DevPage, h.handleChoosePerson)
	// What the menu asks the Hub, answered for the chosen person.
	mux.Handle("GET "+hubmenu.Path, hubmenu.Handler())
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		p := h.current(r)
		writeJSON(w, map[string]any{"subject": p.ID, "name": personName(p), "is_admin": false, "is_owner": false, "owned_systems": []string{}})
	})
	mux.HandleFunc("GET /api/launcher", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"systems": []map[string]any{{"id": localSystem, "name": h.Config.systemName(), "description": "", "route": h.Config.Route}}})
	})
	(&notify.PersonAPI{Store: h.Notes, Viewer: h.viewer}).Register(mux)
	mux.HandleFunc("POST /_hub/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, DevPage, http.StatusSeeOther)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, prefix+"/", http.StatusFound)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix && !strings.HasPrefix(r.URL.Path, prefix+"/") {
			http.Error(w, "Fora da rota do sistema: o emulador só serve "+prefix+"/ (e "+DevPage+" para trocar de pessoa).", http.StatusNotFound)
			return
		}
		proxy.ServeHTTP(w, r)
	})
	return mux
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
	http.Redirect(w, r, "/"+h.Config.Route+"/", http.StatusSeeOther)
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
  <p>As requisições para <code>/{{.Route}}/</code> chegam ao sistema com o token da pessoa escolhida.</p>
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
