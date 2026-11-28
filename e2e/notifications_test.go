//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type noteState struct {
	Unread int `json:"unread"`
	Recent []struct {
		ID         int64  `json:"id"`
		Title      string `json:"title"`
		SenderName string `json:"sender_name"`
		Urgent     bool   `json:"urgent"`
		Read       bool   `json:"read"`
	} `json:"recent"`
	Urgent []struct {
		Title string `json:"title"`
	} `json:"urgent"`
}

// openStream reads carla's notification stream in the background.
func openStream(t *testing.T, b *browser) <-chan noteState {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, hubURL()+"/api/notifications/stream", nil)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := b.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("fluxo: %d %v", resp.StatusCode, resp.Header)
	}
	states := make(chan noteState, 16)
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		event := ""
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				event = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok && event == "state" {
				var st noteState
				json.Unmarshal([]byte(v), &st)
				states <- st
			}
		}
	}()
	return states
}

func waitState(t *testing.T, states <-chan noteState, ok func(noteState) bool) noteState {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case st := <-states:
			if ok(st) {
				return st
			}
		case <-deadline:
			t.Fatal("o fluxo não trouxe o estado esperado em 10s")
		}
	}
}

// TestNotificationsEndToEnd: an admin and the example system notify carla;
// her open stream gets both while she is connected.
func TestNotificationsEndToEnd(t *testing.T) {
	requireExample(t)
	authzURL := envOr("HUB_E2E_AUTHZ_URL", "")
	if authzURL == "" {
		t.Skip("HUB_E2E_AUTHZ_URL não definido (scripts/kind-check.sh)")
	}
	admin := newBrowser(t)
	admin.login("/", "ana.admin").Body.Close()
	sys := examplePets(t, admin)
	owner := newBrowser(t)
	owner.login("/", "bruno.dono").Body.Close()
	exampleCredential(t, owner, sys.ID)
	grantAtendimento(t, owner, sys.ID)

	carla := newBrowser(t)
	carla.login("/", "carla.usuaria").Body.Close()
	var me struct {
		Subject string `json:"subject"`
	}
	carla.getJSON("/api/me", &me)
	carla.send(http.MethodPost, "/api/notifications/read-all", nil)
	states := openStream(t, carla)
	waitState(t, states, func(st noteState) bool { return st.Unread == 0 })

	stamp := time.Now().Format("15:04:05.000")
	title := "Revisão do protocolo de vacinas " + stamp
	if code, out := admin.send(http.MethodPost, "/api/admin/notifications", map[string]any{
		"title": title, "audience": "groups", "groups": []string{"veterinarios"}, "urgent": true,
	}); code != http.StatusCreated {
		t.Fatalf("envio do admin: %d %s", code, out)
	}
	st := waitState(t, states, func(st noteState) bool { return st.Unread >= 1 })
	if len(st.Urgent) == 0 || st.Urgent[0].Title != title {
		t.Fatalf("a urgente do admin deveria chegar pelo fluxo: %+v", st)
	}
	// bruno is not of veterinarios.
	var brunoList struct {
		Notifications []struct {
			Title string `json:"title"`
		} `json:"notifications"`
	}
	owner.getJSON("/api/notifications", &brunoList)
	for _, n := range brunoList.Notifications {
		if n.Title == title {
			t.Fatal("bruno não é de veterinarios e não deveria ver")
		}
	}

	// The example system notifies carla through the internal API.
	c := issueCredential(t, owner, sys.ID, "notificacoes-e2e")
	systemTitle := "Rex precisa da vacina anual " + stamp
	body, _ := json.Marshal(map[string]any{"title": systemTitle, "audience": "people", "subjects": []string{me.Subject}, "link": "/cadastro-pets/"})
	req, _ := http.NewRequest(http.MethodPost, authzURL+"/_hub/notifications", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.Value)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("envio do sistema: %d", resp.StatusCode)
	}
	st = waitState(t, states, func(st noteState) bool { return st.Unread >= 2 })
	if st.Recent[0].Title != systemTitle || st.Recent[0].SenderName != "Cadastro de Pets" {
		t.Fatalf("a do sistema deveria ser a mais recente: %+v", st.Recent[0])
	}

	// Confirming the urgent one reaches the stream too.
	carla.send(http.MethodPost, "/api/notifications/read-all", nil)
	waitState(t, states, func(st noteState) bool { return st.Unread == 0 && len(st.Urgent) == 0 })
}
