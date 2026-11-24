package handlers

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"back/domain/outputs"
)

// sseChannels declara los canales que viajan por el SSE global. Cada canal
// (module, name) tiene su propio permiso; si un modulo emite varias cosas,
// se agregan mas filas con el mismo module y distinto name.
var sseChannels = []struct {
	Module     string
	Name       string
	Permission string
}{
	{Module: "mensajes_pendientes", Name: "activos", Permission: "mensajes_pendientes"},
	// Canal solo-autenticado: cualquier usuario con sesion puede verlo.
	{Module: "laboratorio", Name: "tareas", Permission: ""},
}

type SSEHandler struct {
	deps *Dependencies
}

func NewSSEHandler(deps *Dependencies) *SSEHandler {
	return &SSEHandler{deps: deps}
}

func (h *SSEHandler) Events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	claims := GetClaims(r.Context())
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	// Los permisos del JWT pueden estar desactualizados. La fuente de verdad
	// para abrir el stream es el usuario actual en base de datos.
	user, err := h.deps.UserStore.FindByID(r.Context(), claims.UserID)
	if err != nil || !user.Activo || user.MustChangePassword {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	channels := allowedSSEChannels(user.Permisos)
	if len(channels) == 0 {
		writeJSONError(w, http.StatusForbidden, "sin permisos para tiempo real")
		return
	}

	var expires time.Time
	if claims.ExpiresAt != nil {
		expires = claims.ExpiresAt.Time
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Registrar antes de enviar el snapshot evita perder eventos que ocurran
	// justo al conectar. El cliente deduplica los create por id.
	client, ok := h.deps.SSEHub.Register(channels, claims.UserID, claims.ID, expires)
	if !ok {
		writeJSONError(w, http.StatusTooManyRequests, "demasiadas conexiones en tiempo real")
		return
	}
	defer h.deps.SSEHub.Unregister(client)

	for _, ch := range channels {
		h.writeCurrent(w, flusher, ch)
	}

	revalidateSeconds := h.deps.Config.SSERevalidateSeconds
	if revalidateSeconds < 1 {
		revalidateSeconds = 30
	}
	maxMinutes := h.deps.Config.SSEMaxMinutes
	if maxMinutes < 1 {
		maxMinutes = 30
	}

	ctx := r.Context()
	revalidate := time.NewTicker(time.Duration(revalidateSeconds) * time.Second)
	defer revalidate.Stop()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	maxLifetime := time.NewTimer(time.Duration(maxMinutes) * time.Minute)
	defer maxLifetime.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-maxLifetime.C:
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-revalidate.C:
			current, valid := h.revalidate(ctx, client)
			if !valid {
				writeSessionExpired(w, flusher)
				return
			}
			h.deps.SSEHub.SetChannels(client, current)
		case event, ok := <-client.ch:
			if !ok {
				return
			}
			sseWriteEvent(w, flusher, event)
		}
	}
}

// revalidate comprueba que la sesion siga vigente y devuelve los canales
// actuales del usuario. Se ejecuta periodicamente para no confiar en la
// autorizacion congelada al abrir el stream.
func (h *SSEHandler) revalidate(ctx context.Context, client *sseClient) ([]sseChannel, bool) {
	if !client.expires.IsZero() && time.Now().After(client.expires) {
		return nil, false
	}
	if h.deps.Config.JWTStoreEnabled && !h.deps.JWTStore.Exists(client.jti) {
		return nil, false
	}

	user, err := h.deps.UserStore.FindByID(ctx, client.userID)
	if err != nil || !user.Activo || user.MustChangePassword {
		return nil, false
	}

	channels := allowedSSEChannels(user.Permisos)
	if len(channels) == 0 {
		return nil, false
	}
	return channels, true
}

func writeSessionExpired(w http.ResponseWriter, flusher http.Flusher) {
	sseWriteEvent(w, flusher, SSEEvent{
		Module: "auth",
		Name:   "session",
		Type:   "session_expired",
		Data:   map[string]string{"reason": "session_expired"},
	})
}

func allowedSSEChannels(permisos []string) []sseChannel {
	allowed := make([]sseChannel, 0, len(sseChannels))
	seen := make(map[sseChannel]struct{}, len(sseChannels))

	for _, ch := range sseChannels {
		if ch.Permission != "" && !tienePermiso(permisos, ch.Permission) {
			continue
		}
		key := sseChannel{Module: ch.Module, Name: ch.Name}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		allowed = append(allowed, key)
	}

	sort.Slice(allowed, func(i, j int) bool {
		if allowed[i].Module == allowed[j].Module {
			return allowed[i].Name < allowed[j].Name
		}
		return allowed[i].Module < allowed[j].Module
	})
	return allowed
}

func (h *SSEHandler) writeCurrent(w http.ResponseWriter, flusher http.Flusher, ch sseChannel) {
	switch ch.Module {
	case "mensajes_pendientes":
		activos := h.deps.ActivosStore.GetAll()
		resp := make([]outputs.MensajeResponse, 0, len(activos))
		for i := range activos {
			resp = append(resp, outputs.ToMensajeResponse(&activos[i]))
		}
		sseWriteEvent(w, flusher, SSEEvent{
			Module: ch.Module,
			Name:   ch.Name,
			Type:   "current",
			Data:   resp,
		})
	case "laboratorio":
		sseWriteEvent(w, flusher, SSEEvent{
			Module: ch.Module,
			Name:   ch.Name,
			Type:   "current",
			Data:   h.deps.SlowQueryStore.List(),
		})
	}
}
