package database

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"back/domain"
)

type CategoriaStore struct {
	db *DB
}

func NewCategoriaStore(db *DB) *CategoriaStore {
	return &CategoriaStore{db: db}
}

const categoriaColumns = `id, nombre, descripcion, activo, creado_en, actualizado_en`

func categoriaWhere(f domain.CategoriaFilters) (string, []any) {
	var conds []string
	var args []any
	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		conds = append(conds, `(LOWER(nombre) LIKE ? OR LOWER(descripcion) LIKE ?)`)
		args = append(args, like, like)
	}
	if f.Activo != nil {
		conds = append(conds, `activo = ?`)
		args = append(args, boolInt(*f.Activo))
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (s *CategoriaStore) Count(ctx context.Context, filters domain.CategoriaFilters) (int64, error) {
	where, args := categoriaWhere(filters)
	var count int64
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM categorias`+where), args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *CategoriaStore) List(ctx context.Context, offset, limit int, filters domain.CategoriaFilters) ([]domain.Categoria, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 10
	}

	where, args := categoriaWhere(filters)
	q := s.db.rebind(`SELECT ` + categoriaColumns + ` FROM categorias` + where + ` ORDER BY id LIMIT ? OFFSET ?`)
	args = append(args, limit+1, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	data := []domain.Categoria{}
	hasMore := false
	for rows.Next() {
		if len(data) == limit {
			hasMore = true
			break
		}
		c, err := scanCategoria(rows)
		if err != nil {
			return nil, false, err
		}
		data = append(data, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	return data, hasMore, nil
}

func (s *CategoriaStore) FindByID(ctx context.Context, id int64) (*domain.Categoria, error) {
	q := s.db.rebind(`SELECT ` + categoriaColumns + ` FROM categorias WHERE id = ?`)
	categoria, err := scanCategoria(s.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, translateDBError(err, "categoria no encontrada")
	}
	return categoria, nil
}

func (s *CategoriaStore) Create(ctx context.Context, c domain.Categoria) (domain.Categoria, error) {
	now := time.Now()
	c.CreadoEn = now
	c.ActualizadoEn = now

	q := s.db.rebind(`INSERT INTO categorias (nombre, descripcion, activo, creado_en, actualizado_en)
		VALUES (?, ?, ?, ?, ?) RETURNING id`)
	err := s.db.QueryRowContext(ctx, q,
		c.Nombre, c.Descripcion, boolInt(c.Activo), formatTime(now), formatTime(now),
	).Scan(&c.ID)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Categoria{}, domain.Conflict("conflict", "ya existe una categoría con ese nombre")
		}
		return domain.Categoria{}, err
	}
	return c, nil
}

func (s *CategoriaStore) Update(ctx context.Context, id int64, c domain.Categoria) error {
	oldUpdated := c.ActualizadoEn
	now := time.Now()
	c.ActualizadoEn = now
	q := s.db.rebind(`UPDATE categorias SET nombre = ?, descripcion = ?, activo = ?, actualizado_en = ? WHERE id = ? AND actualizado_en = ?`)
	res, err := s.db.ExecContext(ctx, q, c.Nombre, c.Descripcion, boolInt(c.Activo), formatTime(now), id, formatTime(oldUpdated))
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Conflict("conflict", "ya existe una categoría con ese nombre")
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflict("conflict", "la categoria fue modificada por otra sesión; recarga e intenta de nuevo")
	}
	return nil
}

// DeleteCascade borra en una sola transacción la categoría, sus imágenes y,
// si cascade es true, sus productos e imágenes. Devuelve los archivos a borrar
// del disco después del commit.
func (s *CategoriaStore) DeleteCascade(ctx context.Context, id int64, cascade bool) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	productoIDs, err := queryIDs(ctx, tx, s.db, `SELECT id FROM productos WHERE categoria_id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(productoIDs) > 0 && !cascade {
		return nil, domain.Conflict("conflict", "la categoría tiene productos; usa cascade=true para eliminarlos")
	}

	files := make([]string, 0)
	catFiles, err := queryStrings(ctx, tx, s.db, `SELECT file_name FROM imagenes WHERE tipo = 'categoria' AND entidad_id = ?`, id)
	if err != nil {
		return nil, err
	}
	files = append(files, catFiles...)

	if len(productoIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(productoIDs)), ",")
		args := make([]any, 0, len(productoIDs))
		for _, productID := range productoIDs {
			args = append(args, productID)
		}
		productFiles, err := queryStrings(ctx, tx, s.db,
			`SELECT file_name FROM imagenes WHERE tipo = 'producto' AND entidad_id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		files = append(files, productFiles...)

		if _, err := tx.ExecContext(ctx, s.db.rebind(
			`DELETE FROM imagenes WHERE tipo = 'producto' AND entidad_id IN (`+placeholders+`)`), args...); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, s.db.rebind(`DELETE FROM productos WHERE categoria_id = ?`), id); err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, s.db.rebind(
		`DELETE FROM imagenes WHERE tipo = 'categoria' AND entidad_id = ?`), id); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, s.db.rebind(`DELETE FROM categorias WHERE id = ?`), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, domain.NotFound("categoria no encontrada")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return files, nil
}

func queryIDs(ctx context.Context, tx *sql.Tx, db *DB, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, db.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func queryStrings(ctx context.Context, tx *sql.Tx, db *DB, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, db.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func scanCategoria(sc rowScanner) (*domain.Categoria, error) {
	var (
		c           domain.Categoria
		activo      int64
		creado      string
		actualizado string
	)
	if err := sc.Scan(&c.ID, &c.Nombre, &c.Descripcion, &activo, &creado, &actualizado); err != nil {
		return nil, err
	}
	c.Activo = intBool(activo)
	c.CreadoEn = parseTime(creado)
	c.ActualizadoEn = parseTime(actualizado)
	return &c, nil
}
