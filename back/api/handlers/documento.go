package handlers

import (
	"context"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"back/domain"
	"back/domain/outputs"
	"back/services"
)

type DocumentoHandler struct {
	deps *Dependencies
	svc  *services.DocumentoService
}

func NewDocumentoHandler(deps *Dependencies) *DocumentoHandler {
	reports := services.NewReporteService(deps.BusStore, deps.VentaStore)
	svc := services.NewDocumentoService(deps.DocumentoStore, deps.VentaStore, reports, deps.Config)
	if deps.JobStateStore != nil {
		svc.SetJobsStateStore(deps.JobStateStore)
	}
	return &DocumentoHandler{
		deps: deps,
		svc:  svc,
	}
}

func (h *DocumentoHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 20
	}
	filters := domain.DocumentoFilters{
		Q:      strings.TrimSpace(q.Get("q")),
		Tipo:   strings.TrimSpace(q.Get("tipo")),
		Serie:  strings.TrimSpace(q.Get("serie")),
		Estado: strings.TrimSpace(q.Get("estado")),
	}
	docs, hasMore, err := h.deps.DocumentoStore.List(r.Context(), offset, limit, filters)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "error al listar documentos")
		return
	}
	res := make([]outputs.DocumentoResponse, 0, len(docs))
	for i := range docs {
		res = append(res, outputs.ToDocumentoResponse(&docs[i]))
	}
	writeJSON(w, http.StatusOK, outputs.PaginatedResponse[outputs.DocumentoResponse]{
		Data:    res,
		Offset:  offset,
		Limit:   limit,
		HasMore: hasMore,
	})
}

func (h *DocumentoHandler) Count(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filters := domain.DocumentoFilters{
		Q:      strings.TrimSpace(q.Get("q")),
		Tipo:   strings.TrimSpace(q.Get("tipo")),
		Serie:  strings.TrimSpace(q.Get("serie")),
		Estado: strings.TrimSpace(q.Get("estado")),
	}
	total, err := h.deps.DocumentoStore.Count(r.Context(), filters)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "error al contar documentos")
		return
	}
	writeJSON(w, http.StatusOK, total)
}

func (h *DocumentoHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	doc, err := h.deps.DocumentoStore.FindByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "documento not found")
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToDocumentoResponse(doc))
}

func (h *DocumentoHandler) File(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	doc, err := h.deps.DocumentoStore.FindByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "documento not found")
		return
	}
	formato := r.URL.Query().Get("formato")
	if formato == "" {
		formato = "pdf"
	}
	var selected *struct {
		FileName string
		Mime     string
		Version  int
	}
	for i := range doc.Archivos {
		a := &doc.Archivos[i]
		if a.Formato != formato {
			continue
		}
		if selected == nil || a.Version > selected.Version {
			selected = &struct {
				FileName string
				Mime     string
				Version  int
			}{a.FileName, a.Mime, a.Version}
		}
	}
	if selected == nil {
		writeJSONError(w, http.StatusNotFound, "archivo not found")
		return
	}
	if !safeFileName(selected.FileName) {
		writeJSONError(w, http.StatusNotFound, "archivo no existe")
		return
	}

	root, err := os.OpenRoot(h.deps.Config.DocumentosDir())
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "archivo no existe")
		return
	}
	defer root.Close()

	file, err := root.Open(selected.FileName)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "archivo no existe")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "archivo no existe")
		return
	}

	w.Header().Set("Content-Type", selected.Mime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": selected.FileName}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	http.ServeContent(w, r, selected.FileName, info.ModTime(), file)
}

func (h *DocumentoHandler) Annul(w http.ResponseWriter, r *http.Request) {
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
	doc, err := h.deps.DocumentoStore.Annul(r.Context(), id, body.Motivo, userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, outputs.ToDocumentoResponse(&doc))
}

func (h *DocumentoHandler) GenerateBuses(w http.ResponseWriter, r *http.Request) {
	var p services.BusesDocumentParams
	if err := decodeJSON(r, &p); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	serie, err := services.NormalizeSerie(p.Serie, "BUS")
	if err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	p.Serie = serie
	if p.Plantilla == "" {
		p.Plantilla = "buses-a4-p"
	}
	if p.Politica == "" {
		p.Politica = "inmutable"
	}
	if err := validateBusesDocumentParams(p); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	claims := GetClaims(r.Context())
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}

	job := h.svc.Jobs().Create("documento_buses", func(job *services.Job) {
		doc, exists, err := h.svc.GenerateBuses(context.Background(), p, userID, func(progress int) {
			job.SetProgress(progress)
		})
		if err != nil {
			h.svc.Jobs().Update(job, "error", 100, err.Error(), nil, false)
			return
		}
		h.svc.Jobs().Update(job, "listo", 100, "", &doc, exists)
	})
	h.respondJobOrWait(w, job)
}

func (h *DocumentoHandler) GenerateVenta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p services.VentaDocumentParams
	if err := decodeJSON(r, &p); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if p.Serie != "" {
		serie, err := services.NormalizeSerie(p.Serie, "")
		if err != nil {
			writeError(w, r, domain.Validation(err.Error()))
			return
		}
		p.Serie = serie
	}
	if p.Plantilla == "" {
		p.Plantilla = "venta-factura"
	}
	if p.Politica == "" {
		p.Politica = "inmutable"
	}
	if err := validateVentaDocumentParams(p); err != nil {
		writeError(w, r, domain.Validation(err.Error()))
		return
	}
	p.VentaID = id
	claims := GetClaims(r.Context())
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}

	job := h.svc.Jobs().Create("documento_venta", func(job *services.Job) {
		doc, exists, err := h.svc.GenerateVenta(context.Background(), p, userID, func(progress int) {
			job.SetProgress(progress)
		})
		if err != nil {
			h.svc.Jobs().Update(job, "error", 100, err.Error(), nil, false)
			return
		}
		h.svc.Jobs().Update(job, "listo", 100, "", &doc, exists)
	})
	h.respondJobOrWait(w, job)
}

func (h *DocumentoHandler) respondJobOrWait(w http.ResponseWriter, job *services.Job) {
	select {
	case <-job.Wait():
		snap := job.Snapshot()
		if snap.Estado == "error" {
			writeJSONError(w, http.StatusInternalServerError, snap.Error)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"job_id":    snap.ID,
			"exists":    snap.Exists,
			"documento": outputs.ToDocumentoResponse(snap.Documento),
		})
	case <-time.After(h.svc.SyncTimeout()):
		snap := job.Snapshot()
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": snap.ID, "estado": snap.Estado, "progreso": snap.Progreso})
	}
}

func (h *DocumentoHandler) Job(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "jobID")
	job, ok := h.svc.Jobs().Get(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "job not found")
		return
	}
	resp := map[string]any{
		"id": job.ID, "estado": job.Estado, "progreso": job.Progreso, "error": job.Error,
		"exists": job.Exists,
	}
	if job.Documento != nil {
		resp["documento"] = outputs.ToDocumentoResponse(job.Documento)
	}
	writeJSON(w, http.StatusOK, resp)
}
