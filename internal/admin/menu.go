package admin

import (
	"net/http"

	"github.com/alanyoshida/hub_portal/internal/notify"
)

// notificationURL is where a notification's link leads: a system's links are
// paths at the system's own origin, an admin's at the Hub's.
func (s *Server) notificationURL(n notify.Notification) string {
	if n.SystemRoute != "" {
		return s.cfg.Origins.System(n.SystemRoute) + n.Link
	}
	return s.cfg.Origins.Hub() + n.Link
}

// menuRequest is the person asking for the menu inside the system whose
// route is in the path. The gateway takes the route from the host, so a
// system's pages can only ask for their own menu.
func (s *Server) menuRequest(r *http.Request) (notify.MenuRequest, error) {
	p := s.profileOf(r.Context())
	systems, err := s.visibleSystems(r.Context(), p)
	if err != nil {
		return notify.MenuRequest{}, err
	}
	route := r.PathValue("rota")
	m := notify.MenuRequest{
		Viewer: notify.Viewer{Subject: p.Subject, Groups: p.Groups},
		Menu: notify.Menu{
			Person:           notify.MenuPerson{Subject: p.Subject, Name: p.Name},
			Current:          route,
			Systems:          make([]notify.MenuSystem, 0, len(systems)),
			HubHome:          s.cfg.Origins.Hub() + "/",
			HubNotifications: s.cfg.Origins.Hub() + "/notificacoes",
		},
	}
	for _, sys := range systems {
		m.Viewer.Systems = append(m.Viewer.Systems, sys.ID)
		m.Menu.Systems = append(m.Menu.Systems, notify.MenuSystem{Route: sys.Route, Name: sys.Name, URL: s.cfg.Origins.System(sys.Route) + "/"})
		if sys.Route == route {
			m.SystemID = sys.ID
		}
	}
	if m.SystemID == "" {
		return m, notify.ErrNoMenu
	}
	return m, nil
}
