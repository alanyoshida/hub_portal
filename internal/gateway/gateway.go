package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

const (
	// The __Host- prefix makes browsers keep each cookie to the exact origin
	// that set it: secure, for every path, never shared with other hosts.
	sessionCookie    = "__Host-hub_session"
	loginStateCookie = "__Host-hub_login_state"
	// systemSessionCookie is a person's session at one system's origin.
	systemSessionCookie = "__Host-hub_sistema"
	// entryStateCookie ties an entry code to the browser that asked for it.
	entryStateCookie = "__Host-hub_entrada"
	// Tokens this close to expiring are refreshed before forwarding, so they
	// never expire while a request is in flight.
	refreshSkew = 15 * time.Second
)

// Principal is the person behind an authenticated request.
type Principal struct {
	Subject string
	Name    string
	Groups  []string
}

type principalKey struct{}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

type Options struct {
	// HTTPClient is used to talk to the OIDC provider.
	HTTPClient *http.Client
	// Forward receives every authenticated request that is not handled by the
	// gateway itself. PrincipalFrom returns the person behind it.
	Forward http.Handler
	// JWKS publishes the keys that verify the identity tokens.
	JWKS http.Handler
	// MenuForward receives the menu's calls made at a system's origin, with
	// the path already turned into /api/menu/<route>/... and PrincipalFrom
	// returning the person behind it.
	MenuForward http.Handler
	// Signer and FGA enable the routes of registered systems. Without them
	// the gateway serves only the Hub itself.
	Signer *identity.Signer
	FGA    *authz.Client
}

type Gateway struct {
	cfg      config.Gateway
	sessions *sessionStore
	oidc     *oidcClient
	forward  http.Handler
	menu     http.Handler
	jwks     http.Handler
	systems  *systemRouter
	sysHub   http.Handler
}

func New(ctx context.Context, cfg config.Gateway, pool *pgxpool.Pool, opts Options) (*Gateway, error) {
	oc, err := newOIDCClient(ctx, cfg, opts.HTTPClient)
	if err != nil {
		return nil, err
	}
	fwd := opts.Forward
	if fwd == nil {
		fwd = http.NotFoundHandler()
	}
	menu := opts.MenuForward
	if menu == nil {
		menu = http.NotFoundHandler()
	}
	g := &Gateway{cfg: cfg, sessions: &sessionStore{pool: pool}, oidc: oc, forward: fwd, menu: menu, jwks: opts.JWKS}
	if opts.Signer != nil && opts.FGA != nil {
		g.systems = newSystemRouter(pool, opts.FGA, opts.Signer, cfg.Origins.Hub())
	}
	g.sysHub = g.systemHub()
	return g, nil
}

// Handler serves the Hub at its own host and each approved system at the
// host made from its route. Other hosts get only the health check and the
// keys, which the cluster reaches by the Service name.
func (g *Gateway) Handler() http.Handler {
	hub := http.NewServeMux()
	g.infra(hub)
	hub.HandleFunc("GET /_hub/auth/login", g.handleLogin)
	hub.HandleFunc("GET /_hub/auth/callback", g.handleCallback)
	hub.HandleFunc("POST /_hub/auth/logout", g.handleLogout)
	hub.HandleFunc("GET /_hub/entrar/{rota}", g.handleEntry)
	// Pipelines authenticate with a registration key, checked by the admin.
	hub.Handle("/api/registration/", g.forward)
	hub.HandleFunc("/", g.dispatch)
	hubOnly := g.sameOrigin(g.cfg.Origins.HubScheme(), hub, "/api/registration/")
	// At a system's origin every write is filtered, the system's own paths
	// included: another system, at a neighbouring address, is same-site.
	systemOrigin := g.sameOrigin(g.cfg.Origins.Scheme(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, _ := g.cfg.Origins.RouteForHost(r.Host)
		g.serveSystemOrigin(w, r, route)
	}))

	other := http.NewServeMux()
	g.infra(other)
	other.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado", "Nenhum sistema do Hub responde neste endereço.")
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g.cfg.Origins.IsHub(r.Host) {
			hubOnly.ServeHTTP(w, r)
			return
		}
		if _, ok := g.cfg.Origins.RouteForHost(r.Host); ok {
			systemOrigin.ServeHTTP(w, r)
			return
		}
		other.ServeHTTP(w, r)
	})
}

func (g *Gateway) infra(mux *http.ServeMux) {
	mux.HandleFunc("GET /_hub/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if g.jwks != nil {
		mux.Handle("GET /_hub/.well-known/jwks.json", g.jwks)
	}
}

// dispatch sends everything at the Hub's host to the Hub's admin, except the
// old addresses of systems, /<route>/..., which now live at the system's own
// origin: a page load is sent there, anything else gets a 404.
func (g *Gateway) dispatch(w http.ResponseWriter, r *http.Request) {
	if g.systems != nil {
		e, ok, err := g.systems.catalog.lookup(r.Context(), firstSegment(r.URL.Path))
		if err != nil {
			slog.Error("ler catálogo de sistemas", "erro", err)
			http.Error(w, "Não foi possível atender a requisição.", http.StatusServiceUnavailable)
			return
		}
		if ok {
			g.redirectOldAddress(w, r, e)
			return
		}
	}
	g.requireSession(w, r)
}

func (g *Gateway) redirectOldAddress(w http.ResponseWriter, r *http.Request, e catalogEntry) {
	if !wantsHTML(r) {
		g.page(w, r, http.StatusNotFound, "Endereço não encontrado",
			e.Name+" agora tem endereço próprio: "+g.cfg.Origins.System(e.Route)+"/")
		return
	}
	rest := strings.TrimPrefix(r.URL.EscapedPath(), "/"+e.Route)
	if rest == "" {
		rest = "/"
	}
	target := g.cfg.Origins.System(e.Route) + rest
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (g *Gateway) requireSession(w http.ResponseWriter, r *http.Request) {
	navigation := !isAPI(r.URL.Path) && (r.Method == http.MethodGet || r.Method == http.MethodHead)
	sess, ok := g.session(w, r, navigation)
	if !ok {
		return
	}
	p := Principal{Subject: sess.Subject, Name: sess.Name, Groups: sess.Groups}
	g.forward.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
}

// session returns the request's valid session, refreshing provider tokens when
// needed. Without one it answers the request itself: a navigation goes to the
// login, anything else gets a 401.
func (g *Gateway) session(w http.ResponseWriter, r *http.Request, navigation bool) (*Session, bool) {
	deny := func() { g.unauthenticated(w, r, navigation) }
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		deny()
		return nil, false
	}
	sess, err := g.sessions.get(r.Context(), c.Value)
	return g.usable(r.Context(), w, sess, err, sessionCookie, deny)
}

// usable checks a session just read for a request, refreshing the provider
// tokens when needed. Without a valid one it clears cookie and calls deny.
func (g *Gateway) usable(ctx context.Context, w http.ResponseWriter, sess *Session, err error, cookie string, deny func()) (*Session, bool) {
	if errors.Is(err, errNoSession) {
		clearCookie(w, cookie)
		deny()
		return nil, false
	}
	if err != nil {
		slog.Error("ler sessão", "erro", err)
		http.Error(w, "Não foi possível validar a sessão.", http.StatusServiceUnavailable)
		return nil, false
	}

	if time.Until(sess.TokenExpiresAt) < refreshSkew {
		sess, err = g.refresh(ctx, sess)
		if err != nil {
			slog.Error("renovar token", "erro", err)
			http.Error(w, "Não foi possível validar a sessão.", http.StatusServiceUnavailable)
			return nil, false
		}
		if sess == nil {
			clearCookie(w, cookie)
			deny()
			return nil, false
		}
	}
	return sess, true
}

// refresh renews the provider tokens. It returns nil when the provider refused
// the renewal, in which case the session has been deleted.
func (g *Gateway) refresh(ctx context.Context, sess *Session) (*Session, error) {
	return g.sessions.refresh(ctx, sess.idHash, func(cur *Session) (*Session, error) {
		if time.Until(cur.TokenExpiresAt) >= refreshSkew {
			return cur, nil // another request refreshed it while we waited for the lock
		}
		tok, err := g.oidc.oauth.TokenSource(g.oidc.ctx(ctx), &oauth2.Token{RefreshToken: cur.RefreshToken}).Token()
		if isRefreshRejected(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		next := *cur
		next.AccessToken, next.RefreshToken, next.TokenExpiresAt = tok.AccessToken, tok.RefreshToken, tok.Expiry
		if raw, _ := tok.Extra("id_token").(string); raw != "" {
			claims, err := g.oidc.verify(ctx, raw)
			if err != nil {
				return nil, err
			}
			next.IDToken = raw
			next.Name = claims.displayName()
			next.Groups = NormalizeGroups(claims.Groups)
		} else {
			slog.Warn("renovação sem id_token; grupos mantidos", "subject", cur.Subject)
		}
		return &next, nil
	})
}

func (g *Gateway) unauthenticated(w http.ResponseWriter, r *http.Request, navigation bool) {
	if !navigation {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error":    "sem_sessao",
			"mensagem": "Faça login para continuar.",
		})
		return
	}
	g.startLogin(w, r, r.URL.RequestURI())
}

func isAPI(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// setCookie sets one of the gateway's own cookies, all __Host- cookies: kept
// by the browser for this origin only, for every path, on secure connections.
func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func clearCookie(w http.ResponseWriter, name string) {
	setCookie(w, name, "", -1)
}
