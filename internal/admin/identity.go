package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/alanyoshida/hub_portal/internal/identity"
)

// Audience is the name the gateway uses when issuing tokens for this service.
const Audience = "hub-admin"

type identityKey struct{}

func identityFrom(ctx context.Context) (identity.Claims, bool) {
	c, ok := ctx.Value(identityKey{}).(identity.Claims)
	return c, ok
}

// requireIdentity refuses any request without a valid token issued by the
// gateway for this service.
func requireIdentity(v *identity.Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(identity.Header)
		if raw == "" {
			writeError(w, http.StatusUnauthorized, "sem_identidade", "Requisição sem identidade.")
			return
		}
		c, err := v.Verify(r.Context(), raw, Audience)
		if errors.Is(err, identity.ErrInvalidToken) {
			writeError(w, http.StatusUnauthorized, "identidade_invalida", "Identidade inválida.")
			return
		}
		if err != nil {
			slog.Error("validar identidade", "erro", err)
			writeError(w, http.StatusServiceUnavailable, "indisponivel", "Não foi possível validar a identidade.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, c)))
	})
}
