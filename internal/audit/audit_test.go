package audit_test

import (
	"context"
	"strings"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/testutil/pgtest"
)

func TestAuditLogOnlyAcceptsInserts(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	tx, _ := pool.Begin(ctx)
	if err := (audit.Postgres{}).Write(ctx, tx, audit.Entry{
		Actor:  audit.Actor{Kind: audit.ActorPerson, ID: "sub-ana", Name: "Ana"},
		Action: "teste", TargetKind: "sistema", TargetID: "x",
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{
		`UPDATE audit_log SET actor_name = 'Mallory'`,
		`DELETE FROM audit_log`,
		`TRUNCATE audit_log`,
	} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "só aceita inserção") {
			t.Errorf("%s deveria falhar no banco, veio %v", stmt, err)
		}
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_name = 'Ana'`).Scan(&n)
	if n != 1 {
		t.Fatal("o registro original deveria continuar intacto")
	}
}

func TestSecretsNeverReachTheLog(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	tx, _ := pool.Begin(ctx)
	err := (audit.Postgres{}).Write(ctx, tx, audit.Entry{
		Actor:  audit.Actor{Kind: audit.ActorPerson, ID: "sub-ana", Name: "Ana"},
		Action: "emitir_chave", TargetKind: "chave", TargetID: "k1",
		After: map[string]any{
			"name":    "time-pets",
			"value":   "hubk_segredo1",
			"KeyHash": "abc",
			"nested":  map[string]any{"access_token": "segredo2", "ok": true},
			"list":    []any{map[string]any{"senha": "segredo3"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)

	var after string
	_ = pool.QueryRow(ctx, `SELECT after::text FROM audit_log`).Scan(&after)
	for _, secret := range []string{"segredo1", "abc", "segredo2", "segredo3"} {
		if strings.Contains(after, secret) {
			t.Errorf("segredo %q chegou à auditoria: %s", secret, after)
		}
	}
	if !strings.Contains(after, "time-pets") || !strings.Contains(after, `"ok": true`) {
		t.Errorf("dados comuns deveriam ser mantidos: %s", after)
	}
}
