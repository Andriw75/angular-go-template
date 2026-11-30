package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
	"back/domain/outputs"
)

type BusHandler struct {
	deps *Dependencies
}

func NewBusHandler(deps *Dependencies) *BusHandler {
	return &BusHandler{deps: deps}
}

func parseBusFilters(r *http.Request) domain.BusFilters {
	q := r.URL.Query()
	f := domain.BusFilters{
		Q:    strings.TrimSpace(q.Get("q")),
		Tipo: strings.TrimSpace(q.Get("tipo")),
	}
	if s := q.Get("activo"); s != "" {
		v, err := strconv.ParseBool(s)
		if err == nil {
			f.Activo = &v
		}
	}
	return f
}

func (h *BusHandler) Count(w http.ResponseWriter, r *http.Request) {
	filters := parseBusFilters(r)
	count, err := h.deps.BusStore.Count(r.Context(), filters)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *BusHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 10
	}

	buses, hasMore, err := h.deps.BusStore.List(r.Context(), offset, limit, parseBusFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]outputs.BusResponse, 0, len(buses))
	for i := range buses {
		data = append(data, outputs.ToBusResponse(&buses[i]))
	}
	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.BusResponse]{
		Data:    data,
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *BusHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	bus, err := h.deps.BusStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, outputs.ToBusResponse(bus))
}

func (h *BusHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.BusInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	input.Placa = strings.ToUpper(strings.TrimSpace(input.Placa))
	input.Tipo = strings.ToUpper(strings.TrimSpace(input.Tipo))

	if strings.TrimSpace(input.Placa) == "" || strings.TrimSpace(input.Nombre) == "" {
		writeError(w, r, domain.Validation("placa y nombre son obligatorios"))
		return
	}

	fechaCompra, err := time.Parse("2006-01-02", input.FechaCompra)
	if err != nil {
		writeError(w, r, domain.Validation("invalid fecha_compra, use YYYY-MM-DD"))
		return
	}

	var ultimoMantenimiento *time.Time
	if input.UltimoMantenimiento != nil {
		t, err := time.Parse("2006-01-02", *input.UltimoMantenimiento)
		if err != nil {
			writeError(w, r, domain.Validation("invalid ultimo_mantenimiento, use YYYY-MM-DD"))
			return
		}
		ultimoMantenimiento = &t
	}

	bus := domain.Bus{
		Placa:               input.Placa,
		Nombre:              input.Nombre,
		Marca:               input.Marca,
		Modelo:              input.Modelo,
		Anio:                input.Anio,
		Capacidad:           input.Capacidad,
		Tipo:                input.Tipo,
		Activo:              input.Activo,
		FechaCompra:         fechaCompra,
		UltimoMantenimiento: ultimoMantenimiento,
		Precio:              input.Precio,
		Peso:                input.Peso,
		Color:               input.Color,
		Descripcion:         input.Descripcion,
	}
	if err := validateBus(bus); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	created, err := h.deps.BusStore.Create(r.Context(), bus)
	if err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, outputs.ToBusResponse(&created))
}

func (h *BusHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var input inputs.BusUpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := h.deps.BusStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	if input.Placa != nil {
		existing.Placa = *input.Placa
	}
	if input.Nombre != nil {
		existing.Nombre = *input.Nombre
	}
	if input.Marca != nil {
		existing.Marca = *input.Marca
	}
	if input.Modelo != nil {
		existing.Modelo = *input.Modelo
	}
	if input.Anio != nil {
		existing.Anio = *input.Anio
	}
	if input.Capacidad != nil {
		existing.Capacidad = *input.Capacidad
	}
	if input.Tipo != nil {
		existing.Tipo = *input.Tipo
	}
	if input.Activo != nil {
		existing.Activo = *input.Activo
	}
	if input.Precio != nil {
		existing.Precio = *input.Precio
	}
	if input.Peso != nil {
		existing.Peso = *input.Peso
	}
	if input.Color != nil {
		existing.Color = *input.Color
	}
	if input.Descripcion != nil {
		existing.Descripcion = *input.Descripcion
	}
	if input.FechaCompra != nil {
		fechaCompra, err := time.Parse("2006-01-02", *input.FechaCompra)
		if err != nil {
			writeError(w, r, domain.Validation("invalid fecha_compra, use YYYY-MM-DD"))
			return
		}
		existing.FechaCompra = fechaCompra
	}
	// Permite limpiar ultimo_mantenimiento enviando null.
	if input.UltimoMantenimiento != nil {
		if *input.UltimoMantenimiento == nil {
			existing.UltimoMantenimiento = nil
		} else {
			t, err := time.Parse("2006-01-02", **input.UltimoMantenimiento)
			if err != nil {
				writeError(w, r, domain.Validation("invalid ultimo_mantenimiento, use YYYY-MM-DD"))
				return
			}
			existing.UltimoMantenimiento = &t
		}
	}

	existing.Placa = strings.ToUpper(strings.TrimSpace(existing.Placa))
	existing.Tipo = strings.ToUpper(strings.TrimSpace(existing.Tipo))
	if err := validateBus(*existing); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	if err := h.deps.BusStore.Update(r.Context(), id, *existing); err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, outputs.ToBusResponse(existing))
}

func (h *BusHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.deps.BusStore.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "bus deleted"})
}
