//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"testing"
)

// TestDocumentedRegistrationExampleWorks runs the curl example from
// docs/registration-api.md against the Hub, with a key issued by an admin.
func TestDocumentedRegistrationExampleWorks(t *testing.T) {
	doc, err := os.ReadFile("../docs/registration-api.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Exemplo\\s+```bash\\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("exemplo em bash não encontrado no documento")
	}

	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	key := admin.issueKey("pipeline-exemplo-doc")

	cmd := exec.Command("bash", "-c", string(m[1]))
	cmd.Env = append(os.Environ(), "HUB_URL="+hubURL(), "HUB_REGISTRATION_KEY="+key)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("o exemplo do documento falhou: %v\n%s", err, out)
	}
	var sys struct {
		Route  string `json:"route"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(out, &sys); err != nil {
		t.Fatalf("resposta do exemplo não é JSON: %s", out)
	}
	if sys.Route != "cadastro-pets" || sys.Status != "pending" {
		t.Fatalf("o exemplo deveria criar um sistema pendente, veio %+v", sys)
	}
}
