package database

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"back/domain"
	"back/domain/inputs"
)

type VentaStore struct {
	db *DB
}

func NewVentaStore(db *DB) *VentaStore {
	return &VentaStore{db: db}
}

const ventaColumns = `id, serie, correlativo, codigo, cliente_nombre, cliente_documento,
	cliente_direccion, fecha, moneda, subtotal, descuento, impuesto, total, estado,
	observaciones, user_id, creado_en, actualizado_en`

const ventaItemColumns = `id, venta_id, producto_id, descripcion, cantidad, precio_unitario,
	descuento, impuesto_porcentaje, subtotal, impuesto, total`

func normalizeVenta(input inputs.VentaInput) (domain.Venta, error) {
	if len(input.Items) == 0 {
		return domain.Venta{}, domain.Validation("la venta debe tener al menos un item")
	}

	fecha := time.Now()
	if input.Fecha != "" {
		t, err := time.Parse("2006-01-02", input.Fecha)
		if err != nil {
			return domain.Venta{}, domain.Validation("fecha debe usar el formato YYYY-MM-DD")
		}
		fecha = t
	}

	serie := strings.ToUpper(strings.TrimSpace(input.Serie))
	if serie == "" {
		serie = "FAC"
	}
	moneda := strings.ToUpper(strings.TrimSpace(input.Moneda))
	if moneda == "" {
		moneda = "PEN"
	}

	items := make([]domain.VentaItem, 0, len(input.Items))
	var subtotal, descuento, impuesto, total domain.Money
	for _, it := range input.Items {
		if it.Cantidad <= 0 {
			return domain.Venta{}, domain.Validation("la cantidad debe ser mayor a cero")
		}
		if it.PrecioUnitario < 0 {
			return domain.Venta{}, domain.Validation("el precio no puede ser negativo")
		}
		if it.Descuento < 0 {
			return domain.Venta{}, domain.Validation("el descuento no puede ser negativo")
		}
		if it.ImpuestoPorcentaje < 0 || it.ImpuestoPorcentaje > 100 {
			return domain.Venta{}, domain.Validation("el impuesto debe estar entre 0 y 100")
		}
		if strings.TrimSpace(it.Descripcion) == "" {
			return domain.Venta{}, domain.Validation("la descripcion del item es obligatoria")
		}

		precio := domain.MoneyFromFloat(it.PrecioUnitario)
		descuentoLinea := domain.MoneyFromFloat(it.Descuento)
		base := precio.MulFloat(it.Cantidad).Sub(descuentoLinea)
		if base.IsNegative() {
			return domain.Venta{}, domain.Validation("el descuento no puede superar el importe de la linea")
		}
		lineTax := base.MulFloat(it.ImpuestoPorcentaje / 100)
		lineTotal := base.Add(lineTax)

		subtotal = subtotal.Add(base)
		descuento = descuento.Add(descuentoLinea)
		impuesto = impuesto.Add(lineTax)
		total = total.Add(lineTotal)

		items = append(items, domain.VentaItem{
			ProductoID:         it.ProductoID,
			Descripcion:        strings.TrimSpace(it.Descripcion),
			Cantidad:           it.Cantidad,
			PrecioUnitario:     precio,
			Descuento:          descuentoLinea,
			ImpuestoPorcentaje: it.ImpuestoPorcentaje,
			Subtotal:           base,
			Impuesto:           lineTax,
			Total:              lineTotal,
		})
	}

	return domain.Venta{
		Serie:            serie,
		ClienteNombre:    strings.TrimSpace(input.ClienteNombre),
		ClienteDocumento: strings.TrimSpace(input.ClienteDocumento),
		ClienteDireccion: strings.TrimSpace(input.ClienteDireccion),
		Fecha:            fecha,
		Moneda:           moneda,
		Subtotal:         subtotal,
		Descuento:        descuento,
		Impuesto:         impuesto,
		Total:            total,
		Estado:           "borrador",
		Observaciones:    strings.TrimSpace(input.Observaciones),
		Items:            items,
	}, nil
}

func (s *VentaStore) Create(ctx context.Context, input inputs.VentaInput, userID int64) (domain.Venta, error) {
	venta, err := normalizeVenta(input)
	if err != nil {
		return domain.Venta{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Venta{}, err
	}
	defer tx.Rollback()

	now := time.Now()
	q := s.db.rebind(`INSERT INTO ventas
		(serie, correlativo, codigo, cliente_nombre, cliente_documento, cliente_direccion, fecha,
		 moneda, subtotal, descuento, impuesto, total, estado, observaciones, user_id, creado_en, actualizado_en)
		VALUES (?, 0, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`)

	err = tx.QueryRowContext(ctx, q,
		venta.Serie, venta.ClienteNombre, venta.ClienteDocumento, venta.ClienteDireccion,
		venta.Fecha.Format("2006-01-02"), venta.Moneda, venta.Subtotal.Cents(), venta.Descuento.Cents(),
		venta.Impuesto.Cents(), venta.Total.Cents(), venta.Estado, venta.Observaciones, userID,
		formatTime(now), formatTime(now),
	).Scan(&venta.ID)
	if err != nil {
		return domain.Venta{}, err
	}

	if err := s.insertItems(ctx, tx, venta.ID, venta.Items); err != nil {
		return domain.Venta{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Venta{}, err
	}
	return s.getVenta(ctx, venta.ID)
}

func (s *VentaStore) insertItems(ctx context.Context, tx *sql.Tx, ventaID int64, items []domain.VentaItem) error {
	q := s.db.rebind(`INSERT INTO venta_items
		(venta_id, producto_id, descripcion, cantidad, precio_unitario, descuento,
		 impuesto_porcentaje, subtotal, impuesto, total)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`)
	for i := range items {
		it := &items[i]
		it.VentaID = ventaID
		if err := tx.QueryRowContext(ctx, q,
			ventaID, it.ProductoID, it.Descripcion, it.Cantidad, it.PrecioUnitario.Cents(),
			it.Descuento.Cents(), it.ImpuestoPorcentaje, it.Subtotal.Cents(), it.Impuesto.Cents(), it.Total.Cents(),
		).Scan(&it.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *VentaStore) Update(ctx context.Context, id int64, input inputs.VentaInput) (domain.Venta, error) {
	venta, err := normalizeVenta(input)
	if err != nil {
		return domain.Venta{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Venta{}, err
	}
	defer tx.Rollback()

	var estado string
	if err := tx.QueryRowContext(ctx, s.db.rebind(`SELECT estado FROM ventas WHERE id = ?`), id).Scan(&estado); err != nil {
		return domain.Venta{}, err
	}
	if estado != "borrador" {
		return domain.Venta{}, domain.Validation("solo se puede editar una venta en borrador")
	}

	now := time.Now()
	q := s.db.rebind(`UPDATE ventas SET serie = ?, cliente_nombre = ?, cliente_documento = ?,
		cliente_direccion = ?, fecha = ?, moneda = ?, subtotal = ?, descuento = ?, impuesto = ?,
		total = ?, observaciones = ?, actualizado_en = ? WHERE id = ?`)
	if _, err := tx.ExecContext(ctx, q,
		venta.Serie, venta.ClienteNombre, venta.ClienteDocumento, venta.ClienteDireccion,
		venta.Fecha.Format("2006-01-02"), venta.Moneda, venta.Subtotal.Cents(), venta.Descuento.Cents(),
		venta.Impuesto.Cents(), venta.Total.Cents(), venta.Observaciones, formatTime(now), id,
	); err != nil {
		return domain.Venta{}, err
	}
	if _, err := tx.ExecContext(ctx, s.db.rebind(`DELETE FROM venta_items WHERE venta_id = ?`), id); err != nil {
		return domain.Venta{}, err
	}
	if err := s.insertItems(ctx, tx, id, venta.Items); err != nil {
		return domain.Venta{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Venta{}, err
	}
	return s.getVenta(ctx, id)
}

func (s *VentaStore) Delete(ctx context.Context, id int64) error {
	var estado string
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT estado FROM ventas WHERE id = ?`), id).Scan(&estado); err != nil {
		return err
	}
	if estado != "borrador" {
		return domain.Validation("solo se puede eliminar una venta en borrador")
	}
	res, err := s.db.ExecContext(ctx, s.db.rebind(`DELETE FROM ventas WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.NotFound("venta no encontrada")
	}
	return nil
}

func (s *VentaStore) FindByID(ctx context.Context, id int64) (*domain.Venta, error) {
	q := s.db.rebind(`SELECT ` + ventaColumns + ` FROM ventas WHERE id = ?`)
	venta, err := scanVenta(s.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, translateDBError(err, "venta no encontrada")
	}
	items, err := s.loadItems(ctx, id)
	if err != nil {
		return nil, err
	}
	venta.Items = items
	return venta, nil
}

func (s *VentaStore) loadItems(ctx context.Context, ventaID int64) ([]domain.VentaItem, error) {
	q := s.db.rebind(`SELECT ` + ventaItemColumns + ` FROM venta_items WHERE venta_id = ? ORDER BY id`)
	rows, err := s.db.QueryContext(ctx, q, ventaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.VentaItem, 0)
	for rows.Next() {
		item, err := scanVentaItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func scanVentaItem(sc rowScanner) (*domain.VentaItem, error) {
	var (
		it                                           domain.VentaItem
		productoID                                   sql.NullInt64
		precio, descuento, subtotal, impuesto, total int64
	)
	if err := sc.Scan(&it.ID, &it.VentaID, &productoID, &it.Descripcion, &it.Cantidad,
		&precio, &descuento, &it.ImpuestoPorcentaje, &subtotal,
		&impuesto, &total); err != nil {
		return nil, err
	}
	it.PrecioUnitario = domain.Money(precio)
	it.Descuento = domain.Money(descuento)
	it.Subtotal = domain.Money(subtotal)
	it.Impuesto = domain.Money(impuesto)
	it.Total = domain.Money(total)
	if productoID.Valid {
		v := productoID.Int64
		it.ProductoID = &v
	}
	return &it, nil
}

func ventaWhere(f domain.VentaFilters) (string, []any) {
	var conds []string
	var args []any
	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		conds = append(conds, `(LOWER(cliente_nombre) LIKE ? OR LOWER(COALESCE(codigo,'')) LIKE ? OR LOWER(cliente_documento) LIKE ?)`)
		args = append(args, like, like, like)
	}
	if f.Serie != "" {
		conds = append(conds, `serie = ?`)
		args = append(args, strings.ToUpper(f.Serie))
	}
	if f.Estado != "" {
		conds = append(conds, `estado = ?`)
		args = append(args, f.Estado)
	}
	if f.Desde != "" {
		conds = append(conds, `fecha >= ?`)
		args = append(args, f.Desde)
	}
	if f.Hasta != "" {
		conds = append(conds, `fecha <= ?`)
		args = append(args, f.Hasta)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (s *VentaStore) Count(ctx context.Context, filters domain.VentaFilters) (int, error) {
	where, args := ventaWhere(filters)
	var total int
	if err := s.db.QueryRowContext(ctx, s.db.rebind(`SELECT COUNT(*) FROM ventas`+where), args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (s *VentaStore) List(ctx context.Context, offset, limit int, filters domain.VentaFilters) ([]domain.Venta, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 {
		limit = 20
	}

	where, args := ventaWhere(filters)

	q := s.db.rebind(`SELECT ` + ventaColumns + ` FROM ventas` + where + ` ORDER BY id DESC LIMIT ? OFFSET ?`)
	rows, err := s.db.QueryContext(ctx, q, append(args, limit+1, offset)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	ventas := make([]domain.Venta, 0)
	hasMore := false
	for rows.Next() {
		if len(ventas) == limit {
			hasMore = true
			break
		}
		v, err := scanVenta(rows)
		if err != nil {
			return nil, false, err
		}
		ventas = append(ventas, *v)
	}
	// Cerrar rows antes de cargar items: SQLite usa una sola conexión.
	rows.Close()

	ventaIDs := make([]int64, 0, len(ventas))
	for i := range ventas {
		ventaIDs = append(ventaIDs, ventas[i].ID)
	}
	itemsPorVenta, err := s.loadItemsForVentas(ctx, ventaIDs)
	if err != nil {
		return nil, false, err
	}
	for i := range ventas {
		ventas[i].Items = itemsPorVenta[ventas[i].ID]
	}
	return ventas, hasMore, nil
}

// loadItemsForVentas carga los ítems de varias ventas en una sola consulta.
func (s *VentaStore) loadItemsForVentas(ctx context.Context, ventaIDs []int64) (map[int64][]domain.VentaItem, error) {
	result := make(map[int64][]domain.VentaItem, len(ventaIDs))
	if len(ventaIDs) == 0 {
		return result, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ventaIDs)), ",")
	args := make([]any, 0, len(ventaIDs))
	for _, id := range ventaIDs {
		args = append(args, id)
	}

	q := s.db.rebind(`SELECT ` + ventaItemColumns + ` FROM venta_items
		WHERE venta_id IN (` + placeholders + `) ORDER BY id`)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		item, err := scanVentaItem(rows)
		if err != nil {
			return nil, err
		}
		result[item.VentaID] = append(result[item.VentaID], *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *VentaStore) Emit(ctx context.Context, id int64) (domain.Venta, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Venta{}, err
	}
	defer tx.Rollback()

	var (
		estado string
		serie  string
		fecha  string
	)
	if err := tx.QueryRowContext(ctx, s.db.rebind(`SELECT estado, serie, fecha FROM ventas WHERE id = ?`), id).Scan(&estado, &serie, &fecha); err != nil {
		return domain.Venta{}, err
	}
	if estado != "borrador" {
		return domain.Venta{}, domain.Validation("la venta ya fue emitida o anulada")
	}
	if serie == "" {
		serie = "FAC"
	}
	anio := time.Now().Year()
	if t, err := time.Parse("2006-01-02", fecha); err == nil {
		anio = t.Year()
	}

	items, err := ventaStockItems(ctx, tx, s.db, id)
	if err != nil {
		return domain.Venta{}, err
	}
	now := time.Now()
	for _, item := range items {
		res, err := tx.ExecContext(ctx, s.db.rebind(`UPDATE productos
			SET stock = stock - ?, actualizado_en = ?
			WHERE id = ? AND stock >= ?`),
			item.Cantidad, formatTime(now), item.ProductoID, item.Cantidad)
		if err != nil {
			return domain.Venta{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return domain.Venta{}, domain.Conflict("stock_insuficiente",
				fmt.Sprintf("stock insuficiente para el producto %d", item.ProductoID))
		}
	}

	var correlativo int64
	q := s.db.rebind(`INSERT INTO venta_secuencias (serie, anio, ultimo) VALUES (?, ?, 1)
		ON CONFLICT (serie, anio) DO UPDATE SET ultimo = venta_secuencias.ultimo + 1
		RETURNING ultimo`)
	if err := tx.QueryRowContext(ctx, q, serie, anio).Scan(&correlativo); err != nil {
		return domain.Venta{}, err
	}
	codigo := fmt.Sprintf("%s-%d-%06d", serie, anio, correlativo)

	if _, err := tx.ExecContext(ctx, s.db.rebind(`UPDATE ventas SET serie = ?, correlativo = ?, codigo = ?,
		estado = 'emitido', actualizado_en = ? WHERE id = ?`), serie, correlativo, codigo, formatTime(now), id); err != nil {
		return domain.Venta{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Venta{}, err
	}
	return s.getVenta(ctx, id)
}

func (s *VentaStore) Annul(ctx context.Context, id int64, motivo string, userID int64) (domain.Venta, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Venta{}, err
	}
	defer tx.Rollback()

	var estado string
	if err := tx.QueryRowContext(ctx, s.db.rebind(`SELECT estado FROM ventas WHERE id = ?`), id).Scan(&estado); err != nil {
		return domain.Venta{}, err
	}
	if estado != "emitido" {
		return domain.Venta{}, domain.Validation("solo se puede anular una venta emitida")
	}

	items, err := ventaStockItems(ctx, tx, s.db, id)
	if err != nil {
		return domain.Venta{}, err
	}
	now := time.Now()
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, s.db.rebind(`UPDATE productos
			SET stock = stock + ?, actualizado_en = ?
			WHERE id = ?`), item.Cantidad, formatTime(now), item.ProductoID); err != nil {
			return domain.Venta{}, err
		}
	}

	if motivo != "" {
		_, err = tx.ExecContext(ctx, s.db.rebind(`UPDATE ventas SET estado = 'anulado',
			observaciones = ?, actualizado_en = ? WHERE id = ?`), motivo, formatTime(now), id)
	} else {
		_, err = tx.ExecContext(ctx, s.db.rebind(`UPDATE ventas SET estado = 'anulado',
			actualizado_en = ? WHERE id = ?`), formatTime(now), id)
	}
	if err != nil {
		return domain.Venta{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Venta{}, err
	}
	return s.getVenta(ctx, id)
}

type ventaStockItem struct {
	ProductoID int64
	Cantidad   int64
}

// ventaStockItems devuelve cantidades enteras de los ítems asociados a un
// producto. Las ventas sin producto_id no afectan inventario.
func ventaStockItems(ctx context.Context, tx *sql.Tx, db *DB, ventaID int64) ([]ventaStockItem, error) {
	q := db.rebind(`SELECT producto_id, cantidad FROM venta_items
		WHERE venta_id = ? AND producto_id IS NOT NULL ORDER BY id`)
	rows, err := tx.QueryContext(ctx, q, ventaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []ventaStockItem
	for rows.Next() {
		var productoID int64
		var cantidad float64
		if err := rows.Scan(&productoID, &cantidad); err != nil {
			return nil, err
		}
		entera := math.Round(cantidad)
		if math.Abs(cantidad-entera) > 1e-9 {
			return nil, domain.Validation("la cantidad debe ser entera para productos con stock")
		}
		if entera <= 0 {
			return nil, domain.Validation("la cantidad debe ser mayor a cero")
		}
		items = append(items, ventaStockItem{ProductoID: productoID, Cantidad: int64(entera)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func scanVenta(sc rowScanner) (*domain.Venta, error) {
	var (
		v                                    domain.Venta
		codigo                               sql.NullString
		fecha, creado, actualizado           string
		subtotal, descuento, impuesto, total int64
	)
	if err := sc.Scan(&v.ID, &v.Serie, &v.Correlativo, &codigo, &v.ClienteNombre,
		&v.ClienteDocumento, &v.ClienteDireccion, &fecha, &v.Moneda, &subtotal,
		&descuento, &impuesto, &total, &v.Estado, &v.Observaciones,
		&v.UserID, &creado, &actualizado); err != nil {
		return nil, err
	}
	v.Subtotal = domain.Money(subtotal)
	v.Descuento = domain.Money(descuento)
	v.Impuesto = domain.Money(impuesto)
	v.Total = domain.Money(total)
	if codigo.Valid {
		v.Codigo = codigo.String
	}
	v.Fecha = parseTime(fecha)
	v.CreadoEn = parseTime(creado)
	v.ActualizadoEn = parseTime(actualizado)
	v.Items = []domain.VentaItem{}
	return &v, nil
}

func (s *VentaStore) getVenta(ctx context.Context, id int64) (domain.Venta, error) {
	v, err := s.FindByID(ctx, id)
	if err != nil {
		return domain.Venta{}, err
	}
	return *v, nil
}
