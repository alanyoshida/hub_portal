//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/testutil/kclogin"
)

func hubURL() string {
	if v := os.Getenv("HUB_E2E_URL"); v != "" {
		return v
	}
	return "http://localhost:18000"
}

// systemURL is the origin of a system, from HUB_E2E_SYSTEMS_URL, the same
// pattern as the gateway's HUB_SYSTEMS_URL.
func systemURL(route string) string {
	pattern := os.Getenv("HUB_E2E_SYSTEMS_URL")
	if pattern == "" {
		pattern = "http://{rota}.localhost:18000"
	}
	return strings.Replace(pattern, "{rota}", route, 1)
}

func isLocal(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || strings.HasSuffix(host, ".localhost")
}

// localJar treats http://localhost and http://*.localhost as secure origins,
// as browsers do, so the Hub's Secure cookies work against the local
// environment.
type localJar struct{ *cookiejar.Jar }

func secureURL(u *url.URL) *url.URL {
	if u.Scheme == "http" && isLocal(u.Hostname()) {
		c := *u
		c.Scheme = "https"
		return &c
	}
	return u
}

func (j localJar) SetCookies(u *url.URL, cs []*http.Cookie) { j.Jar.SetCookies(secureURL(u), cs) }
func (j localJar) Cookies(u *url.URL) []*http.Cookie        { return j.Jar.Cookies(secureURL(u)) }

type browser struct {
	t *testing.T
	c *http.Client
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, c: &http.Client{Jar: localJar{jar}, Transport: localTransport}}
}

// localTransport sends *.localhost to the loopback address, as browsers do,
// whatever the machine's resolver says.
var localTransport = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	var d net.Dialer
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, port, err := net.SplitHostPort(addr); err == nil && strings.HasSuffix(host, ".localhost") {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
		return d.DialContext(ctx, network, addr)
	}
	return t
}()

// enter opens a page of a system the way a browser does: without a session
// at the system's origin, the gateway sends it through the Hub and back.
// It returns the last response, wherever it landed.
func (b *browser) enter(route, path string) *http.Response {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, systemURL(route)+path, nil)
	req.Header.Set("Accept", "text/html")
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatalf("abrir %s: %v", route, err)
	}
	return resp
}

// at sends a request to a system's origin, with JSON when body is not nil,
// and extra headers.
func (b *browser) at(route, method, path string, body any, headers ...string) (int, []byte) {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rd = strings.NewReader(string(buf))
	}
	req, err := http.NewRequest(method, systemURL(route)+path, rd)
	if err != nil {
		b.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// cookie returns the value of a cookie the browser keeps for origin.
func (b *browser) cookie(origin, name string) string {
	u, _ := url.Parse(origin)
	for _, c := range b.c.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// login opens path on the Hub, logs in on the Keycloak page and returns the
// page the Hub sends the browser back to.
func (b *browser) login(path, username string) *http.Response {
	b.t.Helper()
	page, err := b.c.Get(hubURL() + path)
	if err != nil {
		b.t.Fatalf("abrir o Hub: %v", err)
	}
	if !strings.HasPrefix(page.Request.URL.String(), keycloakURL()) {
		b.t.Fatalf("esperava a tela de login do Keycloak, chegou em %s", page.Request.URL)
	}
	resp, err := kclogin.SubmitCredentials(b.c, page, username, "dev-senha-123")
	if err != nil {
		b.t.Fatal(err)
	}
	if !strings.HasPrefix(resp.Request.URL.String(), hubURL()) {
		b.t.Fatalf("depois do login esperava voltar ao Hub, ficou em %s", resp.Request.URL)
	}
	return resp
}

func (b *browser) getJSON(path string, v any) int {
	b.t.Helper()
	resp, err := b.c.Get(hubURL() + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	if v != nil && resp.StatusCode == http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(body, v); err != nil {
			b.t.Fatalf("resposta de %s não é JSON: %s", path, body)
		}
	}
	return resp.StatusCode
}

func (b *browser) send(method, path string, body any) (int, []byte) {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rd = strings.NewReader(string(buf))
	}
	req, err := http.NewRequest(method, hubURL()+path, rd)
	if err != nil {
		b.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// issueKey issues a registration key as the logged-in admin and returns its value.
func (b *browser) issueKey(name string) string {
	b.t.Helper()
	code, body := b.send(http.MethodPost, "/api/admin/registration-keys", map[string]string{"name": name})
	if code != http.StatusCreated {
		b.t.Fatalf("emitir chave: esperava 201, veio %d: %s", code, body)
	}
	var k struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(body, &k)
	return k.Value
}
