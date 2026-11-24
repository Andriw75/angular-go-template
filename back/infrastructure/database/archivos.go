package database

import (
	"context"
	"strings"
	"time"

	"back/domain"
)

type ArchivoStore struct {
	db *DB
}

func NewArchivoStore(db *DB) *ArchivoStore {
	return &ArchivoStore{db: db}
}

const archivoColumns = `id, file_name, nombre, tipo, tamano, visibilidad, user_id, creado_en`

func (s *ArchivoStore) Create(ctx context.Context, fileName, nombre, tipo string, tamano int64, visibilidad domain.Visibilidad, userID int64) (domain.Archivo, error) {
	if visibilidad == "" {
		visibilidad = domain.VisibilidadPropietario
	}
	if !domain.IsValidVisibilidad(visibilidad) {
		return domain.Archivo{}, domain.Validation("visibilidad invalida")
	}

	a := domain.Archivo{
		FileName:    fileName,
		Nombre:      nombre,
		Tipo:        tipo,
		Tamano:      tamano,
		Visibilidad: visibilidad,
		UserID:      userID,
		CreadoEn:    time.Now(),
	}

	q := s.db.rebind(`INSERT INTO archivos (file_name, nombre, tipo, tamano, visibilidad, user_id, creado_en)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`)
	err := s.db.QueryRowContext(ctx, q,
		a.FileName, a.Nombre, a.Tipo, a.Tamano, string(a.Visibilidad), a.UserID, formatTime(a.CreadoEn),
	).Scan(&a.ID)
	if err != nil {
		return domain.Archivo{}, err
	}
	return a, nil
}

func (s *ArchivoStore) FindByID(ctx context.Context, id int64) (*domain.Archivo, error) {
	q := s.db.rebind(`SELECT ` + archivoColumns + ` FROM archivos WHERE id = ?`)
	return scanArchivo(s.db.QueryRowContext(ctx, q, id))
}

func (s *ArchivoStore) FindByFileName(ctx context.Context, fileName string) (*domain.Archivo, error) {
	q := s.db.rebind(`SELECT ` + archivoColumns + ` FROM archivos WHERE file_name = ?`)
	return scanArchivo(s.db.QueryRowContext(ctx, q, fileName))
}

func archivoWhere(q string) (string, []any) {
	if q == "" {
		return "", nil
	}
	like := "%" + strings.ToLower(q) + "%"
	return ` WHERE (LOWER(nombre) LIKE ? OR LOWER(file_name) LIKE ?)`, []any{like, like}
}

func (s *ArchivoStore) List(ctx context.Context, offset, limit int, q string) ([]domain.Archivo, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 20
	}

	where, args := archivoWhere(q)

	query := s.db.rebind(`SELECT ` + archivoColumns + ` FROM archivos` + where + ` ORDER BY creado_en DESC LIMIT ? OFFSET ?`)
	args = append(args, limit+1, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var out []domain.Archivo
	hasMore := false
	for rows.Next() {
		if len(out) == limit {
			hasMore = true
			break
		}
		a, err := scanArchivo(rows)
		if err != nil {
			return out, false, err
		}
		out = append(out, *a)
	}
	return out, hasMore, nil
}

func (s *ArchivoStore) Count(ctx context.Context, q string) (int, error) {
	where, args := archivoWhere(q)
	var total int
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM archivos`+where), args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func archivoWhereForUser(q string, userID int64) (string, []any) {
	conds := []string{`(visibilidad <> ? OR user_id = ?)`}
	args := []any{string(domain.VisibilidadPropietario), userID}
	if q != "" {
		like := "%" + strings.ToLower(q) + "%"
		conds = append(conds, `(LOWER(nombre) LIKE ? OR LOWER(file_name) LIKE ?)`)
		args = append(args, like, like)
	}
	return ` WHERE ` + strings.Join(conds, " AND "), args
}

// ListForUser oculta los archivos propietario de otros usuarios.
func (s *ArchivoStore) ListForUser(ctx context.Context, offset, limit int, q string, userID int64) ([]domain.Archivo, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 20
	}

	where, args := archivoWhereForUser(q, userID)
	query := s.db.rebind(`SELECT ` + archivoColumns + ` FROM archivos` + where + ` ORDER BY creado_en DESC LIMIT ? OFFSET ?`)
	args = append(args, limit+1, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var out []domain.Archivo
	hasMore := false
	for rows.Next() {
		if len(out) == limit {
			hasMore = true
			break
		}
		a, err := scanArchivo(rows)
		if err != nil {
			return out, false, err
		}
		out = append(out, *a)
	}
	return out, hasMore, nil
}

func (s *ArchivoStore) CountForUser(ctx context.Context, q string, userID int64) (int, error) {
	where, args := archivoWhereForUser(q, userID)
	var total int
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM archivos`+where), args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (s *ArchivoStore) UpdateVisibilidad(ctx context.Context, id int64, vis domain.Visibilidad) error {
	q := s.db.rebind(`UPDATE archivos SET visibilidad = ? WHERE id = ?`)
	res, err := s.db.ExecContext(ctx, q, string(vis), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.NotFound("archivo no encontrado")
	}
	return nil
}

func (s *ArchivoStore) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, s.db.rebind(`DELETE FROM archivos WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.NotFound("archivo no encontrado")
	}
	return nil
}

func scanArchivo(sc rowScanner) (*domain.Archivo, error) {
	var (
		a      domain.Archivo
		vis    string
		creado string
	)
	if err := sc.Scan(&a.ID, &a.FileName, &a.Nombre, &a.Tipo, &a.Tamano, &vis, &a.UserID, &creado); err != nil {
		return nil, err
	}
	a.Visibilidad = domain.Visibilidad(vis)
	a.CreadoEn = parseTime(creado)
	return &a, nil
}
