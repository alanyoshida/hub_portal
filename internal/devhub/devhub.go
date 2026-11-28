// Package devhub is a local stand-in for the Hub, used by the gateway
// emulator (hub-dev-gateway) and by the conformance suite (hub-conformance).
// It issues identity tokens like the Hub's, with a throwaway key, and serves
// the same authorization API over an in-memory OpenFGA loaded with the
// system's own model.
package devhub

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/authzapi"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

const JWKSPath = "/_hub/.well-known/jwks.json"

// Hub holds the signing key and the local authorization space.
type Hub struct {
	Config Config
	Signer *identity.Signer
	Engine *Embedded
	// Permissions are the general permissions the model declares.
	Permissions []string
	// Notes keeps what the system sends, for the menu of the chosen person.
	Notes *notify.Memory
}

// New compiles the system's model with the Hub's rules, starts the embedded
// OpenFGA and writes the initial relations.
func New(ctx context.Context, cfg Config) (*Hub, error) {
	module, err := cfg.ModuleText()
	if err != nil {
		return nil, err
	}
	model, perms, err := authz.Compile(module)
	if err != nil {
		return nil, fmt.Errorf("modelo de permissões %s: %w", cfg.Model, err)
	}
	signer, err := DevSigner()
	if err != nil {
		return nil, err
	}
	engine, err := NewEmbedded(ctx, model)
	if err != nil {
		return nil, err
	}
	h := &Hub{Config: cfg, Signer: signer, Engine: engine, Permissions: perms, Notes: notify.NewMemory()}
	if len(cfg.Relations) > 0 {
		writes := make([]authz.Tuple, 0, len(cfg.Relations))
		for i, r := range cfg.Relations {
			t, err := authzapi.ToTuple(r)
			if err != nil {
				engine.Close()
				return nil, fmt.Errorf("relations[%d]: %w", i, err)
			}
			writes = append(writes, t)
		}
		if err := engine.Write(ctx, engine.Store, writes, nil); err != nil {
			engine.Close()
			return nil, fmt.Errorf("relações iniciais: %w", err)
		}
	}
	return h, nil
}

func (h *Hub) Close() { h.Engine.Close() }

// devSeed derives the local Hub's signing key. It is public on purpose: the
// emulator and the conformance suite sign with the same key on every run and
// machine, so a system's cached keys stay valid between runs. Only systems
// pointed at the local Hub's keys trust it; the real Hub never uses it.
const devSeed = "hub-dev-gateway: chave de desenvolvimento local, nunca confie nela fora da sua máquina"

// DevSigner is the local Hub's signer, the same on every run.
func DevSigner() (*identity.Signer, error) {
	sum := sha256.Sum256([]byte(devSeed))
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), sum[:])
	if err != nil {
		return nil, err
	}
	return identity.NewSigner(key)
}

// RandomSigner makes a throwaway key that nothing trusts, for checks that
// need a token signed by someone else.
func RandomSigner() (*identity.Signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return identity.NewSigner(key)
}

// Token issues the person's identity token for the system, as the gateway
// does: audience is the route and permissions always a list.
func (h *Hub) Token(p Person) (string, error) {
	perms := p.Permissions
	if perms == nil {
		perms = []string{}
	}
	name := p.Name
	if name == "" {
		name = p.ID
	}
	return h.Signer.Issue(identity.Claims{Subject: p.ID, Name: name, Groups: p.Groups, Permissions: perms}, h.Config.Route)
}

// AuthzHandler serves the authorization API and the public keys, like the
// Hub's internal address.
func (h *Hub) AuthzHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+JWKSPath, h.Signer.JWKSHandler())
	mux.HandleFunc("GET /_hub/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	(&authzapi.Handler{Engine: h.Engine, Backend: backend{h}, Verifier: h.Signer.Verifier()}).Register(mux)
	mux.HandleFunc("POST "+notify.SendPath, notify.SystemSend(h.Notes, h.notificationSender))
	return mux
}

// localSystem is the id of the one system the emulator serves.
const localSystem = "local"

func (h *Hub) notificationSender(r *http.Request) (notify.Sender, error) {
	if r.Header.Get("Authorization") != "Bearer "+h.Config.Credential {
		return notify.Sender{}, notify.ErrUnauthorized
	}
	return notify.Sender{Kind: notify.FromSystem, ID: localSystem, Name: h.Config.systemName(), SystemID: localSystem, Route: h.Config.Route}, nil
}

// viewer is the chosen person, who always uses the local system.
func (h *Hub) viewer(r *http.Request) (notify.Viewer, error) {
	p := h.current(r)
	return notify.Viewer{Subject: p.ID, Groups: p.Groups, Systems: []string{localSystem}}, nil
}

// backend: there is one system, its route and its local credential.
type backend struct{ h *Hub }

func (b backend) system() authzapi.System {
	return authzapi.System{ID: localSystem, Route: b.h.Config.Route, Store: b.h.Engine.Store}
}

func (b backend) SystemByRoute(_ context.Context, route string) (authzapi.System, error) {
	if route != b.h.Config.Route {
		return authzapi.System{}, authzapi.ErrNotLive
	}
	return b.system(), nil
}

func (b backend) SystemByCredential(_ context.Context, value string) (authzapi.System, error) {
	if value != b.h.Config.Credential {
		return authzapi.System{}, authzapi.ErrUnknownCredential
	}
	return b.system(), nil
}

// GroupsInUse keeps every group: locally there are only a few.
func (b backend) GroupsInUse(_ context.Context, _ string, groups []string) ([]string, error) {
	return groups, nil
}

func (b backend) RecordGroups(context.Context, string, []string) error { return nil }
