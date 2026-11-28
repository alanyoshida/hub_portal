//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"testing"
)

func kubeContext() string { return envOr("HUB_E2E_KUBE_CONTEXT", "kind-hub-portal") }

func kubectl(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("kubectl", append([]string{"--context", kubeContext()}, args...)...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kubectl %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

type issuedCredential struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

func issueCredential(t *testing.T, owner *browser, sysID, name string) issuedCredential {
	t.Helper()
	code, out := owner.send(http.MethodPost, "/api/systems/"+sysID+"/credentials", map[string]string{"name": name})
	if code != http.StatusCreated {
		t.Fatalf("emitir credencial: %d %s", code, out)
	}
	var c issuedCredential
	json.Unmarshal(out, &c)
	return c
}

// exampleCredential makes sure the example's pod runs with a runtime
// credential. Without the cadastro-pets-hub Secret, the owner issues one, it
// goes to the Secret and the deployment restarts. Either way the rollout must
// finish: the pod is only ready after writing its clinics to the Hub, which
// proves the credential works.
func exampleCredential(t *testing.T, owner *browser, sysID string) {
	t.Helper()
	cmd := exec.Command("kubectl", "--context", kubeContext(), "-n", "pets", "get", "secret", "cadastro-pets-hub")
	if cmd.Run() != nil {
		c := issueCredential(t, owner, sysID, "kind-e2e")
		secret := kubectl(t, "", "-n", "pets", "create", "secret", "generic", "cadastro-pets-hub",
			"--from-literal=runtime-credential="+c.Value, "--dry-run=client", "-o", "yaml")
		kubectl(t, secret, "apply", "-f", "-")
		kubectl(t, "", "-n", "pets", "rollout", "restart", "deploy/cadastro-pets")
	}
	kubectl(t, "", "-n", "pets", "rollout", "status", "deploy/cadastro-pets", "--timeout=150s")
}

// TestRuntimeCredentialRevocation writes through the cluster's internal
// authorization API with a fresh credential, revokes it and sees the next
// write refused.
func TestRuntimeCredentialRevocation(t *testing.T) {
	requireExample(t)
	authzURL := envOr("HUB_E2E_AUTHZ_URL", "")
	if authzURL == "" {
		t.Skip("HUB_E2E_AUTHZ_URL não definido: teste roda com o hub-authz do cluster encaminhado (scripts/kind-check.sh)")
	}
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	sys := examplePets(t, admin)
	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	c := issueCredential(t, owner, sys.ID, "revogacao-e2e")

	write := func() int {
		body, _ := json.Marshal(map[string]any{"writes": []map[string]any{{
			"object":   map[string]string{"type": "clinic", "id": "e2e"},
			"relation": "member",
			"subject":  map[string]string{"type": "user", "id": "e2e-revogacao"},
		}}})
		req, _ := http.NewRequest(http.MethodPost, authzURL+"/_hub/authz/write", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+c.Value)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := write(); code != http.StatusOK {
		t.Fatalf("com a credencial nova a gravação passa, veio %d", code)
	}
	if code, out := owner.send(http.MethodPost, "/api/systems/"+sys.ID+"/credentials/"+c.ID+"/revoke", nil); code != http.StatusOK {
		t.Fatalf("revogar: %d %s", code, out)
	}
	if code := write(); code != http.StatusUnauthorized {
		t.Fatalf("logo depois da revogação a gravação é recusada com 401, veio %d", code)
	}
}
