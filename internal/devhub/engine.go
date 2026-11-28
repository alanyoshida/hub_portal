package devhub

import (
	"context"
	"fmt"
	"strconv"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/openfga/pkg/server"
	"github.com/openfga/openfga/pkg/storage/memory"
	"google.golang.org/grpc/status"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/authzapi"
)

// Embedded is an in-memory OpenFGA running in this process, the authorization
// engine of the emulator and of the conformance suite. It holds one store.
type Embedded struct {
	srv   *server.Server
	Store string
}

// NewEmbedded starts an empty OpenFGA with the given model in a new store.
func NewEmbedded(ctx context.Context, model *openfgav1.AuthorizationModel) (*Embedded, error) {
	srv, err := server.NewServerWithOpts(server.WithDatastore(memory.New()))
	if err != nil {
		return nil, err
	}
	st, err := srv.CreateStore(ctx, &openfgav1.CreateStoreRequest{Name: "sistema-local"})
	if err != nil {
		srv.Close()
		return nil, err
	}
	if _, err := srv.WriteAuthorizationModel(ctx, &openfgav1.WriteAuthorizationModelRequest{
		StoreId:         st.GetId(),
		SchemaVersion:   model.GetSchemaVersion(),
		TypeDefinitions: model.GetTypeDefinitions(),
		Conditions:      model.GetConditions(),
	}); err != nil {
		srv.Close()
		return nil, fmt.Errorf("gravar modelo no OpenFGA local: %w", err)
	}
	return &Embedded{srv: srv, Store: st.GetId()}, nil
}

func (e *Embedded) Close() { e.srv.Close() }

func consistency(fresh bool) openfgav1.ConsistencyPreference {
	if fresh {
		return openfgav1.ConsistencyPreference_HIGHER_CONSISTENCY
	}
	return openfgav1.ConsistencyPreference_MINIMIZE_LATENCY
}

func contextualKeys(ts []authz.Tuple) *openfgav1.ContextualTupleKeys {
	if len(ts) == 0 {
		return nil
	}
	keys := make([]*openfgav1.TupleKey, 0, len(ts))
	for _, t := range ts {
		keys = append(keys, &openfgav1.TupleKey{User: t.User, Relation: t.Relation, Object: t.Object})
	}
	return &openfgav1.ContextualTupleKeys{TupleKeys: keys}
}

// inputError turns OpenFGA's refusals of a request (its 2xxx validation
// codes and InvalidArgument) into authzapi.InputError.
func inputError(err error) error {
	if err == nil {
		return nil
	}
	if st, ok := status.FromError(err); ok {
		code := int(st.Code())
		if code == 3 || (code >= 2000 && code < 3000) {
			return &authzapi.InputError{Msg: st.Message()}
		}
	}
	return err
}

func (e *Embedded) Check(ctx context.Context, _ string, checks, contextual []authz.Tuple, fresh bool) ([]bool, error) {
	items := make([]*openfgav1.BatchCheckItem, 0, len(checks))
	for i, c := range checks {
		items = append(items, &openfgav1.BatchCheckItem{
			TupleKey:         &openfgav1.CheckRequestTupleKey{User: c.User, Relation: c.Relation, Object: c.Object},
			ContextualTuples: contextualKeys(contextual),
			CorrelationId:    strconv.Itoa(i),
		})
	}
	res, err := e.srv.BatchCheck(ctx, &openfgav1.BatchCheckRequest{StoreId: e.Store, Checks: items, Consistency: consistency(fresh)})
	if err != nil {
		return nil, inputError(err)
	}
	out := make([]bool, len(checks))
	for i := range checks {
		r, ok := res.GetResult()[strconv.Itoa(i)]
		if !ok {
			return nil, fmt.Errorf("checagem %d sem resultado", i)
		}
		if r.GetError() != nil {
			return nil, &authzapi.InputError{Msg: r.GetError().GetMessage()}
		}
		out[i] = r.GetAllowed()
	}
	return out, nil
}

func (e *Embedded) ListObjects(ctx context.Context, _ string, user, relation, typ string, contextual []authz.Tuple, fresh bool) ([]string, error) {
	res, err := e.srv.ListObjects(ctx, &openfgav1.ListObjectsRequest{
		StoreId: e.Store, Type: typ, Relation: relation, User: user,
		ContextualTuples: contextualKeys(contextual), Consistency: consistency(fresh),
	})
	if err != nil {
		return nil, inputError(err)
	}
	return res.GetObjects(), nil
}

func (e *Embedded) Write(ctx context.Context, _ string, writes, deletes []authz.Tuple) error {
	req := &openfgav1.WriteRequest{StoreId: e.Store}
	if len(writes) > 0 {
		keys := make([]*openfgav1.TupleKey, 0, len(writes))
		for _, t := range writes {
			keys = append(keys, &openfgav1.TupleKey{User: t.User, Relation: t.Relation, Object: t.Object})
		}
		req.Writes = &openfgav1.WriteRequestWrites{TupleKeys: keys, OnDuplicate: "ignore"}
	}
	if len(deletes) > 0 {
		keys := make([]*openfgav1.TupleKeyWithoutCondition, 0, len(deletes))
		for _, t := range deletes {
			keys = append(keys, &openfgav1.TupleKeyWithoutCondition{User: t.User, Relation: t.Relation, Object: t.Object})
		}
		req.Deletes = &openfgav1.WriteRequestDeletes{TupleKeys: keys, OnMissing: "ignore"}
	}
	_, err := e.srv.Write(ctx, req)
	return inputError(err)
}
