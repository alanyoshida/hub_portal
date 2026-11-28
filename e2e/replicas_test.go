//go:build e2e

package e2e

import (
	"net/http"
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

	resp, err := b.c.Get(second + "/api/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a sessão criada numa réplica deveria valer na outra, veio %d", resp.StatusCode)
	}
}
