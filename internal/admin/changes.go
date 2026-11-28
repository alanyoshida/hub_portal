package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

// change runs fn in a transaction and records the audit entry it returns in
// that same transaction. If recording fails, the change is rolled back.
func (s *Server) change(ctx context.Context, fn func(tx pgx.Tx) (audit.Entry, error)) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	entry, err := fn(tx)
	if err != nil {
		return err
	}
	if err := s.audit.Write(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func personActor(p profile) audit.Actor {
	return audit.Actor{Kind: audit.ActorPerson, ID: p.Subject, Name: p.Name}
}

func (s *Server) handleAuditQuery(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := audit.Filter{SystemID: q.Get("system_id"), Actor: q.Get("actor")}
	var err error
	if f.From, err = parseDay(q.Get("from"), false); err != nil {
		writeError(w, http.StatusBadRequest, "data_invalida", "Data inicial inválida; use AAAA-MM-DD.")
		return
	}
	if f.To, err = parseDay(q.Get("to"), true); err != nil {
		writeError(w, http.StatusBadRequest, "data_invalida", "Data final inválida; use AAAA-MM-DD.")
		return
	}
	if f.SystemID != "" && !isUUID(f.SystemID) {
		writeError(w, http.StatusBadRequest, "sistema_invalido", "Identificador de sistema inválido.")
		return
	}
	if v := q.Get("before"); v != "" {
		if f.BeforeID, err = strconv.ParseInt(v, 10, 64); err != nil {
			writeError(w, http.StatusBadRequest, "cursor_invalido", "Parâmetro before inválido.")
			return
		}
	}
	f.Limit = 50
	if v := q.Get("limit"); v != "" {
		if f.Limit, err = strconv.Atoi(v); err != nil {
			writeError(w, http.StatusBadRequest, "limite_invalido", "Parâmetro limit inválido.")
			return
		}
	}

	entries, err := audit.Query(r.Context(), s.pool, f)
	if err != nil {
		s.internalError(w, "consultar auditoria", err)
		return
	}
	var next *int64
	if len(entries) > 0 && len(entries) == f.Limit {
		next = &entries[len(entries)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "next_before": next})
}

// parseDay reads a YYYY-MM-DD date. An end date covers the whole day, so it
// becomes the start of the following one.
func parseDay(v string, end bool) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	d, err := time.ParseInLocation(time.DateOnly, v, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if end {
		d = d.AddDate(0, 0, 1)
	}
	return d, nil
}
