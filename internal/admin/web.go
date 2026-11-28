package admin

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// webHandler serves the compiled web app. Files that exist are served as
// they are; any other path gets index.html, so the app's own routes work on
// reload. Built assets carry a content hash in their names and are cached.
func webHandler(dir string) http.Handler {
	if dir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "sem_aplicacao_web", "A aplicação web não está configurada (HUB_WEB_DIR).")
		})
	}
	files := http.FileServer(http.Dir(dir))
	index := filepath.Join(dir, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "metodo_invalido", "Método não permitido.")
			return
		}
		if isAPIPath(r.URL.Path) {
			writeError(w, http.StatusNotFound, "nao_encontrado", "Recurso não encontrado.")
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if clean != "/" {
			if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(clean))); err == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, index)
	})
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/")
}
