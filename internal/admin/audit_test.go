package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

type failingWriter struct{}

func (failingWriter) Write(context.Context, pgx.Tx, audit.Entry) error {
	return errors.New("disco cheio")
}

func renameSystem(h *harness, id, name string) error {
	return h.srv.change(context.Background(), func(tx pgx.Tx) (audit.Entry, error) {
		if _, err := tx.Exec(context.Background(), `UPDATE systems SET name = $2 WHERE id = $1`, id, name); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{
			Actor:  personActor(profile{Claims: ana, IsAdmin: true}),
			Action: "editar_apresentacao", TargetKind: "sistema", TargetID: id, SystemID: id,
			Before: map[string]string{"name": "Pets"}, After: map[string]string{"name": name},
		}, nil
	})
}

func TestChangeIsRecordedWithItsAuditEntry(t *testing.T) {
	h := newHarness(t)
	id := h.insertSystem("Pets", "pets", "approved", "time-pets")
	before := time.Now().Add(-time.Second)

	if err := renameSystem(h, id, "Cadastro de Pets"); err != nil {
		t.Fatal(err)
	}
	entries, err := audit.Query(context.Background(), h.pool, audit.Filter{SystemID: id})
	if err != nil || len(entries) != 1 {
		t.Fatalf("esperava um registro, veio %d (%v)", len(entries), err)
	}
	e := entries[0]
	if e.ActorID != "sub-ana" || e.ActorName != "Ana Admin" || e.Action != "editar_apresentacao" || e.TargetID != id {
		t.Errorf("registro incompleto: %+v", e)
	}
	if e.At.Before(before) {
		t.Errorf("momento do registro = %s", e.At)
	}
	var b, a map[string]string
	_ = json.Unmarshal(e.Before, &b)
	_ = json.Unmarshal(e.After, &a)
	if b["name"] != "Pets" || a["name"] != "Cadastro de Pets" {
		t.Errorf("valores antes e depois = %s / %s", e.Before, e.After)
	}
}

func TestFailedAuditUndoesTheChange(t *testing.T) {
	h := newHarness(t)
	id := h.insertSystem("Pets", "pets", "approved", "time-pets")
	h.srv.audit = failingWriter{}

	if err := renameSystem(h, id, "Outro nome"); err == nil {
		t.Fatal("a mudança deveria falhar junto com a auditoria")
	}
	if n := h.count(`SELECT count(*) FROM systems WHERE id = $1 AND name = 'Pets'`, id); n != 1 {
		t.Fatal("a mudança não pode ter efeito sem o registro de auditoria")
	}
}

func seedAudit(t *testing.T, h *harness, actor audit.Actor, action, systemID string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	tx, _ := h.pool.Begin(ctx)
	if err := (audit.Postgres{}).Write(ctx, tx, audit.Entry{Actor: actor, Action: action, TargetKind: "sistema", TargetID: systemID, SystemID: systemID}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_change`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE audit_log SET at = $1 WHERE id = (SELECT max(id) FROM audit_log)`, at); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_change`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

type auditPage struct {
	Entries    []audit.Record `json:"entries"`
	NextBefore *int64         `json:"next_before"`
}

func TestAuditQuery(t *testing.T) {
	h := newHarness(t)
	pets := h.insertSystem("Pets", "pets", "approved", "time-pets")
	agenda := h.insertSystem("Agenda", "agenda", "approved", "time-pets")
	anaActor := audit.Actor{Kind: audit.ActorPerson, ID: "sub-ana", Name: "Ana Admin"}
	keyActor := audit.Actor{Kind: audit.ActorKey, ID: "k1", Name: "pipeline-pets"}
	day := func(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, time.Local) }

	seedAudit(t, h, anaActor, "aprovar", pets, day(10))
	seedAudit(t, h, keyActor, "atualizar_registro", pets, day(12))
	seedAudit(t, h, anaActor, "desativar", agenda, day(14))

	query := func(q string) []string {
		t.Helper()
		r := h.call(http.MethodGet, "/api/admin/audit"+q, ana, nil)
		h.mustCode(r, http.StatusOK)
		var page auditPage
		r.decode(t, &page)
		var actions []string
		for _, e := range page.Entries {
			actions = append(actions, e.Action)
		}
		return actions
	}
	expect := func(q string, want ...string) {
		t.Helper()
		got := query(q)
		if len(got) != len(want) {
			t.Fatalf("%s: veio %v, esperava %v", q, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: veio %v, esperava %v", q, got, want)
			}
		}
	}

	expect("", "desativar", "atualizar_registro", "aprovar")
	expect("?system_id="+pets, "atualizar_registro", "aprovar")
	expect("?actor=sub-ana", "desativar", "aprovar")
	expect("?actor=pipeline", "atualizar_registro")
	expect("?from=2026-11-11&to=2026-11-12", "atualizar_registro")
	expect("?from=2026-11-13", "desativar")
	expect("?from=2026-11-15")
	expect("?to=2026-11-10", "aprovar")

	r := h.call(http.MethodGet, "/api/admin/audit?limit=2", ana, nil)
	var page auditPage
	r.decode(t, &page)
	if len(page.Entries) != 2 || page.NextBefore == nil {
		t.Fatalf("primeira página deveria ter 2 itens e cursor: %s", r.Body)
	}
	r = h.call(http.MethodGet, "/api/admin/audit?limit=2&before="+itoa64(*page.NextBefore), ana, nil)
	r.decode(t, &page)
	if len(page.Entries) != 1 || page.Entries[0].Action != "aprovar" || page.NextBefore != nil {
		t.Fatalf("segunda página inesperada: %s", r.Body)
	}

	h.mustCode(h.call(http.MethodGet, "/api/admin/audit?from=ontem", ana, nil), http.StatusBadRequest)
	h.mustCode(h.call(http.MethodGet, "/api/admin/audit?system_id=x", ana, nil), http.StatusBadRequest)
}

func TestAuditQueryIsAdminOnly(t *testing.T) {
	h := newHarness(t)
	h.mustCode(h.call(http.MethodGet, "/api/admin/audit", carla, nil), http.StatusForbidden)
	h.mustCode(h.call(http.MethodGet, "/api/admin/audit", bruno, nil), http.StatusForbidden)
}

func itoa64(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
