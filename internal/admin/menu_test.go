package admin

import (
	"net/http"
	"slices"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// menu calls the menu's API as who, with a token of the menu's audience, as
// the gateway does for calls made at a system's origin.
func (h *harness) menu(method, path string, who identity.Claims) result {
	h.t.Helper()
	tok, err := h.signer.Issue(who, MenuAudience)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.call(method, path, identity.Claims{}, nil, identity.Header, tok)
}

func TestMenuShowsOnlyWhatBelongsInTheSystem(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	agenda := h.insertSystem("Agenda", "agenda", "approved", "time-agenda")
	h.grantRole(pets, "veterinarios")
	h.grantRole(agenda, "veterinarios")
	h.mustCode(h.call(http.MethodPost, "/api/admin/notifications", ana, notify.Draft{Title: "Manutenção", Audience: notify.ToAll, Link: "/notificacoes"}), http.StatusCreated)
	h.systemSends(pets, "cadastro-pets", notify.Draft{Title: "Vacina do Rex", Audience: notify.ToUsers, Link: "/pets/1"})
	h.systemSends(agenda, "agenda", notify.Draft{Title: "Consulta amanhã", Audience: notify.ToUsers, Urgent: true})
	h.systemSends(agenda, "agenda", notify.Draft{Title: "Consulta remarcada", Audience: notify.ToUsers})

	r := h.menu(http.MethodGet, "/api/menu/cadastro-pets/estado", carla)
	h.mustCode(r, http.StatusOK)
	var st notify.MenuState
	r.decode(t, &st)
	var got []string
	for _, n := range st.Recent {
		got = append(got, n.Title)
	}
	if !slices.Equal(got, []string{"Vacina do Rex", "Manutenção"}) || len(st.Urgent) != 0 {
		t.Fatalf("o menu do pets mostra só as dos admins e do pets: %v, urgentes %v", got, st.Urgent)
	}
	if st.Unread != 4 || st.UnreadOthers != 2 {
		t.Fatalf("contagens = %d total, %d de outros sistemas", st.Unread, st.UnreadOthers)
	}
	if st.Recent[0].URL != "http://cadastro-pets.sistemas.test/pets/1" || st.Recent[1].URL != "http://hub.test/notificacoes" {
		t.Errorf("endereços completos = %q, %q", st.Recent[0].URL, st.Recent[1].URL)
	}
	if st.Current != "cadastro-pets" || st.Person.Name != carla.Name || st.HubHome != "http://hub.test/" || st.HubNotifications != "http://hub.test/notificacoes" {
		t.Errorf("menu = %+v", st.Menu)
	}
	if len(st.Systems) != 2 || st.Systems[0].URL != "http://agenda.sistemas.test/" {
		t.Errorf("sistemas = %+v", st.Systems)
	}

	// Inside the agenda its urgent one shows; the pets' does not.
	r = h.menu(http.MethodGet, "/api/menu/agenda/estado", carla)
	r.decode(t, &st)
	if len(st.Urgent) != 1 || st.Urgent[0].Title != "Consulta amanhã" || st.UnreadOthers != 1 {
		t.Fatalf("menu da agenda = urgentes %v, %d de outros", st.Urgent, st.UnreadOthers)
	}

	// Reading from the pets' menu reaches only what it shows.
	var other int64
	for _, n := range st.Recent {
		if n.Title == "Consulta remarcada" {
			other = n.ID
		}
	}
	h.mustCode(h.menu(http.MethodPost, "/api/menu/cadastro-pets/notificacoes/"+itoa64(other)+"/lida", carla), http.StatusNotFound)
	r = h.menu(http.MethodPost, "/api/menu/cadastro-pets/notificacoes/lidas", carla)
	h.mustCode(r, http.StatusOK)
	var ns notify.MenuNotifications
	r.decode(t, &ns)
	if ns.Unread != 2 || ns.UnreadOthers != 2 {
		t.Fatalf("depois de ler todas no pets: %+v", ns)
	}
	if c := h.notificationsOf(carla); c.Unread != 2 {
		t.Fatalf("a leitura vale no Hub também: %d não lidas", c.Unread)
	}
}

func TestMenuOnlyForSystemsThePersonUses(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.grantRole(pets, "veterinarios")
	h.mustCode(h.menu(http.MethodGet, "/api/menu/cadastro-pets/estado", bruno), http.StatusNotFound)
	h.mustCode(h.menu(http.MethodGet, "/api/menu/nada/estado", carla), http.StatusNotFound)
}

func TestMenuAudienceStaysInTheMenu(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.grantRole(pets, "veterinarios")
	h.mustCode(h.menu(http.MethodGet, "/api/menu/cadastro-pets/estado", carla), http.StatusOK)
	for _, p := range []string{"/api/me", "/api/launcher", notify.ListPath, "/api/admin/systems"} {
		h.mustCode(h.menu(http.MethodGet, p, ana), http.StatusUnauthorized)
	}
	h.mustCode(h.call(http.MethodGet, "/api/menu/cadastro-pets/estado", carla, nil), http.StatusUnauthorized)
}

func TestLinksLeadToFullAddresses(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.grantRole(pets, "veterinarios")
	h.systemSends(pets, "cadastro-pets", notify.Draft{Title: "Vacina", Audience: notify.ToUsers, Link: "/pets/1?aba=vacinas"})
	h.systemSends(pets, "cadastro-pets", notify.Draft{Title: "Sem link", Audience: notify.ToUsers})
	c := h.notificationsOf(carla)
	if c.Notifications[1].URL != "http://cadastro-pets.sistemas.test/pets/1?aba=vacinas" || c.Notifications[0].URL != "" {
		t.Fatalf("endereços = %q, %q", c.Notifications[1].URL, c.Notifications[0].URL)
	}

	r := h.call(http.MethodGet, "/api/launcher", carla, nil)
	var body struct {
		Systems []launcherCard `json:"systems"`
	}
	r.decode(t, &body)
	if len(body.Systems) != 1 || body.Systems[0].URL != "http://cadastro-pets.sistemas.test/" {
		t.Fatalf("o card leva ao endereço do sistema: %+v", body.Systems)
	}
}
