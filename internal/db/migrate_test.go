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
