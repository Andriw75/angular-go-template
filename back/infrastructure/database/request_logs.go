package database

import (
	"context"
	"fmt"

	"back/store"
)

// requestLogStatements crea la tabla de auditoría y sus índices de consulta.
func requestLogStatements(d Dialect) []string {
	pk := d.AutoIncrementPK()
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS request_logs (
			id %s,
			request_id TEXT NOT NULL DEFAULT '',
			method TEXT NOT NULL,
			route TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL,
			status INTEGER NOT NULL DEFAULT 0,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			bytes BIGINT NOT NULL DEFAULT 0,
			ip TEXT NOT NULL DEFAULT '',
			user_id BIGINT NOT NULL DEFAULT 0,
			user_agent TEXT NOT NULL DEFAULT '',
			creado_en TEXT NOT NULL
		)`, pk),
		`CREATE INDEX IF NOT EXISTS idx_request_logs_creado ON request_logs (creado_en)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_route ON request_logs (route)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_status ON request_logs (status)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_duration ON request_logs (duration_ms)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_user ON request_logs (user_id)`,
	}
}

type RequestLogStore struct {
	db *DB
}

func NewRequestLogStore(db *DB) *RequestLogStore {
	return &RequestLogStore{db: db}
}

func (s *RequestLogStore) Insert(ctx context.Context, entry store.RequestLogEntry) error {
	q := s.db.rebind(`INSERT INTO request_logs
		(request_id, method, route, path, status, duration_ms, bytes, ip, user_id, user_agent, creado_en)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	_, err := s.db.ExecContext(ctx, q,
		entry.RequestID, entry.Method, entry.Route, entry.Path, entry.Status,
		entry.DurationMS, entry.Bytes, entry.IP, entry.UserID, entry.UserAgent,
		formatTime(entry.CreatedAt),
	)
	return err
}
