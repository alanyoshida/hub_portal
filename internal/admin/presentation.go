package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

var errForbidden = errors.New("sem permissão")

// loadManaged returns the system if the person may manage its presentation:
// admins manage any system, owners only the ones their group owns. Everyone
// else gets a 403, and a missing system a 404.
func (s *Server) loadManaged(w http.ResponseWriter, r *http.Request) (system, profile, bool) {
	p := s.profileOf(r.Context())
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return system{}, p, false
	}
	sys, err := getSystem(r.Context(), s.pool, id, false)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "nao_encontrado", "Sistema não encontrado.")
		return system{}, p, false
	}
	if err != nil {
		s.internalError(w, "ler sistema", err)
		return system{}, p, false
	}
	if !p.IsAdmin && !sys.ownedBy(p.Groups) {
		writeForbidden(w)
		return system{}, p, false
	}
	return sys, p, true
}

func (s *Server) handleGetSystem(w http.ResponseWriter, r *http.Request) {
	if sys, _, ok := s.loadManaged(w, r); ok {
		writeJSON(w, http.StatusOK, sys)
	}
}

type presentationRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Image       *string `json:"image"`
	// Present only to detect attempts to change them here.
	Route           *string `json:"route"`
	InternalAddress *string `json:"internal_address"`
}

func (s *Server) handleEditPresentation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*maxImageBytes)
	before, p, ok := s.loadManaged(w, r)
	if !ok {
		return
	}
	var req presentationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com name, description ou image.")
		return
	}
	if req.Route != nil || req.InternalAddress != nil {
		if !p.IsAdmin {
			writeError(w, http.StatusForbidden, "campo_protegido", "Rota e endereço interno não podem ser alterados pelo dono.")
		} else {
			writeError(w, http.StatusBadRequest, "campo_protegido", "Rota e endereço interno não são alterados por esta operação.")
		}
		return
	}

	fields := map[string]string{}
	if req.Name != nil {
		*req.Name = strings.TrimSpace(*req.Name)
		if msg := validateName(*req.Name); msg != "" {
			fields["name"] = msg
		}
	}
	if req.Description != nil {
		*req.Description = strings.TrimSpace(*req.Description)
		if msg := validateDescription(*req.Description); msg != "" {
			fields["description"] = msg
		}
	}
	var img *cardImage
	if req.Image != nil {
		var msg string
		if img, msg = decodeImage(*req.Image); msg != "" {
			fields["image"] = msg
		}
	}
	if len(fields) > 0 {
		writeFieldErrors(w, fields)
		return
	}

	var after system
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		cur, err := getSystem(r.Context(), tx, before.ID, true)
		if err != nil {
			return audit.Entry{}, err
		}
		if !p.IsAdmin && !cur.ownedBy(p.Groups) {
			return audit.Entry{}, errForbidden
		}
		name, desc := cur.Name, cur.Description
		if req.Name != nil {
			name = *req.Name
		}
		if req.Description != nil {
			desc = *req.Description
		}
		if _, err := tx.Exec(r.Context(), `UPDATE systems SET name = $2, description = $3, updated_at = now() WHERE id = $1`, cur.ID, name, desc); err != nil {
			return audit.Entry{}, err
		}
		if img != nil {
			if err := saveImage(r.Context(), tx, cur.ID, img); err != nil {
				return audit.Entry{}, err
			}
		}
		if after, err = getSystem(r.Context(), tx, cur.ID, false); err != nil {
			return audit.Entry{}, err
		}
		v := after.auditView()
		if img != nil {
			v["image_replaced"] = true
		}
		return audit.Entry{
			Actor: personActor(p), Action: "editar_apresentacao", TargetKind: "sistema", TargetID: cur.ID, SystemID: cur.ID,
			Before: cur.auditView(), After: v,
		}, nil
	})
	switch {
	case errors.Is(err, errForbidden):
		writeForbidden(w)
	case err != nil:
		s.internalError(w, "editar apresentação", err)
	default:
		writeJSON(w, http.StatusOK, after)
	}
}

// handleImage serves a system's card image to whoever can see the system.
func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	sys, err := getSystem(r.Context(), s.pool, r.PathValue("id"), false)
	if err != nil || !sys.HasImage || !s.canSeeImage(r, sys) {
		http.NotFound(w, r)
		return
	}
	var (
		ct   string
		data []byte
	)
	if err := s.pool.QueryRow(r.Context(), `SELECT content_type, data FROM system_images WHERE system_id = $1`, sys.ID).Scan(&ct, &data); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(data)
}

func (s *Server) canSeeImage(r *http.Request, sys system) bool {
	p := s.profileOf(r.Context())
	return p.IsAdmin || sys.ownedBy(p.Groups)
}
