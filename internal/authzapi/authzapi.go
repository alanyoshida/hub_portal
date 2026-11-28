// Package authzapi is the authorization API the Hub offers to systems:
// checks and listings with the person's identity token, and relation writes
// with the system's runtime credential. The gateway serves it against the
// shared OpenFGA; the local emulator and the conformance suite serve the same
// handler against an embedded one.
package authzapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/alanyoshida/hub_portal/internal/authz"
	"github.com/alanyoshida/hub_portal/internal/identity"
)

// Routes, served on the gateway's internal listener.
const (
	CheckPath       = "/_hub/authz/check"
	ListObjectsPath = "/_hub/authz/list-objects"
	WritePath       = "/_hub/authz/write"
)

// Limits per call. Writes stay within one OpenFGA request, so a call is
// applied entirely or not at all.
const (
	MaxChecks         = 50
	MaxWrites         = 100
	MaxContextual     = 100
	maxIDLength       = 256
	maxBodyBytes      = 1 << 20
	hubAdminAudience  = "hub-admin"
	credentialSchemes = "Bearer "
)

// InputError is a call the model cannot answer: an unknown type or relation,
// or a tuple the model does not allow.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// Engine evaluates and stores relations in a system's store. Implementations
// return *InputError for what the model refuses.
type Engine interface {
	Check(ctx context.Context, store string, checks, contextual []authz.Tuple, fresh bool) ([]bool, error)
	ListObjects(ctx context.Context, store, user, relation, typ string, contextual []authz.Tuple, fresh bool) ([]string, error)
	Write(ctx context.Context, store string, writes, deletes []authz.Tuple) error
}

// System is the caller's system as the backend knows it.
type System struct {
	ID    string
	Route string
	Store string
}

// Credential lookup outcomes.
var (
	// ErrUnknownCredential: missing, unknown or revoked.
	ErrUnknownCredential = errors.New("credencial desconhecida ou revogada")
	// ErrNotLive: the system is not approved or has no store.
	ErrNotLive = errors.New("sistema sem espaço de autorização")
)

// Backend says which system a call belongs to and keeps the groups each
// system uses.
type Backend interface {
	// SystemByRoute returns the live system for a token's audience, or
	// ErrNotLive.
	SystemByRoute(ctx context.Context, route string) (System, error)
	// SystemByCredential returns the live system owning the credential, or
	// ErrUnknownCredential or ErrNotLive.
	SystemByCredential(ctx context.Context, value string) (System, error)
	// GroupsInUse filters groups to those the system has written as subjects.
	GroupsInUse(ctx context.Context, systemID string, groups []string) ([]string, error)
	// RecordGroups remembers groups the system writes as subjects.
	RecordGroups(ctx context.Context, systemID string, groups []string) error
}

// Verifier checks an identity token issued for any system.
type Verifier interface {
	VerifyAny(ctx context.Context, raw string) (identity.Claims, error)
}

type Handler struct {
	Engine   Engine
	Backend  Backend
	Verifier Verifier
	Log      *slog.Logger
}

// Register adds the API routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+CheckPath, h.handleCheck)
	mux.HandleFunc("POST "+ListObjectsPath, h.handleListObjects)
	mux.HandleFunc("POST "+WritePath, h.handleWrite)
}

// Object is a record of one of the system's types.
type Object struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Subject is who gets the relation: a person (user), the members of a group
// (group with relation member) or a record of the system's types, optionally
// through one of its relations.
type Subject struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Relation string `json:"relation,omitempty"`
}

type checkRequest struct {
	Checks []struct {
		Relation string `json:"relation"`
		Object   Object `json:"object"`
	} `json:"checks"`
	Fresh bool `json:"fresh"`
}

type CheckResult struct {
	Allowed bool `json:"allowed"`
}

type listRequest struct {
	Type     string `json:"type"`
	Relation string `json:"relation"`
	Fresh    bool   `json:"fresh"`
}

// Relation is one tuple in a write call.
type Relation struct {
	Object   Object  `json:"object"`
	Relation string  `json:"relation"`
	Subject  Subject `json:"subject"`
}

type writeRequest struct {
	Writes  []Relation `json:"writes"`
	Deletes []Relation `json:"deletes"`
}

var name = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (h *Handler) log() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}

func (h *Handler) handleCheck(w http.ResponseWriter, r *http.Request) {
	claims, sys, ok := h.person(w, r)
	if !ok {
		return
	}
	var req checkRequest
	if !decode(w, r, &req) {
		return
	}
	if len(req.Checks) == 0 || len(req.Checks) > MaxChecks {
		writeError(w, http.StatusBadRequest, "pedido_invalido", fmt.Sprintf("Envie de 1 a %d checagens.", MaxChecks))
		return
	}
	user := authz.User(claims.Subject)
	checks := make([]authz.Tuple, 0, len(req.Checks))
	for i, c := range req.Checks {
		obj, err := objectID(c.Object)
		if err == nil {
			err = relationName(c.Relation)
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "pedido_invalido", fmt.Sprintf("Checagem %d: %v", i, err))
			return
		}
		checks = append(checks, authz.Tuple{User: user, Relation: c.Relation, Object: obj})
	}
	contextual, err := h.membership(r.Context(), sys, claims)
	if err != nil {
		h.internal(w, "ler grupos do sistema", err)
		return
	}
	allowed, err := h.Engine.Check(r.Context(), sys.Store, checks, contextual, req.Fresh)
	if h.engineError(w, "checar", err) {
		return
	}
	out := make([]CheckResult, len(allowed))
	for i, a := range allowed {
		out[i] = CheckResult{Allowed: a}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (h *Handler) handleListObjects(w http.ResponseWriter, r *http.Request) {
	claims, sys, ok := h.person(w, r)
	if !ok {
		return
	}
	var req listRequest
	if !decode(w, r, &req) {
		return
	}
	if err := ownType(req.Type); err != nil {
		writeError(w, http.StatusBadRequest, "pedido_invalido", err.Error())
		return
	}
	if err := relationName(req.Relation); err != nil {
		writeError(w, http.StatusBadRequest, "pedido_invalido", err.Error())
		return
	}
	contextual, err := h.membership(r.Context(), sys, claims)
	if err != nil {
		h.internal(w, "ler grupos do sistema", err)
		return
	}
	objs, err := h.Engine.ListObjects(r.Context(), sys.Store, authz.User(claims.Subject), req.Relation, req.Type, contextual, req.Fresh)
	if h.engineError(w, "listar", err) {
		return
	}
	ids := make([]string, 0, len(objs))
	for _, o := range objs {
		_, id, _ := strings.Cut(o, ":")
		ids = append(ids, authz.UnescapeID(id))
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": ids})
}

func (h *Handler) handleWrite(w http.ResponseWriter, r *http.Request) {
	value, ok := strings.CutPrefix(r.Header.Get("Authorization"), credentialSchemes)
	if !ok || value == "" {
		writeError(w, http.StatusUnauthorized, "credencial_invalida", "Envie a credencial de execução do sistema em Authorization: Bearer.")
		return
	}
	sys, err := h.Backend.SystemByCredential(r.Context(), value)
	switch {
	case errors.Is(err, ErrUnknownCredential):
		writeError(w, http.StatusUnauthorized, "credencial_invalida", "Credencial de execução ausente, desconhecida ou revogada.")
		return
	case errors.Is(err, ErrNotLive):
		writeNotLive(w)
		return
	case err != nil:
		h.internal(w, "conferir credencial", err)
		return
	}
	var req writeRequest
	if !decode(w, r, &req) {
		return
	}
	n := len(req.Writes) + len(req.Deletes)
	if n == 0 || n > MaxWrites {
		writeError(w, http.StatusBadRequest, "pedido_invalido", fmt.Sprintf("Envie de 1 a %d relações entre writes e deletes.", MaxWrites))
		return
	}
	var groups []string
	convert := func(list []Relation, kind string) ([]authz.Tuple, bool) {
		out := make([]authz.Tuple, 0, len(list))
		for i, rel := range list {
			t, group, err := tuple(rel)
			if err != nil {
				writeError(w, http.StatusBadRequest, "pedido_invalido", fmt.Sprintf("%s %d: %v", kind, i, err))
				return nil, false
			}
			if group != "" {
				groups = append(groups, group)
			}
			out = append(out, t)
		}
		return out, true
	}
	writes, ok := convert(req.Writes, "writes")
	if !ok {
		return
	}
	deletes, ok := convert(req.Deletes, "deletes")
	if !ok {
		return
	}
	// Groups are remembered before the write, so a check right after it
	// already sends them; an extra group never changes an answer.
	if len(groups) > 0 {
		if err := h.Backend.RecordGroups(r.Context(), sys.ID, groups); err != nil {
			h.internal(w, "guardar grupos do sistema", err)
			return
		}
	}
	if h.engineError(w, "gravar", h.Engine.Write(r.Context(), sys.Store, writes, deletes)) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"written": len(writes), "deleted": len(deletes)})
}

// person verifies the identity token and finds the system it was issued for.
func (h *Handler) person(w http.ResponseWriter, r *http.Request) (identity.Claims, System, bool) {
	raw := r.Header.Get(identity.Header)
	if raw == "" {
		writeError(w, http.StatusUnauthorized, "token_invalido", "Envie o token de identidade recebido do Hub no cabeçalho "+identity.Header+".")
		return identity.Claims{}, System{}, false
	}
	claims, err := h.Verifier.VerifyAny(r.Context(), raw)
	if errors.Is(err, identity.ErrInvalidToken) || (err == nil && (claims.Audience == hubAdminAudience || claims.Permissions == nil)) {
		writeError(w, http.StatusUnauthorized, "token_invalido", "Token de identidade ausente, expirado, adulterado ou que não foi emitido para um sistema.")
		return identity.Claims{}, System{}, false
	}
	if err != nil {
		h.internal(w, "verificar token", err)
		return identity.Claims{}, System{}, false
	}
	sys, err := h.Backend.SystemByRoute(r.Context(), claims.Audience)
	if errors.Is(err, ErrNotLive) {
		writeNotLive(w)
		return identity.Claims{}, System{}, false
	}
	if err != nil {
		h.internal(w, "achar sistema", err)
		return identity.Claims{}, System{}, false
	}
	return claims, sys, true
}

// membership turns the person's groups that the system uses into contextual
// tuples, within OpenFGA's limit.
func (h *Handler) membership(ctx context.Context, sys System, c identity.Claims) ([]authz.Tuple, error) {
	if len(c.Groups) == 0 {
		return nil, nil
	}
	groups, err := h.Backend.GroupsInUse(ctx, sys.ID, c.Groups)
	if err != nil {
		return nil, err
	}
	if len(groups) > MaxContextual {
		h.log().Warn("pessoa com mais grupos em uso do que o limite de tuplas contextuais", "sistema", sys.Route, "grupos", len(groups))
		groups = groups[:MaxContextual]
	}
	out := make([]authz.Tuple, 0, len(groups))
	for _, g := range groups {
		out = append(out, authz.Membership(c.Subject, g))
	}
	return out, nil
}

func ownType(t string) error {
	if !name.MatchString(t) {
		return fmt.Errorf("tipo %q inválido: use letras minúsculas, números e sublinhado", t)
	}
	if authz.IsHubType(t) {
		return fmt.Errorf("o tipo %s é do Hub: a API só trata dos tipos do próprio sistema", t)
	}
	return nil
}

func relationName(rel string) error {
	if !name.MatchString(rel) {
		return fmt.Errorf("relação %q inválida: use letras minúsculas, números e sublinhado", rel)
	}
	return nil
}

func validID(id string) error {
	if id == "" || len(id) > maxIDLength {
		return fmt.Errorf("id deve ter de 1 a %d bytes", maxIDLength)
	}
	return nil
}

func objectID(o Object) (string, error) {
	if err := ownType(o.Type); err != nil {
		return "", err
	}
	if err := validID(o.ID); err != nil {
		return "", err
	}
	return o.Type + ":" + authz.EscapeID(o.ID), nil
}

// ToTuple converts a relation as the API receives it into an OpenFGA tuple,
// with the same checks as a write call.
func ToTuple(rel Relation) (authz.Tuple, error) {
	t, _, err := tuple(rel)
	return t, err
}

// tuple converts one relation of a write call and reports the group it names
// as subject, if any.
func tuple(rel Relation) (authz.Tuple, string, error) {
	obj, err := objectID(rel.Object)
	if err != nil {
		return authz.Tuple{}, "", err
	}
	if err := relationName(rel.Relation); err != nil {
		return authz.Tuple{}, "", err
	}
	s := rel.Subject
	if err := validID(s.ID); err != nil {
		return authz.Tuple{}, "", fmt.Errorf("sujeito: %v", err)
	}
	t := authz.Tuple{Relation: rel.Relation, Object: obj}
	switch {
	case s.Type == "user":
		if s.Relation != "" {
			return authz.Tuple{}, "", errors.New("sujeito user não tem relação")
		}
		t.User = authz.User(s.ID)
		return t, "", nil
	case s.Type == "group":
		if s.Relation != "member" {
			return authz.Tuple{}, "", errors.New(`sujeito group precisa de "relation": "member" (os integrantes do grupo)`)
		}
		t.User = authz.Group(s.ID) + "#member"
		return t, s.ID, nil
	case s.Type == "role" || s.Type == "system":
		return authz.Tuple{}, "", fmt.Errorf("sujeito %s não é aceito: roles e acesso ao sistema são do Hub", s.Type)
	}
	if err := ownType(s.Type); err != nil {
		return authz.Tuple{}, "", fmt.Errorf("sujeito: %v", err)
	}
	t.User = s.Type + ":" + authz.EscapeID(s.ID)
	if s.Relation != "" {
		if err := relationName(s.Relation); err != nil {
			return authz.Tuple{}, "", fmt.Errorf("sujeito: %v", err)
		}
		t.User += "#" + s.Relation
	}
	return t, "", nil
}

// engineError writes the answer for an engine failure and reports whether
// there was one.
func (h *Handler) engineError(w http.ResponseWriter, what string, err error) bool {
	if err == nil {
		return false
	}
	var in *InputError
	if errors.As(err, &in) {
		writeError(w, http.StatusBadRequest, "fora_do_modelo", "O modelo de permissões do sistema não aceita o pedido: "+in.Msg)
		return true
	}
	h.log().Error("api de autorização: "+what, "erro", err)
	writeError(w, http.StatusBadGateway, "autorizacao_indisponivel", "O serviço de autorização não respondeu. Tente de novo.")
	return true
}

func (h *Handler) internal(w http.ResponseWriter, what string, err error) {
	h.log().Error("api de autorização: "+what, "erro", err)
	writeError(w, http.StatusInternalServerError, "erro_interno", "Erro interno do Hub.")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Corpo JSON inválido: "+err.Error())
		return false
	}
	return true
}

func writeNotLive(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "sistema_indisponivel", "O sistema não está aprovado ou ainda não tem espaço de autorização.")
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "mensagem": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
