package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"back/api/handlers"
	"back/services"
	"back/store"
)

// requestLogger registra solo la ruta, nunca la query string. Los filtros de
// búsqueda pueden contener nombres o documentos y no deben acabar en logs.
func requestLogger(logWriter *services.RequestLogWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			ctx, meta := handlers.WithRequestMeta(r.Context())
			r = r.WithContext(ctx)

			next.ServeHTTP(ww, r)

			duration := time.Since(start).Milliseconds()
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = r.URL.Path
			}
			status := ww.Status()
			bytes := int64(ww.BytesWritten())
			requestID := middleware.GetReqID(r.Context())

			slog.Info("http request",
				"method", r.Method,
				"route", route,
				"status", status,
				"bytes", bytes,
				"duration_ms", duration,
				"request_id", requestID,
				"user_id", meta.UserID,
			)

			var userID int64
			if claims := handlers.GetClaims(r.Context()); claims != nil {
				userID = claims.UserID
			}
			if userID == 0 {
				userID = meta.UserID
			}
			logWriter.Enqueue(store.RequestLogEntry{
				RequestID:  requestID,
				Method:     r.Method,
				Route:      route,
				Path:       r.URL.Path,
				Status:     status,
				DurationMS: duration,
				Bytes:      bytes,
				IP:         handlers.ClientIP(r),
				UserID:     userID,
				UserAgent:  truncate(r.UserAgent(), 255),
				CreatedAt:  time.Now(),
			})
		})
	}
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return strings.ToValidUTF8(value[:max], "")
}
