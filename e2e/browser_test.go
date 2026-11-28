//go:build e2e

package e2e

import (
	"encoding/json"
	"io"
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

// localJar treats http://localhost as a secure origin, as browsers do, so the
// Hub's Secure cookies work against the local environment.
type localJar struct{ *cookiejar.Jar }

func secureURL(u *url.URL) *url.URL {
	if u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") {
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
	return &browser{t: t, c: &http.Client{Jar: localJar{jar}}}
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
