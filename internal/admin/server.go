package admin

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/audit"
	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/config"
	"github.com/alanyoshida/hub_portal/internal/identity"
	"github.com/alanyoshida/hub_portal/internal/notify"
)

type Server struct {
	cfg      config.Admin
	pool     *pgxpool.Pool
	verifier *identity.Verifier
	fga      *authz.Client
	audit    audit.Writer
	notes    *notify.PG
}

func New(cfg config.Admin, pool *pgxpool.Pool, verifier *identity.Verifier, fga *authz.Client) *Server {
	return &Server{cfg: cfg, pool: pool, verifier: verifier, fga: fga, audit: audit.Postgres{}, notes: notify.NewPG(pool)}
}

func (s *Server) Handler() http.Handler {
	authed := http.NewServeMux()
	authed.HandleFunc("GET /api/me", s.handleMe)
	authed.HandleFunc("GET /api/launcher", s.handleLauncher)
	authed.HandleFunc("GET /api/my-systems", s.handleMySystems)
	(&notify.PersonAPI{Store: s.notes, Viewer: s.notificationViewer, URL: s.notificationURL}).Register(authed)
	(&notify.MenuAPI{Store: s.notes, Request: s.menuRequest, URL: s.notificationURL}).Register(authed, "/api/menu/{rota}")
	authed.HandleFunc("GET /api/admin/notifications", s.requireAdmin(s.handleSentNotifications))
	authed.HandleFunc("POST /api/admin/notifications", s.requireAdmin(s.handleSendNotification))
	authed.HandleFunc("GET /api/admin/audit", s.requireAdmin(s.handleAuditQuery))
	authed.HandleFunc("GET /api/admin/registration-keys", s.requireAdmin(s.handleListKeys))
	authed.HandleFunc("POST /api/admin/registration-keys", s.requireAdmin(s.handleIssueKey))
	authed.HandleFunc("POST /api/admin/registration-keys/{id}/revoke", s.requireAdmin(s.handleRevokeKey))
	authed.HandleFunc("GET /api/admin/systems", s.requireAdmin(s.handleListSystems))
	authed.HandleFunc("POST /api/admin/systems/{id}/approve", s.requireAdmin(s.handleApprove))
	authed.HandleFunc("POST /api/admin/systems/{id}/refuse", s.requireAdmin(s.handleRefuse))
	authed.HandleFunc("POST /api/admin/systems/{id}/disable", s.requireAdmin(s.handleDisable))
	authed.HandleFunc("POST /api/admin/systems/{id}/enable", s.requireAdmin(s.handleEnable))
	authed.HandleFunc("PUT /api/admin/systems/{id}/owner", s.requireAdmin(s.handleChangeOwner))
	authed.HandleFunc("GET /api/systems/{id}", s.handleGetSystem)
	authed.HandleFunc("PATCH /api/systems/{id}", s.handleEditPresentation)
	authed.HandleFunc("GET /api/systems/{id}/image", s.handleImage)
	authed.HandleFunc("GET /api/systems/{id}/permissions", s.handleSystemPermissions)
	authed.HandleFunc("GET /api/systems/{id}/access", s.handleAccess)
	authed.HandleFunc("POST /api/systems/{id}/roles", s.handleCreateRole)
	authed.HandleFunc("PATCH /api/systems/{id}/roles/{role}", s.handleUpdateRole)
	authed.HandleFunc("DELETE /api/systems/{id}/roles/{role}", s.handleDeleteRole)
	authed.HandleFunc("PUT /api/systems/{id}/roles/{role}/permissions", s.handleSetRolePermissions)
	authed.HandleFunc("POST /api/systems/{id}/roles/{role}/grants", s.handleGrant)
	authed.HandleFunc("DELETE /api/systems/{id}/roles/{role}/grants", s.handleRevoke)
	authed.HandleFunc("GET /api/systems/{id}/credentials", s.handleListCredentials)
	authed.HandleFunc("POST /api/systems/{id}/credentials", s.handleIssueCredential)
	authed.HandleFunc("POST /api/systems/{id}/credentials/{cred}/revoke", s.handleRevokeCredential)
	authed.HandleFunc("POST /api/admin/systems/{id}/authz-sync", s.requireAdmin(s.handleSync))
	authed.Handle("/", webHandler(s.cfg.WebDir))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PUT /api/registration/system", s.requireRegistrationKey(s.handleRegister))
	mux.HandleFunc("PUT /api/registration/system/permissions", s.requireRegistrationKey(s.handlePublishModel))
	mux.Handle("/", requireIdentity(s.verifier, authed))
	return mux
}

func (s *Server) internalError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "erro", err)
	writeError(w, http.StatusInternalServerError, "erro_interno", "Não foi possível concluir a operação.")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "mensagem": msg})
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(v string) bool { return uuidPattern.MatchString(v) }
