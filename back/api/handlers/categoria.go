package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
	"back/domain/outputs"
)

type CategoriaHandler struct {
	deps *Dependencies
}

func NewCategoriaHandler(deps *Dependencies) *CategoriaHandler {
	return &CategoriaHandler{deps: deps}
}

func parseCategoriaFilters(r *http.Request) domain.CategoriaFilters {
	q := r.URL.Query()
	f := domain.CategoriaFilters{
		Q: strings.TrimSpace(q.Get("q")),
	}
	if s := q.Get("activo"); s != "" {
		v, err := strconv.ParseBool(s)
		if err == nil {
			f.Activo = &v
		}
	}
	return f
}

func (h *CategoriaHandler) Count(w http.ResponseWriter, r *http.Request) {
	count, err := h.deps.CategoriaStore.Count(r.Context(), parseCategoriaFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *CategoriaHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 10
	}

	categorias, hasMore, err := h.deps.CategoriaStore.List(r.Context(), offset, limit, parseCategoriaFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]outputs.CategoriaResponse, 0, len(categorias))
	for i := range categorias {
		resp := outputs.ToCategoriaResponse(&categorias[i])
		resp.Imagenes = outputs.ToImagenResponses(
			h.deps.ImagenStore.ListByEntidad(r.Context(), "categoria", categorias[i].ID),
			categorias[i].Activo,
		)
		data = append(data, resp)
	}
	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.CategoriaResponse]{
		Data:    data,
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *CategoriaHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	categoria, err := h.deps.CategoriaStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := outputs.ToCategoriaResponse(categoria)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "categoria", resp.ID),
		categoria.Activo,
	)
	writeJSON(w, http.StatusOK, resp)
}

func (h *CategoriaHandler) UploadImages(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.CategoriaStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	uploadImagesForEntity(h.deps, "categoria", id, w, r)
}

func (h *CategoriaHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	id, imagenID, ok := parseImagenParams(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.CategoriaStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	deleteImageForEntity(r.Context(), h.deps, "categoria", id, imagenID, w)
}

func (h *CategoriaHandler) ReorderImages(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.CategoriaStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	reorderImagesForEntity(h.deps, "categoria", id, w, r)
}

func (h *CategoriaHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.CategoriaInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if input.Nombre == "" {
		writeError(w, r, domain.Validation("nombre is required"))
		return
	}

	categoria := domain.Categoria{
		Nombre:      input.Nombre,
		Descripcion: input.Descripcion,
		Activo:      input.Activo,
	}
	if err := validateCategoria(categoria); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	created, err := h.deps.CategoriaStore.Create(r.Context(), categoria)
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := outputs.ToCategoriaResponse(&created)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "categoria", resp.ID),
		created.Activo,
	)
	writeJSON(w, http.StatusCreated, resp)
}

func (h *CategoriaHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var input inputs.CategoriaUpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := h.deps.CategoriaStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	if input.Nombre != nil {
		existing.Nombre = *input.Nombre
	}
	if input.Descripcion != nil {
		existing.Descripcion = *input.Descripcion
	}
	if input.Activo != nil {
		existing.Activo = *input.Activo
	}
	if err := validateCategoria(*existing); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	if err := h.deps.CategoriaStore.Update(r.Context(), id, *existing); err != nil {
		writeError(w, r, err)
		return
	}

	EnsureCategoryImagesPlacement(r.Context(), h.deps, id)

	resp := outputs.ToCategoriaResponse(existing)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "categoria", resp.ID),
		existing.Activo,
	)
	writeJSON(w, http.StatusOK, resp)
}

func (h *CategoriaHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	cascade, _ := strconv.ParseBool(r.URL.Query().Get("cascade"))

	filesToRemove, err := h.deps.CategoriaStore.DeleteCascade(r.Context(), id, cascade)
	if err != nil {
		writeError(w, r, err)
		return
	}

	// Solo tras el commit: limpiar archivos en disco.
	RemoveImageFileNames(h.deps, filesToRemove)

	writeJSON(w, http.StatusOK, map[string]string{"message": "categoria deleted"})
}
