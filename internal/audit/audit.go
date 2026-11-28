// Package audit records who changed what in the Hub. Entries are written in
// the same transaction as the change, so a change never exists without one.
package audit

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ActorPerson    = "pessoa"
	ActorKey       = "chave"
	ActorOperation = "operacao"
)

type Actor struct {
	Kind string
	ID   string
	Name string
}

type Entry struct {
	Actor      Actor
	Action     string
	TargetKind string
	TargetID   string
	// SystemID ties the entry to a system for filtering; empty when none.
	SystemID string
	Before   any
	After    any
}

type Writer interface {
	Write(ctx context.Context, tx pgx.Tx, e Entry) error
}

type Postgres struct{}

func (Postgres) Write(ctx context.Context, tx pgx.Tx, e Entry) error {
	before, err := encode(e.Before)
	if err != nil {
		return err
	}
	after, err := encode(e.After)
	if err != nil {
		return err
	}
	var system any
	if e.SystemID != "" {
		system = e.SystemID
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_log (actor_kind, actor_id, actor_name, action, target_kind, target_id, system_id, before, after)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.Actor.Kind, e.Actor.ID, e.Actor.Name, e.Action, e.TargetKind, e.TargetID, system, before, after)
	return err
}

// secretFields are dropped from recorded values whatever the caller passes,
// as a last line of defence against secrets reaching the log.
var secretFields = []string{"value", "valor", "token", "secret", "segredo", "password", "senha", "hash"}

func isSecret(field string) bool {
	f := strings.ToLower(field)
	for _, s := range secretFields {
		if strings.Contains(f, s) {
			return true
		}
	}
	return false
}

func encode(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	return json.Marshal(scrub(generic))
}

func scrub(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if isSecret(k) {
				delete(t, k)
				continue
			}
			t[k] = scrub(child)
		}
	case []any:
		for i := range t {
			t[i] = scrub(t[i])
		}
	}
	return v
}

type Record struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	ActorKind  string          `json:"actor_kind"`
	ActorID    string          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	TargetKind string          `json:"target_kind"`
	TargetID   string          `json:"target_id"`
	SystemID   *string         `json:"system_id"`
	Before     json.RawMessage `json:"before"`
	After      json.RawMessage `json:"after"`
}

type Filter struct {
	SystemID string
	// Actor matches the actor's ID exactly or part of their name.
	Actor    string
	From, To time.Time
	// BeforeID continues a listing: only entries older than this one.
	BeforeID int64
	Limit    int
}

const maxLimit = 200

// Query lists entries from the most recent to the oldest.
func Query(ctx context.Context, pool *pgxpool.Pool, f Filter) ([]Record, error) {
	if f.Limit <= 0 || f.Limit > maxLimit {
		f.Limit = maxLimit
	}
	var (
		conds = []string{"true"}
		args  []any
	)
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.SystemID != "" {
		add("system_id = ?", f.SystemID)
	}
	if f.Actor != "" {
		add("(actor_id = ? OR actor_name ILIKE '%' || ? || '%')", f.Actor)
	}
	if !f.From.IsZero() {
		add("at >= ?", f.From)
	}
	if !f.To.IsZero() {
		add("at < ?", f.To)
	}
	if f.BeforeID > 0 {
		add("id < ?", f.BeforeID)
	}
	args = append(args, f.Limit)
	rows, err := pool.Query(ctx, `
		SELECT id, at, actor_kind, actor_id, actor_name, action, target_kind, target_id, system_id::text, before, after
		FROM audit_log WHERE `+strings.Join(conds, " AND ")+`
		ORDER BY at DESC, id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ID, &r.At, &r.ActorKind, &r.ActorID, &r.ActorName, &r.Action,
			&r.TargetKind, &r.TargetID, &r.SystemID, &r.Before, &r.After); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
