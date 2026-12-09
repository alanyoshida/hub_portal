package admin

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/origins"
	"github.com/alanyoshida/hub_portal/internal/testutil/fgatest"
	"github.com/alanyoshida/hub_portal/internal/testutil/pgtest"
)

var (
	ana   = identity.Claims{Subject: "sub-ana", Name: "Ana Admin", Groups: []string{"hub-admins"}}
	bruno = identity.Claims{Subject: "sub-bruno", Name: "Bruno Dono", Groups: []string{"time-pets"}}
	carla = identity.Claims{Subject: "sub-carla", Name: "Carla Usuaria", Groups: []string{"veterinarios"}}
)

type harness struct {
	t      *testing.T
	pool   *pgxpool.Pool
	srv    *Server
	h      http.Handler
	signer *identity.Signer
	fga    *authz.Client
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, err := identity.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(signer.JWKSHandler())
	t.Cleanup(jwks.Close)
	pool := pgtest.New(t)
	fga := fgatest.Client(t)
	o, err := origins.Parse("http://hub.test", "http://{rota}.sistemas.test")
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Admin{AdminGroup: "hub-admins", Namespace: "hub", Origins: o}, pool, identity.NewVerifier(jwks.URL, jwks.Client()), fga)
	h := &harness{t: t, pool: pool, srv: srv, h: srv.Handler(), signer: signer, fga: fga}
	// Stores created by the code under test are removed with the test database.
	fgatest.TrackStores(t, fga, func() []string {
		var ids []string
		rows, err := pool.Query(context.Background(), `SELECT fga_store_id FROM systems WHERE fga_store_id IS NOT NULL`)
		if err != nil {
			return nil
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		return ids
	})
	return h
}

func (h *harness) token(who identity.Claims) string {
	h.t.Helper()
	tok, err := h.signer.Issue(who, Audience)
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

type result struct {
	Code int
	Body []byte
	Resp *http.Response
}

func (r result) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("resposta não é JSON (%d): %s", r.Code, r.Body)
	}
}

// call sends a request as who; a zero who sends it without identity. body is
// encoded as JSON unless it is already a []byte.
func (h *harness) call(method, path string, who identity.Claims, body any, header ...string) result {
	h.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		buf, _ := json.Marshal(b)
		rd = bytes.NewReader(buf)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if who.Subject != "" {
		req.Header.Set(identity.Header, h.token(who))
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	resp := rec.Result()
	b, _ := io.ReadAll(resp.Body)
	return result{Code: resp.StatusCode, Body: b, Resp: resp}
}

func (h *harness) mustCode(r result, want int) {
	h.t.Helper()
	if r.Code != want {
		h.t.Fatalf("esperava %d, veio %d: %s", want, r.Code, r.Body)
	}
}

func (h *harness) count(query string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// insertSystem creates a system row directly, for tests that need one.
func (h *harness) insertSystem(name, route, status, ownerGroup string) string {
	h.t.Helper()
	var owner any
	if ownerGroup != "" {
		owner = ownerGroup
	}
	var id string
	err := h.pool.QueryRow(context.Background(), `
		INSERT INTO systems (name, description, route, internal_address, status, owner_group)
		VALUES ($1, 'Descrição de '||$1, $2, $2||'.'||$2||'.svc:8080', $3, $4) RETURNING id`,
		name, route, status, owner).Scan(&id)
	if err != nil {
		h.t.Fatal(err)
	}
	return id
}
