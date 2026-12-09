package devhub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/authzapi"
	"github.com/alanyoshida/hub_portal/internal/hubmenu"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

const clinicModule = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_excluir: [role#assignee]

type clinic
  relations
    define member: [user, group#member]

type pet
  relations
    define clinic: [clinic]
    define editor: member from clinic
`

const devYAML = `route: cadastro-pets
upstream: UPSTREAM
model: model.fga
people:
  - id: carla
    name: Carla Usuária
    groups: [veterinarios]
    permissions: [pets_ler]
  - id: davi
    name: Davi
    groups: [recepcao]
relations:
  - object: {type: clinic, id: centro}
    relation: member
    subject: {type: group, id: veterinarios, relation: member}
  - object: {type: pet, id: "7"}
    relation: clinic
    subject: {type: clinic, id: centro}
`

// newHub writes hub-dev.yaml and the model to a temp dir and starts a Hub in
// front of upstream.
func newHub(t *testing.T, upstream string) *Hub {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "model.fga"), []byte(clinicModule), 0o644)
	os.WriteFile(filepath.Join(dir, "hub-dev.yaml"), []byte(strings.Replace(devYAML, "UPSTREAM", upstream, 1)), 0o644)
	cfg, err := LoadConfig(filepath.Join(dir, "hub-dev.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

func TestTokenValidatesWithThePublishedKeys(t *testing.T) {
	h := newHub(t, "http://localhost:1")
	srv := httptest.NewServer(h.PublicHandler())
	defer srv.Close()
	raw, err := h.Token(h.Config.Person("carla"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := identity.NewVerifier(srv.URL+JWKSPath, srv.Client()).Verify(context.Background(), raw, "cadastro-pets")
	if err != nil || c.Subject != "carla" || c.Name != "Carla Usuária" || !slices.Equal(c.Groups, []string{"veterinarios"}) || !slices.Equal(c.Permissions, []string{"pets_ler"}) {
		t.Fatalf("token = %+v %v", c, err)
	}
	raw, _ = h.Token(h.Config.Person("davi"))
	if c, _ := h.Signer.Verifier().Verify(context.Background(), raw, "cadastro-pets"); c.Permissions == nil {
		t.Fatal("o token de um sistema sempre traz a lista de permissões")
	}
}

func TestLocalAuthorizationFollowsTheModel(t *testing.T) {
	h := newHub(t, "http://localhost:1")
	srv := httptest.NewServer(h.AuthzHandler())
	defer srv.Close()
	post := func(path, header, value string, body any) (int, map[string]any) {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(raw))
		req.Header.Set(header, value)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	carla, _ := h.Token(h.Config.Person("carla"))
	davi, _ := h.Token(h.Config.Person("davi"))
	check := map[string]any{"checks": []map[string]any{
		{"relation": "editor", "object": map[string]string{"type": "pet", "id": "7"}},
		{"relation": "editor", "object": map[string]string{"type": "pet", "id": "8"}},
	}}
	code, out := post(authzapi.CheckPath, identity.Header, carla, check)
	if code != 200 || out["results"].([]any)[0].(map[string]any)["allowed"] != true || out["results"].([]any)[1].(map[string]any)["allowed"] != false {
		t.Fatalf("carla: %d %v", code, out)
	}
	if code, _ := post(authzapi.CheckPath, identity.Header, davi, check); code != 200 {
		t.Fatal("davi deveria poder checar")
	}

	write := map[string]any{"writes": []authzapi.Relation{{Object: authzapi.Object{Type: "pet", ID: "8"}, Relation: "clinic", Subject: authzapi.Subject{Type: "clinic", ID: "centro"}}}}
	if code, _ := post(authzapi.WritePath, "Authorization", "Bearer errada", write); code != 401 {
		t.Fatalf("credencial errada: %d", code)
	}
	if code, out := post(authzapi.WritePath, "Authorization", "Bearer "+h.Config.Credential, write); code != 200 {
		t.Fatalf("gravar: %d %v", code, out)
	}
	code, out = post(authzapi.ListObjectsPath, identity.Header, carla, map[string]any{"type": "pet", "relation": "editor", "fresh": true})
	got := []string{}
	for _, o := range out["objects"].([]any) {
		got = append(got, o.(string))
	}
	slices.Sort(got)
	if code != 200 || !slices.Equal(got, []string{"7", "8"}) {
		t.Fatalf("listagem: %d %v", code, out)
	}
	if code, out := post(authzapi.CheckPath, identity.Header, carla, map[string]any{"checks": []map[string]any{{"relation": "dono", "object": map[string]string{"type": "vacina", "id": "1"}}}}); code != 400 || out["error"] != "fora_do_modelo" {
		t.Fatalf("tipo fora do modelo: %d %v", code, out)
	}
}

type seen struct {
	Path     string
	Identity string
	Cookie   string
}

func upstream(t *testing.T) (*httptest.Server, *[]seen) {
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, seen{Path: r.URL.RequestURI(), Identity: r.Header.Get(identity.Header), Cookie: r.Header.Get("Cookie")})
		io.WriteString(w, "ok")
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestProxyServesAtTheRootAndSwitchesPeople(t *testing.T) {
	up, got := upstream(t)
	h := newHub(t, up.URL)
	pub := httptest.NewServer(h.PublicHandler())
	defer pub.Close()
	client := pub.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	subjectOf := func(raw string) string {
		c, err := h.Signer.Verifier().Verify(context.Background(), raw, "cadastro-pets")
		if err != nil {
			t.Fatalf("token inválido: %v", err)
		}
		return c.Subject
	}

	req, _ := http.NewRequest(http.MethodGet, pub.URL+"/pets/7?x=1", nil)
	req.Header.Set(identity.Header, "forjado")
	req.AddCookie(&http.Cookie{Name: "tema", Value: "claro"})
	if resp, err := client.Do(req); err != nil || resp.StatusCode != 200 {
		t.Fatalf("proxy: %v %v", resp, err)
	}
	last := (*got)[len(*got)-1]
	if last.Path != "/pets/7?x=1" || subjectOf(last.Identity) != "carla" || last.Cookie != "tema=claro" {
		t.Fatalf("requisição recebida pelo sistema = %+v", last)
	}

	// Header switch, for scripts.
	req, _ = http.NewRequest(http.MethodGet, pub.URL+"/", nil)
	req.Header.Set(PersonHeader, "davi")
	client.Do(req)
	if subjectOf((*got)[len(*got)-1].Identity) != "davi" {
		t.Fatal("o cabeçalho deveria escolher davi")
	}

	// Cookie switch from the page, without restarting anything.
	resp, err := client.PostForm(pub.URL+DevPage, url.Values{"pessoa": {"davi"}})
	if err != nil || resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("troca de pessoa: %v %v", resp, err)
	}
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == PersonCookie {
			cookie = c
		}
	}
	req, _ = http.NewRequest(http.MethodGet, pub.URL+"/", nil)
	req.AddCookie(cookie)
	client.Do(req)
	last = (*got)[len(*got)-1]
	if subjectOf(last.Identity) != "davi" || strings.Contains(last.Cookie, PersonCookie) {
		t.Fatalf("depois da troca = %+v", last)
	}

	before := len(*got)
	for _, p := range []string{"/_hub/outra-coisa", "/_hub", "/_hub/auth/logout"} {
		if resp, _ := client.Get(pub.URL + p); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s é do Hub e não existe: %d", p, resp.StatusCode)
		}
	}
	if len(*got) != before {
		t.Fatal("nada sob /_hub/ chega ao sistema")
	}
	if resp, _ := client.Get(pub.URL + DevPage); resp.StatusCode != 200 {
		t.Fatalf("página de pessoas = %d", resp.StatusCode)
	}
}

func TestConfigErrors(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hub-dev.yaml")
	os.WriteFile(p, []byte("route: X\nupstream: localhost\npeople: []\nextra: 1\n"), 0o644)
	if _, err := LoadConfig(p); err == nil {
		t.Fatal("campo desconhecido deveria falhar")
	}
	os.WriteFile(p, []byte("route: X\nupstream: localhost\npeople: []\n"), 0o644)
	_, err := LoadConfig(p)
	if err == nil || !strings.Contains(err.Error(), "route") || !strings.Contains(err.Error(), "upstream") || !strings.Contains(err.Error(), "people") {
		t.Fatalf("erros de configuração = %v", err)
	}
}

func TestEmulatorShowsTheHubMenu(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/api/pets") {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[]`)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<html><head><title>pets</title></head><body></body></html>")
	}))
	defer up.Close()
	h := newHub(t, up.URL)
	h.Config.Name = "Cadastro de Pets"
	pub := httptest.NewServer(h.PublicHandler())
	defer pub.Close()
	get := func(path string, header ...string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodGet, pub.URL+path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		resp, err := pub.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(body)
	}

	if _, body := get("/", "Sec-Fetch-Dest", "document"); !strings.Contains(body, "<head>"+hubmenu.Tag) {
		t.Fatalf("a página deveria trazer o menu: %s", body)
	}
	if _, body := get("/api/pets", "Sec-Fetch-Dest", "empty"); body != "[]" {
		t.Fatalf("a API não muda: %s", body)
	}
	if resp, _ := get(hubmenu.Path); resp.StatusCode != 200 {
		t.Fatalf("script do menu: %d", resp.StatusCode)
	}
	_, state := get("/_hub/menu/estado", PersonHeader, "davi")
	for _, want := range []string{`"subject":"davi"`, `"name":"Cadastro de Pets"`, `"route":"cadastro-pets"`, `"current":"cadastro-pets"`, `"url":"` + pub.URL + `/"`, `"hub_home":"` + pub.URL + DevPage + `"`} {
		if !strings.Contains(state, want) {
			t.Fatalf("estado do menu sem %s: %s", want, state)
		}
	}
	client := pub.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Post(pub.URL+"/_hub/sair", "", nil)
	if err != nil || resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != DevPage {
		t.Fatalf("saída no emulador: %v %v", resp, err)
	}
}

func TestEmulatorTakesNotifications(t *testing.T) {
	h := newHub(t, "http://localhost:1")
	authz := httptest.NewServer(h.AuthzHandler())
	defer authz.Close()
	pub := httptest.NewServer(h.PublicHandler())
	defer pub.Close()
	send := func(cred, body string) int {
		req, _ := http.NewRequest(http.MethodPost, authz.URL+notify.SendPath, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+cred)
		resp, err := authz.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := send("errada", `{"title":"x","audience":"users"}`); code != http.StatusUnauthorized {
		t.Fatalf("credencial errada: %d", code)
	}
	if code := send(h.Config.Credential, `{"title":"x","audience":"users","link":"/_hub/sair"}`); code != http.StatusBadRequest {
		t.Fatalf("link sob /_hub/: %d", code)
	}
	if code := send(h.Config.Credential, `{"title":"Só para carla","audience":"people","subjects":["carla"],"urgent":true}`); code != http.StatusCreated {
		t.Fatalf("envio: %d", code)
	}
	list := func(person string) string {
		req, _ := http.NewRequest(http.MethodGet, pub.URL+"/_hub/menu/estado", nil)
		req.Header.Set(PersonHeader, person)
		resp, err := pub.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if c, d := list("carla"), list("davi"); !strings.Contains(c, "Só para carla") || !strings.Contains(c, `"unread":1`) || strings.Contains(d, "Só para carla") {
		t.Fatalf("carla: %s\ndavi: %s", c, d)
	}
}

// TestLocalKeyIsStable: every run signs with the same key, so systems keep
// their cached keys between runs of the emulator and the conformance suite.
func TestLocalKeyIsStable(t *testing.T) {
	a := newHub(t, "http://localhost:1")
	b := newHub(t, "http://localhost:1")
	tok, err := a.Token(a.Config.Person("carla"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Signer.Verifier().Verify(context.Background(), tok, "cadastro-pets"); err != nil {
		t.Fatalf("o token de um Hub local deveria valer no outro: %v", err)
	}
	other, _ := RandomSigner()
	foreign, _ := other.Issue(identity.Claims{Subject: "x", Permissions: []string{}}, "cadastro-pets")
	if _, err := a.Signer.Verifier().Verify(context.Background(), foreign, "cadastro-pets"); err == nil {
		t.Fatal("uma chave aleatória não pode valer")
	}
}
