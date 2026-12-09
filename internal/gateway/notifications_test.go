package gateway

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// TestForwarderStreamsEvents: the admin's notification stream reaches the
// browser event by event through the gateway.
func TestForwarderStreamsEvents(t *testing.T) {
	release := make(chan struct{})
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: state\ndata: {\"unread\":1}\n\n")
		w.(http.Flusher).Flush()
		<-release
	}))
	defer admin.Close()
	defer close(release)
	target, _ := url.Parse(admin.URL)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := identity.NewSigner(key)
	fwd := NewForwarder(target, signer, "hub-admin")
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := Principal{Subject: "sub-carla", Name: "Carla"}
		fwd.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	}))
	defer front.Close()

	resp, err := front.Client().Get(front.URL + notify.StreamPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	event, _ := r.ReadString('\n')
	data, _ := r.ReadString('\n')
	if event != "event: state\n" || !strings.Contains(data, `"unread":1`) {
		t.Fatalf("o evento deveria chegar antes do fim do fluxo: %q %q", event, data)
	}
}

func (h *harness) sendNotification(cred string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.authz(notify.SendPath, body, "Authorization", "Bearer "+cred)
}

func TestSystemSendsNotifications(t *testing.T) {
	h := newHarness(t)
	id, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	_, pending := h.recordSystem("pendente", "pending", clinicModule)

	rec := h.sendNotification(cred, map[string]any{"title": "Vacina do Rex registrada", "audience": "people", "subjects": []string{"sub-carla"}, "link": "/pets/1"})
	mustStatus(t, rec, http.StatusCreated)
	var sender, system string
	var subjects []string
	h.pool.QueryRow(context.Background(), `SELECT sender_name, system_id::text, subjects FROM notifications`).Scan(&sender, &system, &subjects)
	if sender != "cadastro-pets" || system != id || len(subjects) != 1 || subjects[0] != "sub-carla" {
		t.Fatalf("gravada = %q %q %v", sender, system, subjects)
	}

	mustStatus(t, h.sendNotification("hubrt_inventada", map[string]any{"title": "x", "audience": "users"}), http.StatusUnauthorized)
	mustStatus(t, h.sendNotification(pending, map[string]any{"title": "x", "audience": "users"}), http.StatusConflict)
	rec = h.sendNotification(cred, map[string]any{"title": "x", "audience": "users", "link": "https://agenda.sistemas.test/"})
	mustStatus(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), `"link"`) {
		t.Fatalf("erro deveria apontar o link: %s", rec.Body)
	}
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprint("sub-", i)
	}
	mustStatus(t, h.sendNotification(cred, map[string]any{"title": "x", "audience": "people", "subjects": many}), http.StatusBadRequest)
	mustStatus(t, h.sendNotification(cred, map[string]any{"title": "x", "audience": "groups", "groups": []string{"g"}}), http.StatusBadRequest)

	var notes, audits int
	h.pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications`).Scan(&notes)
	h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log`).Scan(&audits)
	if notes != 1 || audits != 0 {
		t.Fatalf("notificações %d, auditoria %d", notes, audits)
	}
}

// TestDocumentedNotificationExample runs the example of docs/notifications.md.
func TestDocumentedNotificationExample(t *testing.T) {
	doc, err := os.ReadFile("../../docs/notifications.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := map[string]string{}
	for _, m := range regexp.MustCompile("(?s)<!-- exemplo (pedido|resposta)=(\\w+) -->\\s*```json\\n(.*?)```").FindAllSubmatch(doc, -1) {
		blocks[string(m[1])+"="+string(m[2])] = string(m[3])
	}
	h := newHarness(t)
	_, cred := h.recordSystem("cadastro-pets", "approved", clinicModule)
	rec := h.sendNotification(cred, json.RawMessage(blocks["pedido=enviar"]))
	mustStatus(t, rec, http.StatusCreated)
	var got, want map[string]any
	json.Unmarshal(rec.Body.Bytes(), &got)
	json.Unmarshal([]byte(blocks["resposta=enviar"]), &want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("veio %s, o documento diz %s", rec.Body, blocks["resposta=enviar"])
	}
}
