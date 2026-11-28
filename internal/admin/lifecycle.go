package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

var errWrongState = errors.New("estado não permite a operação")

// transition applies an admin decision to a system that must currently be in
// one of the from states. apply makes the change inside the transaction.
func (s *Server) transition(w http.ResponseWriter, r *http.Request, action string, from []string, apply func(tx pgx.Tx, u *undo, id string) error) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return
	}
	p := s.profileOf(r.Context())
	var after system
	err := s.changeFGA(r.Context(), func(tx pgx.Tx, u *undo) (audit.Entry, error) {
		before, err := getSystem(r.Context(), tx, id, true)
		if err != nil {
			return audit.Entry{}, err
		}
		allowed := false
		for _, st := range from {
			allowed = allowed || before.Status == st
		}
		if !allowed {
			return audit.Entry{}, errWrongState
		}
		if err := apply(tx, u, id); err != nil {
			return audit.Entry{}, err
		}
		if after, err = getSystem(r.Context(), tx, id, false); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{
			Actor: personActor(p), Action: action, TargetKind: "sistema", TargetID: id, SystemID: id,
			Before: before.auditView(), After: after.auditView(),
		}, nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
	case errors.Is(err, errWrongState):
		writeError(w, http.StatusConflict, "estado_invalido", "O estado atual do sistema não permite esta operação.")
	case err != nil:
		s.internalError(w, action, err)
	default:
		writeJSON(w, http.StatusOK, after)
	}
}

// readOwnerGroup decodes {"owner_group": "..."} and reports a 400 itself.
func readOwnerGroup(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		OwnerGroup string `json:"owner_group"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo owner_group.")
		return "", false
	}
	g := normalizeGroup(body.OwnerGroup)
	if msg := validateOwnerGroup(g); msg != "" {
		writeFieldErrors(w, map[string]string{"owner_group": msg})
		return "", false
	}
	return g, true
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	group, ok := readOwnerGroup(w, r)
	if !ok {
		return
	}
	s.transition(w, r, "aprovar", []string{statusPending}, func(tx pgx.Tx, u *undo, id string) error {
		if _, err := tx.Exec(r.Context(), `UPDATE systems SET status = 'approved', owner_group = $2, updated_at = now() WHERE id = $1`, id, group); err != nil {
			return err
		}
		sys, err := getSystem(r.Context(), tx, id, false)
		if err != nil {
			return err
		}
		_, err = s.ensureStore(r.Context(), tx, u, sys)
		return err
	})
}

func (s *Server) handleRefuse(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com o campo reason.")
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		writeFieldErrors(w, map[string]string{"reason": "Informe o motivo da recusa, com até 500 caracteres."})
		return
	}
	s.transition(w, r, "recusar", []string{statusPending}, func(tx pgx.Tx, u *undo, id string) error {
		if _, err := tx.Exec(r.Context(), `UPDATE systems SET status = 'refused', refusal_reason = $2, updated_at = now() WHERE id = $1`, id, reason); err != nil {
			return err
		}
		// The key goes back to having no system, so the team can fix the data
		// and register again with it.
		_, err := tx.Exec(r.Context(), `UPDATE registration_keys SET system_id = NULL WHERE system_id = $1`, id)
		return err
	})
}

func (s *Server) handleDisable(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, "desativar", []string{statusApproved}, func(tx pgx.Tx, u *undo, id string) error {
		_, err := tx.Exec(r.Context(), `UPDATE systems SET status = 'disabled', updated_at = now() WHERE id = $1`, id)
		return err
	})
}

func (s *Server) handleEnable(w http.ResponseWriter, r *http.Request) {
	s.transition(w, r, "reativar", []string{statusDisabled}, func(tx pgx.Tx, u *undo, id string) error {
		_, err := tx.Exec(r.Context(), `UPDATE systems SET status = 'approved', updated_at = now() WHERE id = $1`, id)
		return err
	})
}

func (s *Server) handleChangeOwner(w http.ResponseWriter, r *http.Request) {
	group, ok := readOwnerGroup(w, r)
	if !ok {
		return
	}
	s.transition(w, r, "trocar_dono", []string{statusApproved, statusDisabled}, func(tx pgx.Tx, u *undo, id string) error {
		_, err := tx.Exec(r.Context(), `UPDATE systems SET owner_group = $2, updated_at = now() WHERE id = $1`, id, group)
		return err
	})
}

func (s *Server) handleListSystems(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	var (
		list []system
		err  error
	)
	switch status {
	case "":
		list, err = listSystems(r.Context(), s.pool, "true")
	case statusPending, statusApproved, statusRefused, statusDisabled:
		list, err = listSystems(r.Context(), s.pool, "s.status = $1", status)
	default:
		writeError(w, http.StatusBadRequest, "estado_invalido", "Filtre por pending, approved, refused ou disabled.")
		return
	}
	if err != nil {
		s.internalError(w, "listar sistemas", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"systems": list})
}
