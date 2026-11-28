package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/authz"
)

const maxModuleBytes = 64 << 10

type publishResult struct {
	Version       int      `json:"version"`
	Permissions   []string `json:"permissions"`
	Changed       bool     `json:"changed"`
	AffectedRoles []string `json:"affected_roles"`
}

// handlePublishModel takes the system's permission module from its pipeline.
func (s *Server) handlePublishModel(w http.ResponseWriter, r *http.Request) {
	holder := keyHolderFrom(r.Context())
	if holder.SystemID == nil {
		writeError(w, http.StatusForbidden, "chave_sem_sistema", "Registre o sistema com esta chave antes de publicar o modelo de permissões.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxModuleBytes)
	var body struct {
		Module string `json:"module"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo module, até 64 KB.")
		return
	}
	_, perms, err := authz.Compile(body.Module)
	var me *authz.ModelError
	if errors.As(err, &me) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "modelo_invalido", "mensagem": me.Msg, "linha": me.Line})
		return
	}
	if err != nil {
		s.internalError(w, "compilar modelo", err)
		return
	}

	result := publishResult{Permissions: perms, AffectedRoles: []string{}}
	err = s.changeFGA(r.Context(), func(tx pgx.Tx, u *undo) (audit.Entry, error) {
		ctx := r.Context()
		sys, err := getSystem(ctx, tx, *holder.SystemID, true)
		if err != nil {
			return audit.Entry{}, err
		}
		cur, err := currentModel(ctx, tx, sys.ID)
		if err != nil {
			return audit.Entry{}, err
		}
		if cur != nil && cur.Module == body.Module {
			result.Version, result.Permissions = cur.Version, cur.Permissions
			return audit.Entry{}, errNothingChanged
		}
		before := map[string]any{"version": 0, "permissions": []string{}}
		result.Version = 1
		if cur != nil {
			result.Version = cur.Version + 1
			before = map[string]any{"version": cur.Version, "permissions": cur.Permissions}

			// Tuples of dropped permissions go first, while the old model
			// still declares their relations.
			removed := slices.DeleteFunc(slices.Clone(cur.Permissions), func(p string) bool { return slices.Contains(perms, p) })
			if result.AffectedRoles, err = s.dropPermissions(ctx, tx, u, sys, removed); err != nil {
				return audit.Entry{}, err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO permission_models (system_id, version, module, permissions, published_by)
			VALUES ($1, $2, $3, $4, $5)`, sys.ID, result.Version, body.Module, perms, holder.Name); err != nil {
			return audit.Entry{}, err
		}
		switch {
		case sys.FGAStoreID != nil:
			if err := s.writeCurrentModel(ctx, tx, *sys.FGAStoreID, sys.ID); err != nil {
				return audit.Entry{}, err
			}
			prev := ""
			if cur != nil {
				prev = cur.Module
			}
			u.add(func(ctx context.Context) error { return s.writeModule(ctx, *sys.FGAStoreID, prev) })
		case sys.Status == statusApproved || sys.Status == statusDisabled:
			if _, err := s.ensureStore(ctx, tx, u, sys); err != nil {
				return audit.Entry{}, err
			}
		}
		result.Changed = true
		return audit.Entry{
			Actor: holder.actor(), Action: "publicar_modelo", TargetKind: "sistema", TargetID: sys.ID, SystemID: sys.ID,
			Before: before,
			After:  map[string]any{"version": result.Version, "permissions": perms, "affected_roles": result.AffectedRoles},
		}, nil
	})
	switch {
	case err == nil, errors.Is(err, errNothingChanged):
		writeJSON(w, http.StatusOK, result)
	default:
		s.internalError(w, "publicar modelo", err)
	}
}

func (s *Server) writeModule(ctx context.Context, store, module string) error {
	model, _, err := authz.Compile(module)
	if err != nil {
		return err
	}
	_, err = s.fga.WriteModel(ctx, store, model)
	return err
}

// dropPermissions takes the given permissions away from every role of the
// system and returns the names of the roles that lost any.
func (s *Server) dropPermissions(ctx context.Context, tx pgx.Tx, u *undo, sys system, removed []string) ([]string, error) {
	affected := []string{}
	if len(removed) == 0 {
		return affected, nil
	}
	rows, err := tx.Query(ctx, `
		DELETE FROM role_permissions rp USING roles r
		WHERE rp.role_id = r.id AND r.system_id = $1 AND rp.permission = ANY($2)
		RETURNING r.id, r.name, rp.permission`, sys.ID, removed)
	if err != nil {
		return nil, err
	}
	var tuples []authz.Tuple
	for rows.Next() {
		var id, name, perm string
		if err := rows.Scan(&id, &name, &perm); err != nil {
			rows.Close()
			return nil, err
		}
		tuples = append(tuples, authz.RolePermission(id, perm, sys.Route))
		if !slices.Contains(affected, name) {
			affected = append(affected, name)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Sort(affected)
	if sys.FGAStoreID != nil && len(tuples) > 0 {
		store := *sys.FGAStoreID
		if err := s.fga.Write(ctx, store, nil, tuples); err != nil {
			return nil, err
		}
		u.add(func(ctx context.Context) error { return s.fga.Write(ctx, store, tuples, nil) })
	}
	return affected, nil
}

type permissionsView struct {
	Published   bool       `json:"published"`
	Version     int        `json:"version"`
	PublishedAt *time.Time `json:"published_at"`
	PublishedBy string     `json:"published_by,omitempty"`
	Permissions []string   `json:"permissions"`
}

func (s *Server) permissionsOf(ctx context.Context, systemID string) (permissionsView, error) {
	v := permissionsView{Permissions: []string{}}
	var at time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT version, published_at, published_by, permissions FROM permission_models
		WHERE system_id = $1 ORDER BY version DESC LIMIT 1`, systemID).Scan(&v.Version, &at, &v.PublishedBy, &v.Permissions)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return v, nil
	case err != nil:
		return v, err
	}
	v.Published, v.PublishedAt = true, &at
	return v, nil
}

func (s *Server) handleSystemPermissions(w http.ResponseWriter, r *http.Request) {
	sys, _, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	v, err := s.permissionsOf(r.Context(), sys.ID)
	if err != nil {
		s.internalError(w, "ler permissões", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
