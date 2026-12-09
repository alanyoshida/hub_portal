package db_test

import (
	"context"
	"testing"

	"github.com/alanyoshida/hub_portal/internal/db"
	"github.com/alanyoshida/hub_portal/internal/testutil/pgtest"
)

func TestMigrationsApplyAndRevert(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.Empty(t)

	p, sqlDB, err := db.Migrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	sources := p.ListSources()
	latest := sources[len(sources)-1].Version
	if v, err := p.GetDBVersion(ctx); err != nil || v != latest {
		t.Fatalf("versão após up = %d (erro %v), esperava %d", v, err, latest)
	}

	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if v, err := p.GetDBVersion(ctx); err != nil || v != 0 {
		t.Fatalf("versão após down = %d (erro %v), esperava 0", v, err)
	}

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("reaplicar depois de reverter: %v", err)
	}
}

func TestSystemLinksLoseTheRoutePrefix(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.Empty(t)
	p, sqlDB, err := db.Migrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if _, err := p.UpTo(ctx, 12); err != nil {
		t.Fatalf("up 12: %v", err)
	}
	var sys string
	if err := pool.QueryRow(ctx, `INSERT INTO systems (name, route, internal_address) VALUES ('Pets', 'cadastro-pets', 'p.pets.svc:8080') RETURNING id`).Scan(&sys); err != nil {
		t.Fatal(err)
	}
	insert := func(kind, link string, system any) int64 {
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO notifications (sender_kind, sender_id, sender_name, system_id, title, link, audience)
			VALUES ($1, 'x', 'x', $2, 't', $3, 'all') RETURNING id`, kind, system, link).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	cases := map[int64]string{
		insert("system", "/cadastro-pets/pets/1?aba=2", sys): "/pets/1?aba=2",
		insert("system", "/cadastro-pets", sys):              "/",
		insert("system", "", sys):                            "",
		insert("admin", "/cadastro-pets/", nil):              "/cadastro-pets/",
	}
	if _, err := p.UpTo(ctx, 13); err != nil {
		t.Fatalf("up 13: %v", err)
	}
	for id, want := range cases {
		var got string
		if err := pool.QueryRow(ctx, `SELECT link FROM notifications WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("link %d = %q, esperava %q", id, got, want)
		}
	}
}
