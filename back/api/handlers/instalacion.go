package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
)

type InstalacionHandler struct {
	deps *Dependencies
}

func NewInstalacionHandler(deps *Dependencies) *InstalacionHandler {
	return &InstalacionHandler{deps: deps}
}

func (h *InstalacionHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.deps.InstalacionStore.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.Instalacion{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *InstalacionHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.InstalacionInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if input.Tipo == "" || input.Nombre == "" {
		writeError(w, r, domain.Validation("tipo and nombre are required"))
		return
	}
	if input.Estado == "" {
		input.Estado = "PENDIENTE_INSTALACION"
	}
	if input.Direccion == "" {
		input.Direccion = "Sin dirección"
	}
	if input.Zona == "" {
		input.Zona = "CENTRO"
	}
	if input.FechaInstalacion == "" {
		input.FechaInstalacion = time.Now().Format("2006-01-02")
	}
	// Sin serial no es bloqueante: se asigna uno automático.
	if input.Serial == "" {
		input.Serial = "SN-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	input.Tipo = strings.ToUpper(strings.TrimSpace(input.Tipo))
	input.Estado = strings.ToUpper(strings.TrimSpace(input.Estado))
	input.Zona = strings.ToUpper(strings.TrimSpace(input.Zona))
	input.Serial = strings.ToUpper(strings.TrimSpace(input.Serial))

	inst := domain.Instalacion{
		Tipo:             input.Tipo,
		Nombre:           input.Nombre,
		Estado:           input.Estado,
		Lat:              input.Lat,
		Lng:              input.Lng,
		Direccion:        input.Direccion,
		Zona:             input.Zona,
		FechaInstalacion: input.FechaInstalacion,
		Serial:           input.Serial,
		Descripcion:      input.Descripcion,
		Fabricante:       input.Fabricante,
		Modelo:           input.Modelo,
		Instalador:       input.Instalador,
		Proveedor:        input.Proveedor,
		UltimaConexion:   input.UltimaConexion,
		Firmware:         input.Firmware,
		IP:               input.IP,
		MAC:              input.MAC,
		Resolucion:       input.Resolucion,
		Contenido:        input.Contenido,
		Senal:            input.Senal,
		Bateria:          input.Bateria,
		Potencia:         input.Potencia,
		Contacto:         input.Contacto,
	}
	if err := validateInstalacion(inst); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	created, err := h.deps.InstalacionStore.Create(r.Context(), inst)
	if err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (h *InstalacionHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var input inputs.InstalacionUpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := h.deps.InstalacionStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	if input.Tipo != nil {
		existing.Tipo = *input.Tipo
	}
	if input.Nombre != nil {
		existing.Nombre = *input.Nombre
	}
	if input.Estado != nil {
		existing.Estado = *input.Estado
	}
	if input.Lat != nil {
		existing.Lat = *input.Lat
	}
	if input.Lng != nil {
		existing.Lng = *input.Lng
	}
	if input.Direccion != nil {
		existing.Direccion = *input.Direccion
	}
	if input.Zona != nil {
		existing.Zona = *input.Zona
	}
	if input.FechaInstalacion != nil {
		existing.FechaInstalacion = *input.FechaInstalacion
	}
	if input.Serial != nil {
		existing.Serial = *input.Serial
	}
	applyOptionalString(&existing.Descripcion, input.Descripcion)
	applyOptionalString(&existing.Fabricante, input.Fabricante)
	applyOptionalString(&existing.Modelo, input.Modelo)
	applyOptionalString(&existing.Instalador, input.Instalador)
	applyOptionalString(&existing.Proveedor, input.Proveedor)
	applyOptionalString(&existing.Firmware, input.Firmware)
	applyOptionalString(&existing.IP, input.IP)
	applyOptionalString(&existing.MAC, input.MAC)
	applyOptionalString(&existing.Resolucion, input.Resolucion)
	applyOptionalString(&existing.Contenido, input.Contenido)
	applyOptionalNumber(&existing.Senal, input.Senal)
	applyOptionalNumber(&existing.Bateria, input.Bateria)
	applyOptionalNumber(&existing.Potencia, input.Potencia)
	applyOptionalString(&existing.Contacto, input.Contacto)

	// Permite limpiar ultima_conexion enviando null.
	if input.UltimaConexion != nil {
		existing.UltimaConexion = *input.UltimaConexion
	}

	existing.Tipo = strings.ToUpper(strings.TrimSpace(existing.Tipo))
	existing.Estado = strings.ToUpper(strings.TrimSpace(existing.Estado))
	existing.Zona = strings.ToUpper(strings.TrimSpace(existing.Zona))
	existing.Serial = strings.ToUpper(strings.TrimSpace(existing.Serial))
	if err := validateInstalacion(*existing); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	if err := h.deps.InstalacionStore.Update(r.Context(), id, *existing); err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, *existing)
}

func (h *InstalacionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.deps.InstalacionStore.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "instalacion deleted"})
}

// applyOptionalString aplica un puntero opcional; si llega con string vacío, limpia el campo.
func applyOptionalString(dst **string, src *string) {
	if src == nil {
		return
	}
	if *src == "" {
		*dst = nil
		return
	}
	*dst = src
}

func applyOptionalNumber(dst **float64, src **float64) {
	if src == nil {
		return
	}
	if *src == nil {
		*dst = nil
		return
	}
	*dst = *src
}
