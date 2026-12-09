// Package k8s holds the Kubernetes manifests; its test guards the production
// overlay against development values and against breaking the isolation of
// the systems' origins.
package k8s

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/publicsuffix"
	"gopkg.in/yaml.v3"

	"github.com/alanyoshida/hub_portal/internal/origins"
)

type object struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
	Data map[string]string `yaml:"data"`
	Spec struct {
		Template struct {
			Spec struct {
				Containers     []container `yaml:"containers"`
				InitContainers []container `yaml:"initContainers"`
			} `yaml:"spec"`
		} `yaml:"template"`
		Selector struct {
			MatchLabels map[string]string `yaml:"matchLabels"`
		} `yaml:"selector"`
		TLS []struct {
			Hosts      []string `yaml:"hosts"`
			SecretName string   `yaml:"secretName"`
		} `yaml:"tls"`
		Rules []struct {
			Host string `yaml:"host"`
		} `yaml:"rules"`
	} `yaml:"spec"`
}

type container struct {
	Name  string `yaml:"name"`
	Image string `yaml:"image"`
	Env   []struct {
		Name      string `yaml:"name"`
		ValueFrom *struct {
			SecretKeyRef *struct {
				Name     string `yaml:"name"`
				Key      string `yaml:"key"`
				Optional *bool  `yaml:"optional"`
			} `yaml:"secretKeyRef"`
		} `yaml:"valueFrom"`
	} `yaml:"env"`
}

// render runs kubectl kustomize on dir. Without kubectl the test is skipped
// locally and fails in CI, which must prove the overlay on every change.
func render(t *testing.T, dir string) []object {
	t.Helper()
	if _, err := exec.LookPath("kubectl"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("a CI precisa de kubectl para verificar o overlay de produção")
		}
		t.Skip("kubectl não encontrado")
	}
	out, err := exec.Command("kubectl", "kustomize", dir).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("kubectl kustomize %s: %s", dir, ee.Stderr)
		}
		t.Fatal(err)
	}
	return decode(t, out)
}

func decode(t *testing.T, out []byte) []object {
	t.Helper()
	var objs []object
	dec := yaml.NewDecoder(bytes.NewReader(out))
	for {
		var o object
		if err := dec.Decode(&o); errors.Is(err, io.EOF) {
			return objs
		} else if err != nil {
			t.Fatal(err)
		}
		objs = append(objs, o)
	}
}

// productionProblems lists what keeps the rendered objects from going to
// production. Empty means ready.
func productionProblems(objs []object) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	find := func(kind, name string) *object {
		for i := range objs {
			if objs[i].Kind == kind && (objs[i].Metadata.Name == name || strings.HasPrefix(objs[i].Metadata.Name, name+"-") && kind == "ConfigMap") {
				return &objs[i]
			}
		}
		return nil
	}

	for _, o := range objs {
		if o.Metadata.Namespace == "hub-deps" || (o.Kind == "Namespace" && o.Metadata.Name == "hub-deps") {
			add("recurso de desenvolvimento no overlay: %s %s/%s", o.Kind, o.Metadata.Namespace, o.Metadata.Name)
		}
		if o.Kind == "ConfigMap" {
			for k, v := range o.Data {
				if strings.Contains(v, "localhost") || strings.Contains(v, "127.0.0.1") {
					add("ConfigMap %s: %s aponta para a máquina local (%s)", o.Metadata.Name, k, v)
				}
			}
		}
	}

	var hubURL, systemsURL string
	for _, name := range []string{"hub-gateway", "hub-admin"} {
		cm := find("ConfigMap", name)
		if cm == nil {
			add("falta o ConfigMap %s", name)
			continue
		}
		pub, sys := cm.Data["HUB_PUBLIC_URL"], cm.Data["HUB_SYSTEMS_URL"]
		if hubURL == "" {
			hubURL, systemsURL = pub, sys
		} else if pub != hubURL || sys != systemsURL {
			add("os ConfigMaps do gateway e do admin divergem: %s %s e %s %s", hubURL, systemsURL, pub, sys)
		}
	}
	var hubHost, systemsSuffix string
	if hubURL != "" {
		o, err := origins.Parse(hubURL, systemsURL)
		switch {
		case err != nil:
			add("endereços inválidos: %v", err)
		case o.HubScheme() != "https" || o.Scheme() != "https":
			add("o Hub e os sistemas precisam de https (os cookies __Host- exigem Secure): %s, %s", hubURL, systemsURL)
		default:
			h, _ := url.Parse(hubURL)
			s, _ := url.Parse(strings.Replace(systemsURL, origins.Placeholder, "x", 1))
			hubHost = h.Hostname()
			systemsSuffix = strings.TrimPrefix(s.Hostname(), "x")
			hubSite, err1 := publicsuffix.EffectiveTLDPlusOne(hubHost)
			sysSite, err2 := publicsuffix.EffectiveTLDPlusOne(s.Hostname())
			if err1 != nil || err2 != nil || hubSite == sysSite {
				add("os sistemas (%s) precisam de outro site que o do Hub (%s): no mesmo site, a página de um sistema faz o navegador mandar os cookies do Hub", systemsURL, hubURL)
			}
		}
	}

	if ing := find("Ingress", "hub"); ing == nil {
		add("falta o Ingress hub")
	} else if hubHost != "" {
		want := []string{hubHost, "*" + systemsSuffix}
		var hosts, tls []string
		for _, r := range ing.Spec.Rules {
			hosts = append(hosts, r.Host)
		}
		for _, t := range ing.Spec.TLS {
			if t.SecretName != "" {
				tls = append(tls, t.Hosts...)
			}
		}
		for _, h := range want {
			if !slices.Contains(hosts, h) {
				add("o Ingress não atende %s", h)
			}
			if !slices.Contains(tls, h) {
				add("o Ingress não tem TLS para %s", h)
			}
		}
	}

	for _, name := range []string{"hub-gateway", "hub-admin"} {
		d := find("Deployment", name)
		if d == nil {
			add("falta o Deployment %s", name)
			continue
		}
		cs := append(slices.Clone(d.Spec.Template.Spec.Containers), d.Spec.Template.Spec.InitContainers...)
		for _, c := range cs {
			tag := c.Image[strings.LastIndex(c.Image, ":")+1:]
			if !strings.Contains(c.Image, "/") || !strings.Contains(c.Image, ":") || tag == "dev" || tag == "latest" {
				add("%s/%s: imagem %q não é uma versão publicada", name, c.Name, c.Image)
			}
		}
		token := false
		for _, c := range d.Spec.Template.Spec.Containers {
			for _, e := range c.Env {
				if e.Name == "HUB_OPENFGA_TOKEN" && e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil &&
					(e.ValueFrom.SecretKeyRef.Optional == nil || !*e.ValueFrom.SecretKeyRef.Optional) {
					token = true
				}
			}
		}
		if !token {
			add("%s sem HUB_OPENFGA_TOKEN obrigatório vindo de um Secret", name)
		}
	}

	if pdb := find("PodDisruptionBudget", "hub-gateway"); pdb == nil || pdb.Spec.Selector.MatchLabels["app.kubernetes.io/name"] != "hub-gateway" {
		add("falta o PodDisruptionBudget das réplicas do gateway")
	}
	return problems
}

func TestProductionOverlay(t *testing.T) {
	if problems := productionProblems(render(t, "prod")); len(problems) > 0 {
		t.Fatalf("o overlay de produção não está pronto:\n- %s", strings.Join(problems, "\n- "))
	}
}

// TestProductionChecksCatchEachProblem breaks the rendered overlay one rule at
// a time and expects the check to name it.
func TestProductionChecksCatchEachProblem(t *testing.T) {
	good := render(t, "prod")
	if len(productionProblems(good)) > 0 {
		t.Skip("o overlay já tem problemas; veja TestProductionOverlay")
	}
	fresh := func() []object {
		// A deep copy through YAML keeps each case independent.
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		for _, o := range good {
			enc.Encode(o)
		}
		return decode(t, buf.Bytes())
	}
	set := func(objs []object, kind, prefix string, f func(*object)) {
		for i := range objs {
			if objs[i].Kind == kind && strings.HasPrefix(objs[i].Metadata.Name, prefix) {
				f(&objs[i])
			}
		}
	}
	cases := map[string]struct {
		breakIt func([]object) []object
		want    string
	}{
		"sistemas no site do Hub": {func(o []object) []object {
			set(o, "ConfigMap", "hub-", func(c *object) { c.Data["HUB_SYSTEMS_URL"] = "https://{rota}.sistemas.empresa.example" })
			return o
		}, "outro site"},
		"http": {func(o []object) []object {
			set(o, "ConfigMap", "hub-", func(c *object) { c.Data["HUB_PUBLIC_URL"] = "http://hub.empresa.example" })
			return o
		}, "https"},
		"localhost": {func(o []object) []object {
			set(o, "ConfigMap", "hub-gateway", func(c *object) { c.Data["HUB_OIDC_ISSUER"] = "http://localhost:18280/realms/hub" })
			return o
		}, "máquina local"},
		"ConfigMaps divergentes": {func(o []object) []object {
			set(o, "ConfigMap", "hub-admin", func(c *object) { c.Data["HUB_PUBLIC_URL"] = "https://outro.empresa.example" })
			return o
		}, "divergem"},
		"Ingress sem TLS no curinga": {func(o []object) []object {
			set(o, "Ingress", "hub", func(i *object) { i.Spec.TLS = i.Spec.TLS[:1] })
			return o
		}, "TLS para *.empresa-apps.example"},
		"imagem dev": {func(o []object) []object {
			set(o, "Deployment", "hub-admin", func(d *object) { d.Spec.Template.Spec.Containers[0].Image = "hub-admin:dev" })
			return o
		}, "versão publicada"},
		"sem chave do OpenFGA": {func(o []object) []object {
			set(o, "Deployment", "hub-gateway", func(d *object) { d.Spec.Template.Spec.Containers[0].Env = nil })
			return o
		}, "HUB_OPENFGA_TOKEN"},
		"sem PodDisruptionBudget": {func(o []object) []object {
			return slices.DeleteFunc(o, func(x object) bool { return x.Kind == "PodDisruptionBudget" })
		}, "PodDisruptionBudget"},
		"dependências de desenvolvimento": {func(o []object) []object {
			pg := object{Kind: "Deployment"}
			pg.Metadata.Name, pg.Metadata.Namespace = "postgres", "hub-deps"
			return append(o, pg)
		}, "desenvolvimento"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			problems := productionProblems(c.breakIt(fresh()))
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, c.want) }) {
				t.Fatalf("esperava um problema com %q, veio %v", c.want, problems)
			}
		})
	}
}

// TestDevOverlayIsNotProduction makes sure the check is not vacuous: the
// development overlay fails it.
func TestDevOverlayIsNotProduction(t *testing.T) {
	if problems := productionProblems(render(t, "dev")); len(problems) < 3 {
		t.Fatalf("o overlay dev deveria falhar em várias regras de produção, falhou em %v", problems)
	}
}
