package store

import (
	"context"
	"time"
)

// RequestLogEntry es una fila de auditoría de peticiones HTTP. No incluye la
// query string para no guardar filtros con datos personales.
type RequestLogEntry struct {
	ID         int64     `json:"id"`
	RequestID  string    `json:"request_id"`
	Method     string    `json:"method"`
	Route      string    `json:"route"`
	Path       string    `json:"path"`
	Status     int       `json:"status"`
	DurationMS int64     `json:"duration_ms"`
	Bytes      int64     `json:"bytes"`
	IP         string    `json:"ip"`
	UserID     int64     `json:"user_id"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"creado_en"`
}

type RequestLogFilters struct {
	Desde  time.Time
	Hasta  time.Time
	Method string
	Route  string
	Status int
	UserID int64
	Offset int
	Limit  int
}

type RequestLogPage struct {
	Data    []RequestLogEntry `json:"data"`
	Total   int64             `json:"total"`
	Offset  int               `json:"offset"`
	Limit   int               `json:"limit"`
	HasMore bool              `json:"has_more"`
}

type RequestLogRouteStat struct {
	Route         string  `json:"route"`
	Method        string  `json:"method"`
	Count         int64   `json:"count"`
	AvgDurationMS float64 `json:"avg_duration_ms"`
	MaxDurationMS int64   `json:"max_duration_ms"`
}

type RequestLogErrorStat struct {
	Route  string `json:"route"`
	Status int    `json:"status"`
	Count  int64  `json:"count"`
}

type RequestLogSummary struct {
	Total         int64                 `json:"total"`
	AvgDurationMS float64               `json:"avg_duration_ms"`
	MaxDurationMS int64                 `json:"max_duration_ms"`
	TopRoutes     []RequestLogRouteStat `json:"top_routes"`
	SlowRoutes    []RequestLogRouteStat `json:"slow_routes"`
	Errors        []RequestLogErrorStat `json:"errors"`
}

type RequestLogStore interface {
	Insert(ctx context.Context, entry RequestLogEntry) error
	DeleteBefore(ctx context.Context, before time.Time) (int64, error)
	List(ctx context.Context, filters RequestLogFilters) (RequestLogPage, error)
	Summary(ctx context.Context, filters RequestLogFilters) (RequestLogSummary, error)
}
