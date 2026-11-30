package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
	"back/domain/outputs"
	"back/services"
)

type MensajeHandler struct {
	deps *Dependencies
}

func NewMensajeHandler(deps *Dependencies) *MensajeHandler {
	return &MensajeHandler{deps: deps}
}

func (h *MensajeHandler) broadcast(eventType string, data any) {
	h.deps.SSEHub.Broadcast("mensajes_pendientes", "activos", SSEEvent{
		Module: "mensajes_pendientes",
		Name:   "activos",
		Type:   eventType,
		Data:   data,
	})
}

func (h *MensajeHandler) List(w http.ResponseWriter, r *http.Request) {
	activos := h.deps.ActivosStore.GetAll()
	result := make([]outputs.MensajeResponse, 0, len(activos))
	for i := range activos {
		result = append(result, outputs.ToMensajeResponse(&activos[i]))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *MensajeHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if m, ok := h.deps.ActivosStore.GetByID(id); ok {
		writeJSON(w, http.StatusOK, outputs.ToMensajeResponse(&m))
		return
	}

	m, err := h.deps.MensajeStore.FindByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToMensajeResponse(m))
}

func (h *MensajeHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.MensajeInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if input.Telefono == "" || input.HoraDesactivacion == "" {
		writeJSONError(w, http.StatusBadRequest, "telefono and hora_desactivacion are required")
		return
	}

	now := time.Now()
	if _, err := validateMensaje(input, now); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	created, err := h.deps.MensajeStore.Create(r.Context(), input, now)
	if err != nil {
		writeError(w, r, err)
		return
	}

	h.deps.ActivosStore.Set(created)

	resp := outputs.ToMensajeResponse(&created)
	h.broadcast("create", resp)
	writeJSON(w, http.StatusCreated, resp)
}

func (h *MensajeHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var input inputs.MensajeUpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	claims := GetClaims(r.Context())
	username := ""
	if claims != nil {
		username = claims.Username
	}

	if input.UsuarioAcargo != nil && *input.UsuarioAcargo != "" {
		if err := services.OptionalText("usuario_acargo", *input.UsuarioAcargo, services.MaxShortText); err != nil {
			writeError(w, r, domain.Validation(err.Error()))
			return
		}
	}

	now := time.Now()
	updated, err := h.deps.MensajeStore.Update(r.Context(), id, input, now, username)
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := outputs.ToMensajeResponse(&updated)

	if updated.Estado == "finalizado" {
		h.deps.ActivosStore.Delete(id)
		h.broadcast("delete", map[string]int64{"id": id})
	} else {
		h.deps.ActivosStore.Set(updated)
		h.broadcast("update", resp)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *MensajeHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.deps.MensajeStore.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}

	h.deps.ActivosStore.Delete(id)
	h.broadcast("delete", map[string]int64{"id": id})
	writeJSON(w, http.StatusOK, map[string]string{"message": "deleted"})
}

func (h *MensajeHandler) ListPasadas(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 10
	}

	pasadas, hasMore, err := h.deps.MensajeStore.ListPasadas(r.Context(), offset, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result := make([]outputs.MensajeResponse, 0, len(pasadas))
	for i := range pasadas {
		result = append(result, outputs.ToMensajeResponse(&pasadas[i]))
	}

	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.MensajeResponse]{
		Data:    result,
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *MensajeHandler) CountPasadas(w http.ResponseWriter, r *http.Request) {
	count, err := h.deps.MensajeStore.CountPasadas(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, count)
}
