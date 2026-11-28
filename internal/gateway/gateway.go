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
	"github.com/alanyoshida/hub_portal/internal/hubmenu"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

const (
	sessionCookie    = "hub_session"
	loginStateCookie = "hub_login_state"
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
	jwks     http.Handler
	systems  *systemRouter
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
	g := &Gateway{cfg: cfg, sessions: &sessionStore{pool: pool}, oidc: oc, forward: fwd, jwks: opts.JWKS}
	if opts.Signer != nil && opts.FGA != nil {
		g.systems = newSystemRouter(pool, opts.FGA, opts.Signer)
	}
	return g, nil
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_hub/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /_hub/auth/login", g.handleLogin)
	mux.HandleFunc("GET /_hub/auth/callback", g.handleCallback)
	mux.HandleFunc("POST /_hub/auth/logout", g.handleLogout)
	if g.jwks != nil {
		mux.Handle("GET /_hub/.well-known/jwks.json", g.jwks)
	}
	mux.Handle("GET "+hubmenu.Path, hubmenu.Handler())
	// Pipelines authenticate with a registration key, checked by the admin.
	mux.Handle("/api/registration/", g.forward)
	mux.HandleFunc("/", g.dispatch)
	return mux
}

// dispatch sends the routes of approved systems to the system router and
// everything else to the Hub's admin.
func (g *Gateway) dispatch(w http.ResponseWriter, r *http.Request) {
	if g.systems != nil {
		e, ok, err := g.systems.catalog.lookup(r.Context(), firstSegment(r.URL.Path))
		if err != nil {
			slog.Error("ler catálogo de sistemas", "erro", err)
			http.Error(w, "Não foi possível atender a requisição.", http.StatusServiceUnavailable)
			return
		}
		if ok {
			g.serveSystem(w, r, e)
			return
		}
	}
	g.requireSession(w, r)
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
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		g.unauthenticated(w, r, navigation)
		return nil, false
	}
	sess, err := g.sessions.get(r.Context(), c.Value)
	if errors.Is(err, errNoSession) {
		clearCookie(w, sessionCookie, "/")
		g.unauthenticated(w, r, navigation)
		return nil, false
	}
	if err != nil {
		slog.Error("ler sessão", "erro", err)
		http.Error(w, "Não foi possível validar a sessão.", http.StatusServiceUnavailable)
		return nil, false
	}

	if time.Until(sess.TokenExpiresAt) < refreshSkew {
		sess, err = g.refresh(r.Context(), sess)
		if err != nil {
			slog.Error("renovar token", "erro", err)
			http.Error(w, "Não foi possível validar a sessão.", http.StatusServiceUnavailable)
			return nil, false
		}
		if sess == nil {
			clearCookie(w, sessionCookie, "/")
			g.unauthenticated(w, r, navigation)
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

func setCookie(w http.ResponseWriter, name, value, path string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func clearCookie(w http.ResponseWriter, name, path string) {
	setCookie(w, name, "", path, -1)
}
