package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
	"back/domain/outputs"
	"back/services"
)

type VentaHandler struct {
	deps *Dependencies
}

func NewVentaHandler(deps *Dependencies) *VentaHandler {
	return &VentaHandler{deps: deps}
}

func parseVentaFilters(r *http.Request) domain.VentaFilters {
	q := r.URL.Query()
	return domain.VentaFilters{
		Q:      strings.TrimSpace(q.Get("q")),
		Serie:  strings.TrimSpace(q.Get("serie")),
		Estado: strings.TrimSpace(q.Get("estado")),
		Desde:  strings.TrimSpace(q.Get("desde")),
		Hasta:  strings.TrimSpace(q.Get("hasta")),
	}
}

func (h *VentaHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 1000 {
		limit = 20
	}

	ventas, hasMore, err := h.deps.VentaStore.List(r.Context(), offset, limit, parseVentaFilters(r))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "error al listar ventas")
		return
	}
	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.VentaResponse]{
		Data:    outputs.ToVentaResponses(ventas),
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *VentaHandler) Count(w http.ResponseWriter, r *http.Request) {
	count, err := h.deps.VentaStore.Count(r.Context(), parseVentaFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *VentaHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	venta, err := h.deps.VentaStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToVentaResponse(venta))
}

func (h *VentaHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.VentaInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	serie, err := services.NormalizeSerie(input.Serie, "FAC")
	if err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	input.Serie = serie
	input.Moneda = strings.ToUpper(strings.TrimSpace(input.Moneda))
	if input.Moneda == "" {
		input.Moneda = "PEN"
	}
	if err := validateVenta(input); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	if err := validateVentaProductos(r.Context(), h.deps.ProductoStore, input.Items); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	claims := GetClaims(r.Context())
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}

	venta, err := h.deps.VentaStore.Create(r.Context(), input, userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, outputs.ToVentaResponse(&venta))
}

func (h *VentaHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var input inputs.VentaInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	serie, err := services.NormalizeSerie(input.Serie, "FAC")
	if err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	input.Serie = serie
	input.Moneda = strings.ToUpper(strings.TrimSpace(input.Moneda))
	if input.Moneda == "" {
		input.Moneda = "PEN"
	}
	if err := validateVenta(input); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	if err := validateVentaProductos(r.Context(), h.deps.ProductoStore, input.Items); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	venta, err := h.deps.VentaStore.Update(r.Context(), id, input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToVentaResponse(&venta))
}

func (h *VentaHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.deps.VentaStore.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "venta deleted"})
}

func (h *VentaHandler) Emit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	venta, err := h.deps.VentaStore.Emit(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToVentaResponse(&venta))
}

func (h *VentaHandler) Annul(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Motivo string `json:"motivo"`
	}
	_ = decodeJSON(r, &body)

	claims := GetClaims(r.Context())
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}

	venta, err := h.deps.VentaStore.Annul(r.Context(), id, body.Motivo, userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToVentaResponse(&venta))
}
