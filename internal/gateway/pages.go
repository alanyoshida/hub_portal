package gateway

import (
	"html/template"
	"net/http"
)

var hubPageTemplate = template.Must(template.New("pagina").Parse(`<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · Hub</title>
<style>
:root{color-scheme:light}
body{margin:0;background:#f2f3ef;color:#1d1f24;font:15px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
header{height:64px;display:flex;align-items:center;padding:0 48px;border-bottom:2px solid #1d1f24}
header a{color:#1d1f24;font-weight:800;font-size:22px;letter-spacing:-.02em;text-decoration:none}
main{padding:40px 48px;max-width:70ch}
h1{font-size:32px;line-height:1.15;letter-spacing:-.02em;margin:0 0 8px}
p{color:#474b54;margin:0 0 16px}
a{color:#1f3fa6;text-underline-offset:.2em}
.stamp{display:inline-block;margin-bottom:24px;padding:3px 10px 2px;border:3px double #b3261e;border-radius:3px;color:#b3261e;font-weight:800;font-size:12px;letter-spacing:.14em;text-transform:uppercase;transform:rotate(-4deg)}
@media (max-width:900px){header,main{padding-left:16px;padding-right:16px}}
</style></head><body>
<header><a href="{{.Hub}}/">Hub</a></header>
<main>
<span class="stamp">{{.Code}}</span>
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
<p><a href="{{.Hub}}/">Voltar ao início do Hub</a></p>
</main>
</body></html>`))

var stampWord = map[int]string{
	http.StatusBadRequest:         "Recusado",
	http.StatusNotFound:           "Não existe",
	http.StatusForbidden:          "Sem acesso",
	http.StatusBadGateway:         "Indisponível",
	http.StatusServiceUnavailable: "Indisponível",
}

// page answers with a Hub page whose links lead to the Hub's own origin, also
// when it is shown at a system's origin.
func (g *Gateway) page(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	hubPage(w, r, g.cfg.Origins.Hub(), status, title, message)
}

// hubPage answers a browser navigation with a Hub page and anything else with
// JSON, both with the same status.
func hubPage(w http.ResponseWriter, r *http.Request, hub string, status int, title, message string) {
	w.Header().Set("Cache-Control", "no-store")
	if !wantsHTML(r) {
		writeJSON(w, status, map[string]string{"error": http.StatusText(status), "mensagem": message})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = hubPageTemplate.Execute(w, map[string]string{"Hub": hub, "Code": stampWord[status], "Title": title, "Message": message})
}
