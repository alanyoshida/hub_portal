package hubmenu

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func page(contentType, encoding string, body []byte) *http.Response {
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}
	resp.Header.Set("Content-Type", contentType)
	resp.Header.Set("Content-Length", "123")
	resp.Header.Set("ETag", `"v1"`)
	if encoding != "" {
		resp.Header.Set("Content-Encoding", encoding)
	}
	return resp
}

func request(method string, header ...string) *http.Request {
	r := httptest.NewRequest(method, "/cadastro-pets/", nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	return r
}

var html = []byte("<html><head><title>t</title></head><body>oi</body></html>")

func TestWhichRequestsAreNavigations(t *testing.T) {
	cases := map[string]struct {
		req  *http.Request
		want bool
	}{
		"documento":                {request("GET", "Sec-Fetch-Dest", "document", "Sec-Fetch-Mode", "navigate"), true},
		"fetch":                    {request("GET", "Sec-Fetch-Dest", "empty", "Sec-Fetch-Mode", "cors", "Accept", "text/html"), false},
		"iframe":                   {request("GET", "Sec-Fetch-Dest", "iframe", "Sec-Fetch-Mode", "navigate"), false},
		"sem Sec-Fetch, html":      {request("GET", "Accept", "text/html,application/xhtml+xml"), true},
		"sem Sec-Fetch, htmx":      {request("GET", "Accept", "text/html", "HX-Request", "true"), false},
		"sem Sec-Fetch, XHR":       {request("GET", "Accept", "text/html", "X-Requested-With", "XMLHttpRequest"), false},
		"sem Sec-Fetch, json":      {request("GET", "Accept", "application/json"), false},
		"HEAD":                     {request("HEAD", "Sec-Fetch-Dest", "document"), false},
		"POST de formulário":       {request("POST", "Sec-Fetch-Dest", "document"), false},
		"só Sec-Fetch-Mode navega": {request("GET", "Sec-Fetch-Mode", "navigate"), true},
	}
	for name, c := range cases {
		if got := IsNavigation(c.req); got != c.want {
			t.Errorf("%s: %v, esperava %v", name, got, c.want)
		}
	}
}

func TestRewritePage(t *testing.T) {
	resp := page("text/html; charset=utf-8", "", html)
	if Rewrite(request("GET", "Sec-Fetch-Dest", "document"), resp) != Injected {
		t.Fatal("a página deveria receber o menu")
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "<head>"+Tag) || resp.Header.Get("Content-Length") != "" || resp.ContentLength != -1 || resp.Header.Get("ETag") != `W/"v1"` {
		t.Fatalf("resposta = %q %v", body, resp.Header)
	}
}

func TestRewriteLeavesOthersAlone(t *testing.T) {
	doc := request("GET", "Sec-Fetch-Dest", "document")
	cases := map[string]struct {
		req  *http.Request
		resp *http.Response
		want Outcome
	}{
		"json":     {doc, page("application/json", "", []byte(`{}`)), Skipped},
		"fetch":    {request("GET", "Sec-Fetch-Dest", "empty"), page("text/html", "", html), Skipped},
		"HEAD":     {request("HEAD", "Sec-Fetch-Dest", "document"), page("text/html", "", html), Skipped},
		"brotli":   {doc, page("text/html", "br", []byte("xx")), Unsupported},
		"css":      {doc, page("text/css", "", []byte("a{}")), Skipped},
		"sem tipo": {doc, page("", "", html), Skipped},
	}
	for name, c := range cases {
		before := c.resp.Header.Clone()
		if got := Rewrite(c.req, c.resp); got != c.want {
			t.Errorf("%s: %v, esperava %v", name, got, c.want)
		}
		if c.resp.Header.Get("Content-Length") != before.Get("Content-Length") || c.resp.Header.Get("ETag") != before.Get("ETag") {
			t.Errorf("%s: cabeçalhos mudaram", name)
		}
	}
}

func TestRewriteGzipPage(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(html)
	zw.Close()
	resp := page("text/html", "gzip", buf.Bytes())
	if Rewrite(request("GET", "Sec-Fetch-Dest", "document"), resp) != Injected {
		t.Fatal("página gzip deveria receber o menu")
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.Header.Get("Content-Encoding") != "" || string(body) != strings.Replace(string(html), "<head>", "<head>"+Tag, 1) {
		t.Fatalf("página = %q %v %v", body, resp.Header, err)
	}
}

func TestPrepareRequestAsksForGzipOnPages(t *testing.T) {
	r := request("GET", "Sec-Fetch-Dest", "document", "Accept-Encoding", "gzip, deflate, br, zstd")
	PrepareRequest(r)
	if r.Header.Get("Accept-Encoding") != "gzip" {
		t.Fatalf("Accept-Encoding = %q", r.Header.Get("Accept-Encoding"))
	}
	api := request("GET", "Sec-Fetch-Dest", "empty", "Accept-Encoding", "br")
	PrepareRequest(api)
	if api.Header.Get("Accept-Encoding") != "br" {
		t.Fatal("chamadas de código não mudam")
	}
}

func TestScriptHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", Path, nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") || rec.Header().Get("Cache-Control") != "no-cache" || rec.Body.Len() == 0 {
		t.Fatalf("script = %d %v", rec.Code, rec.Header())
	}
	req := httptest.NewRequest("GET", Path, nil)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec = httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("revalidação = %d", rec.Code)
	}
}
