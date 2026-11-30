package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/inputs"
	"back/domain/outputs"
)

type ProductoHandler struct {
	deps *Dependencies
}

func NewProductoHandler(deps *Dependencies) *ProductoHandler {
	return &ProductoHandler{deps: deps}
}

func parseProductoFilters(r *http.Request) domain.ProductoFilters {
	q := r.URL.Query()
	f := domain.ProductoFilters{
		Q: strings.TrimSpace(q.Get("q")),
	}
	if s := q.Get("categoria_id"); s != "" {
		v, err := strconv.ParseInt(s, 10, 64)
		if err == nil {
			f.CategoriaID = v
		}
	}
	if s := q.Get("activo"); s != "" {
		v, err := strconv.ParseBool(s)
		if err == nil {
			f.Activo = &v
		}
	}
	return f
}

func (h *ProductoHandler) Count(w http.ResponseWriter, r *http.Request) {
	count, err := h.deps.ProductoStore.Count(r.Context(), parseProductoFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *ProductoHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 10
	}

	productos, hasMore, err := h.deps.ProductoStore.List(r.Context(), offset, limit, parseProductoFilters(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]outputs.ProductoResponse, 0, len(productos))
	for i := range productos {
		publico, _ := ImageIsPublic(r.Context(), h.deps, "producto", productos[i].ID)
		resp := outputs.ToProductoResponse(&productos[i])
		resp.Imagenes = outputs.ToImagenResponses(
			h.deps.ImagenStore.ListByEntidad(r.Context(), "producto", productos[i].ID),
			publico,
		)
		data = append(data, resp)
	}
	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.ProductoResponse]{
		Data:    data,
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *ProductoHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	producto, err := h.deps.ProductoStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	publico, _ := ImageIsPublic(r.Context(), h.deps, "producto", producto.ID)
	resp := outputs.ToProductoResponse(producto)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "producto", resp.ID),
		publico,
	)
	writeJSON(w, http.StatusOK, resp)
}

func (h *ProductoHandler) UploadImages(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.ProductoStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	uploadImagesForEntity(h.deps, "producto", id, w, r)
}

func (h *ProductoHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	id, imagenID, ok := parseImagenParams(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.ProductoStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	deleteImageForEntity(r.Context(), h.deps, "producto", id, imagenID, w)
}

func (h *ProductoHandler) ReorderImages(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.deps.ProductoStore.FindByID(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	reorderImagesForEntity(h.deps, "producto", id, w, r)
}

func (h *ProductoHandler) validateCategoria(ctx context.Context, id int64) bool {
	_, err := h.deps.CategoriaStore.FindByID(ctx, id)
	return err == nil
}

func (h *ProductoHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input inputs.ProductoInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if input.Nombre == "" {
		writeError(w, r, domain.Validation("nombre is required"))
		return
	}
	if input.CategoriaID <= 0 || !h.validateCategoria(r.Context(), input.CategoriaID) {
		writeError(w, r, domain.Validation("invalid categoria_id"))
		return
	}

	producto := domain.Producto{
		Nombre:      input.Nombre,
		Descripcion: input.Descripcion,
		Precio:      input.Precio,
		Stock:       input.Stock,
		CategoriaID: input.CategoriaID,
		Activo:      input.Activo,
	}
	if err := validateProducto(producto); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	created, err := h.deps.ProductoStore.Create(r.Context(), producto)
	if err != nil {
		writeError(w, r, err)
		return
	}

	publico, _ := ImageIsPublic(r.Context(), h.deps, "producto", created.ID)
	resp := outputs.ToProductoResponse(&created)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "producto", resp.ID),
		publico,
	)
	writeJSON(w, http.StatusCreated, resp)
}

func (h *ProductoHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var input inputs.ProductoUpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := h.deps.ProductoStore.FindByID(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	if input.CategoriaID != nil && (*input.CategoriaID <= 0 || !h.validateCategoria(r.Context(), *input.CategoriaID)) {
		writeError(w, r, domain.Validation("invalid categoria_id"))
		return
	}

	if input.Nombre != nil {
		existing.Nombre = *input.Nombre
	}
	if input.Descripcion != nil {
		existing.Descripcion = *input.Descripcion
	}
	if input.Precio != nil {
		existing.Precio = *input.Precio
	}
	if input.Stock != nil {
		existing.Stock = *input.Stock
	}
	if input.CategoriaID != nil {
		existing.CategoriaID = *input.CategoriaID
	}
	if input.Activo != nil {
		existing.Activo = *input.Activo
	}
	if err := validateProducto(*existing); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}

	if err := h.deps.ProductoStore.Update(r.Context(), id, *existing); err != nil {
		writeError(w, r, err)
		return
	}

	EnsureImagePlacement(r.Context(), h.deps, "producto", id)

	publico, _ := ImageIsPublic(r.Context(), h.deps, "producto", id)
	resp := outputs.ToProductoResponse(existing)
	resp.Imagenes = outputs.ToImagenResponses(
		h.deps.ImagenStore.ListByEntidad(r.Context(), "producto", resp.ID),
		publico,
	)
	writeJSON(w, http.StatusOK, resp)
}

func (h *ProductoHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}

	filesToRemove, err := h.deps.ProductoStore.DeleteCascade(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}

	// Solo tras el commit: limpiar archivos en disco (públicos y privados).
	RemoveImageFileNames(h.deps, filesToRemove)

	writeJSON(w, http.StatusOK, map[string]string{"message": "producto deleted"})
}
