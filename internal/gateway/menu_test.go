package gateway

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/hubmenu"
)

const systemPage = "<!doctype html><html><head><title>Pets</title></head><body><h1>Pets</h1></body></html>"

// pageBackend answers HTML pages, a JSON API and an HTML fragment, and
// compresses with gzip or brotli when the path asks for it.
func pageBackend(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/pets"):
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[{"nome":"Rex"}]`)
		case strings.HasSuffix(r.URL.Path, "/gzip"):
			if r.Header.Get("Accept-Encoding") != "gzip" {
				http.Error(w, "esperava Accept-Encoding: gzip, veio "+r.Header.Get("Accept-Encoding"), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			io.WriteString(zw, systemPage)
			zw.Close()
		case strings.HasSuffix(r.URL.Path, "/brotli"):
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "br")
			io.WriteString(w, "bytes-em-brotli")
		case strings.HasSuffix(r.URL.Path, "/inexistente"):
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, "<html><head></head><body>não achei</body></html>")
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, systemPage)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

var document = http.Header{"Accept": {"text/html"}, "Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"document"}}

func TestMenuOnSystemPages(t *testing.T) {
	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")
	withMenu := strings.Replace(systemPage, "<head>", "<head>"+hubmenu.Tag, 1)

	cases := []struct {
		name   string
		path   string
		header http.Header
		want   string
		status int
	}{
		{"página", "/cadastro-pets/", document, withMenu, 200},
		{"página com gzip", "/cadastro-pets/gzip", document, withMenu, 200},
		{"página de erro do sistema", "/cadastro-pets/inexistente", document, "<html><head>" + hubmenu.Tag + "</head><body>não achei</body></html>", 404},
		{"api", "/cadastro-pets/api/pets", apiCall, `[{"nome":"Rex"}]`, 200},
		{"fragmento por fetch", "/cadastro-pets/", http.Header{"Accept": {"text/html"}, "Sec-Fetch-Mode": {"cors"}, "Sec-Fetch-Dest": {"empty"}}, systemPage, 200},
		{"iframe", "/cadastro-pets/", http.Header{"Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"iframe"}}, systemPage, 200},
		{"brotli passa sem menu", "/cadastro-pets/brotli", document, "bytes-em-brotli", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := h.send(http.MethodGet, c.path, "", c.header, sess)
			body := bodyString(resp)
			if resp.StatusCode != c.status || body != c.want {
				t.Fatalf("%d %q\nesperava %d %q", resp.StatusCode, body, c.status, c.want)
			}
			if resp.Header.Get("Content-Encoding") == "gzip" {
				t.Fatal("a página reescrita segue sem compressão")
			}
		})
	}
}

func TestHubPagesHaveNoInjectedMenu(t *testing.T) {
	h := newHarness(t)
	sess := h.login("carla", "/")
	resp := h.send(http.MethodGet, "/", "", document, sess)
	if strings.Contains(bodyString(resp), "_hub/menu.js") {
		t.Fatal("as telas do Hub não recebem o menu dos sistemas")
	}
}

func TestMenuScriptIsServed(t *testing.T) {
	h := newHarness(t)
	resp := h.send(http.MethodGet, hubmenu.Path, "", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("script do menu = %d %v", resp.StatusCode, resp.Header)
	}
}

// TestStreamedPageWithMenu: the start of a page reaches the browser, with the
// menu, before the system finishes it.
func TestStreamedPageWithMenu(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><head><title>t</title></head><body>\n<p>primeiro</p>\n")
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprint(w, "<p>segundo</p></body></html>")
	}))
	defer backend.Close()
	h.liveSystem("cadastro-pets", backend.URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")
	front := httptest.NewServer(h.h)
	defer front.Close()

	req, _ := http.NewRequest(http.MethodGet, front.URL+"/cadastro-pets/relatorio", nil)
	req.Header = document.Clone()
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: sess.Value})
	resp, err := front.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(resp.Body)
	head, _ := r.ReadString('\n')
	first, _ := r.ReadString('\n')
	if !strings.Contains(head, hubmenu.Tag) || first != "<p>primeiro</p>\n" {
		t.Fatalf("o começo deveria chegar antes do fim, com o menu: %q %q", head, first)
	}
	close(release)
	rest, _ := io.ReadAll(r)
	resp.Body.Close()
	if string(rest) != "<p>segundo</p></body></html>" {
		t.Fatalf("resto = %q", rest)
	}
}

// TestUnsupportedEncodingIsLoggedOnce: one warning per system, not one per page.
func TestUnsupportedEncodingIsLoggedOnce(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	h := newHarness(t)
	h.liveSystem("cadastro-pets", pageBackend(t).URL, map[string][]string{"veterinarios": {"pets_ler"}})
	sess := h.login("carla", "/")
	for range 3 {
		bodyString(h.send(http.MethodGet, "/cadastro-pets/brotli", "", document, sess))
	}
	if n := strings.Count(buf.String(), "sem o menu do Hub"); n != 1 {
		t.Fatalf("avisos = %d:\n%s", n, buf.String())
	}
}
