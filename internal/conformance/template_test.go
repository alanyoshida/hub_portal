package conformance

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/devhub"
)

const template = "../../templates/hub-system/"

// TestAgentsFileNamesEveryVerification: an agent that follows AGENTS.md finds
// in it every rule the suite checks, with the names the suite prints.
func TestAgentsFileNamesEveryVerification(t *testing.T) {
	doc, err := os.ReadFile(template + "AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range Verifications {
		if !strings.Contains(string(doc), "**"+v+"**") {
			t.Errorf("AGENTS.md não cita a verificação %q", v)
		}
	}
	for _, name := range []string{"HUB_ROUTE", "HUB_JWKS_URL", "HUB_AUTHZ_URL", "HUB_RUNTIME_CREDENTIAL", "ES256", "X-Hub-Identity", "make conformance", "make dev", "/_hub/authz/check", "/_hub/authz/write", "/_hub/notifications"} {
		if !strings.Contains(string(doc), name) {
			t.Errorf("AGENTS.md não fala de %s", name)
		}
	}
}

// TestTemplateFilesAreValid: the template works as it is, before anyone
// fills it in.
func TestTemplateFilesAreValid(t *testing.T) {
	cfg, err := LoadConfig(template + "hub/conformance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dev, err := devhub.LoadConfig(cfg.DevConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	hub, err := devhub.New(context.Background(), dev)
	if err != nil {
		t.Fatalf("hub-dev.yaml e o modelo do template: %v", err)
	}
	defer hub.Close()
	if err := (&Suite{Config: cfg, Hub: hub}).Validate(); err != nil {
		t.Fatalf("conformance.yaml do template: %v", err)
	}
}

// TestFixedFilesMatch: files nobody edits are the same in the template, the
// example and the Hub.
func TestFixedFilesMatch(t *testing.T) {
	pairs := [][2]string{
		{template + "hub/pipeline.sh", "../../examples/cadastro-pets/hub/pipeline.sh"},
		{template + "hub/authz/hub.fga", "../authz/hub.fga"},
		{template + "hub/authz/fga.mod", "../../examples/cadastro-pets/hub/authz/fga.mod"},
	}
	for _, p := range pairs {
		a, errA := os.ReadFile(p[0])
		b, errB := os.ReadFile(p[1])
		if errA != nil || errB != nil {
			t.Fatalf("ler %v: %v %v", p, errA, errB)
		}
		if string(a) != string(b) {
			t.Errorf("%s difere de %s", p[0], p[1])
		}
	}
}
