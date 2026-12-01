package database

import (
	"context"
	"fmt"
	"strings"
	"time"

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

// DeleteBefore elimina la auditoría más antigua que la fecha indicada.
func (s *RequestLogStore) DeleteBefore(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		s.db.rebind(`DELETE FROM request_logs WHERE creado_en < ?`), formatTime(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

const requestLogColumns = `id, request_id, method, route, path, status, duration_ms, bytes,
	ip, user_id, user_agent, creado_en`

func requestLogWhere(f store.RequestLogFilters) (string, []any) {
	var conds []string
	var args []any
	if !f.Desde.IsZero() {
		conds = append(conds, `creado_en >= ?`)
		args = append(args, formatTime(f.Desde))
	}
	if !f.Hasta.IsZero() {
		conds = append(conds, `creado_en <= ?`)
		args = append(args, formatTime(f.Hasta))
	}
	if f.Method != "" {
		conds = append(conds, `method = ?`)
		args = append(args, strings.ToUpper(f.Method))
	}
	if f.Route != "" {
		conds = append(conds, `LOWER(route) LIKE ?`)
		args = append(args, "%"+strings.ToLower(f.Route)+"%")
	}
	if f.Status > 0 {
		conds = append(conds, `status = ?`)
		args = append(args, f.Status)
	}
	if f.UserID > 0 {
		conds = append(conds, `user_id = ?`)
		args = append(args, f.UserID)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (s *RequestLogStore) List(ctx context.Context, f store.RequestLogFilters) (store.RequestLogPage, error) {
	if f.Offset < 0 {
		f.Offset = 0
	}
	if f.Limit < 1 || f.Limit > 200 {
		f.Limit = 50
	}

	where, args := requestLogWhere(f)
	page := store.RequestLogPage{Offset: f.Offset, Limit: f.Limit}

	countQuery := s.db.rebind(`SELECT COUNT(*) FROM request_logs` + where)
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&page.Total); err != nil {
		return page, err
	}

	query := s.db.rebind(`SELECT ` + requestLogColumns + ` FROM request_logs` + where +
		` ORDER BY id DESC LIMIT ? OFFSET ?`)
	queryArgs := append(append([]any{}, args...), f.Limit+1, f.Offset)
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return page, err
	}
	defer rows.Close()

	page.Data = make([]store.RequestLogEntry, 0, f.Limit)
	for rows.Next() {
		if len(page.Data) == f.Limit {
			page.HasMore = true
			break
		}
		entry, err := scanRequestLog(rows)
		if err != nil {
			return page, err
		}
		page.Data = append(page.Data, *entry)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	return page, nil
}

func (s *RequestLogStore) Summary(ctx context.Context, f store.RequestLogFilters) (store.RequestLogSummary, error) {
	where, args := requestLogWhere(f)
	summary := store.RequestLogSummary{
		TopRoutes:  []store.RequestLogRouteStat{},
		SlowRoutes: []store.RequestLogRouteStat{},
		Errors:     []store.RequestLogErrorStat{},
	}

	totalQuery := s.db.rebind(`SELECT COUNT(*), COALESCE(AVG(duration_ms), 0), COALESCE(MAX(duration_ms), 0)
		FROM request_logs` + where)
	if err := s.db.QueryRowContext(ctx, totalQuery, args...).Scan(
		&summary.Total, &summary.AvgDurationMS, &summary.MaxDurationMS,
	); err != nil {
		return summary, err
	}

	statsQuery := s.db.rebind(`SELECT route, method, COUNT(*), AVG(duration_ms), MAX(duration_ms)
		FROM request_logs` + where + `
		GROUP BY route, method ORDER BY COUNT(*) DESC, route ASC LIMIT 10`)
	top, err := s.requestLogRouteStats(ctx, statsQuery, args)
	if err != nil {
		return summary, err
	}
	summary.TopRoutes = top

	slowQuery := s.db.rebind(`SELECT route, method, COUNT(*), AVG(duration_ms), MAX(duration_ms)
		FROM request_logs` + where + `
		GROUP BY route, method HAVING COUNT(*) >= 3 ORDER BY AVG(duration_ms) DESC, route ASC LIMIT 10`)
	slow, err := s.requestLogRouteStats(ctx, slowQuery, args)
	if err != nil {
		return summary, err
	}
	summary.SlowRoutes = slow

	errorWhere := `status >= 400`
	if where != "" {
		errorWhere = strings.TrimPrefix(where, " WHERE ") + " AND status >= 400"
	}
	errorQuery := s.db.rebind(`SELECT route, status, COUNT(*) FROM request_logs WHERE ` +
		errorWhere + ` GROUP BY route, status ORDER BY COUNT(*) DESC, route ASC LIMIT 10`)
	rows, err := s.db.QueryContext(ctx, errorQuery, args...)
	if err != nil {
		return summary, err
	}
	defer rows.Close()
	for rows.Next() {
		var stat store.RequestLogErrorStat
		if err := rows.Scan(&stat.Route, &stat.Status, &stat.Count); err != nil {
			return summary, err
		}
		summary.Errors = append(summary.Errors, stat)
	}
	return summary, rows.Err()
}

func (s *RequestLogStore) requestLogRouteStats(ctx context.Context, query string, args []any) ([]store.RequestLogRouteStat, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []store.RequestLogRouteStat
	for rows.Next() {
		var stat store.RequestLogRouteStat
		if err := rows.Scan(&stat.Route, &stat.Method, &stat.Count, &stat.AvgDurationMS, &stat.MaxDurationMS); err != nil {
			return nil, err
		}
		out = append(out, stat)
	}
	return out, rows.Err()
}

func scanRequestLog(sc rowScanner) (*store.RequestLogEntry, error) {
	var (
		entry  store.RequestLogEntry
		creado string
	)
	if err := sc.Scan(&entry.ID, &entry.RequestID, &entry.Method, &entry.Route, &entry.Path,
		&entry.Status, &entry.DurationMS, &entry.Bytes, &entry.IP, &entry.UserID,
		&entry.UserAgent, &creado); err != nil {
		return nil, err
	}
	entry.CreatedAt = parseTime(creado)
	return &entry, nil
}
