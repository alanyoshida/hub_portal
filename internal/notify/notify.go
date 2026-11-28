// Package notify holds the notifications the Hub and the systems send to
// people: the model, its validation, who sees each one, the stores
// (Postgres in the Hub, memory in the local emulator), the delivery of
// changes in real time and the HTTP handlers they share.
package notify

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Sender kinds.
const (
	FromAdmin  = "admin"
	FromSystem = "system"
)

// Audiences.
const (
	ToAll    = "all"    // admin: everyone
	ToGroups = "groups" // admin: members of the groups
	ToPeople = "people" // system: the listed people
	ToUsers  = "users"  // system: everyone with access to it
)

// Limits.
const (
	MaxTitle    = 120
	MaxBody     = 2000
	MaxLink     = 500
	MaxPeople   = 100
	MaxGroups   = 50
	MaxIDLength = 256
	// Window is how far back people see notifications.
	Window = 90 * 24 * time.Hour
	// RecentInState is how many notifications a state carries.
	RecentInState = 20
)

// Notification as a person sees it. Subjects never leave the Hub.
type Notification struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	SenderKind string    `json:"sender_kind"`
	SenderName string    `json:"sender_name"`
	SystemID   string    `json:"system_id,omitempty"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Link       string    `json:"link"`
	Urgent     bool      `json:"urgent"`
	Audience   string    `json:"audience"`
	Groups     []string  `json:"groups,omitempty"`
	Read       bool      `json:"read"`
}

// Draft is what a sender asks to send.
type Draft struct {
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Link     string   `json:"link"`
	Urgent   bool     `json:"urgent"`
	Audience string   `json:"audience"`
	Groups   []string `json:"groups"`
	Subjects []string `json:"subjects"`
}

// Sender identifies who sends: an admin, or a system with its route.
type Sender struct {
	Kind     string
	ID       string
	Name     string
	SystemID string
	Route    string
}

// Viewer is a person reading: her subject, her groups and the ids of the
// systems she uses now.
type Viewer struct {
	Subject string
	Groups  []string
	Systems []string
}

// State is what a person's screens need: unread count, the latest ones and
// the urgent ones she has not confirmed.
type State struct {
	Unread int            `json:"unread"`
	Recent []Notification `json:"recent"`
	Urgent []Notification `json:"urgent"`
}

// Event tells the processes that something changed: a new notification, or
// a person who read some. Resync asks every listener to refresh.
type Event struct {
	Type    string `json:"type"`
	ID      int64  `json:"id,omitempty"`
	Subject string `json:"sub,omitempty"`
}

const (
	EventNew    = "new"
	EventRead   = "read"
	EventResync = "resync"
)

// Store keeps notifications and reads.
type Store interface {
	Insert(ctx context.Context, s Sender, d Draft) (Notification, error)
	List(ctx context.Context, v Viewer, limit int) ([]Notification, error)
	State(ctx context.Context, v Viewer) (State, error)
	Visible(ctx context.Context, v Viewer, id int64) (bool, error)
	// MarkRead reports false when the person cannot see the notification.
	MarkRead(ctx context.Context, v Viewer, id int64) (bool, error)
	MarkAllRead(ctx context.Context, v Viewer) error
	Broker() *Broker
}

// Normalize trims the draft and checks it for the sender. The result maps
// each bad field to a message for people.
func (d *Draft) Normalize(s Sender) map[string]string {
	errs := map[string]string{}
	d.Title = strings.TrimSpace(d.Title)
	d.Body = strings.TrimSpace(d.Body)
	d.Link = strings.TrimSpace(d.Link)
	if d.Title == "" || utf8.RuneCountInString(d.Title) > MaxTitle {
		errs["title"] = fmt.Sprintf("Informe um título de até %d caracteres.", MaxTitle)
	}
	if utf8.RuneCountInString(d.Body) > MaxBody {
		errs["body"] = fmt.Sprintf("O texto pode ter até %d caracteres.", MaxBody)
	}
	if d.Link != "" {
		if msg := checkLink(d.Link, s); msg != "" {
			errs["link"] = msg
		}
	}
	switch s.Kind {
	case FromAdmin:
		d.Subjects = nil
		switch d.Audience {
		case ToAll:
			d.Groups = nil
		case ToGroups:
			d.Groups = cleanList(d.Groups, func(g string) string { return strings.TrimPrefix(g, "/") })
			if len(d.Groups) == 0 || len(d.Groups) > MaxGroups {
				errs["groups"] = fmt.Sprintf("Informe de 1 a %d grupos.", MaxGroups)
			}
		default:
			errs["audience"] = `Escolha o público: "all" (todos) ou "groups" (grupos).`
		}
	case FromSystem:
		d.Groups = nil
		switch d.Audience {
		case ToUsers:
			d.Subjects = nil
		case ToPeople:
			d.Subjects = cleanList(d.Subjects, nil)
			if len(d.Subjects) == 0 || len(d.Subjects) > MaxPeople {
				errs["subjects"] = fmt.Sprintf("Informe de 1 a %d pessoas, pelo sub do token.", MaxPeople)
			}
			for _, sub := range d.Subjects {
				if len(sub) > MaxIDLength {
					errs["subjects"] = fmt.Sprintf("Cada pessoa tem até %d bytes.", MaxIDLength)
				}
			}
		default:
			errs["audience"] = `Escolha o público: "people" (pessoas) ou "users" (todos os usuários do sistema).`
		}
	default:
		errs["sender"] = "remetente desconhecido"
	}
	return errs
}

func cleanList(in []string, fix func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if fix != nil {
			v = fix(v)
		}
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// checkLink keeps links inside the Hub, and a system's links inside its route.
func checkLink(link string, s Sender) string {
	if len(link) > MaxLink || !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") ||
		strings.HasPrefix(link, `/\`) || strings.ContainsAny(link, "\r\n\t ") {
		return "O link deve ser um endereço do Hub começando por /, como /cadastro-pets/pets/7."
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "O link deve ser um endereço do Hub começando por /."
	}
	if s.Kind == FromSystem {
		prefix := "/" + s.Route
		if u.Path != prefix && !strings.HasPrefix(u.Path, prefix+"/") {
			return "O link de um sistema fica sob a rota dele, começando por " + prefix + "/."
		}
	}
	return ""
}
