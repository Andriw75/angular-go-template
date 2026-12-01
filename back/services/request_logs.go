package services

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"back/store"
)

// RequestLogWriter escribe la auditoría HTTP en segundo plano para no sumar
// una escritura de base de datos a la latencia de cada petición.
type RequestLogWriter struct {
	store   store.RequestLogStore
	entries chan store.RequestLogEntry
	stop    chan struct{}
	done    chan struct{}
	closed  atomic.Bool
	once    sync.Once
}

func NewRequestLogWriter(logs store.RequestLogStore, buffer int) *RequestLogWriter {
	if buffer < 1 {
		buffer = 1024
	}
	w := &RequestLogWriter{
		store:   logs,
		entries: make(chan store.RequestLogEntry, buffer),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go w.loop()
	return w
}

// Enqueue no bloquea: si el buffer se llena, descarta la fila y avisa por log.
func (w *RequestLogWriter) Enqueue(entry store.RequestLogEntry) {
	if w == nil || w.store == nil || w.closed.Load() {
		return
	}
	select {
	case w.entries <- entry:
	default:
		slog.Warn("buffer de request_logs lleno; se descarta una fila",
			"method", entry.Method, "route", entry.Route)
	}
}

// Close vacía lo pendiente y espera al writer. Debe llamarse después de
// srv.Shutdown para que no queden handlers encolando filas.
func (w *RequestLogWriter) Close(ctx context.Context) error {
	if w == nil {
		return nil
	}
	w.once.Do(func() {
		w.closed.Store(true)
		close(w.stop)
	})
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *RequestLogWriter) loop() {
	defer close(w.done)
	for {
		select {
		case entry := <-w.entries:
			w.insert(entry)
		case <-w.stop:
			// Drenar lo que ya estaba encolado.
			for {
				select {
				case entry := <-w.entries:
					w.insert(entry)
				default:
					return
				}
			}
		}
	}
}

func (w *RequestLogWriter) insert(entry store.RequestLogEntry) {
	if w.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := w.store.Insert(ctx, entry); err != nil {
		slog.Warn("no se pudo guardar request_log", "error", err, "method", entry.Method, "route", entry.Route)
	}
}

// RunRequestLogRetention borra la auditoría más antigua que retentionDays.
// retentionDays = 0 desactiva la limpieza. Se ejecuta al arrancar y luego cada
// interval (24h por defecto).
func RunRequestLogRetention(ctx context.Context, logs store.RequestLogStore, retentionDays int, interval time.Duration) {
	if logs == nil || retentionDays <= 0 {
		return
	}
	if interval <= 0 {
		interval = 24 * time.Hour
	}

	prune := func() {
		cutoff := time.Now().AddDate(0, 0, -retentionDays)
		pruneCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		deleted, err := logs.DeleteBefore(pruneCtx, cutoff)
		if err != nil {
			slog.Warn("no se pudo limpiar request_logs", "error", err)
			return
		}
		if deleted > 0 {
			slog.Info("request_logs antiguos eliminados", "count", deleted, "desde", cutoff.Format(time.RFC3339))
		}
	}

	prune()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prune()
		}
	}
}
