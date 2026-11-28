package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

const keyPrefix = "hubk_"

type keySystem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Route string `json:"route"`
}

type registrationKey struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name"`
	RevokedAt     *time.Time `json:"revoked_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	System        *keySystem `json:"system"`
}

// auditView is what the audit log records about a key: never its value.
func (k registrationKey) auditView() map[string]any {
	v := map[string]any{"id": k.ID, "name": k.Name, "revoked_at": k.RevokedAt}
	if k.System != nil {
		v["system_id"] = k.System.ID
	} else {
		v["system_id"] = nil
	}
	return v
}

func newKeyValue() (value string, hash []byte) {
	value = keyPrefix + newRandomValue()
	return value, hashKey(value)
}

// newRandomValue is 32 random bytes in base64url, the secret part of keys and
// credentials.
func newRandomValue() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashKey(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

const keySelect = `
	SELECT k.id, k.name, k.created_at, k.created_by_name, k.revoked_at, k.last_used_at,
	       s.id, s.name, s.route
	FROM registration_keys k LEFT JOIN systems s ON s.id = k.system_id`

func scanKey(row pgx.Row) (registrationKey, error) {
	var (
		k                     registrationKey
		sysID, sysName, route *string
	)
	err := row.Scan(&k.ID, &k.Name, &k.CreatedAt, &k.CreatedByName, &k.RevokedAt, &k.LastUsedAt, &sysID, &sysName, &route)
	if sysID != nil {
		k.System = &keySystem{ID: *sysID, Name: *sysName, Route: *route}
	}
	return k, err
}

func getKey(ctx context.Context, q pgx.Tx, id string) (registrationKey, error) {
	return scanKey(q.QueryRow(ctx, keySelect+` WHERE k.id = $1 FOR UPDATE OF k`, id))
}

func (s *Server) handleIssueKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		SystemID string `json:"system_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo name e, para um sistema existente, system_id.")
		return
	}
	if body.SystemID != "" && !isUUID(body.SystemID) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		writeFieldErrors(w, map[string]string{"name": "Informe um nome de até 100 caracteres."})
		return
	}

	p := s.profileOf(r.Context())
	value, hash := newKeyValue()
	var key registrationKey
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		// A key issued for an existing system replaces a lost or revoked one:
		// it is linked from the start, as if it had registered the system.
		var linked any
		if body.SystemID != "" {
			sys, err := getSystem(r.Context(), tx, body.SystemID, true)
			if err != nil {
				return audit.Entry{}, err
			}
			if sys.Status == statusRefused {
				return audit.Entry{}, errWrongState
			}
			linked = sys.ID
		}
		var id string
		err := tx.QueryRow(r.Context(), `
			INSERT INTO registration_keys (name, key_hash, created_by_id, created_by_name, system_id)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, name, hash, p.Subject, p.Name, linked).Scan(&id)
		if err != nil {
			return audit.Entry{}, err
		}
		if key, err = getKey(r.Context(), tx, id); err != nil {
			return audit.Entry{}, err
		}
		e := audit.Entry{
			Actor: personActor(p), Action: "emitir_chave", TargetKind: "chave", TargetID: id,
			After: key.auditView(),
		}
		if key.System != nil {
			e.SystemID = key.System.ID
		}
		return e, nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return
	case errors.Is(err, errWrongState):
		writeError(w, http.StatusConflict, "sistema_recusado", "Não é possível emitir chave para um sistema recusado.")
		return
	case err != nil:
		s.internalError(w, "emitir chave", err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		registrationKey
		Value string `json:"value"`
	}{key, value})
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), keySelect+` ORDER BY k.revoked_at IS NOT NULL, k.created_at DESC`)
	if err != nil {
		s.internalError(w, "listar chaves", err)
		return
	}
	defer rows.Close()
	keys := []registrationKey{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			s.internalError(w, "listar chaves", err)
			return
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		s.internalError(w, "listar chaves", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

var errAlreadyRevoked = errors.New("chave já revogada")

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "nao_encontrada", "Chave não encontrada.")
		return
	}
	p := s.profileOf(r.Context())
	var after registrationKey
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		before, err := getKey(r.Context(), tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		if before.RevokedAt != nil {
			return audit.Entry{}, errAlreadyRevoked
		}
		if _, err := tx.Exec(r.Context(), `UPDATE registration_keys SET revoked_at = now() WHERE id = $1`, id); err != nil {
			return audit.Entry{}, err
		}
		if after, err = getKey(r.Context(), tx, id); err != nil {
			return audit.Entry{}, err
		}
		e := audit.Entry{
			Actor: personActor(p), Action: "revogar_chave", TargetKind: "chave", TargetID: id,
			Before: before.auditView(), After: after.auditView(),
		}
		if after.System != nil {
			e.SystemID = after.System.ID
		}
		return e, nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "nao_encontrada", "Chave não encontrada.")
	case errors.Is(err, errAlreadyRevoked):
		writeError(w, http.StatusConflict, "ja_revogada", "Esta chave já foi revogada.")
	case err != nil:
		s.internalError(w, "revogar chave", err)
	default:
		writeJSON(w, http.StatusOK, after)
	}
}

// keyHolder is the pipeline behind a registration request.
type keyHolder struct {
	ID       string
	Name     string
	SystemID *string
}

func (k keyHolder) actor() audit.Actor {
	return audit.Actor{Kind: audit.ActorKey, ID: k.ID, Name: k.Name}
}

type keyHolderKey struct{}

func keyHolderFrom(ctx context.Context) keyHolder {
	k, _ := ctx.Value(keyHolderKey{}).(keyHolder)
	return k
}

// requireRegistrationKey authenticates a pipeline by its key, sent as a
// bearer token. Unknown and revoked keys get the same 401.
func (s *Server) requireRegistrationKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(value, keyPrefix) {
			writeError(w, http.StatusUnauthorized, "chave_ausente", "Envie a chave de registro no cabeçalho Authorization: Bearer.")
			return
		}
		var k keyHolder
		err := s.pool.QueryRow(r.Context(), `
			UPDATE registration_keys SET last_used_at = now()
			WHERE key_hash = $1 AND revoked_at IS NULL
			RETURNING id, name, system_id`, hashKey(value)).Scan(&k.ID, &k.Name, &k.SystemID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "chave_invalida", "Chave de registro inválida ou revogada.")
			return
		}
		if err != nil {
			s.internalError(w, "autenticar chave", err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), keyHolderKey{}, k)))
	}
}

func writeFieldErrors(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error":    "dados_invalidos",
		"mensagem": "Corrija os campos indicados.",
		"campos":   fields,
	})
}
