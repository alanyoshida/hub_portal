package authz_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/openfga/language/pkg/go/transformer"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/testutil/fgatest"
)

const testModel = `model
  schema 1.1
type user
type group
  relations
    define member: [user]
type doc
  relations
    define viewer: [group#member]
    define editor: [group#member]
`

func setup(t *testing.T) (*authz.Client, string) {
	t.Helper()
	c := fgatest.Client(t)
	store := fgatest.Store(t, c)
	model, err := transformer.TransformDSLToProto(testModel)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := c.WriteModel(context.Background(), store, model); err != nil || id == "" {
		t.Fatalf("gravar modelo: %q %v", id, err)
	}
	return c, store
}

func TestWriteCheckAndRead(t *testing.T) {
	ctx := context.Background()
	c, store := setup(t)

	grant := authz.Tuple{User: "group:vets#member", Relation: "viewer", Object: "doc:1"}
	if err := c.Write(ctx, store, []authz.Tuple{grant}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Write(ctx, store, []authz.Tuple{grant}, nil); err != nil {
		t.Fatalf("escrever tupla repetida não deveria falhar: %v", err)
	}

	member := []authz.Tuple{{User: "user:ana", Relation: "member", Object: "group:vets"}}
	got, err := c.BatchCheck(ctx, store, "user:ana", "doc:1", []string{"viewer", "editor"}, member)
	if err != nil {
		t.Fatal(err)
	}
	if !got["viewer"] || got["editor"] {
		t.Fatalf("com o grupo contextual esperava viewer e não editor, veio %v", got)
	}
	got, _ = c.BatchCheck(ctx, store, "user:ana", "doc:1", []string{"viewer"}, nil)
	if got["viewer"] {
		t.Fatal("sem a tupla contextual a pessoa não deveria ter acesso")
	}

	tuples, err := c.Read(ctx, store)
	if err != nil || len(tuples) != 1 || tuples[0] != grant {
		t.Fatalf("leitura = %v (%v)", tuples, err)
	}

	if err := c.Write(ctx, store, nil, []authz.Tuple{grant, {User: "group:x#member", Relation: "viewer", Object: "doc:9"}}); err != nil {
		t.Fatalf("apagar tuplas, inclusive inexistente, não deveria falhar: %v", err)
	}
	if tuples, _ := c.Read(ctx, store); len(tuples) != 0 {
		t.Fatalf("esperava store vazio, veio %v", tuples)
	}
}

func TestLargeWritesAndReadsArePaged(t *testing.T) {
	ctx := context.Background()
	c, store := setup(t)
	var many []authz.Tuple
	for i := range 230 {
		many = append(many, authz.Tuple{User: fmt.Sprintf("group:g%d#member", i), Relation: "viewer", Object: "doc:1"})
	}
	if err := c.Write(ctx, store, many, nil); err != nil {
		t.Fatal(err)
	}
	tuples, err := c.Read(ctx, store)
	if err != nil || len(tuples) != 230 {
		t.Fatalf("esperava 230 tuplas, veio %d (%v)", len(tuples), err)
	}

	// More relations than one batch-check call takes.
	var rels []string
	for range 60 {
		rels = append(rels, "viewer", "editor")
	}
	got, err := c.BatchCheck(ctx, store, "user:x", "doc:1", rels, []authz.Tuple{{User: "user:x", Relation: "member", Object: "group:g7"}})
	if err != nil || !got["viewer"] || got["editor"] {
		t.Fatalf("lote grande: %v %v", got, err)
	}
}

func TestStoresAreIsolated(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c, a := setup(t)
	_, b := setup(t)
	grant := authz.Tuple{User: "group:vets#member", Relation: "viewer", Object: "doc:1"}
	if err := c.Write(ctx, a, []authz.Tuple{grant}, nil); err != nil {
		t.Fatal(err)
	}
	member := []authz.Tuple{{User: "user:ana", Relation: "member", Object: "group:vets"}}
	got, err := c.BatchCheck(ctx, b, "user:ana", "doc:1", []string{"viewer"}, member)
	if err != nil || got["viewer"] {
		t.Fatalf("uma tupla do store A não pode valer no store B: %v %v", got, err)
	}
}

func TestErrorsAreReported(t *testing.T) {
	c, store := setup(t)
	err := c.Write(context.Background(), store, []authz.Tuple{{User: "user:x", Relation: "inexistente", Object: "doc:1"}}, nil)
	var fgaErr *authz.Error
	if !errors.As(err, &fgaErr) || fgaErr.Status != http.StatusBadRequest {
		t.Fatalf("relação inexistente deveria dar erro 400 do OpenFGA, veio %v", err)
	}

	down := authz.New(config.OpenFGA{URL: "http://127.0.0.1:1"}, &http.Client{Timeout: time.Second})
	if _, err := down.CreateStore(context.Background(), "x"); err == nil {
		t.Fatal("OpenFGA inacessível deveria gerar erro")
	}
}

func TestEscapeRoundTrip(t *testing.T) {
	for _, id := range []string{"7", "clínica centro", "a:b#c", "100%", "x/y.z~w"} {
		if got := authz.UnescapeID(authz.EscapeID(id)); got != id {
			t.Errorf("%q voltou como %q", id, got)
		}
	}
}

func TestCheckPairsAndListObjects(t *testing.T) {
	c, store := setup(t)
	ctx := context.Background()
	if err := c.Write(ctx, store, []authz.Tuple{
		{User: "group:vets#member", Relation: "viewer", Object: "doc:1"},
		{User: "group:vets#member", Relation: "editor", Object: "doc:2"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	member := []authz.Tuple{{User: "user:carla", Relation: "member", Object: "group:vets"}}
	got, err := c.Check(ctx, store, []authz.Tuple{
		{User: "user:carla", Relation: "viewer", Object: "doc:1"},
		{User: "user:carla", Relation: "editor", Object: "doc:1"},
		{User: "user:carla", Relation: "editor", Object: "doc:2"},
	}, member, true)
	if err != nil || len(got) != 3 || !got[0] || got[1] || !got[2] {
		t.Fatalf("Check = %v %v", got, err)
	}
	objs, err := c.ListObjects(ctx, store, "user:carla", "viewer", "doc", member, false)
	if err != nil || len(objs) != 1 || objs[0] != "doc:1" {
		t.Fatalf("ListObjects = %v %v", objs, err)
	}
	_, err = c.Check(ctx, store, []authz.Tuple{{User: "user:carla", Relation: "dono", Object: "doc:1"}}, nil, false)
	var ce *authz.CheckError
	var fe *authz.Error
	if !errors.As(err, &ce) && !(errors.As(err, &fe) && fe.Status == http.StatusBadRequest) {
		t.Fatalf("relação inexistente deveria ser erro de entrada: %v", err)
	}
}
