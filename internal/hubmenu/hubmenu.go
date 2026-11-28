// Package hubmenu puts the Hub's menu on systems' pages: it decides which
// responses get it, injects the script tag while the page streams, and serves
// the script. The gateway and the local emulator use it alike.
package hubmenu

import (
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"strings"
)

// Path is where the menu script is served.
const Path = "/_hub/menu.js"

//go:embed menu.js
var script []byte

// IsNavigation says whether the browser is loading a page as a document:
// not code of the page asking for data or fragments, not a frame.
func IsNavigation(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" {
		return dest == "document"
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		return mode == "navigate"
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html") &&
		r.Header.Get("HX-Request") == "" && r.Header.Get("X-Requested-With") == ""
}

// PrepareRequest is applied to the request sent to the system: page loads
// accept only gzip, the encoding the menu can be injected into.
func PrepareRequest(out *http.Request) {
	if IsNavigation(out) {
		out.Header.Set("Accept-Encoding", "gzip")
	}
}

// Outcome of Rewrite.
type Outcome int

const (
	// Skipped: the response is not a page for the menu.
	Skipped Outcome = iota
	// Injected: the body now carries the menu.
	Injected
	// Unsupported: a page, but in an encoding the menu cannot go into.
	Unsupported
)

// Rewrite injects the menu into resp when req loads a page and resp is HTML.
func Rewrite(req *http.Request, resp *http.Response) Outcome {
	if !IsNavigation(req) || resp.Body == nil || resp.Body == http.NoBody ||
		resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified {
		return Skipped
	}
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mt != "text/html" {
		return Skipped
	}
	var body io.Reader = resp.Body
	switch enc := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))); enc {
	case "", "identity":
	case "gzip":
		body = &gzipBody{src: resp.Body}
		resp.Header.Del("Content-Encoding")
	default:
		return Unsupported
	}
	resp.Body = &readCloser{Reader: newInjector(body), closer: resp.Body}
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Uncompressed = false
	if etag := resp.Header.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		resp.Header.Set("ETag", "W/"+etag)
	}
	return Injected
}

// gzipBody opens the gzip stream on first read, so headers go out before the
// system sends its first bytes.
type gzipBody struct {
	src io.Reader
	zr  *gzip.Reader
}

func (g *gzipBody) Read(p []byte) (int, error) {
	if g.zr == nil {
		zr, err := gzip.NewReader(g.src)
		if err != nil {
			return 0, err
		}
		g.zr = zr
	}
	return g.zr.Read(p)
}

type readCloser struct {
	io.Reader
	closer io.Closer
}

func (r *readCloser) Close() error { return r.closer.Close() }

var etag = func() string {
	sum := sha256.Sum256(script)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}()

// Handler serves the menu script. Browsers revalidate it on every page load
// and download it only when it changed.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(script)
	})
}
