package handlers

import "net/http"

type PermisoHandler struct {
	deps *Dependencies
}

func NewPermisoHandler(deps *Dependencies) *PermisoHandler {
	return &PermisoHandler{deps: deps}
}

func (h *PermisoHandler) List(w http.ResponseWriter, r *http.Request) {
	permisos, err := h.deps.PermisoStore.FindAll(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, permisos)
}
