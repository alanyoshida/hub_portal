package gateway

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/hubmenu"
	"github.com/alanyoshida/hub_portal/internal/origins"
)

// entryStateTTL bounds how long a browser may take between leaving a system's
// origin for the Hub and coming back with the entry code, login included.
const entryStateTTL = 600

type systemKey struct{}

func systemFrom(ctx context.Context) catalogEntry {
	e, _ := ctx.Value(systemKey{}).(catalogEntry)
	return e
}

// systemHub is the closed list of what the Hub answers under /_hub/ at a
// system's origin: the menu, the end of the entry, and the logout. Anything
// else there is a 404, so a system's pages reach nothing else of the Hub.
// Writes from other origins never get here (Handler filters the whole origin).
func (g *Gateway) systemHub() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+hubmenu.Path, hubmenu.Handler())
	mux.HandleFunc("GET /_hub/sessao", g.handleSystemEntry)
	mux.HandleFunc("GET /_hub/menu/estado", g.handleMenu)
	mux.HandleFunc("GET /_hub/menu/fluxo", g.handleMenu)
	mux.HandleFunc("POST /_hub/menu/notificacoes/{id}/lida", g.handleMenu)
	mux.HandleFunc("POST /_hub/menu/notificacoes/lidas", g.handleMenu)
	mux.HandleFunc("POST /_hub/sair", g.handleSystemLogout)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado", "Este endereço não existe.")
	})
	return mux
}

// serveSystemOrigin answers every request made at a system's own origin.
func (g *Gateway) serveSystemOrigin(w http.ResponseWriter, r *http.Request, route string) {
	if g.systems == nil {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado", "Nenhum sistema do Hub responde neste endereço.")
		return
	}
	e, ok, err := g.systems.catalog.lookup(r.Context(), route)
	if err != nil {
		slog.Error("ler catálogo de sistemas", "erro", err)
		http.Error(w, "Não foi possível atender a requisição.", http.StatusServiceUnavailable)
		return
	}
	if !ok {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado", "Nenhum sistema do Hub responde neste endereço.")
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), systemKey{}, e))
	if r.URL.Path == "/_hub" || strings.HasPrefix(r.URL.Path, "/_hub/") {
		g.sysHub.ServeHTTP(w, r)
		return
	}
	sess, ok := g.systemSession(w, r, e, wantsHTML(r))
	if !ok {
		return
	}
	g.forwardToSystem(w, r, e, sess)
}

// systemSession returns the Hub session behind the request's session for
// this system. Without one, a page load goes through the Hub to enter, and
// anything else gets a 401.
func (g *Gateway) systemSession(w http.ResponseWriter, r *http.Request, e catalogEntry, navigation bool) (*Session, bool) {
	deny := func() {
		if navigation {
			g.startEntry(w, r, e, r.URL.RequestURI())
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error":    "sem_sessao",
			"mensagem": "Abra o sistema de novo para continuar.",
		})
	}
	c, err := r.Cookie(systemSessionCookie)
	if err != nil {
		deny()
		return nil, false
	}
	sess, err := g.sessions.getSystemSession(r.Context(), c.Value, e.ID)
	return g.usable(r.Context(), w, sess, err, systemSessionCookie, deny)
}

// startEntry sends the browser to the Hub, which will send it back here with
// a code for a session at this system. A random state kept in a cookie of
// this origin ties the code to this browser.
func (g *Gateway) startEntry(w http.ResponseWriter, r *http.Request, e catalogEntry, back string) {
	state := randomToken()
	setCookie(w, entryStateCookie, state, entryStateTTL)
	w.Header().Set("Cache-Control", "no-store")
	q := url.Values{"estado": {state}, "volta": {systemPath(back)}}
	http.Redirect(w, r, g.cfg.Origins.Hub()+"/_hub/entrar/"+e.Route+"?"+q.Encode(), http.StatusSeeOther)
}

// handleEntry, at the Hub's origin, lets a person with a Hub session and
// access to the system into it: it hands the browser a single-use code for
// the system's origin.
func (g *Gateway) handleEntry(w http.ResponseWriter, r *http.Request) {
	if g.systems == nil {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado", "Este endereço não existe.")
		return
	}
	e, ok, err := g.systems.catalog.lookup(r.Context(), r.PathValue("rota"))
	if err != nil {
		slog.Error("ler catálogo de sistemas", "erro", err)
		http.Error(w, "Não foi possível atender a requisição.", http.StatusServiceUnavailable)
		return
	}
	if !ok {
		g.page(w, r, http.StatusNotFound, "Sistema não encontrado", "Não há sistema em uso com este endereço.")
		return
	}
	q := r.URL.Query()
	state := q.Get("estado")
	if state == "" {
		g.page(w, r, http.StatusBadRequest, "Não foi possível entrar em "+e.Name,
			"O endereço de entrada está incompleto. Abra o sistema de novo pelo Hub.")
		return
	}
	sess, ok := g.session(w, r, true)
	if !ok {
		return
	}
	if _, ok := g.allowed(w, r, sess, e); !ok {
		return
	}
	stateHash := sha256.Sum256([]byte(state))
	code, err := g.sessions.createEntryCode(r.Context(), entryCode{
		SessionHash: sess.idHash, SystemID: e.ID, StateHash: stateHash[:], ReturnTo: systemPath(q.Get("volta")),
	})
	if err != nil {
		slog.Error("criar código de entrada", "sistema", e.Route, "erro", err)
		g.page(w, r, http.StatusServiceUnavailable, "Não foi possível entrar em "+e.Name, "Tente de novo em instantes.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, g.cfg.Origins.System(e.Route)+"/_hub/sessao?"+url.Values{"codigo": {code}}.Encode(), http.StatusSeeOther)
}

// handleSystemEntry, at the system's origin, turns the entry code into a
// session for this system. A code already used, expired, for another system
// or from another browser creates nothing and the entry starts again.
func (g *Gateway) handleSystemEntry(w http.ResponseWriter, r *http.Request) {
	e := systemFrom(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	st, err := r.Cookie(entryStateCookie)
	if err != nil || st.Value == "" {
		g.page(w, r, http.StatusBadRequest, "Não foi possível entrar em "+e.Name,
			"Este navegador não guardou o início da entrada. Confira se os cookies estão permitidos e abra o sistema de novo pelo Hub.")
		return
	}
	c, err := g.sessions.takeEntryCode(r.Context(), r.URL.Query().Get("codigo"), e.ID)
	if errors.Is(err, errNoSession) {
		g.startEntry(w, r, e, "/")
		return
	}
	if err != nil {
		slog.Error("ler código de entrada", "sistema", e.Route, "erro", err)
		g.page(w, r, http.StatusServiceUnavailable, "Não foi possível entrar em "+e.Name, "Tente de novo em instantes.")
		return
	}
	stateHash := sha256.Sum256([]byte(st.Value))
	if subtle.ConstantTimeCompare(stateHash[:], c.StateHash) != 1 {
		g.startEntry(w, r, e, "/")
		return
	}
	raw, err := g.sessions.createSystemSession(r.Context(), c.SessionHash, e.ID)
	if err != nil {
		slog.Error("criar sessão do sistema", "sistema", e.Route, "erro", err)
		g.page(w, r, http.StatusServiceUnavailable, "Não foi possível entrar em "+e.Name, "Tente de novo em instantes.")
		return
	}
	clearCookie(w, entryStateCookie)
	setCookie(w, systemSessionCookie, raw, 0)
	http.Redirect(w, r, c.ReturnTo, http.StatusSeeOther)
}

// handleMenu forwards the menu's calls at a system's origin to the admin, as
// /api/menu/<route>/..., for the person behind the system session. The route
// comes from the host, never from the page.
func (g *Gateway) handleMenu(w http.ResponseWriter, r *http.Request) {
	e := systemFrom(r.Context())
	sess, ok := g.systemSession(w, r, e, false)
	if !ok {
		return
	}
	if _, ok := g.allowed(w, r, sess, e); !ok {
		return
	}
	p := Principal{Subject: sess.Subject, Name: sess.Name, Groups: sess.Groups}
	out := r.Clone(context.WithValue(r.Context(), principalKey{}, p))
	out.URL.Path = "/api/menu/" + e.Route + strings.TrimPrefix(r.URL.Path, "/_hub/menu")
	out.URL.RawPath = ""
	g.menu.ServeHTTP(w, out)
}

// handleSystemLogout ends, from a system's menu, the Hub session behind the
// system session, and with it every system session, then the provider's.
func (g *Gateway) handleSystemLogout(w http.ResponseWriter, r *http.Request) {
	e := systemFrom(r.Context())
	target := g.cfg.Origins.Hub() + "/"
	if c, err := r.Cookie(systemSessionCookie); err == nil {
		if sess, err := g.sessions.getSystemSession(r.Context(), c.Value, e.ID); err == nil {
			if err := g.sessions.delete(r.Context(), sess.idHash); err != nil {
				slog.Error("apagar sessão", "erro", err)
				http.Error(w, "Não foi possível sair.", http.StatusServiceUnavailable)
				return
			}
			target = g.endSessionURL(sess)
		}
	}
	clearCookie(w, systemSessionCookie)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// sameOrigin refuses requests that change something when the browser says
// they come from another origin, before anything else looks at them.
// Clients that are not browsers send neither header and are not affected,
// nor are paths under exempt (the registration API, on the Hub's host).
func (g *Gateway) sameOrigin(scheme string, next http.Handler, exempt ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !slices.ContainsFunc(exempt, func(p string) bool { return strings.HasPrefix(r.URL.Path, p) }) && crossOrigin(r, scheme) {
				g.page(w, r, http.StatusForbidden, "Requisição recusada",
					"Esta ação só é aceita vinda das páginas do próprio endereço.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func crossOrigin(r *http.Request, scheme string) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site != "same-origin"
	}
	if o := r.Header.Get("Origin"); o != "" {
		return !origins.SameOrigin(o, scheme, r.Host)
	}
	return false
}

// systemPath keeps only a path of the system itself to return to, never one
// under /_hub/.
func systemPath(s string) string {
	p := safeReturnTo(s)
	if p == "/_hub" || strings.HasPrefix(p, "/_hub/") || strings.HasPrefix(p, "/_hub?") {
		return "/"
	}
	return p
}
