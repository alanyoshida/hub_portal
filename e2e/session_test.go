//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// expireTokens makes the Hub treat every stored provider token as expired, so
// the next request goes through a renewal against the real Keycloak instead
// of waiting out the realm's token lifetime.
func expireTokens(t *testing.T) {
	t.Helper()
	dsn := os.Getenv("HUB_DATABASE_URL")
	if dsn == "" {
		t.Skip("HUB_DATABASE_URL não definido; rode pelo scripts/e2e.sh")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `UPDATE sessions SET token_expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
}

// endKeycloakSessions logs the user out of Keycloak directly, the way an
// administrator or an idle timeout would.
func endKeycloakSessions(t *testing.T, username string) {
	t.Helper()
	tok, err := http.PostForm(keycloakURL()+"/realms/master/protocol/openid-connect/token", url.Values{
		"grant_type": {"password"},
		"client_id":  {"admin-cli"},
		"username":   {envOr("HUB_E2E_KEYCLOAK_ADMIN", "admin")},
		"password":   {envOr("HUB_E2E_KEYCLOAK_ADMIN_PASSWORD", "admin")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var admin struct {
		AccessToken string `json:"access_token"`
	}
	json.NewDecoder(tok.Body).Decode(&admin)
	tok.Body.Close()
	if admin.AccessToken == "" {
		t.Fatalf("não foi possível obter token de administração do Keycloak (status %d)", tok.StatusCode)
	}

	call := func(method, path string) *http.Response {
		req, _ := http.NewRequest(method, keycloakURL()+"/admin/realms/hub"+path, nil)
		req.Header.Set("Authorization", "Bearer "+admin.AccessToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := call(http.MethodGet, "/users?exact=true&username="+url.QueryEscape(username))
	var users []struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&users)
	resp.Body.Close()
	if len(users) != 1 {
		t.Fatalf("usuário %s não encontrado no Keycloak", username)
	}
	resp = call(http.MethodPost, "/users/"+users[0].ID+"/logout")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("encerrar sessões no Keycloak: status %d", resp.StatusCode)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func TestSessionLifecycle(t *testing.T) {
	b := newBrowser(t)
	b.login("/", "carla.usuaria").Body.Close()

	t.Run("renovação transparente", func(t *testing.T) {
		expireTokens(t)
		var me struct {
			Name string `json:"name"`
		}
		if code := b.getJSON("/api/me", &me); code != http.StatusOK || me.Name != "Carla Usuaria" {
			t.Fatalf("depois da renovação esperava 200 com a mesma pessoa, veio %d %+v", code, me)
		}
	})

	t.Run("sessão encerrada no Keycloak", func(t *testing.T) {
		endKeycloakSessions(t, "carla.usuaria")
		expireTokens(t)
		if code := b.getJSON("/api/me", nil); code != http.StatusUnauthorized {
			t.Fatalf("com a sessão encerrada no Keycloak esperava 401, veio %d", code)
		}
	})

	t.Run("logout", func(t *testing.T) {
		b := newBrowser(t)
		b.login("/", "carla.usuaria").Body.Close()
		if code := b.getJSON("/api/me", nil); code != http.StatusOK {
			t.Fatalf("antes de sair esperava 200, veio %d", code)
		}

		req, _ := http.NewRequest(http.MethodPost, hubURL()+"/_hub/auth/logout", nil)
		resp, err := b.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		// The logout ends the session in Keycloak too, so following the
		// redirects lands on the Keycloak login page instead of the Hub.
		if !strings.HasPrefix(resp.Request.URL.String(), keycloakURL()) || !strings.Contains(resp.Request.URL.Path, "/protocol/openid-connect/auth") {
			t.Fatalf("depois de sair esperava a tela de login do Keycloak, chegou em %s", resp.Request.URL)
		}
		if code := b.getJSON("/api/me", nil); code != http.StatusUnauthorized {
			t.Fatalf("depois de sair esperava 401, veio %d", code)
		}
	})
}
