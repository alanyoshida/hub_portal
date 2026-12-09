package gateway

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

func (g *Gateway) handleLogin(w http.ResponseWriter, r *http.Request) {
	g.startLogin(w, r, r.URL.Query().Get("return_to"))
}

func (g *Gateway) startLogin(w http.ResponseWriter, r *http.Request, returnTo string) {
	ls := loginState{
		State:        randomToken(),
		Nonce:        randomToken(),
		CodeVerifier: oauth2.GenerateVerifier(),
		ReturnTo:     safeReturnTo(returnTo),
	}
	if err := g.sessions.saveLoginState(r.Context(), ls); err != nil {
		slog.Error("salvar estado do login", "erro", err)
		http.Error(w, "Não foi possível iniciar o login.", http.StatusServiceUnavailable)
		return
	}
	// The state is also kept in a cookie: the callback must come back to the
	// same browser that started the login.
	setCookie(w, loginStateCookie, ls.State, int(loginStateTTL.Seconds()))
	http.Redirect(w, r, g.oidc.oauth.AuthCodeURL(ls.State, oidc.Nonce(ls.Nonce), oauth2.S256ChallengeOption(ls.CodeVerifier)), http.StatusFound)
}

func (g *Gateway) handleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	clearCookie(w, loginStateCookie)

	if q.Get("error") != "" {
		g.loginError(w, http.StatusBadRequest, "O login foi cancelado ou recusado pelo provedor de identidade.")
		return
	}
	state := q.Get("state")
	c, err := r.Cookie(loginStateCookie)
	if state == "" || err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(state)) != 1 {
		g.loginError(w, http.StatusBadRequest, "O retorno do login não corresponde a um login iniciado neste navegador.")
		return
	}
	ls, err := g.sessions.takeLoginState(r.Context(), state)
	if errors.Is(err, errNoSession) {
		g.loginError(w, http.StatusBadRequest, "Este retorno de login já foi usado ou expirou.")
		return
	}
	if err != nil {
		slog.Error("ler estado do login", "erro", err)
		g.loginError(w, http.StatusServiceUnavailable, "Não foi possível concluir o login.")
		return
	}

	tok, err := g.oidc.oauth.Exchange(g.oidc.ctx(r.Context()), q.Get("code"), oauth2.VerifierOption(ls.CodeVerifier))
	if err != nil {
		slog.Warn("trocar código por tokens", "erro", err)
		g.loginError(w, http.StatusBadGateway, "O provedor de identidade não confirmou o login.")
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	claims, err := g.oidc.verify(r.Context(), raw)
	if err != nil || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(ls.Nonce)) != 1 {
		slog.Warn("id_token inválido no login", "erro", err)
		g.loginError(w, http.StatusBadGateway, "O provedor de identidade devolveu uma identidade inválida.")
		return
	}

	cookie, err := g.sessions.create(r.Context(), &Session{
		Subject:        claims.Subject,
		Name:           claims.displayName(),
		Groups:         NormalizeGroups(claims.Groups),
		AccessToken:    tok.AccessToken,
		RefreshToken:   tok.RefreshToken,
		IDToken:        raw,
		TokenExpiresAt: tok.Expiry,
	})
	if err != nil {
		slog.Error("criar sessão", "erro", err)
		g.loginError(w, http.StatusServiceUnavailable, "Não foi possível concluir o login.")
		return
	}
	setCookie(w, sessionCookie, cookie, 0)
	http.Redirect(w, r, ls.ReturnTo, http.StatusFound)
}

func (g *Gateway) handleLogout(w http.ResponseWriter, r *http.Request) {
	target := g.cfg.PublicURL + "/"
	if c, err := r.Cookie(sessionCookie); err == nil {
		if sess, err := g.sessions.get(r.Context(), c.Value); err == nil {
			if err := g.sessions.delete(r.Context(), sess.idHash); err != nil {
				slog.Error("apagar sessão", "erro", err)
				http.Error(w, "Não foi possível sair.", http.StatusServiceUnavailable)
				return
			}
			target = g.endSessionURL(sess)
		}
	}
	clearCookie(w, sessionCookie)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// endSessionURL ends the session at the identity provider too, coming back to
// the Hub's home.
func (g *Gateway) endSessionURL(sess *Session) string {
	if g.oidc.endSession == "" {
		return g.cfg.PublicURL + "/"
	}
	return g.oidc.endSession + "?" + url.Values{
		"id_token_hint":            {sess.IDToken},
		"post_logout_redirect_uri": {g.cfg.PublicURL + "/"},
		"client_id":                {g.cfg.OIDCClientID},
	}.Encode()
}

// safeReturnTo only accepts paths on the Hub itself, so the login cannot be
// used to send people to another site.
func safeReturnTo(s string) string {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.HasPrefix(s, `/\`) ||
		strings.HasPrefix(s, "/_hub/auth/") || strings.ContainsAny(s, "\r\n\t") {
		return "/"
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return s
}

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

var loginErrorPage = template.Must(template.New("erro").Parse(`<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Não foi possível entrar - Hub</title>
<style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:4rem auto;padding:0 1rem;line-height:1.5;color:#1f2328}a{color:#0b5cad}</style>
</head><body>
<h1>Não foi possível entrar</h1>
<p>{{.Message}}</p>
<p><a href="{{.Hub}}/_hub/auth/login">Tentar de novo</a></p>
</body></html>`))

func (g *Gateway) loginError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = loginErrorPage.Execute(w, map[string]string{"Hub": g.cfg.Origins.Hub(), "Message": msg})
}
