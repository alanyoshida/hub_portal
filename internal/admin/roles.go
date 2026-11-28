package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/authz"
)

type roleView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	Groups      []string `json:"groups"`
}

func (r roleView) auditView() map[string]any {
	return map[string]any{"role": r.Name, "description": r.Description, "permissions": r.Permissions, "groups": r.Groups}
}

type accessView struct {
	System      system          `json:"system"`
	Permissions permissionsView `json:"permissions"`
	Roles       []roleView      `json:"roles"`
	CanSync     bool            `json:"can_sync"`
}

var (
	errRoleNotFound  = errors.New("role não encontrada")
	errRoleNameTaken = errors.New("nome de role em uso")
	errNotLive       = errors.New("sistema sem acesso gerenciável")
)

type fieldError struct{ fields map[string]string }

func (e *fieldError) Error() string { return "dados inválidos" }

func listRoles(ctx context.Context, q querier, systemID string) ([]roleView, error) {
	rows, err := q.Query(ctx, `
		SELECT r.id, r.name, r.description,
		       coalesce((SELECT array_agg(permission ORDER BY permission) FROM role_permissions WHERE role_id = r.id), '{}'),
		       coalesce((SELECT array_agg(group_name ORDER BY group_name) FROM role_grants WHERE role_id = r.id), '{}')
		FROM roles r WHERE r.system_id = $1 ORDER BY lower(r.name)`, systemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []roleView{}
	for rows.Next() {
		var v roleView
		if err := rows.Scan(&v.ID, &v.Name, &v.Description, &v.Permissions, &v.Groups); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func getRole(ctx context.Context, tx pgx.Tx, systemID, roleID string) (roleView, error) {
	if !isUUID(roleID) {
		return roleView{}, errRoleNotFound
	}
	roles, err := listRoles(ctx, tx, systemID)
	if err != nil {
		return roleView{}, err
	}
	for _, r := range roles {
		if r.ID == roleID {
			return r, nil
		}
	}
	return roleView{}, errRoleNotFound
}

func (s *Server) accessOf(ctx context.Context, sys system, p profile) (accessView, error) {
	v := accessView{System: sys, CanSync: p.IsAdmin, Permissions: permissionsView{Permissions: []string{}}}
	cur, err := currentModel(ctx, s.pool, sys.ID)
	if err != nil {
		return v, err
	}
	if cur != nil {
		v.Permissions.Published, v.Permissions.Version, v.Permissions.Permissions = true, cur.Version, cur.Permissions
	}
	v.Roles, err = listRoles(ctx, s.pool, sys.ID)
	return v, err
}

func (s *Server) handleAccess(w http.ResponseWriter, r *http.Request) {
	sys, p, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	v, err := s.accessOf(r.Context(), sys, p)
	if err != nil {
		s.internalError(w, "ler acesso", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// manageAccess runs an access change on the system named in the path, for an
// admin or a member of its owner group, and answers with the new access view.
func (s *Server) manageAccess(w http.ResponseWriter, r *http.Request, action string,
	fn func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error)) {
	sys, p, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	err := s.changeFGA(r.Context(), func(tx pgx.Tx, u *undo) (audit.Entry, error) {
		ctx := r.Context()
		cur, err := getSystem(ctx, tx, sys.ID, true)
		if err != nil {
			return audit.Entry{}, err
		}
		if !p.IsAdmin && !cur.ownedBy(p.Groups) {
			return audit.Entry{}, errForbidden
		}
		if cur.Status != statusApproved && cur.Status != statusDisabled {
			return audit.Entry{}, errNotLive
		}
		store, err := s.ensureStore(ctx, tx, u, cur)
		if err != nil {
			return audit.Entry{}, err
		}
		cur.FGAStoreID = &store
		e, err := fn(ctx, tx, u, cur, store)
		if err != nil {
			return e, err
		}
		e.Actor, e.Action, e.SystemID = personActor(p), action, cur.ID
		return e, nil
	})
	var fe *fieldError
	switch {
	case err == nil, errors.Is(err, errNothingChanged):
	case errors.As(err, &fe):
		writeFieldErrors(w, fe.fields)
		return
	case errors.Is(err, errForbidden):
		writeForbidden(w)
		return
	case errors.Is(err, errRoleNotFound):
		writeError(w, http.StatusNotFound, "role_nao_encontrada", "Role não encontrada neste sistema.")
		return
	case errors.Is(err, errRoleNameTaken):
		writeError(w, http.StatusConflict, "nome_em_uso", "Já existe uma role com esse nome neste sistema.")
		return
	case errors.Is(err, errNotLive):
		writeError(w, http.StatusConflict, "sistema_nao_aprovado", "O acesso só pode ser gerenciado depois que o sistema é aprovado.")
		return
	default:
		s.internalError(w, action, err)
		return
	}
	v, err := s.accessOf(r.Context(), sys, p)
	if err != nil {
		s.internalError(w, "ler acesso", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// write applies tuple changes to the store and registers their inverse.
func (s *Server) write(ctx context.Context, u *undo, store string, writes, deletes []authz.Tuple) error {
	if len(writes) == 0 && len(deletes) == 0 {
		return nil
	}
	if err := s.fga.Write(ctx, store, writes, deletes); err != nil {
		return err
	}
	u.add(func(ctx context.Context) error { return s.fga.Write(ctx, store, deletes, writes) })
	return nil
}

func readRoleFields(r *http.Request, requireName bool) (name, description *string, err error) {
	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, nil, &fieldError{fields: map[string]string{"corpo": "Envie um JSON com name e description."}}
	}
	fields := map[string]string{}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		body.Name = &n
	}
	if (requireName && body.Name == nil) || (body.Name != nil && (*body.Name == "" || utf8.RuneCountInString(*body.Name) > 80)) {
		fields["name"] = "Informe um nome de até 80 caracteres."
	}
	if body.Description != nil {
		d := strings.TrimSpace(*body.Description)
		body.Description = &d
		if utf8.RuneCountInString(d) > 300 {
			fields["description"] = "A descrição deve ter até 300 caracteres."
		}
	}
	if len(fields) > 0 {
		return nil, nil, &fieldError{fields: fields}
	}
	return body.Name, body.Description, nil
}

func (s *Server) handleCreateRole(w http.ResponseWriter, r *http.Request) {
	name, desc, err := readRoleFields(r, true)
	if err != nil {
		writeFieldErrors(w, err.(*fieldError).fields)
		return
	}
	description := ""
	if desc != nil {
		description = *desc
	}
	s.manageAccess(w, r, "criar_role", func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error) {
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO roles (system_id, name, description) VALUES ($1, $2, $3) RETURNING id`, sys.ID, *name, description).Scan(&id)
		if isUniqueViolation(err) {
			return audit.Entry{}, errRoleNameTaken
		}
		if err != nil {
			return audit.Entry{}, err
		}
		if err := s.write(ctx, u, store, []authz.Tuple{authz.RoleAccess(id, sys.Route)}, nil); err != nil {
			return audit.Entry{}, err
		}
		role := roleView{ID: id, Name: *name, Description: description, Permissions: []string{}, Groups: []string{}}
		return audit.Entry{TargetKind: "role", TargetID: id, After: role.auditView()}, nil
	})
}

func (s *Server) handleUpdateRole(w http.ResponseWriter, r *http.Request) {
	name, desc, err := readRoleFields(r, false)
	if err != nil {
		writeFieldErrors(w, err.(*fieldError).fields)
		return
	}
	s.manageAccess(w, r, "renomear_role", func(ctx context.Context, tx pgx.Tx, _ *undo, sys system, _ string) (audit.Entry, error) {
		before, err := getRole(ctx, tx, sys.ID, r.PathValue("role"))
		if err != nil {
			return audit.Entry{}, err
		}
		after := before
		if name != nil {
			after.Name = *name
		}
		if desc != nil {
			after.Description = *desc
		}
		if after.Name == before.Name && after.Description == before.Description {
			return audit.Entry{}, errNothingChanged
		}
		_, err = tx.Exec(ctx, `UPDATE roles SET name = $2, description = $3 WHERE id = $1`, before.ID, after.Name, after.Description)
		if isUniqueViolation(err) {
			return audit.Entry{}, errRoleNameTaken
		}
		if err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{TargetKind: "role", TargetID: before.ID, Before: before.auditView(), After: after.auditView()}, nil
	})
}

func (s *Server) handleDeleteRole(w http.ResponseWriter, r *http.Request) {
	s.manageAccess(w, r, "excluir_role", func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error) {
		role, err := getRole(ctx, tx, sys.ID, r.PathValue("role"))
		if err != nil {
			return audit.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE id = $1`, role.ID); err != nil {
			return audit.Entry{}, err
		}
		if err := s.write(ctx, u, store, nil, roleTuples(role, sys.Route)); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{TargetKind: "role", TargetID: role.ID, Before: role.auditView()}, nil
	})
}

func roleTuples(role roleView, route string) []authz.Tuple {
	tuples := []authz.Tuple{authz.RoleAccess(role.ID, route)}
	for _, p := range role.Permissions {
		tuples = append(tuples, authz.RolePermission(role.ID, p, route))
	}
	for _, g := range role.Groups {
		tuples = append(tuples, authz.RoleGrant(g, role.ID))
	}
	return tuples
}

func (s *Server) handleSetRolePermissions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Permissions == nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com a lista permissions.")
		return
	}
	want := slices.Compact(slices.Sorted(slices.Values(body.Permissions)))
	s.manageAccess(w, r, "alterar_permissoes_role", func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error) {
		role, err := getRole(ctx, tx, sys.ID, r.PathValue("role"))
		if err != nil {
			return audit.Entry{}, err
		}
		cur, err := currentModel(ctx, tx, sys.ID)
		if err != nil {
			return audit.Entry{}, err
		}
		var unknown []string
		for _, p := range want {
			if cur == nil || !slices.Contains(cur.Permissions, p) {
				unknown = append(unknown, p)
			}
		}
		if len(unknown) > 0 {
			return audit.Entry{}, &fieldError{fields: map[string]string{"permissions": "O modelo do sistema não declara: " + strings.Join(unknown, ", ") + "."}}
		}
		if slices.Equal(want, role.Permissions) {
			return audit.Entry{}, errNothingChanged
		}
		var writes, deletes []authz.Tuple
		for _, p := range want {
			if !slices.Contains(role.Permissions, p) {
				writes = append(writes, authz.RolePermission(role.ID, p, sys.Route))
			}
		}
		for _, p := range role.Permissions {
			if !slices.Contains(want, p) {
				deletes = append(deletes, authz.RolePermission(role.ID, p, sys.Route))
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, role.ID); err != nil {
			return audit.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, permission) SELECT $1, unnest($2::text[])`, role.ID, want); err != nil {
			return audit.Entry{}, err
		}
		if err := s.write(ctx, u, store, writes, deletes); err != nil {
			return audit.Entry{}, err
		}
		after := role
		after.Permissions = want
		return audit.Entry{TargetKind: "role", TargetID: role.ID, Before: role.auditView(), After: after.auditView()}, nil
	})
}

func (s *Server) handleGrant(w http.ResponseWriter, r *http.Request) {
	group, ok := readGroup(w, r)
	if !ok {
		return
	}
	s.manageAccess(w, r, "conceder_role", func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error) {
		role, err := getRole(ctx, tx, sys.ID, r.PathValue("role"))
		if err != nil {
			return audit.Entry{}, err
		}
		if slices.Contains(role.Groups, group) {
			return audit.Entry{}, errNothingChanged
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_grants (role_id, group_name) VALUES ($1, $2)`, role.ID, group); err != nil {
			return audit.Entry{}, err
		}
		if err := s.write(ctx, u, store, []authz.Tuple{authz.RoleGrant(group, role.ID)}, nil); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{TargetKind: "role", TargetID: role.ID, After: map[string]any{"role": role.Name, "group": group}}, nil
	})
}

func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	group := normalizeGroup(r.URL.Query().Get("group"))
	s.manageAccess(w, r, "retirar_role", func(ctx context.Context, tx pgx.Tx, u *undo, sys system, store string) (audit.Entry, error) {
		role, err := getRole(ctx, tx, sys.ID, r.PathValue("role"))
		if err != nil {
			return audit.Entry{}, err
		}
		if !slices.Contains(role.Groups, group) {
			return audit.Entry{}, errNothingChanged
		}
		if _, err := tx.Exec(ctx, `DELETE FROM role_grants WHERE role_id = $1 AND group_name = $2`, role.ID, group); err != nil {
			return audit.Entry{}, err
		}
		if err := s.write(ctx, u, store, nil, []authz.Tuple{authz.RoleGrant(group, role.ID)}); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{TargetKind: "role", TargetID: role.ID, Before: map[string]any{"role": role.Name, "group": group}}, nil
	})
}

func readGroup(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Group string `json:"group"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo group.")
		return "", false
	}
	g := normalizeGroup(body.Group)
	if g == "" || utf8.RuneCountInString(g) > 200 {
		writeFieldErrors(w, map[string]string{"group": "Informe o nome do grupo no diretório, com até 200 caracteres."})
		return "", false
	}
	return g, true
}
