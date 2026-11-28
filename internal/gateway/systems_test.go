package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/testutil/fgatest"
)

const petsModule = `module cadastro-pets

extend type system
  relations
    define pets_ler: [role#assignee]
    define pets_criar: [role#assignee]
    define pets_excluir: [role#assignee]
`

type echoed struct {
	Method   string `json:"method"`
	URI      string `json:"uri"`
	Body     string `json:"body"`
	Host     string `json:"host"`
	Identity string `json:"identity"`
	Cookie   string `json:"cookie"`
}

// echoBackend stands in for a system: it answers with what it received.
func echoBackend(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		writeJSON(w, http.StatusOK, echoed{
			Method: r.Method, URI: r.URL.RequestURI(), Body: string(body), Host: r.Host,
			Identity: r.Header.Get(identity.Header), Cookie: r.Header.Get("Cookie"),
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

type liveSystem struct {
	ID, Route, Store string
	roles            map[string]string // group -> role id
}

// liveSystem registers an approved system at backend, with a store holding
// the pets model and, for each group, a role with the given permissions.
func (h *harness) liveSystem(route, backend string, grants map[string][]string) liveSystem {
	h.t.Helper()
	ctx := context.Background()
	addr := strings.TrimPrefix(backend, "http://")
	s := liveSystem{Route: route, roles: map[string]string{}}
	model, perms, err := authz.Compile(petsModule)
	if err != nil {
		h.t.Fatal(err)
	}
	s.Store = fgatest.Store(h.t, h.fga)
	if _, err := h.fga.WriteModel(ctx, s.Store, model); err != nil {
		h.t.Fatal(err)
	}
	err = h.pool.QueryRow(ctx, `
		INSERT INTO systems (name, route, internal_address, status, owner_group, fga_store_id)
		VALUES ('Cadastro de Pets', $1, $2, 'approved', 'time-pets', $3) RETURNING id`, route, addr, s.Store).Scan(&s.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	h.pool.Exec(ctx, `INSERT INTO permission_models (system_id, version, module, permissions, published_by) VALUES ($1, 1, $2, $3, 'teste')`, s.ID, petsModule, perms)
	for group, ps := range grants {
		var role string
		h.pool.QueryRow(ctx, `INSERT INTO roles (system_id, name) VALUES ($1, $2) RETURNING id`, s.ID, "role-"+group).Scan(&role)
		h.pool.Exec(ctx, `INSERT INTO role_grants (role_id, group_name) VALUES ($1, $2)`, role, group)
		tuples := []authz.Tuple{authz.RoleAccess(role, route), authz.RoleGrant(group, role)}
		for _, p := range ps {
			h.pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission) VALUES ($1, $2)`, role, p)
			tuples = append(tuples, authz.RolePermission(role, p, route))
		}
		if err := h.fga.Write(ctx, s.Store, tuples, nil); err != nil {
			h.t.Fatal(err)
		}
		s.roles[group] = role
	}
	return s
}

// forgetDecisions makes the next request ask OpenFGA again, as it would after
// the cache window.
func (h *harness) forgetDecisions() {
	h.gw.systems.mu.Lock()
	clear(h.gw.systems.decisions)
	h.gw.systems.mu.Unlock()
}

func (h *harness) send(method, target, body string, header http.Header, cookies ...*http.Cookie) *http.Response {
	h.t.Helper()
	req := httptest.NewRequest(method, publicURL+target, strings.NewReader(body))
	for k, v := range header {
		req.Header[k] = v
	}
	for _, c := range cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return rec.Result()
}

var navigation = http.Header{"Accept": {"text/html"}, "Sec-Fetch-Mode": {"navigate"}}
var apiCall = http.Header{"Accept": {"application/json"}}

func decodeEcho(t *testing.T, resp *http.Response) echoed {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("esperava a resposta do sistema (200), veio %d: %s", resp.StatusCode, bodyString(resp))
	}
	var e echoed
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestForwardPreservesTheRequest(t *testing.T) {
	h := newHarness(t)
	backend, _ := echoBackend(t)
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")

	hdr := http.Header{"Accept": {"application/json"}, identity.Header: {"forjado"}}
	e := decodeEcho(t, h.send(http.MethodPost, "/cadastro-pets/pets?pagina=2", `{"nome":"Rex"}`, hdr, sess,
		&http.Cookie{Name: "preferencia", Value: "escuro"}))
	if e.Method != http.MethodPost || e.URI != "/cadastro-pets/pets?pagina=2" || e.Body != `{"nome":"Rex"}` || e.Host != "hub.test" {
		t.Fatalf("o sistema deveria receber a requisição intacta: %+v", e)
	}
	if e.Cookie != "preferencia=escuro" {
		t.Errorf("cookies do Hub não podem chegar ao sistema: %q", e.Cookie)
	}
	if e.Identity == "forjado" || e.Identity == "" {
		t.Errorf("o cabeçalho de identidade deve ser o do gateway: %q", e.Identity)
	}
}

func TestSystemReceivesItsTokenWithPermissions(t *testing.T) {
	h := newHarness(t)
	backend, _ := echoBackend(t)
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler", "pets_criar"}})
	sess := h.login("carla", "/")

	e := decodeEcho(t, h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess))
	jwks := httptest.NewServer(h.signer.JWKSHandler())
	defer jwks.Close()
	v := identity.NewVerifier(jwks.URL, jwks.Client())
	c, err := v.Verify(context.Background(), e.Identity, "cadastro-pets")
	if err != nil {
		t.Fatalf("o token deveria valer para a audiência do sistema: %v", err)
	}
	if c.Subject != "sub-carla" || !slices.Equal(c.Permissions, []string{"pets_criar", "pets_ler"}) {
		t.Fatalf("identidade = %+v", c)
	}
	if _, err := v.Verify(context.Background(), e.Identity, "agenda"); err == nil {
		t.Fatal("o token de um sistema não pode valer em outro")
	}
}

func TestRoleWithoutPermissionsStillEnters(t *testing.T) {
	h := newHarness(t)
	backend, _ := echoBackend(t)
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": nil})
	sess := h.login("carla", "/")
	e := decodeEcho(t, h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess))

	jwks := httptest.NewServer(h.signer.JWKSHandler())
	defer jwks.Close()
	c, _ := identity.NewVerifier(jwks.URL, jwks.Client()).Verify(context.Background(), e.Identity, "cadastro-pets")
	if c.Permissions == nil || len(c.Permissions) != 0 {
		t.Fatalf("esperava lista vazia de permissões, veio %#v", c.Permissions)
	}
}

func TestSystemRoutesWithoutSession(t *testing.T) {
	h := newHarness(t)
	backend, calls := echoBackend(t)
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})

	resp := h.send(http.MethodGet, "/cadastro-pets/pets/7", "", navigation)
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), h.idp.Issuer()) {
		t.Fatalf("navegação sem sessão deveria ir ao login, veio %d", resp.StatusCode)
	}
	var returnTo string
	h.pool.QueryRow(context.Background(), `SELECT return_to FROM login_states`).Scan(&returnTo)
	if returnTo != "/cadastro-pets/pets/7" {
		t.Errorf("depois do login deveria voltar ao link direto, guardou %q", returnTo)
	}

	resp = h.send(http.MethodGet, "/cadastro-pets/api/pets", "", apiCall)
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("Location") != "" {
		t.Fatalf("chamada sem sessão deveria receber 401 sem redirecionar, veio %d", resp.StatusCode)
	}
	if *calls != 0 {
		t.Fatal("nada pode chegar ao sistema sem sessão")
	}
}

func TestEntryBarrier(t *testing.T) {
	h := newHarness(t)
	backend, calls := echoBackend(t)
	sys := h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"outro-grupo": {"pets_ler"}})
	sess := h.login("carla", "/")

	resp := h.send(http.MethodGet, "/cadastro-pets/", "", navigation, sess)
	body := bodyString(resp)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "Você não tem acesso a Cadastro de Pets") || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("pessoa sem role deveria ver a página de recusa (403), veio %d: %s", resp.StatusCode, body)
	}
	resp = h.send(http.MethodGet, "/cadastro-pets/api/pets", "", apiCall, sess)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("chamada recusada deveria receber 403 em JSON, veio %d", resp.StatusCode)
	}
	if *calls != 0 {
		t.Fatal("a requisição recusada não pode chegar ao sistema")
	}

	// Granting access to carla's group, then taking it away again.
	var role string
	h.pool.QueryRow(context.Background(), `INSERT INTO roles (system_id, name) VALUES ($1, 'Vets') RETURNING id`, sys.ID).Scan(&role)
	h.pool.Exec(context.Background(), `INSERT INTO role_grants (role_id, group_name) VALUES ($1, 'veterinarios')`, role)
	grant := []authz.Tuple{authz.RoleAccess(role, sys.Route), authz.RoleGrant("veterinarios", role)}
	h.fga.Write(context.Background(), sys.Store, grant, nil)
	h.forgetDecisions()
	decodeEcho(t, h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess))

	h.fga.Write(context.Background(), sys.Store, nil, grant)
	if resp := h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess); resp.StatusCode != http.StatusOK {
		t.Fatalf("dentro da janela de cache a decisão anterior ainda vale, veio %d", resp.StatusCode)
	}
	h.forgetDecisions()
	if resp := h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("depois da janela a retirada deveria valer, veio %d", resp.StatusCode)
	}
	if decisionTTL > 10*time.Second {
		t.Fatal("a janela de cache não pode passar de 10 segundos")
	}
}

func TestOnlyApprovedSystemsAreRouted(t *testing.T) {
	h := newHarness(t)
	backend, calls := echoBackend(t)
	sys := h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	ctx := context.Background()

	e, ok, err := h.gw.systems.catalog.lookup(ctx, "cadastro-pets")
	if err != nil || !ok || e.Target.Host != strings.TrimPrefix(backend.URL, "http://") || len(e.Permissions) != 3 {
		t.Fatalf("catálogo = %+v %v %v", e, ok, err)
	}
	h.pool.Exec(ctx, `UPDATE systems SET status = 'disabled' WHERE id = $1`, sys.ID)
	if _, ok, _ := h.gw.systems.catalog.lookup(ctx, "cadastro-pets"); !ok {
		t.Fatal("dentro da janela o catálogo ainda tem o sistema")
	}
	h.gw.systems.catalog.mu.Lock()
	h.gw.systems.catalog.loaded = time.Now().Add(-catalogTTL)
	h.gw.systems.catalog.mu.Unlock()
	if _, ok, _ := h.gw.systems.catalog.lookup(ctx, "cadastro-pets"); ok {
		t.Fatal("depois da janela o sistema desativado sai do catálogo")
	}

	sess := h.login("carla", "/")
	resp := h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, sess)
	if resp.StatusCode != http.StatusOK || *calls != 0 {
		t.Fatalf("rota de sistema desativado vai para o Hub, não para o sistema (%d, %d chamadas)", resp.StatusCode, *calls)
	}
}

func TestUnavailableSystemPage(t *testing.T) {
	h := newHarness(t)
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	h.liveSystem("cadastro-pets", dead.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")

	resp := h.send(http.MethodGet, "/cadastro-pets/", "", navigation, sess)
	body := bodyString(resp)
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(body, "Cadastro de Pets está indisponível") {
		t.Fatalf("esperava a página de indisponível (502), veio %d: %s", resp.StatusCode, body)
	}
}

func TestStreamingAndWebSocket(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "websocket" {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			fmt.Fprint(buf, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
			buf.Flush()
			line, _ := buf.ReadString('\n')
			fmt.Fprint(buf, "eco: "+line)
			buf.Flush()
			return
		}
		fmt.Fprint(w, "primeiro\n")
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprint(w, "segundo\n")
	}))
	defer backend.Close()
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")
	front := httptest.NewServer(h.h)
	defer front.Close()

	req, _ := http.NewRequest(http.MethodGet, front.URL+"/cadastro-pets/eventos", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: sess.Value})
	resp, err := front.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(resp.Body)
	first, _ := r.ReadString('\n')
	if first != "primeiro\n" {
		t.Fatalf("o primeiro pedaço deveria chegar antes do fim da resposta, veio %q", first)
	}
	close(release)
	rest, _ := io.ReadAll(r)
	resp.Body.Close()
	if string(rest) != "segundo\n" {
		t.Fatalf("resto = %q", rest)
	}

	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET /cadastro-pets/ws HTTP/1.1\r\nHost: hub.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nCookie: %s=%s\r\n\r\n", sessionCookie, sess.Value)
	br := bufio.NewReader(conn)
	status, _ := br.ReadString('\n')
	if !strings.Contains(status, "101") {
		t.Fatalf("esperava 101 Switching Protocols, veio %q", status)
	}
	for {
		l, _ := br.ReadString('\n')
		if l == "\r\n" || l == "" {
			break
		}
	}
	fmt.Fprint(conn, "olá\n")
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	echo, _ := br.ReadString('\n')
	if echo != "eco: olá\n" {
		t.Fatalf("a conexão deveria ir e voltar pelo gateway, veio %q", echo)
	}
}

func TestEntriesAndRefusalsAreAuditedOncePerSession(t *testing.T) {
	h := newHarness(t)
	backend, _ := echoBackend(t)
	sys := h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	count := func(action string) int {
		var n int
		h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = $1 AND system_id = $2`, action, sys.ID).Scan(&n)
		return n
	}

	carla := h.login("carla", "/")
	for range 3 {
		decodeEcho(t, h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, carla))
		h.forgetDecisions()
	}
	if n := count("entrar"); n != 1 {
		t.Fatalf("esperava uma entrada registrada, há %d", n)
	}

	ana := h.login("ana", "/")
	for range 3 {
		h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, ana)
		h.forgetDecisions()
	}
	if n := count("acesso_recusado"); n != 1 {
		t.Fatalf("esperava uma recusa registrada, há %d", n)
	}

	h.send(http.MethodPost, "/_hub/auth/logout", "", nil, carla)
	carla = h.login("carla", "/")
	decodeEcho(t, h.send(http.MethodGet, "/cadastro-pets/", "", apiCall, carla))
	if n := count("entrar"); n != 2 {
		t.Fatalf("uma nova sessão deveria registrar nova entrada, há %d", n)
	}
}
