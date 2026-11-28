//go:build e2e

package e2e

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/testutil/kclogin"
)

// TestRealmUsersCanLogIn checks that each fixture user of the example realm
// completes the Keycloak login form and is sent back to the Hub callback with
// an authorization code.
func TestRealmUsersCanLogIn(t *testing.T) {
	for _, user := range []string{"ana.admin", "bruno.dono", "carla.usuaria"} {
		t.Run(user, func(t *testing.T) {
			jar, _ := cookiejar.New(nil)
			c := &http.Client{
				Jar: jar,
				CheckRedirect: func(req *http.Request, _ []*http.Request) error {
					if req.URL.Path == "/_hub/auth/callback" {
						return http.ErrUseLastResponse
					}
					return nil
				},
			}

			auth := keycloakURL() + "/realms/hub/protocol/openid-connect/auth?" + url.Values{
				"client_id":             {"hub-gateway"},
				"response_type":         {"code"},
				"scope":                 {"openid"},
				"redirect_uri":          {"http://localhost:18000/_hub/auth/callback"},
				"state":                 {"teste"},
				"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
				"code_challenge_method": {"S256"},
			}.Encode()

			page, err := c.Get(auth)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := kclogin.SubmitCredentials(c, page, user, "dev-senha-123")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			loc, err := resp.Location()
			if resp.StatusCode != http.StatusFound || err != nil {
				t.Fatalf("esperava redirecionamento ao callback, veio status %d", resp.StatusCode)
			}
			if loc.Query().Get("code") == "" || loc.Query().Get("state") != "teste" {
				t.Fatalf("callback sem código ou com estado errado: %s", loc)
			}
		})
	}
}
