//go:build e2e

package e2e

import (
	"net/http"
	"testing"
)

func TestRealmUsersGetTheirProfiles(t *testing.T) {
	cases := []struct {
		user, name string
		admin      bool
	}{
		{"ana.admin", "Ana Admin", true},
		{"bruno.dono", "Bruno Dono", false},
		{"carla.usuaria", "Carla Usuaria", false},
	}
	for _, c := range cases {
		t.Run(c.user, func(t *testing.T) {
			b := newBrowser(t)
			if code := b.getJSON("/api/me", nil); code != http.StatusUnauthorized {
				t.Fatalf("sem sessão esperava 401, veio %d", code)
			}
			b.login("/", c.user).Body.Close()

			var me struct {
				Name    string `json:"name"`
				IsAdmin bool   `json:"is_admin"`
			}
			if code := b.getJSON("/api/me", &me); code != http.StatusOK {
				t.Fatalf("depois do login esperava 200, veio %d", code)
			}
			if me.Name != c.name || me.IsAdmin != c.admin {
				t.Fatalf("perfil = %+v, esperava nome %q e admin %v", me, c.name, c.admin)
			}
		})
	}
}

func TestJWKSIsPublished(t *testing.T) {
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			D   string `json:"d"`
		} `json:"keys"`
	}
	if code := newBrowser(t).getJSON("/_hub/.well-known/jwks.json", &set); code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d", code)
	}
	if len(set.Keys) != 1 || set.Keys[0].Kid == "" || set.Keys[0].Alg != "ES256" || set.Keys[0].D != "" {
		t.Fatalf("conjunto de chaves inesperado: %+v", set.Keys)
	}
}
