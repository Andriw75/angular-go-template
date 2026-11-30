package store

import (
	"context"
	"time"
)

// RequestLogEntry es una fila de auditoría de peticiones HTTP. No incluye la
// query string para no guardar filtros con datos personales.
type RequestLogEntry struct {
	RequestID  string
	Method     string
	Route      string
	Path       string
	Status     int
	DurationMS int64
	Bytes      int64
	IP         string
	UserID     int64
	UserAgent  string
	CreatedAt  time.Time
}

type RequestLogStore interface {
	Insert(ctx context.Context, entry RequestLogEntry) error
}
