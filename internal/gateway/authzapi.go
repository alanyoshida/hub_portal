package gateway

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/authzapi"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// authzBackend answers the authorization API's questions from the Hub's
// tables: the catalog for tokens, the credentials table for writes.
type authzBackend struct {
	pool    *pgxpool.Pool
	catalog *catalog
}

func (b *authzBackend) SystemByRoute(ctx context.Context, route string) (authzapi.System, error) {
	e, ok, err := b.catalog.lookup(ctx, route)
	if err != nil {
		return authzapi.System{}, err
	}
	if !ok || e.Store == "" {
		return authzapi.System{}, authzapi.ErrNotLive
	}
	return authzapi.System{ID: e.ID, Route: e.Route, Store: e.Store}, nil
}

// SystemByCredential reads the credential on every call, without caching, so
// a revocation takes effect at once.
func (b *authzBackend) SystemByCredential(ctx context.Context, value string) (authzapi.System, error) {
	sum := sha256.Sum256([]byte(value))
	var (
		sys    authzapi.System
		status string
		store  *string
	)
	err := b.pool.QueryRow(ctx, `
		UPDATE runtime_credentials c SET last_used_at = now()
		FROM systems s
		WHERE c.credential_hash = $1 AND c.revoked_at IS NULL AND s.id = c.system_id
		RETURNING s.id, s.route, s.status, s.fga_store_id`, sum[:]).Scan(&sys.ID, &sys.Route, &status, &store)
	if errors.Is(err, pgx.ErrNoRows) {
		return authzapi.System{}, authzapi.ErrUnknownCredential
	}
	if err != nil {
		return authzapi.System{}, err
	}
	if status != "approved" || store == nil || *store == "" {
		return authzapi.System{}, authzapi.ErrNotLive
	}
	sys.Store = *store
	return sys, nil
}

func (b *authzBackend) GroupsInUse(ctx context.Context, systemID string, groups []string) ([]string, error) {
	rows, err := b.pool.Query(ctx, `
		SELECT group_name FROM system_groups WHERE system_id = $1 AND group_name = ANY($2) ORDER BY group_name`, systemID, groups)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (b *authzBackend) RecordGroups(ctx context.Context, systemID string, groups []string) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO system_groups (system_id, group_name)
		SELECT $1, g FROM unnest($2::text[]) AS g
		ON CONFLICT DO NOTHING`, systemID, groups)
	return err
}

// AuthzHandler serves the authorization API for systems. It is meant for the
// internal listener only; nil when the gateway has no authorization service.
func (g *Gateway) AuthzHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_hub/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if g.jwks != nil {
		mux.Handle("GET /_hub/.well-known/jwks.json", g.jwks)
	}
	if g.systems == nil {
		return mux
	}
	backend := &authzBackend{pool: g.systems.pool, catalog: g.systems.catalog}
	h := &authzapi.Handler{
		Engine:   authzapi.Remote{Client: g.systems.fga},
		Backend:  backend,
		Verifier: g.systems.verifier,
	}
	h.Register(mux)
	mux.HandleFunc("POST "+notify.SendPath, notify.SystemSend(notify.NewPG(g.systems.pool), backend.notificationSender))
	return mux
}

// notificationSender is the system behind a runtime credential, as the
// sender of its notifications.
func (b *authzBackend) notificationSender(r *http.Request) (notify.Sender, error) {
	value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || value == "" {
		return notify.Sender{}, notify.ErrUnauthorized
	}
	sys, err := b.SystemByCredential(r.Context(), value)
	switch {
	case errors.Is(err, authzapi.ErrUnknownCredential):
		return notify.Sender{}, notify.ErrUnauthorized
	case errors.Is(err, authzapi.ErrNotLive):
		return notify.Sender{}, notify.ErrNotLive
	case err != nil:
		return notify.Sender{}, err
	}
	var name string
	if err := b.pool.QueryRow(r.Context(), `SELECT name FROM systems WHERE id = $1`, sys.ID).Scan(&name); err != nil {
		return notify.Sender{}, err
	}
	return notify.Sender{Kind: notify.FromSystem, ID: sys.ID, Name: name, SystemID: sys.ID, Route: sys.Route}, nil
}
