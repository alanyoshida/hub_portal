package devhub

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alanyoshida/hub_portal/internal/authzapi"
	"github.com/alanyoshida/hub_portal/internal/origins"
)

// Config is hub-dev.yaml: how the local stand-in for the Hub reaches the
// system and who the simulated people are.
type Config struct {
	// Route is the system's route in the Hub: the first name of its address
	// and the audience of its tokens. The emulator serves the system at the
	// root, as the Hub does at the system's own origin.
	Route string `yaml:"route"`
	// Name is the system's name in the Hub menu; defaults to the route.
	Name string `yaml:"name"`
	// Upstream is where the system runs, such as http://localhost:8080.
	Upstream string `yaml:"upstream"`
	// Listen is the public address (proxy, keys, person switcher).
	Listen string `yaml:"listen"`
	// AuthzListen serves the authorization API and the keys, as the Hub's
	// internal address does.
	AuthzListen string `yaml:"authz_listen"`
	// Model is the system's permission module, relative to this file.
	Model string `yaml:"model"`
	// Credential is the local runtime credential the system writes with.
	Credential string `yaml:"credential"`
	// People are the identities to choose from; the first is the default.
	People []Person `yaml:"people"`
	// Relations are written to the local authorization space at start.
	Relations []authzapi.Relation `yaml:"relations"`

	dir string
}

type Person struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Groups      []string `yaml:"groups"`
	Permissions []string `yaml:"permissions"`
}

// LoadConfig reads and checks a hub-dev.yaml file.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	c.dir = filepath.Dir(path)
	if c.Listen == "" {
		c.Listen = ":18400"
	}
	if c.AuthzListen == "" {
		c.AuthzListen = ":18402"
	}
	if c.Credential == "" {
		c.Credential = "hubrt_local"
	}
	return c, c.check(path)
}

func (c Config) check(path string) error {
	var problems []string
	if !origins.ValidRoute(c.Route) {
		problems = append(problems, "route: use um nome de até 63 letras minúsculas, números e hífens, sem hífen no começo nem no fim, como cadastro-pets")
	}
	if u, err := url.Parse(c.Upstream); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		problems = append(problems, "upstream: informe o endereço do sistema, como http://localhost:8080")
	}
	if len(c.People) == 0 {
		problems = append(problems, "people: declare ao menos uma pessoa")
	}
	seen := map[string]bool{}
	for i, p := range c.People {
		if p.ID == "" || seen[p.ID] {
			problems = append(problems, fmt.Sprintf("people[%d]: id vazio ou repetido", i))
		}
		seen[p.ID] = true
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s:\n  %s", path, strings.Join(problems, "\n  "))
	}
	return nil
}

// ModuleText reads the permission module, empty when none is configured.
func (c Config) ModuleText() (string, error) {
	if c.Model == "" {
		return "", nil
	}
	p := c.Model
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.dir, p)
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("model: arquivo %s não encontrado", p)
	}
	return string(data), err
}

// Person returns the person with the given id, or the first one.
func (c Config) Person(id string) Person {
	for _, p := range c.People {
		if p.ID == id {
			return p
		}
	}
	return c.People[0]
}

func (c Config) systemName() string {
	if c.Name != "" {
		return c.Name
	}
	return c.Route
}
