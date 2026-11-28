package gateway

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPageWithoutSessionRedirectsToProvider(t *testing.T) {
	h := newHarness(t)
	authURL, state := h.startLogin("/admin/sistemas?estado=pendente")

	u, _ := url.Parse(authURL)
	if !strings.HasPrefix(authURL, h.idp.Issuer()+"/auth?") {
		t.Fatalf("redirecionou para %s, esperava o provedor", authURL)
	}
	q := u.Query()
	if q.Get("state") != state.Value || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("pedido de autorização incompleto: %s", authURL)
	}
	if q.Get("redirect_uri") != publicURL+"/_hub/auth/callback" {
		t.Errorf("redirect_uri = %q", q.Get("redirect_uri"))
	}
	if !state.HttpOnly || !state.Secure || state.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie de estado sem os atributos de segurança: %+v", state)
	}
}

func TestLoginReturnsToOriginalAddress(t *testing.T) {
	h := newHarness(t)
	authURL, state := h.startLogin("/admin/sistemas?estado=pendente")
	resp := h.do(http.MethodGet, callbackPath(t, h.idp.Authorize(authURL, "ana")), state)

	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin/sistemas?estado=pendente" {
		t.Fatalf("esperava voltar ao endereço original, veio %d para %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	sess := cookieNamed(resp, sessionCookie)
	p := decodePrincipal(t, h.do(http.MethodGet, "/", sess))
	if p.Subject != "sub-ana" || p.Name != "Ana Admin" || !slices.Equal(p.Groups, []string{"hub-admins"}) {
		t.Errorf("identidade encaminhada = %+v", p)
	}
}

func TestCallbackRejectsBadState(t *testing.T) {
	h := newHarness(t)

	t.Run("estado ausente", func(t *testing.T) {
		authURL, state := h.startLogin("/")
		cb, _ := url.Parse(h.idp.Authorize(authURL, "ana"))
		q := cb.Query()
		q.Del("state")
		cb.RawQuery = q.Encode()
		assertLoginRefused(t, h.do(http.MethodGet, cb.RequestURI(), state))
	})

	t.Run("estado diferente do emitido", func(t *testing.T) {
		authURL, _ := h.startLogin("/")
		_, otherState := h.startLogin("/")
		assertLoginRefused(t, h.do(http.MethodGet, callbackPath(t, h.idp.Authorize(authURL, "ana")), otherState))
	})

	t.Run("estado sem o cookie do navegador", func(t *testing.T) {
		authURL, _ := h.startLogin("/")
		assertLoginRefused(t, h.do(http.MethodGet, callbackPath(t, h.idp.Authorize(authURL, "ana"))))
	})

	t.Run("estado repetido", func(t *testing.T) {
		authURL, state := h.startLogin("/")
		cb := callbackPath(t, h.idp.Authorize(authURL, "ana"))
		if resp := h.do(http.MethodGet, cb, state); resp.StatusCode != http.StatusFound {
			t.Fatalf("primeiro uso deveria funcionar, veio %d", resp.StatusCode)
		}
		assertLoginRefused(t, h.do(http.MethodGet, cb, state))
	})
}

func assertLoginRefused(t *testing.T, resp *http.Response) {
	t.Helper()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("esperava 400, veio %d", resp.StatusCode)
	}
	if c := cookieNamed(resp, sessionCookie); c != nil && c.Value != "" {
		t.Fatal("não deveria criar sessão")
	}
	body := bodyString(resp)
	if !strings.Contains(body, "Não foi possível entrar") || !strings.Contains(body, "Tentar de novo") {
		t.Errorf("página de erro sem mensagem ou sem opção de tentar de novo: %s", body)
	}
}

func TestLoginRejectsUnsafeReturnTo(t *testing.T) {
	for _, target := range []string{"//evil.test/x", "https://evil.test/", `/\evil.test`, "evil"} {
		if got := safeReturnTo(target); got != "/" {
			t.Errorf("safeReturnTo(%q) = %q, esperava /", target, got)
		}
	}
	if got := safeReturnTo("/cadastro-pets/x?y=1"); got != "/cadastro-pets/x?y=1" {
		t.Errorf("caminho interno deveria ser mantido: %q", got)
	}
}

func TestSessionCookieIsOpaqueAndProtected(t *testing.T) {
	h := newHarness(t)
	authURL, state := h.startLogin("/")
	resp := h.do(http.MethodGet, callbackPath(t, h.idp.Authorize(authURL, "ana")), state)
	c := cookieNamed(resp, sessionCookie)

	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("cookie de sessão sem os atributos esperados: %+v", c)
	}
	var access, refresh, id string
	err := h.pool.QueryRow(context.Background(), `SELECT access_token, refresh_token, id_token FROM sessions`).Scan(&access, &refresh, &id)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{access, refresh, id} {
		if strings.Contains(c.Value, tok) || strings.Contains(tok, c.Value) {
			t.Fatal("o cookie não pode carregar tokens do provedor")
		}
	}
	for _, sc := range resp.Header.Values("Set-Cookie") {
		if strings.Contains(sc, access) || strings.Contains(sc, refresh) || strings.Contains(sc, id) {
			t.Fatal("nenhum cookie pode carregar tokens do provedor")
		}
	}
	var stored int
	_ = h.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE id_hash = $1`, []byte(c.Value)).Scan(&stored)
	if stored != 0 {
		t.Fatal("o identificador do cookie não pode ser guardado em claro")
	}
}

func TestUnknownSessionIsTreatedAsNoSession(t *testing.T) {
	h := newHarness(t)
	resp := h.do(http.MethodGet, "/api/me", &http.Cookie{Name: sessionCookie, Value: "inventado"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("esperava 401, veio %d", resp.StatusCode)
	}
	resp = h.do(http.MethodGet, "/", &http.Cookie{Name: sessionCookie, Value: "inventado"})
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), h.idp.Issuer()) {
		t.Fatalf("esperava redirecionamento ao login, veio %d", resp.StatusCode)
	}
}

func TestTokenIsRefreshedTransparently(t *testing.T) {
	h := newHarness(t)
	h.idp.SetTokenTTL(5 * time.Second) // below refreshSkew, so every request refreshes
	sess := h.login("ana", "/")

	decodePrincipal(t, h.do(http.MethodGet, "/api/me", sess))
	if h.idp.RefreshCount != 1 {
		t.Fatalf("esperava uma renovação, houve %d", h.idp.RefreshCount)
	}
	var exp time.Time
	_ = h.pool.QueryRow(context.Background(), `SELECT token_expires_at FROM sessions`).Scan(&exp)
	if time.Until(exp) <= 0 {
		t.Error("a sessão deveria guardar o novo vencimento do token")
	}
}

func TestSessionEndsWhenProviderRefusesRefresh(t *testing.T) {
	h := newHarness(t)
	h.idp.SetTokenTTL(5 * time.Second)
	sess := h.login("ana", "/")
	h.idp.RejectRefresh(true)

	resp := h.do(http.MethodGet, "/api/me", sess)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("esperava 401 depois da recusa, veio %d", resp.StatusCode)
	}
	var n int
	_ = h.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions`).Scan(&n)
	if n != 0 {
		t.Fatal("a sessão deveria ter sido apagada")
	}
	h.idp.RejectRefresh(false)
	if resp := h.do(http.MethodGet, "/api/me", sess); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a sessão encerrada não pode voltar a valer, veio %d", resp.StatusCode)
	}
}

func TestGroupsAreUpdatedOnRefresh(t *testing.T) {
	h := newHarness(t)
	sess := h.login("ana", "/")
	if p := decodePrincipal(t, h.do(http.MethodGet, "/", sess)); !slices.Equal(p.Groups, []string{"hub-admins"}) {
		t.Fatalf("grupos iniciais = %q", p.Groups)
	}

	h.idp.SetGroups("ana", []string{"/org/time-pets", "veterinarios"})
	h.idp.SetTokenTTL(5 * time.Second)
	_, _ = h.pool.Exec(context.Background(), `UPDATE sessions SET token_expires_at = now()`)

	p := decodePrincipal(t, h.do(http.MethodGet, "/", sess))
	if !slices.Equal(p.Groups, []string{"org/time-pets", "veterinarios"}) {
		t.Fatalf("grupos depois da renovação = %q", p.Groups)
	}
}

func TestLogout(t *testing.T) {
	h := newHarness(t)
	sess := h.login("ana", "/")

	resp := h.do(http.MethodPost, "/_hub/auth/logout", sess)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout deveria redirecionar com 303, veio %d", resp.StatusCode)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if loc.Scheme+"://"+loc.Host+loc.Path != h.idp.Issuer()+"/logout" {
		t.Fatalf("logout deveria encerrar a sessão no provedor, foi para %s", loc)
	}
	if loc.Query().Get("id_token_hint") == "" || loc.Query().Get("post_logout_redirect_uri") != publicURL+"/" {
		t.Errorf("encerramento no provedor sem id_token_hint ou retorno: %s", loc)
	}
	if c := cookieNamed(resp, sessionCookie); c == nil || c.MaxAge >= 0 {
		t.Error("o cookie de sessão deveria ser apagado no navegador")
	}

	if resp := h.do(http.MethodGet, "/api/me", sess); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie antigo após sair deveria ser recusado, veio %d", resp.StatusCode)
	}
	if resp := h.do(http.MethodGet, "/", sess); resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), h.idp.Issuer()) {
		t.Fatalf("abrir o Hub depois de sair deveria exigir novo login, veio %d", resp.StatusCode)
	}
}

func TestAPIWithoutSessionGets401(t *testing.T) {
	h := newHarness(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		resp := h.do(method, "/api/launcher")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s sem sessão: esperava 401, veio %d", method, resp.StatusCode)
		}
		if resp.Header.Get("Location") != "" {
			t.Fatal("chamada de API não deve ser redirecionada")
		}
		if !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
			t.Errorf("resposta 401 deveria ser JSON, veio %q", resp.Header.Get("Content-Type"))
		}
	}
	if len(h.forwarded) != 0 {
		t.Fatal("nada deveria ser encaminhado sem sessão")
	}
}

func TestRegistrationAPIPassesWithoutSession(t *testing.T) {
	h := newHarness(t)
	resp := h.do(http.MethodPut, "/api/registration/system")
	if resp.StatusCode != http.StatusOK || len(h.forwarded) != 1 {
		t.Fatalf("a API de registro deveria ser encaminhada sem sessão, veio %d", resp.StatusCode)
	}
	if _, ok := PrincipalFrom(h.forwarded[0].Context()); ok {
		t.Fatal("chamada de pipeline não pode levar identidade de pessoa")
	}

	sess := h.login("ana", "/")
	h.do(http.MethodPut, "/api/registration/system", sess)
	if _, ok := PrincipalFrom(h.forwarded[len(h.forwarded)-1].Context()); ok {
		t.Fatal("mesmo com sessão, a API de registro não leva identidade de pessoa")
	}
}
