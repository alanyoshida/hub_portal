// Package pgtest creates a throwaway Postgres database per test, using the local
// environment started with `make up`.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/db"
)

const defaultURL = "postgres://hub:hub@localhost:55432/postgres?sslmode=disable"

func baseURL() string {
	if v := os.Getenv("HUB_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return defaultURL
}

// Empty returns a pool for a brand-new database with no migrations applied.
func Empty(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, baseURL())
	if err != nil {
		t.Fatalf("Postgres de teste indisponível em %s (rode `make up`): %v", baseURL(), err)
	}
	defer admin.Close(context.Background())

	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	name := "hubtest_" + hex.EncodeToString(buf)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("criar banco de teste: %v", err)
	}

	u, _ := url.Parse(baseURL())
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("abrir banco de teste: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c, err := pgx.Connect(ctx, baseURL())
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return pool
}

// New returns a pool for a new database with every migration applied.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool := Empty(t)
	if err := db.MigrateUp(context.Background(), pool); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	return pool
}
