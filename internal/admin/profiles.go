package admin

import (
	"context"
	"net/http"
	"slices"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

// profile is what a person may do in the Hub. It is derived on every request
// from the groups in the identity token; the Hub stores no roles of its own.
type profile struct {
	identity.Claims
	IsAdmin bool
}

func (s *Server) profileOf(ctx context.Context) profile {
	id, _ := identityFrom(ctx)
	return profile{Claims: id, IsAdmin: slices.Contains(id.Groups, s.cfg.AdminGroup)}
}

// requireAdmin refuses the request with 403 unless the person is an admin.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.profileOf(r.Context()).IsAdmin {
			writeForbidden(w)
			return
		}
		next(w, r)
	}
}

func writeForbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "proibido", "Você não tem permissão para esta operação.")
}

type ownedSystem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Route string `json:"route"`
}

// ownedSystems lists the systems whose owner group the person belongs to.
// Ownership is set on approval, so only approved or disabled systems count.
func (s *Server) ownedSystems(ctx context.Context, groups []string) ([]ownedSystem, error) {
	out := []ownedSystem{}
	if len(groups) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, route FROM systems
		WHERE owner_group = ANY($1) AND status IN ('approved', 'disabled')
		ORDER BY name, route`, groups)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o ownedSystem
		if err := rows.Scan(&o.ID, &o.Name, &o.Route); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := s.profileOf(r.Context())
	owned, err := s.ownedSystems(r.Context(), p.Groups)
	if err != nil {
		s.internalError(w, "listar sistemas do dono", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subject":       p.Subject,
		"name":          p.Name,
		"is_admin":      p.IsAdmin,
		"is_owner":      len(owned) > 0,
		"owned_systems": owned,
	})
}

// handleMySystems lists the systems the person owns, for the "Meus sistemas"
// area. Someone who owns nothing gets an empty list.
func (s *Server) handleMySystems(w http.ResponseWriter, r *http.Request) {
	p := s.profileOf(r.Context())
	list := []system{}
	if len(p.Groups) > 0 {
		var err error
		list, err = listSystems(r.Context(), s.pool, "s.owner_group = ANY($1) AND s.status IN ('approved', 'disabled')", p.Groups)
		if err != nil {
			s.internalError(w, "listar sistemas do dono", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"systems": list})
}
