package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// migration es una migración secuencial y transaccional. El template mantiene
// una lista en código para no depender de un binario externo; si el proyecto
// crece, se puede sustituir por goose/golang-migrate sin cambiar el contrato.
type migration struct {
	Version int
	Name    string
	Up      func(ctx context.Context, tx *sql.Tx) error
}

// Migrate crea la tabla de versiones y aplica las migraciones pendientes.
// Después valida que el esquema esperado exista.
func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.ExecContext(ctx, d.rebind(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at TEXT NOT NULL
	)`)); err != nil {
		return fmt.Errorf("crear schema_migrations: %w", err)
	}

	current := 0
	if err := d.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("leer versión de esquema: %w", err)
	}

	for _, m := range d.migrations() {
		if m.Version <= current {
			continue
		}
		if err := d.applyMigration(ctx, m); err != nil {
			return fmt.Errorf("migración %d (%s): %w", m.Version, m.Name, err)
		}
	}
	return d.ValidateSchema(ctx)
}

func (d *DB) applyMigration(ctx context.Context, m migration) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := m.Up(ctx, tx); err != nil {
		return err
	}
	q := d.rebind(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`)
	if _, err := tx.ExecContext(ctx, q, m.Version, m.Name, formatTime(time.Now())); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) migrations() []migration {
	return []migration{
		{
			Version: 1,
			Name:    "initial_schema",
			Up: func(ctx context.Context, tx *sql.Tx) error {
				for _, stmt := range schema(d.dialect) {
					if _, err := tx.ExecContext(ctx, stmt); err != nil {
						return err
					}
				}
				return nil
			},
		},
		{
			Version: 2,
			Name:    "unique_business_keys",
			Up: func(ctx context.Context, tx *sql.Tx) error {
				return execAll(ctx, tx, d, uniqueIndexStatements())
			},
		},
		{
			Version: 3,
			Name:    "request_logs",
			Up: func(ctx context.Context, tx *sql.Tx) error {
				return execAll(ctx, tx, d, requestLogStatements(d.dialect))
			},
		},
		{
			Version: 4,
			Name:    "money_cents",
			Up: func(ctx context.Context, tx *sql.Tx) error {
				return execAll(ctx, tx, d, moneyMigrationStatements())
			},
		},
	}
}

func execAll(ctx context.Context, tx *sql.Tx, db *DB, statements []string) error {
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, db.rebind(stmt)); err != nil {
			return err
		}
	}
	return nil
}

// uniqueIndexStatements son índices únicos de claves de negocio. Se aplican
// también en schema() para que una base nueva nazca consistente; la migración
// 2 los replica en bases que ya existían antes de versionar el esquema.
func uniqueIndexStatements() []string {
	return []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_buses_placa ON buses (LOWER(placa))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_username ON users (LOWER(username))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_email ON users (LOWER(email))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_categorias_nombre ON categorias (LOWER(nombre))`,
	}
}

// moneyMigrationStatements convierte datos históricos de unidades monetarias a
// céntimos. En una base nueva las tablas están vacías y el UPDATE no hace nada.
func moneyMigrationStatements() []string {
	return []string{
		`UPDATE buses SET precio = ROUND(precio * 100)`,
		`UPDATE productos SET precio = ROUND(precio * 100)`,
		`UPDATE ventas SET subtotal = ROUND(subtotal * 100), descuento = ROUND(descuento * 100),
			impuesto = ROUND(impuesto * 100), total = ROUND(total * 100)`,
		`UPDATE venta_items SET precio_unitario = ROUND(precio_unitario * 100),
			descuento = ROUND(descuento * 100), subtotal = ROUND(subtotal * 100),
			impuesto = ROUND(impuesto * 100), total = ROUND(total * 100)`,
	}
}
