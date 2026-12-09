//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"os"
	"testing"
)

// TestSessionWorksOnEveryReplica logs in through one gateway replica and uses
// the session on another. It runs against a cluster where each replica is
// port-forwarded separately (scripts/kind-replicas-check.sh sets this up).
func TestSessionWorksOnEveryReplica(t *testing.T) {
	second := os.Getenv("HUB_E2E_SECOND_URL")
	if second == "" {
		t.Skip("HUB_E2E_SECOND_URL não definido: teste só roda contra o cluster com duas réplicas")
	}
	b := newBrowser(t)
	b.login("/", "ana.admin").Body.Close()

	// The gateway answers by host, so the second replica is asked for the
	// Hub's host, as the Ingress would send it.
	req, _ := http.NewRequest(http.MethodGet, second+"/api/me", nil)
	hub, _ := url.Parse(hubURL())
	req.Host = hub.Host
	resp, err := b.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a sessão criada numa réplica deveria valer na outra, veio %d", resp.StatusCode)
	}
}
