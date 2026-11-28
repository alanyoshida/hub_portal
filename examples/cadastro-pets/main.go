// Command cadastro-pets is a minimal system behind the Hub. It trusts nothing
// but the identity token the gateway attaches, and checks the permissions in
// it before each action.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

type pet struct {
	ID      int    `json:"id"`
	Nome    string `json:"nome"`
	Especie string `json:"especie"`
}

type store struct {
	mu   sync.Mutex
	next int
	pets []pet
}

func newStore() *store {
	return &store{next: 3, pets: []pet{{1, "Rex", "cão"}, {2, "Mia", "gata"}}}
}

func (s *store) list() []pet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.pets)
}

func (s *store) add(nome, especie string) pet {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := pet{ID: s.next, Nome: nome, Especie: especie}
	s.next++
	s.pets = append(s.pets, p)
	return p
}

func (s *store) remove(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.pets)
	s.pets = slices.DeleteFunc(s.pets, func(p pet) bool { return p.ID == id })
	return len(s.pets) != n
}

type verifier interface {
	Verify(ctx context.Context, raw, audience string) (identity.Claims, error)
}

type app struct {
	route    string
	verifier verifier
	pets     *store
}

type personKey struct{}

func person(r *http.Request) identity.Claims {
	return r.Context().Value(personKey{}).(identity.Claims)
}

func can(r *http.Request, permission string) bool {
	return slices.Contains(person(r).Permissions, permission)
}

// requireIdentity accepts only requests that came through the Hub, with a
// token issued for this system.
func (a *app) requireIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := a.verifier.Verify(r.Context(), r.Header.Get(identity.Header), a.route)
		if err != nil {
			status := http.StatusUnauthorized
			if !errors.Is(err, identity.ErrInvalidToken) {
				status = http.StatusServiceUnavailable
			}
			http.Error(w, "acesso só pelo Hub", status)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), personKey{}, c)))
	})
}

func (a *app) handler() http.Handler {
	p := "/" + a.route
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+p+"/{$}", a.page)
	mux.HandleFunc("POST "+p+"/pets", a.createFromForm)
	mux.HandleFunc("POST "+p+"/pets/{id}/excluir", a.deleteFromForm)
	mux.HandleFunc("GET "+p+"/api/pets", a.apiList)
	mux.HandleFunc("POST "+p+"/api/pets", a.apiCreate)
	mux.HandleFunc("DELETE "+p+"/api/pets/{id}", a.apiDelete)
	mux.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, p+"/", http.StatusFound)
	})

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	root.Handle("/", a.requireIdentity(mux))
	return root
}

func forbidden(w http.ResponseWriter, permission string) {
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem_permissao", "permissao": permission})
}

func (a *app) apiList(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_ler") {
		forbidden(w, "pets_ler")
		return
	}
	writeJSON(w, http.StatusOK, a.pets.list())
}

func (a *app) apiCreate(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_criar") {
		forbidden(w, "pets_criar")
		return
	}
	var in pet
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Nome) == "" {
		http.Error(w, "envie nome e especie", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusCreated, a.pets.add(strings.TrimSpace(in.Nome), strings.TrimSpace(in.Especie)))
}

func (a *app) apiDelete(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_excluir") {
		forbidden(w, "pets_excluir")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if !a.pets.remove(id) {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) createFromForm(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_criar") {
		http.Error(w, "sem a permissão pets_criar", http.StatusForbidden)
		return
	}
	if nome := strings.TrimSpace(r.PostFormValue("nome")); nome != "" {
		a.pets.add(nome, strings.TrimSpace(r.PostFormValue("especie")))
	}
	http.Redirect(w, r, "/"+a.route+"/", http.StatusSeeOther)
}

func (a *app) deleteFromForm(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_excluir") {
		http.Error(w, "sem a permissão pets_excluir", http.StatusForbidden)
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.pets.remove(id)
	http.Redirect(w, r, "/"+a.route+"/", http.StatusSeeOther)
}

var pageTemplate = template.Must(template.New("pagina").Parse(`<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Cadastro de Pets</title>
<style>
body{font-family:system-ui,sans-serif;max-width:720px;margin:32px auto;padding:0 16px;line-height:1.5;color:#1d1f24}
table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:8px;border-bottom:1px solid #d3d6cf}
code{font-family:ui-monospace,monospace}form{display:inline}
.box{padding:12px 16px;border:1px solid #8f939b;margin:16px 0}
</style></head><body>
<h1>Cadastro de Pets</h1>
<p class="box">Sistema de exemplo do Hub. Você é <strong>{{.Person.Name}}</strong>.
Permissões recebidas do Hub: {{range .Person.Permissions}}<code>{{.}}</code> {{else}}nenhuma{{end}}</p>
{{if .CanRead}}
<table><thead><tr><th>Nome</th><th>Espécie</th><th></th></tr></thead><tbody>
{{range .Pets}}<tr><td>{{.Nome}}</td><td>{{.Especie}}</td><td>{{if $.CanDelete}}<form method="post" action="{{$.Base}}/pets/{{.ID}}/excluir"><button>Excluir</button></form>{{end}}</td></tr>{{end}}
</tbody></table>
{{else}}<p>Você não tem a permissão <code>pets_ler</code> para ver os pets.</p>{{end}}
{{if .CanCreate}}
<h2>Novo pet</h2>
<form method="post" action="{{.Base}}/pets"><label>Nome <input name="nome" required></label> <label>Espécie <input name="especie"></label> <button>Cadastrar</button></form>
{{end}}
</body></html>`))

func (a *app) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, map[string]any{
		"Person":    person(r),
		"Base":      "/" + a.route,
		"Pets":      a.pets.list(),
		"CanRead":   can(r, "pets_ler"),
		"CanCreate": can(r, "pets_criar"),
		"CanDelete": can(r, "pets_excluir"),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func main() {
	jwks := os.Getenv("PETS_JWKS_URL")
	if jwks == "" {
		fmt.Fprintln(os.Stderr, "cadastro-pets: defina PETS_JWKS_URL (as chaves públicas do gateway do Hub)")
		os.Exit(1)
	}
	a := &app{route: env("PETS_ROUTE", "cadastro-pets"), verifier: identity.NewVerifier(jwks, nil), pets: newStore()}
	addr := env("PETS_ADDR", ":8080")
	slog.Info("cadastro-pets no ar", "addr", addr, "rota", a.route)
	srv := &http.Server{Addr: addr, Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "cadastro-pets:", err)
		os.Exit(1)
	}
}
