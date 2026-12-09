package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// Paths.
const (
	ListPath    = "/api/notifications"
	StreamPath  = "/api/notifications/stream"
	ReadAllPath = "/api/notifications/read-all"
	// SendPath is where systems send, on the Hub's internal address.
	SendPath = "/_hub/notifications"
)

// Stream timing.
var (
	Heartbeat  = 25 * time.Second
	StreamLife = 10 * time.Minute
)

// PersonAPI serves a person her notifications. Viewer says who is asking;
// it is called again on each change, so access changes count.
type PersonAPI struct {
	Store  Store
	Viewer func(r *http.Request) (Viewer, error)
	// URL gives the full address of a notification's link.
	URL func(Notification) string
}

// Register adds the person's routes to mux.
func (a *PersonAPI) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ListPath, a.handleList)
	mux.HandleFunc("GET "+StreamPath, a.handleStream)
	mux.HandleFunc("POST "+ReadAllPath, a.handleReadAll)
	mux.HandleFunc("POST "+ListPath+"/{id}/read", a.handleRead)
}

func (a *PersonAPI) viewer(w http.ResponseWriter, r *http.Request) (Viewer, bool) {
	v, err := a.Viewer(r)
	if err != nil {
		internal(w, "identificar a pessoa", err)
		return Viewer{}, false
	}
	return v, true
}

func (a *PersonAPI) handleList(w http.ResponseWriter, r *http.Request) {
	v, ok := a.viewer(w, r)
	if !ok {
		return
	}
	list, err := a.Store.List(r.Context(), v, 50)
	if err != nil {
		internal(w, "listar notificações", err)
		return
	}
	st, err := a.Store.State(r.Context(), v)
	if err != nil {
		internal(w, "contar notificações", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": WithURL(list, a.URL), "unread": st.Unread})
}

func (a *PersonAPI) handleRead(w http.ResponseWriter, r *http.Request) {
	v, ok := a.viewer(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "nao_encontrada", "Notificação não encontrada.")
		return
	}
	found, err := a.Store.MarkRead(r.Context(), v, id)
	if err != nil {
		internal(w, "marcar notificação", err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "nao_encontrada", "Notificação não encontrada.")
		return
	}
	a.writeState(w, r, v)
}

func (a *PersonAPI) handleReadAll(w http.ResponseWriter, r *http.Request) {
	v, ok := a.viewer(w, r)
	if !ok {
		return
	}
	if err := a.Store.MarkAllRead(r.Context(), v); err != nil {
		internal(w, "marcar notificações", err)
		return
	}
	a.writeState(w, r, v)
}

func (a *PersonAPI) writeState(w http.ResponseWriter, r *http.Request, v Viewer) {
	st, err := a.state(r.Context(), v)
	if err != nil {
		internal(w, "ler notificações", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *PersonAPI) state(ctx context.Context, v Viewer) (any, error) {
	st, err := a.Store.State(ctx, v)
	st.Recent, st.Urgent = WithURL(st.Recent, a.URL), WithURL(st.Urgent, a.URL)
	return st, err
}

// handleStream keeps a Server-Sent Events stream with the person's state:
// once on open, then after every change she can see.
func (a *PersonAPI) handleStream(w http.ResponseWriter, r *http.Request) {
	stream(w, r, a.Store, func() (Viewer, error) { return a.Viewer(r) }, a.state)
}

// stream sends state(viewer) as a Server-Sent Event once on open, then after
// every change the viewer can see. viewer is asked again on each new
// notification, so access changes count.
func stream(w http.ResponseWriter, r *http.Request, store Store, viewer func() (Viewer, error), state func(context.Context, Viewer) (any, error)) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		internal(w, "abrir fluxo", errors.New("sem suporte a flush"))
		return
	}
	v, err := viewer()
	if err != nil {
		internal(w, "identificar a pessoa", err)
		return
	}
	events, stop := store.Broker().Subscribe()
	defer stop()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")

	ctx := r.Context()
	send := func() bool {
		st, err := state(ctx, v)
		if err != nil {
			slog.Error("notificações: ler estado", "erro", err)
			return false
		}
		data, _ := json.Marshal(st)
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	beat := time.NewTicker(Heartbeat)
	defer beat.Stop()
	end := time.NewTimer(StreamLife)
	defer end.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-end.C:
			return
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case e, open := <-events:
			if !open {
				return
			}
			refresh := false
			switch e.Type {
			case EventResync:
				refresh = true
			case EventRead:
				refresh = e.Subject == v.Subject
			case EventNew:
				if nv, err := viewer(); err == nil {
					v = nv
				}
				refresh, _ = store.Visible(ctx, v, e.ID)
			}
			if refresh && !send() {
				return
			}
		}
	}
}

// Auth errors for SystemSend.
var (
	ErrUnauthorized = errors.New("credencial ausente, desconhecida ou revogada")
	ErrNotLive      = errors.New("sistema não aprovado")
)

// SystemSend serves the systems' send route. auth turns the request into the
// sending system, or ErrUnauthorized or ErrNotLive.
func SystemSend(store Store, auth func(r *http.Request) (Sender, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		from, err := auth(r)
		switch {
		case errors.Is(err, ErrUnauthorized):
			writeError(w, http.StatusUnauthorized, "credencial_invalida", "Credencial de execução ausente, desconhecida ou revogada.")
			return
		case errors.Is(err, ErrNotLive):
			writeError(w, http.StatusConflict, "sistema_indisponivel", "O sistema não está aprovado.")
			return
		case err != nil:
			internal(w, "conferir credencial", err)
			return
		}
		var d Draft
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&d); err != nil {
			writeError(w, http.StatusBadRequest, "corpo_invalido", "Corpo JSON inválido: "+err.Error())
			return
		}
		if errs := d.Normalize(from); len(errs) > 0 {
			WriteFieldErrors(w, errs)
			return
		}
		n, err := store.Insert(r.Context(), from, d)
		if err != nil {
			internal(w, "gravar notificação", err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": n.ID})
	}
}

// WriteFieldErrors answers 400 with the bad fields, as the Hub's APIs do.
func WriteFieldErrors(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": "dados_invalidos", "mensagem": "Corrija os campos indicados.", "campos": fields})
}

func internal(w http.ResponseWriter, what string, err error) {
	slog.Error("notificações: "+what, "erro", err)
	writeError(w, http.StatusInternalServerError, "erro_interno", "Erro interno do Hub.")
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
