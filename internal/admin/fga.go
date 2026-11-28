package admin

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

// undo collects compensations for OpenFGA writes made inside a database
// transaction, run when the transaction does not commit.
type undo struct {
	steps []func(context.Context) error
}

func (u *undo) add(f func(context.Context) error) { u.steps = append(u.steps, f) }

func (u *undo) run(ctx context.Context) {
	for i := len(u.steps) - 1; i >= 0; i-- {
		if err := u.steps[i](ctx); err != nil {
			slog.Error("desfazer escrita no OpenFGA", "erro", err)
		}
	}
}

// changeFGA is change for operations that also write to OpenFGA: the writes
// happen before the commit, and are undone when the change does not commit.
func (s *Server) changeFGA(ctx context.Context, fn func(tx pgx.Tx, u *undo) (audit.Entry, error)) error {
	u := &undo{}
	err := s.change(ctx, func(tx pgx.Tx) (audit.Entry, error) { return fn(tx, u) })
	if err != nil && !errors.Is(err, errNothingChanged) {
		u.run(context.WithoutCancel(ctx))
	}
	return err
}

type modelVersion struct {
	Version     int
	Module      string
	Permissions []string
}

// currentModel returns the latest published model, or nil when the system
// never published one.
func currentModel(ctx context.Context, q querier, systemID string) (*modelVersion, error) {
	var m modelVersion
	err := q.QueryRow(ctx, `
		SELECT version, module, permissions FROM permission_models
		WHERE system_id = $1 ORDER BY version DESC LIMIT 1`, systemID).Scan(&m.Version, &m.Module, &m.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &m, err
}

// ensureStore gives the system its OpenFGA store, with the system's current
// model (or the base model when none was published), and returns its id.
func (s *Server) ensureStore(ctx context.Context, tx pgx.Tx, u *undo, sys system) (string, error) {
	if sys.FGAStoreID != nil {
		return *sys.FGAStoreID, nil
	}
	store, err := s.fga.CreateStore(ctx, "hub-"+sys.Route)
	if err != nil {
		return "", err
	}
	u.add(func(ctx context.Context) error { return s.fga.DeleteStore(ctx, store) })
	if err := s.writeCurrentModel(ctx, tx, store, sys.ID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE systems SET fga_store_id = $2 WHERE id = $1`, sys.ID, store); err != nil {
		return "", err
	}
	return store, nil
}

func (s *Server) writeCurrentModel(ctx context.Context, tx pgx.Tx, store, systemID string) error {
	cur, err := currentModel(ctx, tx, systemID)
	if err != nil {
		return err
	}
	module := ""
	if cur != nil {
		module = cur.Module
	}
	return s.writeModule(ctx, store, module)
}
