package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Channel is the Postgres channel that carries Events between processes.
const Channel = "hub_notificacoes"

// PG is the Hub's store. Writes notify the channel in the same transaction,
// so other processes hear about them once they are committed.
type PG struct {
	pool   *pgxpool.Pool
	broker *Broker
}

func NewPG(pool *pgxpool.Pool) *PG { return &PG{pool: pool, broker: NewBroker()} }

func (s *PG) Broker() *Broker { return s.broker }

// visible is the rule of who sees a notification n; $1 is the subject, $2
// the groups and $3 the ids of the systems the person uses.
const visible = `n.created_at > now() - interval '90 days' AND (
	(n.sender_kind = 'admin' AND (n.audience = 'all' OR n.groups && $2::text[])) OR
	(n.sender_kind = 'system' AND n.system_id::text = ANY($3::text[]) AND (n.audience = 'users' OR $1 = ANY(n.subjects))))`

const columns = `n.id, n.created_at, n.sender_kind, n.sender_name, coalesce(n.system_id::text, ''), n.title, n.body,
	n.link, n.urgent, n.audience, n.groups,
	EXISTS (SELECT 1 FROM notification_reads r WHERE r.notification_id = n.id AND r.subject = $1),
	coalesce((SELECT s.route FROM systems s WHERE s.id = n.system_id), '')`

func args(v Viewer, more ...any) []any {
	groups, systems := v.Groups, v.Systems
	if groups == nil {
		groups = []string{}
	}
	if systems == nil {
		systems = []string{}
	}
	return append([]any{v.Subject, groups, systems}, more...)
}

func scan(rows pgx.Rows) ([]Notification, error) {
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.CreatedAt, &n.SenderKind, &n.SenderName, &n.SystemID, &n.Title, &n.Body,
			&n.Link, &n.Urgent, &n.Audience, &n.Groups, &n.Read, &n.SystemRoute); err != nil {
			return nil, err
		}
		if len(n.Groups) == 0 {
			n.Groups = nil
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func notifyTx(ctx context.Context, tx pgx.Tx, e Event) error {
	payload, _ := json.Marshal(e)
	_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel, string(payload))
	return err
}

// InsertTx stores a normalized draft inside the caller's transaction, so an
// admin's notification and its audit entry are saved together.
func (s *PG) InsertTx(ctx context.Context, tx pgx.Tx, from Sender, d Draft) (Notification, error) {
	var systemID any
	if from.Kind == FromSystem {
		systemID = from.SystemID
	}
	groups, subjects := d.Groups, d.Subjects
	if groups == nil {
		groups = []string{}
	}
	if subjects == nil {
		subjects = []string{}
	}
	n := Notification{SenderKind: from.Kind, SenderName: from.Name, SystemID: from.SystemID, Title: d.Title, Body: d.Body,
		Link: d.Link, Urgent: d.Urgent, Audience: d.Audience, Groups: d.Groups, SystemRoute: from.Route}
	err := tx.QueryRow(ctx, `
		INSERT INTO notifications (sender_kind, sender_id, sender_name, system_id, title, body, link, urgent, audience, groups, subjects)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id, created_at`,
		from.Kind, from.ID, from.Name, systemID, d.Title, d.Body, d.Link, d.Urgent, d.Audience, groups, subjects).Scan(&n.ID, &n.CreatedAt)
	if err != nil {
		return Notification{}, err
	}
	return n, notifyTx(ctx, tx, Event{Type: EventNew, ID: n.ID})
}

func (s *PG) Insert(ctx context.Context, from Sender, d Draft) (Notification, error) {
	var n Notification
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		n, err = s.InsertTx(ctx, tx, from, d)
		return err
	})
	return n, err
}

func (s *PG) List(ctx context.Context, v Viewer, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM notifications n WHERE `+visible+`
		ORDER BY n.created_at DESC, n.id DESC LIMIT $4`, args(v, limit)...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

func (s *PG) State(ctx context.Context, v Viewer) (State, error) {
	st := State{}
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM notifications n WHERE `+visible+`
		AND NOT EXISTS (SELECT 1 FROM notification_reads r WHERE r.notification_id = n.id AND r.subject = $1)`, args(v)...).Scan(&st.Unread)
	if err != nil {
		return st, err
	}
	if st.Recent, err = s.List(ctx, v, RecentInState); err != nil {
		return st, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM notifications n WHERE `+visible+` AND n.urgent
		AND NOT EXISTS (SELECT 1 FROM notification_reads r WHERE r.notification_id = n.id AND r.subject = $1)
		ORDER BY n.created_at, n.id LIMIT 5`, args(v)...)
	if err != nil {
		return st, err
	}
	st.Urgent, err = scan(rows)
	return st, err
}

func (s *PG) Visible(ctx context.Context, v Viewer, id int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications n WHERE n.id = $4 AND `+visible+`)`, args(v, id)...).Scan(&ok)
	return ok, err
}

func (s *PG) MarkRead(ctx context.Context, v Viewer, id int64) (bool, error) {
	ok, err := s.Visible(ctx, v, id)
	if err != nil || !ok {
		return false, err
	}
	return true, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO notification_reads (notification_id, subject) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, v.Subject); err != nil {
			return err
		}
		return notifyTx(ctx, tx, Event{Type: EventRead, Subject: v.Subject})
	})
}

func (s *PG) MarkAllRead(ctx context.Context, v Viewer) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO notification_reads (notification_id, subject)
			SELECT n.id, $1 FROM notifications n WHERE `+visible+` ON CONFLICT DO NOTHING`, args(v)...); err != nil {
			return err
		}
		return notifyTx(ctx, tx, Event{Type: EventRead, Subject: v.Subject})
	})
}

// Listen hands the channel's events to the broker until ctx ends. When the
// connection drops it reconnects with a growing pause and asks every stream
// to refresh, covering what was missed meanwhile.
func (s *PG) Listen(ctx context.Context) {
	wait := time.Second
	for ctx.Err() == nil {
		err := s.listenOnce(ctx, func() { wait = time.Second })
		if ctx.Err() != nil {
			return
		}
		slog.Warn("notificações: escuta do Postgres interrompida; tentando de novo", "erro", err, "espera", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (s *PG) listenOnce(ctx context.Context, connected func()) error {
	c, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := c.Hijack()
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	connected()
	s.broker.Publish(Event{Type: EventResync})
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var e Event
		if err := json.Unmarshal([]byte(n.Payload), &e); err != nil {
			return fmt.Errorf("aviso inválido no canal: %w", err)
		}
		s.broker.Publish(e)
	}
}
