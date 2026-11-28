package admin

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

type personList struct {
	Notifications []notify.Notification `json:"notifications"`
	Unread        int                   `json:"unread"`
}

func (h *harness) notificationsOf(who identity.Claims) personList {
	h.t.Helper()
	r := h.call(http.MethodGet, notify.ListPath, who, nil)
	h.mustCode(r, http.StatusOK)
	var l personList
	r.decode(h.t, &l)
	return l
}

func titles(l personList) []string {
	var out []string
	for _, n := range l.Notifications {
		out = append(out, n.Title)
	}
	return out
}

func (h *harness) systemSends(systemID, route string, d notify.Draft) notify.Notification {
	h.t.Helper()
	from := notify.Sender{Kind: notify.FromSystem, ID: systemID, Name: "Cadastro de Pets", SystemID: systemID, Route: route}
	if errs := d.Normalize(from); len(errs) > 0 {
		h.t.Fatal(errs)
	}
	n, err := h.srv.notes.Insert(context.Background(), from, d)
	if err != nil {
		h.t.Fatal(err)
	}
	return n
}

func TestAdminSendsAndPeopleRead(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodPost, "/api/admin/notifications", carla, notify.Draft{Title: "x", Audience: notify.ToAll}), http.StatusForbidden)

	r := h.call(http.MethodPost, "/api/admin/notifications", ana, notify.Draft{Title: "x", Audience: notify.ToAll, Link: "https://exemplo.com"})
	h.mustCode(r, http.StatusBadRequest)
	if !strings.Contains(string(r.Body), `"link"`) {
		t.Fatalf("erro deveria apontar o link: %s", r.Body)
	}

	h.mustCode(h.call(http.MethodPost, "/api/admin/notifications", ana, notify.Draft{Title: "Manutenção sábado às 22h", Audience: notify.ToAll}), http.StatusCreated)
	h.mustCode(h.call(http.MethodPost, "/api/admin/notifications", ana, notify.Draft{Title: "Só veterinários", Audience: notify.ToGroups, Groups: []string{"veterinarios"}, Urgent: true}), http.StatusCreated)

	c, b := h.notificationsOf(carla), h.notificationsOf(bruno)
	if len(c.Notifications) != 2 || c.Unread != 2 || len(b.Notifications) != 1 || b.Notifications[0].Title != "Manutenção sábado às 22h" {
		t.Fatalf("carla %v, bruno %v", titles(c), titles(b))
	}

	// Reading counts for carla only, and only for what she sees.
	urgent := c.Notifications[0]
	h.mustCode(h.call(http.MethodPost, notify.ListPath+"/"+itoa64(urgent.ID)+"/read", bruno, nil), http.StatusNotFound)
	r = h.call(http.MethodPost, notify.ListPath+"/"+itoa64(urgent.ID)+"/read", carla, nil)
	h.mustCode(r, http.StatusOK)
	var st notify.State
	r.decode(t, &st)
	if st.Unread != 1 || len(st.Urgent) != 0 {
		t.Fatalf("estado depois de ler = %+v", st)
	}
	h.mustCode(h.call(http.MethodPost, notify.ReadAllPath, carla, nil), http.StatusOK)
	if c := h.notificationsOf(carla); c.Unread != 0 {
		t.Fatalf("depois de ler todas: %+v", c)
	}
	if b := h.notificationsOf(bruno); b.Unread != 1 {
		t.Fatal("a leitura de carla não conta para bruno")
	}

	// The audit names the admin, the title, the audience and the urgency.
	var after []byte
	h.pool.QueryRow(context.Background(), `SELECT after FROM audit_log WHERE action = 'enviar_notificacao' AND actor_name = 'Ana Admin' ORDER BY id DESC LIMIT 1`).Scan(&after)
	var a map[string]any
	json.Unmarshal(after, &a)
	if a["title"] != "Só veterinários" || a["audience"] != "groups" || a["urgent"] != true {
		t.Fatalf("auditoria = %s", after)
	}

	r = h.call(http.MethodGet, "/api/admin/notifications", ana, nil)
	h.mustCode(r, http.StatusOK)
	var sent struct {
		Notifications []sentNotification `json:"notifications"`
	}
	r.decode(t, &sent)
	if len(sent.Notifications) != 2 || sent.Notifications[0].Reads != 1 || sent.Notifications[1].Reads != 1 {
		t.Fatalf("enviadas = %+v", sent.Notifications)
	}
	h.mustCode(h.call(http.MethodGet, "/api/admin/notifications", carla, nil), http.StatusForbidden)
}

func TestSystemNotificationsNeedAccess(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Cadastro de Pets", "cadastro-pets", "approved", "time-pets")
	h.grantRole(pets, "veterinarios")
	h.systemSends(pets, "cadastro-pets", notify.Draft{Title: "Para todos do pets", Audience: notify.ToUsers})
	h.systemSends(pets, "cadastro-pets", notify.Draft{Title: "Só para bruno", Audience: notify.ToPeople, Subjects: []string{"sub-bruno"}})

	if c := h.notificationsOf(carla); len(c.Notifications) != 1 || c.Notifications[0].SenderName != "Cadastro de Pets" {
		t.Fatalf("carla usa o pets e vê a dos usuários: %v", titles(c))
	}
	if b := h.notificationsOf(bruno); len(b.Notifications) != 0 {
		t.Fatalf("bruno não tem acesso ao pets e não vê nada dele: %v", titles(b))
	}
	// Access goes, the notification goes too.
	h.pool.Exec(context.Background(), `DELETE FROM role_grants`)
	if c := h.notificationsOf(carla); len(c.Notifications) != 0 {
		t.Fatalf("sem acesso, carla deixa de ver: %v", titles(c))
	}
}

// stream opens the notifications stream as who and returns a function that
// reads the next state.
func (h *harness) stream(who identity.Claims) func() notify.State {
	h.t.Helper()
	srv := httptest.NewServer(h.h)
	h.t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+notify.StreamPath, nil)
	req.Header.Set(identity.Header, h.token(who))
	resp, err := srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { resp.Body.Close() })
	if resp.Header.Get("Content-Type") != "text/event-stream; charset=utf-8" || resp.Header.Get("X-Accel-Buffering") != "no" {
		h.t.Fatalf("cabeçalhos do fluxo = %v", resp.Header)
	}
	states := make(chan notify.State, 16)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		event := ""
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: ") && event == "state":
				var st notify.State
				json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &st)
				states <- st
			}
		}
		close(states)
	}()
	return func() notify.State {
		h.t.Helper()
		select {
		case st, ok := <-states:
			if !ok {
				h.t.Fatal("o fluxo terminou")
			}
			return st
		case <-time.After(5 * time.Second):
			h.t.Fatal("nenhum estado em 5s")
		}
		return notify.State{}
	}
}

func TestStreamDeliversChanges(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.srv.ListenNotifications(ctx)
	other := New(h.srv.cfg, h.pool, h.srv.verifier, h.fga) // another replica writes
	time.Sleep(200 * time.Millisecond)

	next := h.stream(carla)
	if st := next(); st.Unread != 0 {
		t.Fatalf("estado inicial = %+v", st)
	}
	n, err := other.notes.Insert(ctx, notify.Sender{Kind: notify.FromAdmin, ID: "sub-ana", Name: "Ana"}, notify.Draft{Title: "Urgente", Audience: notify.ToAll, Urgent: true})
	if err != nil {
		t.Fatal(err)
	}
	st := next()
	for st.Unread == 0 { // a resync may come first
		st = next()
	}
	if st.Unread != 1 || len(st.Urgent) != 1 || st.Urgent[0].ID != n.ID {
		t.Fatalf("depois do envio = %+v", st)
	}
	// One notification only for another group: carla's stream stays quiet,
	// then her own read arrives.
	other.notes.Insert(ctx, notify.Sender{Kind: notify.FromAdmin, ID: "sub-ana", Name: "Ana"}, notify.Draft{Title: "Outros", Audience: notify.ToGroups, Groups: []string{"time-pets"}})
	h.mustCode(h.call(http.MethodPost, notify.ReadAllPath, carla, nil), http.StatusOK)
	if st := next(); st.Unread != 0 || len(st.Urgent) != 0 {
		t.Fatalf("depois de ler = %+v", st)
	}
}

func TestStreamHeartbeatAndEnd(t *testing.T) {
	oldBeat, oldLife := notify.Heartbeat, notify.StreamLife
	notify.Heartbeat, notify.StreamLife = 50*time.Millisecond, 300*time.Millisecond
	defer func() { notify.Heartbeat, notify.StreamLife = oldBeat, oldLife }()

	h := newHarness(t)
	srv := httptest.NewServer(h.h)
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+notify.StreamPath, nil)
	req.Header.Set(identity.Header, h.token(carla))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	start := time.Now()
	var body strings.Builder
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		body.WriteString(sc.Text() + "\n")
	}
	if !strings.Contains(body.String(), ": ping") || !strings.Contains(body.String(), "retry: 3000") || time.Since(start) > 3*time.Second {
		t.Fatalf("fluxo = %q em %s", body.String(), time.Since(start))
	}
}
