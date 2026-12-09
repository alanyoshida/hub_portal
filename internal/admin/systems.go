package admin

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/alanyoshida/hub_portal/internal/origins"
)

const (
	statusPending  = "pending"
	statusApproved = "approved"
	statusRefused  = "refused"
	statusDisabled = "disabled"

	maxImageBytes = 512 << 10
	maxNameLen    = 100
	maxDescLen    = 500
)

type system struct {
	ID              string    `json:"id"`
	Protocol        int64     `json:"protocol"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Route           string    `json:"route"`
	InternalAddress string    `json:"internal_address"`
	Status          string    `json:"status"`
	OwnerGroup      *string   `json:"owner_group"`
	RefusalReason   *string   `json:"refusal_reason"`
	HasImage        bool      `json:"has_image"`
	ImageVersion    int64     `json:"image_version,omitempty"`
	FGAStoreID      *string   `json:"-"`
	RegisteredAt    time.Time `json:"registered_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// auditView is the system as the audit log records it.
func (s system) auditView() map[string]any {
	return map[string]any{
		"name": s.Name, "description": s.Description, "route": s.Route,
		"internal_address": s.InternalAddress, "status": s.Status,
		"owner_group": s.OwnerGroup, "refusal_reason": s.RefusalReason, "has_image": s.HasImage,
	}
}

func (s system) ownedBy(groups []string) bool {
	if s.OwnerGroup == nil || (s.Status != statusApproved && s.Status != statusDisabled) {
		return false
	}
	for _, g := range groups {
		if g == *s.OwnerGroup {
			return true
		}
	}
	return false
}

const systemSelect = `
	SELECT s.id, s.protocol, s.name, s.description, s.route, s.internal_address, s.status, s.owner_group,
	       s.refusal_reason, i.system_id IS NOT NULL, coalesce(extract(epoch FROM i.updated_at)::bigint, 0),
	       s.fga_store_id, s.registered_at, s.updated_at
	FROM systems s LEFT JOIN system_images i ON i.system_id = s.id`

func scanSystem(row pgx.Row) (system, error) {
	var s system
	err := row.Scan(&s.ID, &s.Protocol, &s.Name, &s.Description, &s.Route, &s.InternalAddress, &s.Status, &s.OwnerGroup,
		&s.RefusalReason, &s.HasImage, &s.ImageVersion, &s.FGAStoreID, &s.RegisteredAt, &s.UpdatedAt)
	return s, err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func getSystem(ctx context.Context, q querier, id string, forUpdate bool) (system, error) {
	sql := systemSelect + ` WHERE s.id = $1`
	if forUpdate {
		sql += ` FOR UPDATE OF s`
	}
	return scanSystem(q.QueryRow(ctx, sql, id))
}

func listSystems(ctx context.Context, q querier, where string, args ...any) ([]system, error) {
	rows, err := q.Query(ctx, systemSelect+` WHERE `+where+` ORDER BY s.name, s.route`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []system{}
	for rows.Next() {
		s, err := scanSystem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

var (
	// Paths the Hub serves itself, or may serve. A route is a system's host
	// name, and on the Hub's own host /<route>/ leads to the system, so no
	// route may hide one of the Hub's screens.
	reservedRoutes = map[string]bool{
		"api": true, "admin": true, "assets": true, "editar": true, "healthz": true,
		"static": true, "login": true, "logout": true, "hub": true,
		"notificacoes": true, "meus-sistemas": true, "sistemas": true,
	}
	dnsLabel = `[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?`
	// <service>.<namespace>.svc, optionally followed by the cluster domain.
	serviceHost = regexp.MustCompile(`^(` + dnsLabel + `)\.(` + dnsLabel + `)\.svc(?:\.cluster\.local)?$`)
)

func validateRoute(route string) string {
	switch {
	case route == "":
		return "Informe a rota."
	case !origins.ValidRoute(route):
		return "Use um único segmento com letras minúsculas, números e hífens, por exemplo cadastro-pets."
	case reservedRoutes[route]:
		return "Esta rota é reservada ao Hub."
	}
	return ""
}

// validateInternalAddress accepts only a Kubernetes service name with an
// optional port, outside the Hub's own namespace.
func (s *Server) validateInternalAddress(addr string) string {
	if addr == "" {
		return "Informe o endereço interno."
	}
	host, port := addr, ""
	if h, p, err := net.SplitHostPort(addr); err == nil {
		host, port = h, p
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "Porta inválida."
		}
	}
	if net.ParseIP(host) != nil {
		return "Use o nome do serviço no cluster, não um endereço IP."
	}
	m := serviceHost.FindStringSubmatch(host)
	if m == nil {
		return "Use um serviço do cluster no formato servico.namespace.svc[:porta]."
	}
	if m[2] == s.cfg.Namespace {
		return "O endereço não pode apontar para o próprio Hub."
	}
	return ""
}

func validateName(name string) string {
	if name == "" || utf8.RuneCountInString(name) > maxNameLen {
		return "Informe um nome de até 100 caracteres."
	}
	return ""
}

func validateDescription(desc string) string {
	if utf8.RuneCountInString(desc) > maxDescLen {
		return "A descrição deve ter até 500 caracteres."
	}
	return ""
}

var allowedImageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

type cardImage struct {
	ContentType string
	Data        []byte
}

// decodeImage reads a base64 image and checks its real type and size.
func decodeImage(b64 string) (*cardImage, string) {
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, "A imagem deve estar em base64."
	}
	if len(data) > maxImageBytes {
		return nil, "A imagem deve ter até 512 KB."
	}
	ct := http.DetectContentType(data)
	if !allowedImageTypes[ct] {
		return nil, "Envie uma imagem PNG, JPEG, GIF ou WebP."
	}
	return &cardImage{ContentType: ct, Data: data}, ""
}

func saveImage(ctx context.Context, tx pgx.Tx, systemID string, img *cardImage) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO system_images (system_id, content_type, data) VALUES ($1, $2, $3)
		ON CONFLICT (system_id) DO UPDATE SET content_type = EXCLUDED.content_type, data = EXCLUDED.data, updated_at = now()`,
		systemID, img.ContentType, img.Data)
	return err
}

func imageChanged(ctx context.Context, tx pgx.Tx, systemID string, img *cardImage) (bool, error) {
	var same bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM system_images WHERE system_id = $1 AND data = $2)`, systemID, img.Data).Scan(&same)
	return !same, err
}

func normalizeGroup(g string) string {
	return strings.Trim(strings.TrimSpace(g), "/")
}

func validateOwnerGroup(g string) string {
	if g == "" || utf8.RuneCountInString(g) > 200 {
		return "Informe o grupo dono, com até 200 caracteres."
	}
	return ""
}
