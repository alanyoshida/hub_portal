package authzapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/alanyoshida/hub_portal/internal/authz"
)

// Remote is the Engine backed by an OpenFGA server over HTTP.
type Remote struct{ Client *authz.Client }

func (e Remote) Check(ctx context.Context, store string, checks, contextual []authz.Tuple, fresh bool) ([]bool, error) {
	out, err := e.Client.Check(ctx, store, checks, contextual, fresh)
	return out, remoteError(err)
}

func (e Remote) ListObjects(ctx context.Context, store, user, relation, typ string, contextual []authz.Tuple, fresh bool) ([]string, error) {
	out, err := e.Client.ListObjects(ctx, store, user, relation, typ, contextual, fresh)
	return out, remoteError(err)
}

func (e Remote) Write(ctx context.Context, store string, writes, deletes []authz.Tuple) error {
	return remoteError(e.Client.Write(ctx, store, writes, deletes))
}

// remoteError turns OpenFGA's refusals of the request into InputError.
func remoteError(err error) error {
	if err == nil {
		return nil
	}
	var ce *authz.CheckError
	if errors.As(err, &ce) {
		return &InputError{Msg: ce.Message}
	}
	var fe *authz.Error
	if errors.As(err, &fe) && fe.Status == http.StatusBadRequest {
		return &InputError{Msg: fe.Message}
	}
	return err
}
