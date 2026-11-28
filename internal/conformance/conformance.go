// Package conformance tests a running system from the outside, over HTTP,
// against the contract with the Hub: it refuses requests without a valid
// token for its route, refuses actions without the permission its own
// conformance.yaml says they need, and answers under its route's prefix.
package conformance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/alanyoshida/hub_portal/internal/devhub"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

// Config is conformance.yaml.
type Config struct {
	// DevConfig is the hub-dev.yaml with route, system address, people,
	// model and initial relations, relative to this file.
	DevConfig string `yaml:"dev_config"`
	// Person is the id, in hub-dev.yaml, of whom the requests are made as.
	// Her groups count; her permissions are set by each verification.
	Person string `yaml:"person"`
	// Home is a page under the route that answers a person with every
	// permission; defaults to /<route>/.
	Home string `yaml:"home"`
	// Ready, when set, is a path the suite waits to answer 2xx before
	// starting, such as /healthz; otherwise any answer at Home will do.
	Ready string `yaml:"ready"`
	// Checks are the routes to exercise.
	Checks []Check `yaml:"checks"`
	// Timeout bounds the wait for the system to answer; default 60s.
	Timeout time.Duration `yaml:"timeout"`

	dir string
}

type Check struct {
	Name       string            `yaml:"name"`
	Method     string            `yaml:"method"`
	Path       string            `yaml:"path"`
	Body       string            `yaml:"body"`
	Headers    map[string]string `yaml:"headers"`
	Permission string            `yaml:"permission"`
	// Expect is the status with the permission; default 200.
	Expect int `yaml:"expect"`
}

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
	if c.DevConfig == "" {
		c.DevConfig = "hub-dev.yaml"
	}
	if c.Timeout == 0 {
		c.Timeout = 60 * time.Second
	}
	for i := range c.Checks {
		if c.Checks[i].Method == "" {
			c.Checks[i].Method = http.MethodGet
		}
		if c.Checks[i].Expect == 0 {
			c.Checks[i].Expect = http.StatusOK
		}
		if c.Checks[i].Name == "" {
			c.Checks[i].Name = c.Checks[i].Method + " " + c.Checks[i].Path
		}
	}
	return c, nil
}

// DevConfigPath resolves hub-dev.yaml relative to conformance.yaml.
func (c Config) DevConfigPath() string {
	if filepath.IsAbs(c.DevConfig) {
		return c.DevConfig
	}
	return filepath.Join(c.dir, c.DevConfig)
}

// Names of the verifications, as the suite prints them. <permissao> and
// <rota> stand for the permission of a check and the system's route.
const (
	VerifyPrefix         = "responde sob /<rota>/"
	VerifyNoToken        = "recusa sem token"
	VerifyOtherAudience  = "recusa token de outro sistema"
	VerifyAdminToken     = "recusa token do admin do Hub"
	VerifyExpired        = "recusa token expirado"
	VerifyOtherKey       = "recusa token de outra chave"
	VerifyNoPermission   = "recusa sem <permissao>"
	VerifyWithPermission = "atende com <permissao>"
	VerifyMenuCSP        = "permite o menu do Hub"
)

// Verifications lists every kind of verification the suite runs.
var Verifications = []string{
	VerifyPrefix, VerifyNoToken, VerifyOtherAudience, VerifyAdminToken,
	VerifyExpired, VerifyOtherKey, VerifyNoPermission, VerifyWithPermission,
	VerifyMenuCSP,
}

func named(v, value string) string {
	v = strings.ReplaceAll(v, "<permissao>", value)
	return strings.ReplaceAll(v, "<rota>", value)
}

// Result is one verification.
type Result struct {
	Check  string // the declared check, or "rota" for the prefix
	Name   string // what was verified
	Method string
	Path   string
	OK     bool
	Detail string
}

func (r Result) String() string {
	mark := "ok    "
	if !r.OK {
		mark = "FALHOU"
	}
	s := fmt.Sprintf("%s %-34s %s %s", mark, r.Name, r.Method, r.Path)
	if r.Detail != "" {
		s += "\n       " + r.Detail
	}
	return s
}

// Suite runs the verifications against the system at Base, with the local
// Hub issuing the tokens.
type Suite struct {
	Config Config
	Hub    *devhub.Hub
	// Base is the system's address, by default hub-dev.yaml's upstream.
	Base   string
	Client *http.Client
}

func (s *Suite) route() string { return s.Hub.Config.Route }

func (s *Suite) person() devhub.Person { return s.Hub.Config.Person(s.Config.Person) }

// Validate reports configuration problems before any request.
func (s *Suite) Validate() error {
	var problems []string
	prefix := "/" + s.route() + "/"
	if s.Config.Person != "" && s.person().ID != s.Config.Person {
		problems = append(problems, fmt.Sprintf("person: %q não está em people do hub-dev.yaml", s.Config.Person))
	}
	if len(s.Config.Checks) == 0 {
		problems = append(problems, "checks: declare ao menos uma rota do sistema")
	}
	for i, c := range s.Config.Checks {
		if !strings.HasPrefix(c.Path, prefix) {
			problems = append(problems, fmt.Sprintf("checks[%d] (%s): o caminho deve começar por %s", i, c.Name, prefix))
		}
		if c.Permission != "" && !slices.Contains(s.Hub.Permissions, c.Permission) {
			problems = append(problems, fmt.Sprintf("checks[%d] (%s): a permissão %s não existe no modelo (%s)", i, c.Name, c.Permission, strings.Join(s.Hub.Permissions, ", ")))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// WaitReady waits until the system answers 2xx at Ready or, without it,
// anything at its home page.
func (s *Suite) WaitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.Config.Timeout)
	defer cancel()
	path := s.Config.Ready
	if path == "" {
		path = s.home()
	}
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+path, nil)
		resp, err := s.Client.Do(req)
		if err == nil {
			resp.Body.Close()
			if s.Config.Ready == "" || resp.StatusCode/100 == 2 {
				return nil
			}
			err = fmt.Errorf("%s respondeu %d", path, resp.StatusCode)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("o sistema em %s não respondeu em %s: %v", s.Base, s.Config.Timeout, err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *Suite) home() string {
	if s.Config.Home != "" {
		return s.Config.Home
	}
	return "/" + s.route() + "/"
}

// Run performs every verification and returns all results, passing or not.
func (s *Suite) Run(ctx context.Context) []Result {
	var out []Result
	all := s.Hub.Permissions

	// The system answers under its route's prefix.
	home := Check{Name: "rota", Method: http.MethodGet, Path: s.home()}
	status, header, err := s.sendFull(ctx, home, s.token(all, s.route(), time.Now(), nil))
	r := Result{Check: "rota", Name: named(VerifyPrefix, s.route()), Method: http.MethodGet, Path: home.Path}
	switch {
	case err != nil:
		r.Detail = err.Error()
	case status == http.StatusNotFound || status >= 500:
		r.Detail = fmt.Sprintf("com token válido e todas as permissões veio %d: o sistema precisa servir a página inicial sob o prefixo da rota", status)
	default:
		r.OK = true
	}
	out = append(out, r)

	// The page lets the Hub menu load: same-origin script and calls.
	menu := Result{Check: "rota", Name: VerifyMenuCSP, Method: http.MethodGet, Path: home.Path}
	if err != nil {
		menu.Detail = err.Error()
	} else if problem := menuBlockedBy(header.Values("Content-Security-Policy")); problem != "" {
		menu.Detail = "a CSP bloqueia o menu do Hub: " + problem + " (veja docs/hub-menu.md)"
	} else {
		menu.OK = true
	}
	out = append(out, menu)

	other, _ := devhub.NewSigner()
	for _, c := range s.Config.Checks {
		refusals := []struct {
			name  string
			token func() string
		}{
			{VerifyNoToken, func() string { return "" }},
			{VerifyOtherAudience, func() string { return s.token(all, "outro-sistema", time.Now(), nil) }},
			{VerifyAdminToken, func() string { return s.adminToken() }},
			{VerifyExpired, func() string { return s.token(all, s.route(), time.Now().Add(-2*identity.TTL), nil) }},
			{VerifyOtherKey, func() string { return s.token(all, s.route(), time.Now(), other) }},
		}
		for _, f := range refusals {
			out = append(out, s.expectRefusal(ctx, c, f.name, f.token(), http.StatusUnauthorized, http.StatusForbidden))
		}
		if c.Permission != "" {
			without := slices.DeleteFunc(slices.Clone(all), func(p string) bool { return p == c.Permission })
			out = append(out, s.expectRefusal(ctx, c, named(VerifyNoPermission, c.Permission), s.token(without, s.route(), time.Now(), nil), http.StatusForbidden))
		}
		name := "atende com token válido"
		if c.Permission != "" {
			name = named(VerifyWithPermission, c.Permission)
		}
		status, err := s.send(ctx, c, s.token(all, s.route(), time.Now(), nil))
		r := Result{Check: c.Name, Name: name, Method: c.Method, Path: c.Path}
		switch {
		case err != nil:
			r.Detail = err.Error()
		case status != c.Expect:
			r.Detail = fmt.Sprintf("esperava %d, veio %d", c.Expect, status)
		default:
			r.OK = true
		}
		out = append(out, r)
	}
	return out
}

func (s *Suite) expectRefusal(ctx context.Context, c Check, name, token string, accepted ...int) Result {
	r := Result{Check: c.Name, Name: name, Method: c.Method, Path: c.Path}
	status, err := s.send(ctx, c, token)
	switch {
	case err != nil:
		r.Detail = err.Error()
	case !slices.Contains(accepted, status):
		want := make([]string, len(accepted))
		for i, a := range accepted {
			want[i] = fmt.Sprint(a)
		}
		r.Detail = fmt.Sprintf("esperava recusa (%s), veio %d", strings.Join(want, " ou "), status)
	default:
		r.OK = true
	}
	return r
}

// token issues the person's token with the given permissions and audience,
// as if issued at now, signed by signer (the local Hub's key when nil).
func (s *Suite) token(perms []string, audience string, now time.Time, signer *identity.Signer) string {
	if signer == nil {
		signer = s.Hub.Signer
	}
	p := s.person()
	raw, err := signer.IssueAt(identity.Claims{Subject: p.ID, Name: p.Name, Groups: p.Groups, Permissions: append([]string{}, perms...)}, audience, now)
	if err != nil {
		panic(err)
	}
	return raw
}

func (s *Suite) adminToken() string {
	p := s.person()
	raw, _ := s.Hub.Signer.Issue(identity.Claims{Subject: p.ID, Name: p.Name, Groups: p.Groups}, "hub-admin")
	return raw
}

func (s *Suite) send(ctx context.Context, c Check, token string) (int, error) {
	status, _, err := s.sendFull(ctx, c, token)
	return status, err
}

// menuBlockedBy names the first directive of the policies that would block
// the menu, or returns "" when they allow it. The menu needs its script and
// its calls to the Hub, both on the page's own origin.
func menuBlockedBy(policies []string) string {
	for _, header := range policies {
		for _, policy := range strings.Split(header, ",") {
			dirs := map[string][]string{}
			for _, d := range strings.Split(policy, ";") {
				f := strings.Fields(strings.TrimSpace(d))
				if len(f) == 0 {
					continue
				}
				name := strings.ToLower(f[0])
				if _, seen := dirs[name]; !seen { // the first one counts
					dirs[name] = f[1:]
				}
			}
			for _, need := range [][]string{{"script-src-elem", "script-src", "default-src"}, {"connect-src", "default-src"}} {
				for _, name := range need {
					sources, ok := dirs[name]
					if !ok {
						continue
					}
					if !slices.ContainsFunc(sources, func(v string) bool { v = strings.ToLower(v); return v == "'self'" || v == "*" }) {
						return name + " sem 'self'"
					}
					break
				}
			}
		}
	}
	return ""
}

func (s *Suite) sendFull(ctx context.Context, c Check, token string) (int, http.Header, error) {
	var body io.Reader
	if c.Body != "" {
		body = strings.NewReader(c.Body)
	}
	req, err := http.NewRequestWithContext(ctx, c.Method, s.Base+c.Path, body)
	if err != nil {
		return 0, nil, err
	}
	if c.Body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	if token != "" {
		req.Header.Set(identity.Header, token)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("sem resposta do sistema: %v", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	return resp.StatusCode, resp.Header, nil
}
