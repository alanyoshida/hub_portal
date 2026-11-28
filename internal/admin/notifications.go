package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

// ListenNotifications follows the notifications channel until ctx ends, so
// this process's open streams hear about changes made by any replica.
func (s *Server) ListenNotifications(ctx context.Context) { s.notes.Listen(ctx) }

// notificationViewer is the person behind the request: her groups and the
// systems she uses now, the same ones her home screen shows.
func (s *Server) notificationViewer(r *http.Request) (notify.Viewer, error) {
	p := s.profileOf(r.Context())
	systems, err := s.visibleSystems(r.Context(), p)
	if err != nil {
		return notify.Viewer{}, err
	}
	v := notify.Viewer{Subject: p.Subject, Groups: p.Groups}
	for _, sys := range systems {
		v.Systems = append(v.Systems, sys.ID)
	}
	return v, nil
}

func (s *Server) handleSendNotification(w http.ResponseWriter, r *http.Request) {
	var d notify.Draft
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com title, body, link, urgent, audience e, para grupos, groups.")
		return
	}
	p := s.profileOf(r.Context())
	from := notify.Sender{Kind: notify.FromAdmin, ID: p.Subject, Name: p.Name}
	if errs := d.Normalize(from); len(errs) > 0 {
		writeFieldErrors(w, errs)
		return
	}
	var n notify.Notification
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		var err error
		if n, err = s.notes.InsertTx(r.Context(), tx, from, d); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{
			Actor: personActor(p), Action: "enviar_notificacao", TargetKind: "notificacao", TargetID: strconv.FormatInt(n.ID, 10),
			After: map[string]any{"title": d.Title, "audience": d.Audience, "groups": d.Groups, "urgent": d.Urgent, "link": d.Link},
		}, nil
	})
	if err != nil {
		s.internalError(w, "enviar notificação", err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

type sentNotification struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	SenderName string    `json:"sender_name"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Link       string    `json:"link"`
	Urgent     bool      `json:"urgent"`
	Audience   string    `json:"audience"`
	Groups     []string  `json:"groups"`
	Reads      int       `json:"reads"`
}

// handleSentNotifications lists what admins sent, newest first, with how
// many people read each one.
func (s *Server) handleSentNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		SELECT n.id, n.created_at, n.sender_name, n.title, n.body, n.link, n.urgent, n.audience, n.groups,
		       (SELECT count(*) FROM notification_reads r WHERE r.notification_id = n.id)
		FROM notifications n WHERE n.sender_kind = 'admin'
		ORDER BY n.created_at DESC, n.id DESC LIMIT 100`)
	if err != nil {
		s.internalError(w, "listar notificações enviadas", err)
		return
	}
	defer rows.Close()
	list := []sentNotification{}
	for rows.Next() {
		var n sentNotification
		if err := rows.Scan(&n.ID, &n.CreatedAt, &n.SenderName, &n.Title, &n.Body, &n.Link, &n.Urgent, &n.Audience, &n.Groups, &n.Reads); err != nil {
			s.internalError(w, "listar notificações enviadas", err)
			return
		}
		list = append(list, n)
	}
	if err := rows.Err(); err != nil {
		s.internalError(w, "listar notificações enviadas", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": list})
}
