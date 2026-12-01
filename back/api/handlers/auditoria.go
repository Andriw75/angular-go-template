package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"back/domain"
	"back/services"
	"back/store"
)

type AuditoriaHandler struct {
	deps *Dependencies
}

func NewAuditoriaHandler(deps *Dependencies) *AuditoriaHandler {
	return &AuditoriaHandler{deps: deps}
}

// List devuelve la auditoría paginada. Solo se registra el path, no la query
// string original; los filtros se aplican sobre method/route/status/user_id.
func (h *AuditoriaHandler) List(w http.ResponseWriter, r *http.Request) {
	filters, err := parseAuditoriaFilters(r)
	if err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	page, err := h.deps.RequestLogStore.List(r.Context(), filters)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// Resumen devuelve totales, rutas más solicitadas, rutas más lentas y errores.
func (h *AuditoriaHandler) Resumen(w http.ResponseWriter, r *http.Request) {
	filters, err := parseAuditoriaFilters(r)
	if err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	summary, err := h.deps.RequestLogStore.Summary(r.Context(), filters)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func parseAuditoriaFilters(r *http.Request) (store.RequestLogFilters, error) {
	q := r.URL.Query()
	f := store.RequestLogFilters{
		Method: strings.ToUpper(strings.TrimSpace(q.Get("method"))),
		Route:  strings.TrimSpace(q.Get("route")),
	}

	desde, err := services.ValidateDate("desde", q.Get("desde"), false)
	if err != nil {
		return f, err
	}
	hasta, err := services.ValidateDate("hasta", q.Get("hasta"), false)
	if err != nil {
		return f, err
	}
	if !desde.IsZero() && !hasta.IsZero() && desde.After(hasta) {
		return f, domain.Validation("desde no puede ser posterior a hasta")
	}
	f.Desde = desde
	if !hasta.IsZero() {
		f.Hasta = time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 23, 59, 59, 999999999, time.UTC)
	}

	if f.Method != "" {
		if err := services.ValidateEnum("method", f.Method,
			"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"); err != nil {
			return f, err
		}
	}
	if s := q.Get("status"); s != "" {
		status, err := strconv.Atoi(s)
		if err != nil || status < 100 || status > 599 {
			return f, domain.Validation("status debe estar entre 100 y 599")
		}
		f.Status = status
	}
	if s := q.Get("user_id"); s != "" {
		userID, err := strconv.ParseInt(s, 10, 64)
		if err != nil || userID < 0 {
			return f, domain.Validation("user_id inválido")
		}
		f.UserID = userID
	}
	if s := q.Get("offset"); s != "" {
		offset, err := strconv.Atoi(s)
		if err != nil || offset < 0 {
			return f, domain.Validation("offset inválido")
		}
		f.Offset = offset
	}
	if s := q.Get("limit"); s != "" {
		limit, err := strconv.Atoi(s)
		if err != nil || limit < 1 || limit > 200 {
			return f, domain.Validation("limit debe estar entre 1 y 200")
		}
		f.Limit = limit
	}
	return f, nil
}
