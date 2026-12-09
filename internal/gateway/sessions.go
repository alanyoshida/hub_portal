package gateway

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Session is what the gateway knows about a logged-in person.
type Session struct {
	idHash         []byte
	Subject        string
	Name           string
	Groups         []string
	AccessToken    string
	RefreshToken   string
	IDToken        string
	TokenExpiresAt time.Time
}

var errNoSession = errors.New("sessão inexistente")

type sessionStore struct {
	pool *pgxpool.Pool
}

func newSessionID() (raw string, hash []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashID(raw)
}

func hashID(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func (s *sessionStore) create(ctx context.Context, sess *Session) (cookieValue string, err error) {
	raw, hash := newSessionID()
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sessions (id_hash, subject, name, groups, access_token, refresh_token, id_token, token_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		hash, sess.Subject, sess.Name, sess.Groups, sess.AccessToken, sess.RefreshToken, sess.IDToken, sess.TokenExpiresAt)
	if err != nil {
		return "", err
	}
	sess.idHash = hash
	return raw, nil
}

const sessionColumns = `id_hash, subject, name, groups, access_token, refresh_token, id_token, token_expires_at`

func scanSession(row pgx.Row) (*Session, error) {
	var s Session
	err := row.Scan(&s.idHash, &s.Subject, &s.Name, &s.Groups, &s.AccessToken, &s.RefreshToken, &s.IDToken, &s.TokenExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSession
	}
	return &s, err
}

func (s *sessionStore) get(ctx context.Context, cookieValue string) (*Session, error) {
	return scanSession(s.pool.QueryRow(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id_hash = $1`, hashID(cookieValue)))
}

// refresh runs fn with the session row locked, so concurrent requests holding
// the same expired token refresh it only once. fn receives the current row and
// returns the updated session, or nil to delete it.
func (s *sessionStore) refresh(ctx context.Context, idHash []byte, fn func(*Session) (*Session, error)) (*Session, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	cur, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id_hash = $1 FOR UPDATE`, idHash))
	if err != nil {
		return nil, err
	}
	next, err := fn(cur)
	if err != nil {
		return nil, err
	}
	if next == nil {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id_hash = $1`, idHash); err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	if next != cur {
		_, err = tx.Exec(ctx, `
			UPDATE sessions SET name = $2, groups = $3, access_token = $4, refresh_token = $5,
			       id_token = $6, token_expires_at = $7, updated_at = now()
			WHERE id_hash = $1`,
			idHash, next.Name, next.Groups, next.AccessToken, next.RefreshToken, next.IDToken, next.TokenExpiresAt)
		if err != nil {
			return nil, err
		}
	}
	next.idHash = idHash
	return next, tx.Commit(ctx)
}

func (s *sessionStore) delete(ctx context.Context, idHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id_hash = $1`, idHash)
	return err
}

type loginState struct {
	State, Nonce, CodeVerifier, ReturnTo string
}

const loginStateTTL = 10 * time.Minute

func (s *sessionStore) saveLoginState(ctx context.Context, ls loginState) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO login_states (state, nonce, code_verifier, return_to) VALUES ($1, $2, $3, $4)`,
		ls.State, ls.Nonce, ls.CodeVerifier, ls.ReturnTo)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM login_states WHERE created_at < now() - $1::interval`, loginStateTTL.String())
	return err
}

// takeLoginState returns the state and deletes it, so each one is accepted once.
func (s *sessionStore) takeLoginState(ctx context.Context, state string) (*loginState, error) {
	var ls loginState
	err := s.pool.QueryRow(ctx, `
		DELETE FROM login_states WHERE state = $1 AND created_at >= now() - $2::interval
		RETURNING state, nonce, code_verifier, return_to`, state, loginStateTTL.String()).
		Scan(&ls.State, &ls.Nonce, &ls.CodeVerifier, &ls.ReturnTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSession
	}
	return &ls, err
}

// entryCodeTTL bounds how long the code that carries a person from the Hub to
// a system's origin stays valid.
const entryCodeTTL = 60 * time.Second

// entryCode is what the Hub hands a system's origin when someone enters it.
type entryCode struct {
	SessionHash []byte
	SystemID    string
	StateHash   []byte
	ReturnTo    string
}

// createEntryCode stores a single-use code for entering a system and returns
// the code to put in the address.
func (s *sessionStore) createEntryCode(ctx context.Context, c entryCode) (string, error) {
	raw, hash := newSessionID()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO system_entry_codes (code_hash, session_id_hash, system_id, state_hash, return_to)
		VALUES ($1, $2, $3, $4, $5)`, hash, c.SessionHash, c.SystemID, c.StateHash, c.ReturnTo)
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM system_entry_codes WHERE created_at < now() - $1::interval`, entryCodeTTL.String())
	return raw, err
}

// takeEntryCode returns the code for the system and deletes it, so each code
// is accepted once.
func (s *sessionStore) takeEntryCode(ctx context.Context, raw, systemID string) (*entryCode, error) {
	c := entryCode{SystemID: systemID}
	err := s.pool.QueryRow(ctx, `
		DELETE FROM system_entry_codes
		WHERE code_hash = $1 AND system_id = $2 AND created_at >= now() - $3::interval
		RETURNING session_id_hash, state_hash, return_to`, hashID(raw), systemID, entryCodeTTL.String()).
		Scan(&c.SessionHash, &c.StateHash, &c.ReturnTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSession
	}
	return &c, err
}

// createSystemSession opens a session at a system's origin, tied to the Hub
// session it came from: it ends when that one ends.
func (s *sessionStore) createSystemSession(ctx context.Context, sessionHash []byte, systemID string) (string, error) {
	raw, hash := newSessionID()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO system_sessions (id_hash, session_id_hash, system_id) VALUES ($1, $2, $3)`,
		hash, sessionHash, systemID)
	return raw, err
}

// getSystemSession returns the Hub session behind a system session, only for
// the system it was opened for.
func (s *sessionStore) getSystemSession(ctx context.Context, raw, systemID string) (*Session, error) {
	return scanSession(s.pool.QueryRow(ctx, `
		SELECT `+prefixed("s.", sessionColumns)+` FROM system_sessions ss
		JOIN sessions s ON s.id_hash = ss.session_id_hash
		WHERE ss.id_hash = $1 AND ss.system_id = $2`, hashID(raw), systemID))
}

func prefixed(prefix, columns string) string {
	parts := strings.Split(columns, ", ")
	for i, p := range parts {
		parts[i] = prefix + p
	}
	return strings.Join(parts, ", ")
}
