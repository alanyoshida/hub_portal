// Command cadastro-pets is a minimal system behind the Hub. It trusts nothing
// but the identity token the gateway attaches, checks the general permissions
// in it before each action, and asks the Hub's authorization API for the
// record-level rule: only people of a pet's clinic may edit or delete it.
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
	"sync/atomic"
	"time"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

type pet struct {
	ID      int    `json:"id"`
	Nome    string `json:"nome"`
	Especie string `json:"especie"`
	Clinica string `json:"clinica"`
}

// clinics of the example, and the directory group that works at each. The
// system writes these memberships to the Hub when it starts.
var clinics = []struct{ ID, Nome, Grupo string }{
	{"centro", "Clínica Centro", "veterinarios"},
	{"norte", "Clínica Norte", "time-pets"},
}

func clinicName(id string) string {
	for _, c := range clinics {
		if c.ID == id {
			return c.Nome
		}
	}
	return id
}

type store struct {
	mu   sync.Mutex
	next int
	pets []pet
}

func newStore() *store {
	return &store{next: 3, pets: []pet{{1, "Rex", "cão", "centro"}, {2, "Mia", "gata", "norte"}}}
}

func (s *store) list() []pet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.pets)
}

func (s *store) get(id int) (pet, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.pets, func(p pet) bool { return p.ID == id })
	if i < 0 {
		return pet{}, false
	}
	return s.pets[i], true
}

func (s *store) add(p pet) pet {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.ID = s.next
	s.next++
	s.pets = append(s.pets, p)
	return p
}

func (s *store) update(id int, nome, especie string) (pet, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.pets, func(p pet) bool { return p.ID == id })
	if i < 0 {
		return pet{}, false
	}
	if nome != "" {
		s.pets[i].Nome = nome
	}
	if especie != "" {
		s.pets[i].Especie = especie
	}
	return s.pets[i], true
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
	authz    *hubAuthz
	pets     *store
	seeded   atomic.Bool
}

// The person behind the request, and the raw token to ask the Hub about her.
type personKey struct{}

type requestPerson struct {
	identity.Claims
	token string
}

func person(r *http.Request) requestPerson {
	return r.Context().Value(personKey{}).(requestPerson)
}

func can(r *http.Request, permission string) bool {
	return slices.Contains(person(r).Permissions, permission)
}

func petObject(id int) object { return object{Type: "pet", ID: strconv.Itoa(id)} }

func petClinic(p pet) relation {
	return relation{Object: petObject(p.ID), Relation: "clinic", Subject: subject{Type: "clinic", ID: p.Clinica}}
}

// seed writes the clinics' members and the clinic of each stored pet. It is
// idempotent, so the system can run it at every start.
func (a *app) seed(ctx context.Context) error {
	var writes []relation
	for _, c := range clinics {
		writes = append(writes, relation{Object: object{Type: "clinic", ID: c.ID}, Relation: "member", Subject: subject{Type: "group", ID: c.Grupo, Relation: "member"}})
	}
	for _, p := range a.pets.list() {
		writes = append(writes, petClinic(p))
	}
	if err := a.authz.write(ctx, writes, nil); err != nil {
		return err
	}
	a.seeded.Store(true)
	return nil
}

// seedUntilDone writes the clinics' relations until the Hub answers, then
// again every minute: writes are idempotent, and a Hub whose authorization
// space started over (as the local one does) gets them back.
func (a *app) seedUntilDone(ctx context.Context) {
	wait := 2 * time.Second
	for {
		if err := a.seed(ctx); err != nil {
			slog.Warn("gravar relações das clínicas no Hub; tentando de novo", "erro", err)
			wait = 2 * time.Second
		} else {
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// requireIdentity accepts only requests that came through the Hub, with a
// token issued for this system.
func (a *app) requireIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(identity.Header)
		c, err := a.verifier.Verify(r.Context(), raw, a.route)
		if err != nil {
			status := http.StatusUnauthorized
			if !errors.Is(err, identity.ErrInvalidToken) {
				status = http.StatusServiceUnavailable
			}
			http.Error(w, "acesso só pelo Hub", status)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), personKey{}, requestPerson{c, raw})))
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
	mux.HandleFunc("PATCH "+p+"/api/pets/{id}", a.apiUpdate)
	mux.HandleFunc("DELETE "+p+"/api/pets/{id}", a.apiDelete)
	mux.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, p+"/", http.StatusFound)
	})

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if !a.seeded.Load() {
			http.Error(w, "esperando o Hub", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	root.Handle("/", a.requireIdentity(mux))
	return root
}

func forbidden(w http.ResponseWriter, permission string) {
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem_permissao", "permissao": permission})
}

func otherClinic(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "fora_da_clinica", "mensagem": "Só quem é da clínica do pet pode alterá-lo."})
}

// authzDown denies the action when the Hub gives no answer.
func authzDown(w http.ResponseWriter, err error) {
	slog.Error("api de autorização do Hub", "erro", err)
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "autorizacao_indisponivel"})
}

type listedPet struct {
	pet
	Editavel bool `json:"editavel"`
}

// editable is the set of pets the person may edit, as the Hub lists them.
func (a *app) editable(r *http.Request) (map[string]bool, error) {
	ids, err := a.authz.list(r.Context(), person(r).token, "pet", "editor")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

func (a *app) apiList(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_ler") {
		forbidden(w, "pets_ler")
		return
	}
	mine, err := a.editable(r)
	if err != nil {
		authzDown(w, err)
		return
	}
	out := []listedPet{}
	for _, p := range a.pets.list() {
		out = append(out, listedPet{p, mine[strconv.Itoa(p.ID)]})
	}
	writeJSON(w, http.StatusOK, out)
}

// create checks that the person works at the clinic, stores the pet and
// tells the Hub which clinic it belongs to.
func (a *app) create(r *http.Request, in pet) (pet, int, error) {
	member, err := a.authz.can(r.Context(), person(r).token, "member", object{Type: "clinic", ID: in.Clinica}, false)
	if err != nil {
		return pet{}, http.StatusServiceUnavailable, err
	}
	if !member {
		return pet{}, http.StatusForbidden, nil
	}
	p := a.pets.add(in)
	// Ids are a counter in memory, so after a restart an id may come back
	// while the Hub still links it to another clinic. The same call unlinks
	// it from the other clinics; a system with a database uses unique ids.
	var stale []relation
	for _, c := range clinics {
		if c.ID != p.Clinica {
			stale = append(stale, petClinic(pet{ID: p.ID, Clinica: c.ID}))
		}
	}
	if err := a.authz.write(r.Context(), []relation{petClinic(p)}, stale); err != nil {
		a.pets.remove(p.ID)
		return pet{}, http.StatusServiceUnavailable, err
	}
	// A receipt in the person's Hub notifications. The pet is saved either way.
	title := fmt.Sprintf("%s cadastrado na %s", p.Nome, clinicName(p.Clinica))
	if err := a.authz.notify(r.Context(), []string{person(r).Subject}, title, "O pet já aparece na lista do Cadastro de Pets.", "/"+a.route+"/"); err != nil {
		slog.Warn("avisar o cadastro do pet", "pet", p.ID, "erro", err)
	}
	return p, http.StatusCreated, nil
}

func (a *app) apiCreate(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_criar") {
		forbidden(w, "pets_criar")
		return
	}
	var in pet
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Nome) == "" || strings.TrimSpace(in.Clinica) == "" {
		http.Error(w, "envie nome, especie e clinica", http.StatusBadRequest)
		return
	}
	in = pet{Nome: strings.TrimSpace(in.Nome), Especie: strings.TrimSpace(in.Especie), Clinica: strings.TrimSpace(in.Clinica)}
	p, status, err := a.create(r, in)
	switch {
	case err != nil:
		authzDown(w, err)
	case status == http.StatusForbidden:
		otherClinic(w)
	default:
		writeJSON(w, status, p)
	}
}

// mayChange answers whether the person is an editor of the pet; deletions
// ask with fresh so a clinic change just made already counts.
func (a *app) mayChange(w http.ResponseWriter, r *http.Request, id int, fresh bool) bool {
	ok, err := a.authz.can(r.Context(), person(r).token, "editor", petObject(id), fresh)
	if err != nil {
		authzDown(w, err)
		return false
	}
	if !ok {
		otherClinic(w)
	}
	return ok
}

func (a *app) apiUpdate(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_editar") {
		forbidden(w, "pets_editar")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if _, ok := a.pets.get(id); !ok {
		http.NotFound(w, r)
		return
	}
	var in pet
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "envie nome ou especie", http.StatusBadRequest)
		return
	}
	if !a.mayChange(w, r, id, false) {
		return
	}
	p, _ := a.pets.update(id, strings.TrimSpace(in.Nome), strings.TrimSpace(in.Especie))
	writeJSON(w, http.StatusOK, p)
}

func (a *app) delete(w http.ResponseWriter, r *http.Request) (ok bool) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	p, found := a.pets.get(id)
	if !found {
		http.NotFound(w, r)
		return false
	}
	if !a.mayChange(w, r, id, true) {
		return false
	}
	a.pets.remove(id)
	// The pet is gone; its relation would only linger in the Hub.
	if err := a.authz.write(r.Context(), nil, []relation{petClinic(p)}); err != nil {
		slog.Warn("apagar a clínica do pet excluído no Hub", "pet", id, "erro", err)
	}
	return true
}

func (a *app) apiDelete(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_excluir") {
		forbidden(w, "pets_excluir")
		return
	}
	if a.delete(w, r) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *app) createFromForm(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_criar") {
		http.Error(w, "sem a permissão pets_criar", http.StatusForbidden)
		return
	}
	nome := strings.TrimSpace(r.PostFormValue("nome"))
	if nome != "" {
		_, status, err := a.create(r, pet{Nome: nome, Especie: strings.TrimSpace(r.PostFormValue("especie")), Clinica: r.PostFormValue("clinica")})
		switch {
		case err != nil:
			authzDown(w, err)
			return
		case status == http.StatusForbidden:
			http.Error(w, "Você não é da clínica escolhida.", http.StatusForbidden)
			return
		}
	}
	http.Redirect(w, r, "/"+a.route+"/", http.StatusSeeOther)
}

func (a *app) deleteFromForm(w http.ResponseWriter, r *http.Request) {
	if !can(r, "pets_excluir") {
		http.Error(w, "sem a permissão pets_excluir", http.StatusForbidden)
		return
	}
	if a.delete(w, r) {
		http.Redirect(w, r, "/"+a.route+"/", http.StatusSeeOther)
	}
}

var pageTemplate = template.Must(template.New("pagina").Funcs(template.FuncMap{"clinica": clinicName}).Parse(`<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Cadastro de Pets</title>
<style>
body{font-family:system-ui,sans-serif;max-width:760px;margin:32px auto;padding:0 16px;line-height:1.5;color:#1d1f24}
table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:8px;border-bottom:1px solid #d3d6cf}
code{font-family:ui-monospace,monospace}form{display:inline}.muted{color:#5b5f68}
.box{padding:12px 16px;border:1px solid #8f939b;margin:16px 0}
</style></head><body>
<h1>Cadastro de Pets</h1>
<p class="box">Sistema de exemplo do Hub. Você é <strong>{{.Person.Name}}</strong>.
Permissões recebidas do Hub: {{range .Person.Permissions}}<code>{{.}}</code> {{else}}nenhuma{{end}}<br>
Suas clínicas: {{range $i, $c := .MyClinics}}{{if $i}}, {{end}}{{clinica $c}}{{else}}nenhuma{{end}}</p>
{{if .CanRead}}
<table><thead><tr><th>Nome</th><th>Espécie</th><th>Clínica</th><th></th></tr></thead><tbody>
{{range .Pets}}<tr><td>{{.Nome}}</td><td>{{.Especie}}</td><td>{{clinica .Clinica}}</td><td>{{if and $.CanDelete .Editavel}}<form method="post" action="{{$.Base}}/pets/{{.ID}}/excluir"><button>Excluir</button></form>{{else if $.CanDelete}}<span class="muted">de outra clínica</span>{{end}}</td></tr>{{end}}
</tbody></table>
{{else}}<p>Você não tem a permissão <code>pets_ler</code> para ver os pets.</p>{{end}}
{{if and .CanCreate .MyClinics}}
<h2>Novo pet</h2>
<form method="post" action="{{.Base}}/pets"><label>Nome <input name="nome" required></label> <label>Espécie <input name="especie"></label>
<label>Clínica <select name="clinica">{{range .MyClinics}}<option value="{{.}}">{{clinica .}}</option>{{end}}</select></label> <button>Cadastrar</button></form>
{{end}}
</body></html>`))

func (a *app) page(w http.ResponseWriter, r *http.Request) {
	mine, err := a.editable(r)
	if err != nil {
		authzDown(w, err)
		return
	}
	myClinics, err := a.authz.list(r.Context(), person(r).token, "clinic", "member")
	if err != nil {
		authzDown(w, err)
		return
	}
	slices.Sort(myClinics)
	var pets []listedPet
	for _, p := range a.pets.list() {
		pets = append(pets, listedPet{p, mine[strconv.Itoa(p.ID)]})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, map[string]any{
		"Person":    person(r).Claims,
		"Base":      "/" + a.route,
		"Pets":      pets,
		"MyClinics": myClinics,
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
	var missing []string
	for _, name := range []string{"HUB_JWKS_URL", "HUB_AUTHZ_URL", "HUB_RUNTIME_CREDENTIAL"} {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintln(os.Stderr, "cadastro-pets: defina", strings.Join(missing, ", "), "(veja docs/authz-api.md)")
		os.Exit(1)
	}
	a := &app{
		route:    env("HUB_ROUTE", "cadastro-pets"),
		verifier: identity.NewVerifier(os.Getenv("HUB_JWKS_URL"), nil),
		authz:    newHubAuthz(strings.TrimSuffix(os.Getenv("HUB_AUTHZ_URL"), "/"), os.Getenv("HUB_RUNTIME_CREDENTIAL")),
		pets:     newStore(),
	}
	go a.seedUntilDone(context.Background())
	addr := env("PETS_ADDR", ":8080")
	slog.Info("cadastro-pets no ar", "addr", addr, "rota", a.route)
	srv := &http.Server{Addr: addr, Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "cadastro-pets:", err)
		os.Exit(1)
	}
}
