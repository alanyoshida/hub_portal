package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/authz"
)

type syncResult struct {
	Route   string `json:"route"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// syncStore makes the system's OpenFGA store match the Hub's tables, which are
// the source of truth for roles, permissions and grants: it rewrites the
// current model, adds missing tuples and deletes role and system tuples the Hub
// does not know. Tuples on the system's own types are the system's data and
// are left alone.
func (s *Server) syncStore(ctx context.Context, actor audit.Actor, systemID string) (syncResult, error) {
	var res syncResult
	err := s.changeFGA(ctx, func(tx pgx.Tx, u *undo) (audit.Entry, error) {
		sys, err := getSystem(ctx, tx, systemID, true)
		if err != nil {
			return audit.Entry{}, err
		}
		if sys.Status != statusApproved && sys.Status != statusDisabled {
			return audit.Entry{}, errNotLive
		}
		res.Route = sys.Route
		store, err := s.ensureStore(ctx, tx, u, sys)
		if err != nil {
			return audit.Entry{}, err
		}
		if err := s.writeCurrentModel(ctx, tx, store, sys.ID); err != nil {
			return audit.Entry{}, err
		}
		roles, err := listRoles(ctx, tx, sys.ID)
		if err != nil {
			return audit.Entry{}, err
		}
		want := map[authz.Tuple]bool{}
		for _, r := range roles {
			for _, t := range roleTuples(r, sys.Route) {
				want[t] = true
			}
		}
		have, err := s.fga.Read(ctx, store)
		if err != nil {
			return audit.Entry{}, err
		}
		var writes, deletes []authz.Tuple
		seen := map[authz.Tuple]bool{}
		for _, t := range have {
			if !hubOwned(t) {
				continue
			}
			seen[t] = true
			if !want[t] {
				deletes = append(deletes, t)
			}
		}
		for t := range want {
			if !seen[t] {
				writes = append(writes, t)
			}
		}
		if err := s.write(ctx, u, store, writes, deletes); err != nil {
			return audit.Entry{}, err
		}
		res.Added, res.Removed = len(writes), len(deletes)
		return audit.Entry{
			Actor: actor, Action: "reconstruir_espelho", TargetKind: "sistema", TargetID: sys.ID, SystemID: sys.ID,
			After: map[string]any{"added": res.Added, "removed": res.Removed},
		}, nil
	})
	return res, err
}

// hubOwned says whether the Hub manages the tuple: its object is a role or the
// system itself.
func hubOwned(t authz.Tuple) bool {
	typ, _, _ := strings.Cut(t.Object, ":")
	return typ == "role" || typ == "system"
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return
	}
	res, err := s.syncStore(r.Context(), personActor(s.profileOf(r.Context())), id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
	case errors.Is(err, errNotLive):
		writeError(w, http.StatusConflict, "sistema_nao_aprovado", "Só sistemas aprovados ou desativados têm espelho de autorização.")
	case err != nil:
		s.internalError(w, "reconstruir espelho", err)
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

// SyncAll rebuilds the mirror of every approved or disabled system, for the
// `admin authz sync` command.
func (s *Server) SyncAll(ctx context.Context) ([]syncResult, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM systems WHERE status IN ('approved', 'disabled') ORDER BY route`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	actor := audit.Actor{Kind: audit.ActorOperation, ID: "admin authz sync", Name: "linha de comando"}
	var out []syncResult
	for _, id := range ids {
		res, err := s.syncStore(ctx, actor, id)
		if err != nil {
			return out, err
		}
		out = append(out, res)
	}
	return out, nil
}
