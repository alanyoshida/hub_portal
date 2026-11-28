package admin

import (
	"context"
	"net/http"
)

type launcherCard struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Route        string `json:"route"`
	HasImage     bool   `json:"has_image"`
	ImageVersion int64  `json:"image_version,omitempty"`
	Owned        bool   `json:"owned"`
}

// visibleSystems is the one place that decides which systems appear on a
// person's home screen. Until roles and grants exist, admins see every
// approved system and owners see the approved systems they own.
func (s *Server) visibleSystems(ctx context.Context, p profile) ([]system, error) {
	if p.IsAdmin {
		return listSystems(ctx, s.pool, "s.status = 'approved'")
	}
	if len(p.Groups) == 0 {
		return []system{}, nil
	}
	return listSystems(ctx, s.pool, "s.status = 'approved' AND s.owner_group = ANY($1)", p.Groups)
}

func (s *Server) handleLauncher(w http.ResponseWriter, r *http.Request) {
	p := s.profileOf(r.Context())
	list, err := s.visibleSystems(r.Context(), p)
	if err != nil {
		s.internalError(w, "listar sistemas da tela inicial", err)
		return
	}
	cards := make([]launcherCard, 0, len(list))
	for _, sys := range list {
		cards = append(cards, launcherCard{
			ID: sys.ID, Name: sys.Name, Description: sys.Description, Route: sys.Route,
			HasImage: sys.HasImage, ImageVersion: sys.ImageVersion, Owned: sys.ownedBy(p.Groups),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"systems": cards})
}
