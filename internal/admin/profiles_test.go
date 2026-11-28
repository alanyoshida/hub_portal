package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

func profileFor(cfg config.Admin, who identity.Claims) profile {
	s := &Server{cfg: cfg}
	return s.profileOf(context.WithValue(context.Background(), identityKey{}, who))
}

func TestAdminProfileFollowsConfiguredGroup(t *testing.T) {
	def := config.Admin{AdminGroup: "hub-admins"}
	if !profileFor(def, ana).IsAdmin {
		t.Error("integrante de hub-admins deveria ser admin com a configuração padrão")
	}
	if profileFor(def, carla).IsAdmin {
		t.Error("pessoa sem o grupo de admin não pode ser admin")
	}
	if profileFor(def, identity.Claims{Subject: "x"}).IsAdmin {
		t.Error("pessoa sem grupos não pode ser admin")
	}

	other := config.Admin{AdminGroup: "ti/admins-portal"}
	if profileFor(other, ana).IsAdmin {
		t.Error("com outro grupo configurado, hub-admins não deveria mais ser admin")
	}
	if !profileFor(other, identity.Claims{Subject: "x", Groups: []string{"ti/admins-portal"}}).IsAdmin {
		t.Error("integrante do grupo configurado deveria ser admin")
	}
}

func TestAdminOnlyOperationRefusesOthers(t *testing.T) {
	h := newHarness(t)
	changed := 0
	op := h.srv.requireAdmin(func(w http.ResponseWriter, _ *http.Request) {
		changed++
		w.WriteHeader(http.StatusNoContent)
	})
	run := func(who identity.Claims) int {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/qualquer", nil)
		req = req.WithContext(context.WithValue(req.Context(), identityKey{}, who))
		rec := httptest.NewRecorder()
		op(rec, req)
		return rec.Code
	}

	if code := run(carla); code != http.StatusForbidden {
		t.Fatalf("usuário comum: esperava 403, veio %d", code)
	}
	removed := ana
	removed.Groups = []string{"veterinarios"}
	if code := run(removed); code != http.StatusForbidden {
		t.Fatalf("pessoa removida do grupo de admin: esperava 403, veio %d", code)
	}
	if changed != 0 {
		t.Fatal("operação recusada não pode alterar nada")
	}
	if code := run(ana); code != http.StatusNoContent || changed != 1 {
		t.Fatalf("admin deveria executar a operação, veio %d", code)
	}
}

type meResponse struct {
	Subject      string        `json:"subject"`
	Name         string        `json:"name"`
	IsAdmin      bool          `json:"is_admin"`
	OwnedSystems []ownedSystem `json:"owned_systems"`
}

func TestMeReportsNameAdminAndOwnedSystems(t *testing.T) {
	h := newHarness(t)
	h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.insertSystem("Agenda", "agenda", "disabled", "time-pets")
	h.insertSystem("Pendente", "pendente", "pending", "")
	h.insertSystem("Outro time", "estoque", "approved", "time-estoque")

	cases := []struct {
		who       identity.Claims
		admin     bool
		ownRoutes []string
	}{
		{ana, true, nil},
		{bruno, false, []string{"agenda", "cadastro-pets"}},
		{carla, false, nil},
	}
	for _, c := range cases {
		t.Run(c.who.Name, func(t *testing.T) {
			r := h.call(http.MethodGet, "/api/me", c.who, nil)
			h.mustCode(r, http.StatusOK)
			var me meResponse
			r.decode(t, &me)
			if me.Name != c.who.Name || me.Subject != c.who.Subject || me.IsAdmin != c.admin {
				t.Errorf("identidade = %+v", me)
			}
			if me.OwnedSystems == nil {
				t.Fatal("owned_systems deveria ser uma lista, mesmo vazia")
			}
			var routes []string
			for _, o := range me.OwnedSystems {
				routes = append(routes, o.Route)
			}
			if len(routes) != len(c.ownRoutes) {
				t.Fatalf("sistemas do dono = %v, esperava %v", routes, c.ownRoutes)
			}
			for i := range routes {
				if routes[i] != c.ownRoutes[i] {
					t.Fatalf("sistemas do dono = %v, esperava %v", routes, c.ownRoutes)
				}
			}
		})
	}
}

func TestMySystems(t *testing.T) {
	h := newHarness(t)
	h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.insertSystem("Antigo", "antigo", "disabled", "time-pets")
	h.insertSystem("Agenda", "agenda", "approved", "time-agenda")

	list := func(who identity.Claims) []string {
		t.Helper()
		r := h.call(http.MethodGet, "/api/my-systems", who, nil)
		h.mustCode(r, http.StatusOK)
		var body struct {
			Systems []system `json:"systems"`
		}
		r.decode(t, &body)
		routes := []string{}
		for _, s := range body.Systems {
			routes = append(routes, s.Route)
		}
		return routes
	}
	if got := list(bruno); len(got) != 2 || got[0] != "antigo" || got[1] != "cadastro-pets" {
		t.Fatalf("Meus sistemas do dono = %v", got)
	}
	if got := list(carla); len(got) != 0 {
		t.Fatalf("quem não é dono recebe lista vazia, veio %v", got)
	}

	var me struct {
		IsOwner bool `json:"is_owner"`
	}
	h.call(http.MethodGet, "/api/me", bruno, nil).decode(t, &me)
	if !me.IsOwner {
		t.Fatal("bruno deveria aparecer como dono")
	}
	h.call(http.MethodGet, "/api/me", carla, nil).decode(t, &me)
	if me.IsOwner {
		t.Fatal("carla não é dona de nada")
	}
}
