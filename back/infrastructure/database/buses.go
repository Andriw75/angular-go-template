package database

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"back/domain"
)

type BusStore struct {
	db *DB
}

func NewBusStore(db *DB) *BusStore {
	return &BusStore{db: db}
}

const busColumns = `id, placa, nombre, marca, modelo, anio, capacidad, tipo, activo,
	fecha_compra, ultimo_mantenimiento, precio, peso, color, descripcion, creado_en, actualizado_en`

func busWhere(f domain.BusFilters) (string, []any) {
	var conds []string
	var args []any

	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		conds = append(conds, `(LOWER(placa) LIKE ? OR LOWER(nombre) LIKE ? OR LOWER(marca) LIKE ? OR LOWER(modelo) LIKE ?)`)
		args = append(args, like, like, like, like)
	}
	if f.Tipo != "" {
		conds = append(conds, `LOWER(tipo) = LOWER(?)`)
		args = append(args, f.Tipo)
	}
	if f.Activo != nil {
		conds = append(conds, `activo = ?`)
		args = append(args, boolInt(*f.Activo))
	}
	if f.Desde != "" {
		conds = append(conds, `fecha_compra >= ?`)
		args = append(args, f.Desde)
	}
	if f.Hasta != "" {
		conds = append(conds, `fecha_compra <= ?`)
		args = append(args, f.Hasta)
	}

	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (s *BusStore) Count(ctx context.Context, filters domain.BusFilters) (int64, error) {
	where, args := busWhere(filters)
	var count int64
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM buses`+where), args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *BusStore) List(ctx context.Context, offset, limit int, filters domain.BusFilters) ([]domain.Bus, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 10
	}

	where, args := busWhere(filters)
	q := s.db.rebind(`SELECT ` + busColumns + ` FROM buses` + where + ` ORDER BY id LIMIT ? OFFSET ?`)
	args = append(args, limit+1, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	data := []domain.Bus{}
	hasMore := false
	for rows.Next() {
		if len(data) == limit {
			hasMore = true
			break
		}
		b, err := scanBus(rows)
		if err != nil {
			return nil, false, err
		}
		data = append(data, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	return data, hasMore, nil
}

func (s *BusStore) FindByID(ctx context.Context, id int64) (*domain.Bus, error) {
	q := s.db.rebind(`SELECT ` + busColumns + ` FROM buses WHERE id = ?`)
	bus, err := scanBus(s.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, translateDBError(err, "bus no encontrado")
	}
	return bus, nil
}

func (s *BusStore) Create(ctx context.Context, b domain.Bus) (domain.Bus, error) {
	now := time.Now()
	b.CreadoEn = now
	b.ActualizadoEn = now

	q := s.db.rebind(`INSERT INTO buses
		(placa, nombre, marca, modelo, anio, capacidad, tipo, activo, fecha_compra,
		 ultimo_mantenimiento, precio, peso, color, descripcion, creado_en, actualizado_en)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`)

	err := s.db.QueryRowContext(ctx, q,
		b.Placa, b.Nombre, b.Marca, b.Modelo, b.Anio, b.Capacidad, b.Tipo, boolInt(b.Activo),
		b.FechaCompra.Format("2006-01-02"), formatTimePtr(b.UltimoMantenimiento), moneyCents(b.Precio), b.Peso,
		b.Color, b.Descripcion, formatTime(now), formatTime(now),
	).Scan(&b.ID)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Bus{}, domain.Conflict("conflict", "ya existe un bus con esa placa")
		}
		return domain.Bus{}, err
	}
	return b, nil
}

// Update aplica bloqueo optimista sobre actualizado_en: si otra sesión modificó
// la fila desde que se leyó, no se pisa y se devuelve un conflicto.
func (s *BusStore) Update(ctx context.Context, id int64, b domain.Bus) error {
	oldUpdated := b.ActualizadoEn
	now := time.Now()
	b.ActualizadoEn = now
	q := s.db.rebind(`UPDATE buses SET
		placa = ?, nombre = ?, marca = ?, modelo = ?, anio = ?, capacidad = ?, tipo = ?, activo = ?,
		fecha_compra = ?, ultimo_mantenimiento = ?, precio = ?, peso = ?, color = ?, descripcion = ?, actualizado_en = ?
		WHERE id = ? AND actualizado_en = ?`)

	res, err := s.db.ExecContext(ctx, q,
		b.Placa, b.Nombre, b.Marca, b.Modelo, b.Anio, b.Capacidad, b.Tipo, boolInt(b.Activo),
		b.FechaCompra.Format("2006-01-02"), formatTimePtr(b.UltimoMantenimiento), moneyCents(b.Precio), b.Peso,
		b.Color, b.Descripcion, formatTime(now), id, formatTime(oldUpdated),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Conflict("conflict", "ya existe un bus con esa placa")
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Conflict("conflict", "el bus fue modificado por otra sesión; recarga e intenta de nuevo")
	}
	return nil
}

func (s *BusStore) Delete(ctx context.Context, id int64) error {
	q := s.db.rebind(`DELETE FROM buses WHERE id = ?`)
	res, err := s.db.ExecContext(ctx, q, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.NotFound("bus no encontrado")
	}
	return nil
}

func scanBus(sc rowScanner) (*domain.Bus, error) {
	var (
		b           domain.Bus
		activo      int64
		precioCents int64
		fecha       string
		ultimo      sql.NullString
		creado      string
		actualizado string
	)
	if err := sc.Scan(
		&b.ID, &b.Placa, &b.Nombre, &b.Marca, &b.Modelo, &b.Anio, &b.Capacidad,
		&b.Tipo, &activo, &fecha, &ultimo, &precioCents, &b.Peso, &b.Color,
		&b.Descripcion, &creado, &actualizado,
	); err != nil {
		return nil, err
	}
	b.Precio = moneyFloat(precioCents)
	b.Activo = intBool(activo)
	b.FechaCompra = parseTime(fecha)
	if ultimo.Valid {
		t := parseTime(ultimo.String)
		b.UltimoMantenimiento = &t
	}
	b.CreadoEn = parseTime(creado)
	b.ActualizadoEn = parseTime(actualizado)
	return &b, nil
}
