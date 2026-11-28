package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/alanyoshida/hub_portal/internal/audit"
)

type registrationRequest struct {
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	Route           string  `json:"route"`
	InternalAddress string  `json:"internal_address"`
	Image           *string `json:"image"`
}

var (
	errRouteTaken     = errors.New("rota em uso")
	errOtherSystem    = errors.New("chave ligada a outro sistema")
	errNothingChanged = errors.New("nada mudou")
)

// handleRegister creates a pending system on a key's first use, and updates
// the key's system afterwards. The route identifies the system and never
// changes through this API.
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*maxImageBytes)
	var req registrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corpo_invalido", "Envie um JSON com name, description, route, internal_address e, se quiser, image em base64.")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.Route = strings.TrimSpace(req.Route)
	req.InternalAddress = strings.TrimSpace(req.InternalAddress)

	fields := map[string]string{}
	if msg := validateName(req.Name); msg != "" {
		fields["name"] = msg
	}
	if msg := validateDescription(req.Description); msg != "" {
		fields["description"] = msg
	}
	if msg := validateRoute(req.Route); msg != "" {
		fields["route"] = msg
	}
	if msg := s.validateInternalAddress(req.InternalAddress); msg != "" {
		fields["internal_address"] = msg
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

	holder := keyHolderFrom(r.Context())
	var (
		result  system
		created bool
	)
	err := s.change(r.Context(), func(tx pgx.Tx) (audit.Entry, error) {
		// Lock the key so two concurrent first registrations cannot both link it.
		var linked *string
		if err := tx.QueryRow(r.Context(), `SELECT system_id FROM registration_keys WHERE id = $1 FOR UPDATE`, holder.ID).Scan(&linked); err != nil {
			return audit.Entry{}, err
		}
		if linked == nil {
			created = true
			return s.registerNew(r, tx, holder, req, img, &result)
		}
		return s.updateRegistered(r, tx, holder, *linked, req, img, &result)
	})
	switch {
	case errors.Is(err, errNothingChanged):
		writeJSON(w, http.StatusOK, result)
	case errors.Is(err, errRouteTaken):
		writeError(w, http.StatusConflict, "rota_em_uso", "A rota já é usada por outro sistema.")
	case errors.Is(err, errOtherSystem):
		writeError(w, http.StatusForbidden, "chave_de_outro_sistema", "Esta chave pertence a outro sistema; a rota não pode ser trocada pelo pipeline.")
	case err != nil:
		s.internalError(w, "registrar sistema", err)
	case created:
		writeJSON(w, http.StatusCreated, result)
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

func (s *Server) registerNew(r *http.Request, tx pgx.Tx, holder keyHolder, req registrationRequest, img *cardImage, out *system) (audit.Entry, error) {
	ctx := r.Context()
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO systems (name, description, route, internal_address) VALUES ($1, $2, $3, $4) RETURNING id`,
		req.Name, req.Description, req.Route, req.InternalAddress).Scan(&id)
	if isUniqueViolation(err) {
		return audit.Entry{}, errRouteTaken
	}
	if err != nil {
		return audit.Entry{}, err
	}
	if img != nil {
		if err := saveImage(ctx, tx, id, img); err != nil {
			return audit.Entry{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE registration_keys SET system_id = $1 WHERE id = $2`, id, holder.ID); err != nil {
		return audit.Entry{}, err
	}
	if *out, err = getSystem(ctx, tx, id, false); err != nil {
		return audit.Entry{}, err
	}
	return audit.Entry{
		Actor: holder.actor(), Action: "registrar", TargetKind: "sistema", TargetID: id, SystemID: id,
		After: out.auditView(),
	}, nil
}

func (s *Server) updateRegistered(r *http.Request, tx pgx.Tx, holder keyHolder, systemID string, req registrationRequest, img *cardImage, out *system) (audit.Entry, error) {
	ctx := r.Context()
	before, err := getSystem(ctx, tx, systemID, true)
	if err != nil {
		return audit.Entry{}, err
	}
	if before.Route != req.Route {
		return audit.Entry{}, errOtherSystem
	}
	newImage := false
	if img != nil {
		if newImage, err = imageChanged(ctx, tx, systemID, img); err != nil {
			return audit.Entry{}, err
		}
	}
	if before.Name == req.Name && before.Description == req.Description && before.InternalAddress == req.InternalAddress && !newImage {
		*out = before
		return audit.Entry{}, errNothingChanged
	}

	if _, err := tx.Exec(ctx, `
		UPDATE systems SET name = $2, description = $3, internal_address = $4, updated_at = now() WHERE id = $1`,
		systemID, req.Name, req.Description, req.InternalAddress); err != nil {
		return audit.Entry{}, err
	}
	if newImage {
		if err := saveImage(ctx, tx, systemID, img); err != nil {
			return audit.Entry{}, err
		}
	}
	if *out, err = getSystem(ctx, tx, systemID, false); err != nil {
		return audit.Entry{}, err
	}
	after := out.auditView()
	if newImage {
		after["image_replaced"] = true
	}
	return audit.Entry{
		Actor: holder.actor(), Action: "atualizar_registro", TargetKind: "sistema", TargetID: systemID, SystemID: systemID,
		Before: before.auditView(), After: after,
	}, nil
}
