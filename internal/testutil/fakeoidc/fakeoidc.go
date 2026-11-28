// Package fakeoidc is an in-process OpenID provider for tests. It implements
// the authorization code flow with PKCE, refresh tokens and end-session.
package fakeoidc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	ClientID     = "hub-gateway"
	ClientSecret = "segredo-de-teste"
)

type User struct {
	Subject string
	Name    string
	Groups  []string
}

type pendingCode struct {
	user      string
	nonce     string
	challenge string
	redirect  string
}

type Provider struct {
	t      testing.TB
	Server *httptest.Server
	signer jose.Signer
	key    *rsa.PrivateKey

	mu            sync.Mutex
	users         map[string]User
	codes         map[string]pendingCode
	refresh       map[string]string // refresh token -> username
	rejectRefresh bool
	tokenTTL      time.Duration
	Logouts       []url.Values
	RefreshCount  int
}

func New(t testing.TB) *Provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{
		t: t, signer: signer, key: key,
		users:    map[string]User{},
		codes:    map[string]pendingCode{},
		refresh:  map[string]string{},
		tokenTTL: 5 * time.Minute,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /logout", p.logout)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

func (p *Provider) Issuer() string { return p.Server.URL }

func (p *Provider) AddUser(username string, u User) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.users[username] = u
}

// SetGroups changes a user's groups; they show up on the next token refresh.
func (p *Provider) SetGroups(username string, groups []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.users[username]
	u.Groups = groups
	p.users[username] = u
}

func (p *Provider) RejectRefresh(v bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rejectRefresh = v
}

// SetTokenTTL sets the lifetime reported for access tokens issued from now on.
func (p *Provider) SetTokenTTL(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tokenTTL = d
}

// Authorize plays the part of the browser on the provider's login page: it
// accepts the authorization request URL and returns the callback URL the
// browser would be redirected to after the user logs in.
func (p *Provider) Authorize(authURL, username string) string {
	p.t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		p.t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != ClientID || q.Get("response_type") != "code" {
		p.t.Fatalf("pedido de autorização inválido: %s", authURL)
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		p.t.Fatalf("pedido de autorização sem PKCE S256: %s", authURL)
	}
	code := randomString()
	p.mu.Lock()
	p.codes[code] = pendingCode{user: username, nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
	p.mu.Unlock()
	cb, _ := url.Parse(q.Get("redirect_uri"))
	cq := cb.Query()
	cq.Set("code", code)
	cq.Set("state", q.Get("state"))
	cb.RawQuery = cq.Encode()
	return cb.String()
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.Issuer(),
		"authorization_endpoint":                p.Issuer() + "/auth",
		"token_endpoint":                        p.Issuer() + "/token",
		"jwks_uri":                              p.Issuer() + "/jwks",
		"end_session_endpoint":                  p.Issuer() + "/logout",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &p.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
	}})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != ClientID || secret != ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	var username, nonce string
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		c, found := p.codes[r.PostForm.Get("code")]
		delete(p.codes, r.PostForm.Get("code"))
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !found || c.redirect != r.PostForm.Get("redirect_uri") ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		username, nonce = c.user, c.nonce
	case "refresh_token":
		p.RefreshCount++
		u, found := p.refresh[r.PostForm.Get("refresh_token")]
		if !found || p.rejectRefresh {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Session not active"})
			return
		}
		username = u
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}

	user := p.users[username]
	now := time.Now()
	claims := map[string]any{
		"iss": p.Issuer(), "aud": ClientID, "sub": user.Subject, "name": user.Name,
		"groups": user.Groups, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	idToken, err := jwt.Signed(p.signer).Claims(claims).Serialize()
	if err != nil {
		p.t.Error(err)
		return
	}
	refresh := randomString()
	p.refresh[refresh] = username
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  randomString(),
		"token_type":    "Bearer",
		"expires_in":    int(p.tokenTTL.Seconds()),
		"refresh_token": refresh,
		"id_token":      idToken,
	})
}

func (p *Provider) logout(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.Logouts = append(p.Logouts, r.URL.Query())
	p.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomString() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
