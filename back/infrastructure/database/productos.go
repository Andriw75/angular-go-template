package database

import (
	"context"
	"strings"
	"time"

	"back/domain"
)

type ProductoStore struct {
	db *DB
}

func NewProductoStore(db *DB) *ProductoStore {
	return &ProductoStore{db: db}
}

const productoColumns = `id, nombre, descripcion, precio, stock, categoria_id, activo, creado_en, actualizado_en`

func productoWhere(f domain.ProductoFilters) (string, []any) {
	var conds []string
	var args []any
	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		conds = append(conds, `(LOWER(nombre) LIKE ? OR LOWER(descripcion) LIKE ?)`)
		args = append(args, like, like)
	}
	if f.CategoriaID > 0 {
		conds = append(conds, `categoria_id = ?`)
		args = append(args, f.CategoriaID)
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

func (s *ProductoStore) Count(ctx context.Context, filters domain.ProductoFilters) (int64, error) {
	where, args := productoWhere(filters)
	var count int64
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM productos`+where), args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *ProductoStore) List(ctx context.Context, offset, limit int, filters domain.ProductoFilters) ([]domain.Producto, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 10
	}

	where, args := productoWhere(filters)
	q := s.db.rebind(`SELECT ` + productoColumns + ` FROM productos` + where + ` ORDER BY id LIMIT ? OFFSET ?`)
	args = append(args, limit+1, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	data := []domain.Producto{}
	hasMore := false
	for rows.Next() {
		if len(data) == limit {
			hasMore = true
			break
		}
		p, err := scanProducto(rows)
		if err != nil {
			return nil, false, err
		}
		data = append(data, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	return data, hasMore, nil
}

func (s *ProductoStore) FindByID(ctx context.Context, id int64) (*domain.Producto, error) {
	q := s.db.rebind(`SELECT ` + productoColumns + ` FROM productos WHERE id = ?`)
	producto, err := scanProducto(s.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, translateDBError(err, "producto no encontrado")
	}
	return producto, nil
}

func (s *ProductoStore) Create(ctx context.Context, p domain.Producto) (domain.Producto, error) {
	now := time.Now()
	p.CreadoEn = now
	p.ActualizadoEn = now

	q := s.db.rebind(`INSERT INTO productos (nombre, descripcion, precio, stock, categoria_id, activo, creado_en, actualizado_en)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`)
	err := s.db.QueryRowContext(ctx, q,
		p.Nombre, p.Descripcion, moneyCents(p.Precio), p.Stock, p.CategoriaID, boolInt(p.Activo), formatTime(now), formatTime(now),
	).Scan(&p.ID)
	if err != nil {
		return domain.Producto{}, err
	}
	return p, nil
}

func (s *ProductoStore) Update(ctx context.Context, id int64, p domain.Producto) error {
	oldUpdated := p.ActualizadoEn
	now := time.Now()
	p.ActualizadoEn = now
	q := s.db.rebind(`UPDATE productos SET nombre = ?, descripcion = ?, precio = ?, stock = ?,
		categoria_id = ?, activo = ?, actualizado_en = ? WHERE id = ? AND actualizado_en = ?`)
	res, err := s.db.ExecContext(ctx, q,
		p.Nombre, p.Descripcion, moneyCents(p.Precio), p.Stock, p.CategoriaID, boolInt(p.Activo), formatTime(now), id, formatTime(oldUpdated))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflict("conflict", "el producto fue modificado por otra sesión; recarga e intenta de nuevo")
	}
	return nil
}

// DeleteCascade borra el producto y sus imágenes en una transacción y devuelve
// los archivos que el handler debe eliminar del disco después del commit.
func (s *ProductoStore) DeleteCascade(ctx context.Context, id int64) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	files, err := queryStrings(ctx, tx, s.db,
		`SELECT file_name FROM imagenes WHERE tipo = 'producto' AND entidad_id = ?`, id)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.db.rebind(
		`DELETE FROM imagenes WHERE tipo = 'producto' AND entidad_id = ?`), id); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, s.db.rebind(`DELETE FROM productos WHERE id = ?`), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, domain.NotFound("producto no encontrado")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return files, nil
}

func (s *ProductoStore) CountByCategoria(ctx context.Context, categoriaID int64) (int64, error) {
	var count int64
	q := s.db.rebind(`SELECT COUNT(*) FROM productos WHERE categoria_id = ?`)
	if err := s.db.QueryRowContext(ctx, q, categoriaID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *ProductoStore) ListByCategoria(ctx context.Context, categoriaID int64) ([]domain.Producto, error) {
	q := s.db.rebind(`SELECT ` + productoColumns + ` FROM productos WHERE categoria_id = ? ORDER BY id`)
	rows, err := s.db.QueryContext(ctx, q, categoriaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Producto
	for rows.Next() {
		p, err := scanProducto(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (s *ProductoStore) DeleteByCategoria(ctx context.Context, categoriaID int64) error {
	_, err := s.db.ExecContext(ctx, s.db.rebind(`DELETE FROM productos WHERE categoria_id = ?`), categoriaID)
	return err
}

func scanProducto(sc rowScanner) (*domain.Producto, error) {
	var (
		p           domain.Producto
		activo      int64
		precioCents int64
		creado      string
		actualizado string
	)
	if err := sc.Scan(&p.ID, &p.Nombre, &p.Descripcion, &precioCents, &p.Stock,
		&p.CategoriaID, &activo, &creado, &actualizado); err != nil {
		return nil, err
	}
	p.Precio = moneyFloat(precioCents)
	p.Activo = intBool(activo)
	p.CreadoEn = parseTime(creado)
	p.ActualizadoEn = parseTime(actualizado)
	return &p, nil
}
