package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

// CredentialPrefix marks runtime credentials, which only write relations
// through the authorization API, apart from registration keys.
const CredentialPrefix = "hubrt_"

type runtimeCredential struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedByName *string    `json:"revoked_by_name"`
	LastUsedAt    *time.Time `json:"last_used_at"`
}

// auditView is what the audit log records about a credential: never its value.
func (c runtimeCredential) auditView() map[string]any {
	return map[string]any{"id": c.ID, "name": c.Name, "revoked_at": c.RevokedAt}
}

const credentialSelect = `
	SELECT id, name, created_at, created_by_name, revoked_at, revoked_by_name, last_used_at
	FROM runtime_credentials`

func scanCredential(row pgx.Row) (runtimeCredential, error) {
	var c runtimeCredential
	err := row.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.CreatedByName, &c.RevokedAt, &c.RevokedByName, &c.LastUsedAt)
	return c, err
}

func getCredential(ctx context.Context, tx pgx.Tx, systemID, id string) (runtimeCredential, error) {
	return scanCredential(tx.QueryRow(ctx, credentialSelect+` WHERE id = $1 AND system_id = $2 FOR UPDATE`, id, systemID))
}

func (s *Server) handleListCredentials(w http.ResponseWriter, r *http.Request) {
	sys, _, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	rows, err := s.pool.Query(r.Context(), credentialSelect+` WHERE system_id = $1 ORDER BY revoked_at IS NOT NULL, created_at DESC`, sys.ID)
	if err != nil {
		s.internalError(w, "listar credenciais", err)
		return
	}
	defer rows.Close()
	list := []runtimeCredential{}
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			s.internalError(w, "listar credenciais", err)
			return
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		s.internalError(w, "listar credenciais", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"credentials": list})
}

func (s *Server) handleIssueCredential(w http.ResponseWriter, r *http.Request) {
	sys, p, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo name.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		writeFieldErrors(w, map[string]string{"name": "Informe um nome de até 100 caracteres."})
		return
	}
	b := newRandomValue()
	value := CredentialPrefix + b
	var cred runtimeCredential
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		cur, err := getSystem(r.Context(), tx, sys.ID, true)
		if err != nil {
			return audit.Entry{}, err
		}
		if cur.Status == statusRefused {
			return audit.Entry{}, errWrongState
		}
		var id string
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO runtime_credentials (system_id, name, credential_hash, created_by_id, created_by_name)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, sys.ID, name, hashKey(value), p.Subject, p.Name).Scan(&id); err != nil {
			return audit.Entry{}, err
		}
		if cred, err = getCredential(r.Context(), tx, sys.ID, id); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{
			Actor: personActor(p), Action: "emitir_credencial", TargetKind: "credencial", TargetID: id, SystemID: sys.ID,
			After: cred.auditView(),
		}, nil
	})
	switch {
	case errors.Is(err, errWrongState):
		writeError(w, http.StatusConflict, "sistema_recusado", "Não é possível emitir credencial para um sistema recusado.")
		return
	case err != nil:
		s.internalError(w, "emitir credencial", err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		runtimeCredential
		Value string `json:"value"`
	}{cred, value})
}

func (s *Server) handleRevokeCredential(w http.ResponseWriter, r *http.Request) {
	sys, p, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	id := r.PathValue("cred")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "nao_encontrada", "Credencial não encontrada.")
		return
	}
	var after runtimeCredential
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		before, err := getCredential(r.Context(), tx, sys.ID, id)
		if err != nil {
			return audit.Entry{}, err
		}
		if before.RevokedAt != nil {
			return audit.Entry{}, errAlreadyRevoked
		}
		if _, err := tx.Exec(r.Context(), `UPDATE runtime_credentials SET revoked_at = now(), revoked_by_name = $2 WHERE id = $1`, id, p.Name); err != nil {
			return audit.Entry{}, err
		}
		if after, err = getCredential(r.Context(), tx, sys.ID, id); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{
			Actor: personActor(p), Action: "revogar_credencial", TargetKind: "credencial", TargetID: id, SystemID: sys.ID,
			Before: before.auditView(), After: after.auditView(),
		}, nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "nao_encontrada", "Credencial não encontrada.")
		return
	case errors.Is(err, errAlreadyRevoked):
		writeError(w, http.StatusConflict, "ja_revogada", "Esta credencial já foi revogada.")
		return
	case err != nil:
		s.internalError(w, "revogar credencial", err)
		return
	}
	writeJSON(w, http.StatusOK, after)
}
