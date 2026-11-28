// Package fgatest gives each test its own OpenFGA store on the local
// environment started with `make up`.
package fgatest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
)

func URL() string {
	if v := os.Getenv("HUB_TEST_OPENFGA_URL"); v != "" {
		return v
	}
	return "http://localhost:18380"
}

func Client(t testing.TB) *authz.Client {
	t.Helper()
	c := authz.New(config.OpenFGA{URL: URL()}, &http.Client{Timeout: 10 * time.Second})
	resp, err := http.Get(URL() + "/healthz")
	if err != nil {
		t.Fatalf("OpenFGA de teste indisponível em %s (rode `make up`): %v", URL(), err)
	}
	resp.Body.Close()
	return c
}

// Store creates a store that is deleted when the test ends.
func Store(t testing.TB, c *authz.Client) string {
	t.Helper()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	id, err := c.CreateStore(context.Background(), "teste-"+hex.EncodeToString(b))
	if err != nil {
		t.Fatalf("criar store de teste: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteStore(context.Background(), id) })
	return id
}

// TrackStores deletes, when the test ends, every store created through
// stores() that is not already gone. Tests use it when code under test creates
// stores on its own.
func TrackStores(t testing.TB, c *authz.Client, stores func() []string) {
	t.Helper()
	t.Cleanup(func() {
		for _, id := range stores() {
			_ = c.DeleteStore(context.Background(), id)
		}
	})
}
