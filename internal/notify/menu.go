package notify

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
)

// ErrNoMenu means the menu asked for is not of a system the person can use.
var ErrNoMenu = errors.New("menu de sistema inexistente")

// Menu is what the Hub's menu needs inside one system, besides the
// notifications: who is there, where to go, and which system this is.
type Menu struct {
	Person  MenuPerson   `json:"person"`
	Current string       `json:"current"`
	Systems []MenuSystem `json:"systems"`
	// HubHome and HubNotifications are full addresses at the Hub's origin.
	HubHome          string `json:"hub_home"`
	HubNotifications string `json:"hub_notifications"`
}

type MenuPerson struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
}

type MenuSystem struct {
	Route string `json:"route"`
	Name  string `json:"name"`
	URL   string `json:"url"`
}

// MenuNotifications is the menu's view of the person's notifications inside
// one system: only those of the admins and of that system, plus how many
// unread ones other systems sent, without their content.
type MenuNotifications struct {
	Unread       int            `json:"unread"`
	UnreadOthers int            `json:"unread_other_systems"`
	Recent       []Notification `json:"recent"`
	Urgent       []Notification `json:"urgent"`
}

// MenuState is the whole state the menu loads on opening a page.
type MenuState struct {
	Menu
	MenuNotifications
}

// MenuRequest is who asks for the menu and inside which system.
type MenuRequest struct {
	Viewer   Viewer
	SystemID string
	Menu     Menu
}

// MenuAPI serves the menu inside a system. Request returns ErrNoMenu when
// the system is not one the person can use.
type MenuAPI struct {
	Store   Store
	Request func(r *http.Request) (MenuRequest, error)
	URL     func(Notification) string
}

// Register adds the menu's routes under prefix, such as /api/menu/{rota}.
func (a *MenuAPI) Register(mux *http.ServeMux, prefix string) {
	mux.HandleFunc("GET "+prefix+"/estado", a.handleState)
	mux.HandleFunc("GET "+prefix+"/fluxo", a.handleStream)
	mux.HandleFunc("POST "+prefix+"/notificacoes/{id}/lida", a.handleRead)
	mux.HandleFunc("POST "+prefix+"/notificacoes/lidas", a.handleReadAll)
}

// inside is the viewer limited to what can be shown inside the system: the
// admins' notifications and the system's own.
func inside(v Viewer, systemID string) Viewer {
	in := Viewer{Subject: v.Subject, Groups: v.Groups, Systems: []string{}}
	if slices.Contains(v.Systems, systemID) {
		in.Systems = []string{systemID}
	}
	return in
}

// Notifications returns the menu's notifications for the person inside the
// system.
func (a *MenuAPI) Notifications(ctx context.Context, v Viewer, systemID string) (MenuNotifications, error) {
	here, err := a.Store.State(ctx, inside(v, systemID))
	if err != nil {
		return MenuNotifications{}, err
	}
	all, err := a.Store.State(ctx, v)
	if err != nil {
		return MenuNotifications{}, err
	}
	return MenuNotifications{
		Unread:       all.Unread,
		UnreadOthers: max(all.Unread-here.Unread, 0),
		Recent:       WithURL(here.Recent, a.URL),
		Urgent:       WithURL(here.Urgent, a.URL),
	}, nil
}

func (a *MenuAPI) request(w http.ResponseWriter, r *http.Request) (MenuRequest, bool) {
	m, err := a.Request(r)
	if errors.Is(err, ErrNoMenu) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return m, false
	}
	if err != nil {
		internal(w, "identificar a pessoa", err)
		return m, false
	}
	return m, true
}

func (a *MenuAPI) handleState(w http.ResponseWriter, r *http.Request) {
	m, ok := a.request(w, r)
	if !ok {
		return
	}
	ns, err := a.Notifications(r.Context(), m.Viewer, m.SystemID)
	if err != nil {
		internal(w, "ler notificações", err)
		return
	}
	writeJSON(w, http.StatusOK, MenuState{Menu: m.Menu, MenuNotifications: ns})
}

func (a *MenuAPI) handleStream(w http.ResponseWriter, r *http.Request) {
	m, ok := a.request(w, r)
	if !ok {
		return
	}
	stream(w, r, a.Store,
		func() (Viewer, error) {
			next, err := a.Request(r)
			return next.Viewer, err
		},
		func(ctx context.Context, v Viewer) (any, error) { return a.Notifications(ctx, v, m.SystemID) })
}

func (a *MenuAPI) handleRead(w http.ResponseWriter, r *http.Request) {
	m, ok := a.request(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	found := err == nil
	if found {
		found, err = a.Store.MarkRead(r.Context(), inside(m.Viewer, m.SystemID), id)
		if err != nil {
			internal(w, "marcar notificação", err)
			return
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "nao_encontrada", "Notificação não encontrada.")
		return
	}
	a.writeNotifications(w, r, m)
}

func (a *MenuAPI) handleReadAll(w http.ResponseWriter, r *http.Request) {
	m, ok := a.request(w, r)
	if !ok {
		return
	}
	if err := a.Store.MarkAllRead(r.Context(), inside(m.Viewer, m.SystemID)); err != nil {
		internal(w, "marcar notificações", err)
		return
	}
	a.writeNotifications(w, r, m)
}

func (a *MenuAPI) writeNotifications(w http.ResponseWriter, r *http.Request, m MenuRequest) {
	ns, err := a.Notifications(r.Context(), m.Viewer, m.SystemID)
	if err != nil {
		internal(w, "ler notificações", err)
		return
	}
	writeJSON(w, http.StatusOK, ns)
}
