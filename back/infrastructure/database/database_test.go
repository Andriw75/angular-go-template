package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"back/domain"
	"back/domain/inputs"
	"back/infrastructure/auth"
	"back/services"
	"back/store"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()

	cfg := &services.Config{
		DBType: "sqlite",
		DBPath: filepath.Join(t.TempDir(), "test.db"),
	}
	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("abrir sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrar esquema: %v", err)
	}
	if err := db.Seed(ctx, auth.NewCryptManager(), cfg); err != nil {
		t.Fatalf("sembrar permisos: %v", err)
	}
	return db
}

func countRows(t *testing.T, db *DB, table string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
		t.Fatalf("contar %s: %v", table, err)
	}
	return count
}

func TestUserCreateRollsBackOnInvalidPermission(t *testing.T) {
	db := newTestDB(t)
	store := NewUserStore(db, auth.NewCryptManager())

	_, err := store.Create(context.Background(), inputs.UserInput{
		Username: "admin",
		Email:    "admin@example.com",
		Password: testPassword(t),
		Activo:   true,
		Permisos: []string{"permiso_que_no_existe"},
	})
	if err == nil {
		t.Fatal("se esperaba error por permiso inexistente")
	}
	if got := countRows(t, db, "users"); got != 0 {
		t.Fatalf("usuarios = %d, quiero 0 después del rollback", got)
	}
}

func TestUserUpdateKeepsPermissionsOnFailure(t *testing.T) {
	db := newTestDB(t)
	store := NewUserStore(db, auth.NewCryptManager())

	created, err := store.Create(context.Background(), inputs.UserInput{
		Username: "admin",
		Email:    "admin@example.com",
		Password: testPassword(t),
		Activo:   true,
		Permisos: []string{"usuarios"},
	})
	if err != nil {
		t.Fatalf("crear usuario: %v", err)
	}

	invalid := []string{"usuarios", "permiso_que_no_existe"}
	err = store.Update(context.Background(), created.ID, inputs.UserUpdateInput{
		Email:    ptrString("otro@example.com"),
		Permisos: &invalid,
	})
	if err == nil {
		t.Fatal("se esperaba error por permiso inexistente")
	}

	user, err := store.FindByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("buscar usuario: %v", err)
	}
	if user.Email != "admin@example.com" {
		t.Fatalf("email = %q, el update debió revertirse", user.Email)
	}
	if len(user.Permisos) != 1 || user.Permisos[0] != "usuarios" {
		t.Fatalf("permisos = %v, quiero [usuarios]", user.Permisos)
	}
}

func TestCategoriaDeleteCascadeIsTransactional(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	categorias := NewCategoriaStore(db)
	productos := NewProductoStore(db)
	imagenes := NewImagenStore(db)

	categoria, err := categorias.Create(ctx, domain.Categoria{Nombre: "Bebidas", Activo: true})
	if err != nil {
		t.Fatalf("crear categoría: %v", err)
	}
	producto, err := productos.Create(ctx, domain.Producto{
		Nombre: "Agua", Precio: 2.5, Stock: 10, CategoriaID: categoria.ID, Activo: true,
	})
	if err != nil {
		t.Fatalf("crear producto: %v", err)
	}
	if _, err := imagenes.Add(ctx, "categoria", categoria.ID, "categoria.png"); err != nil {
		t.Fatalf("agregar imagen categoría: %v", err)
	}
	if _, err := imagenes.Add(ctx, "producto", producto.ID, "producto.png"); err != nil {
		t.Fatalf("agregar imagen producto: %v", err)
	}

	if _, err := categorias.DeleteCascade(ctx, categoria.ID, false); err == nil {
		t.Fatal("se esperaba conflicto sin cascade")
	}
	if got := countRows(t, db, "productos"); got != 1 {
		t.Fatalf("productos = %d, quiero 1 tras el conflicto", got)
	}

	files, err := categorias.DeleteCascade(ctx, categoria.ID, true)
	if err != nil {
		t.Fatalf("borrar categoría con cascade: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("archivos devueltos = %v, quiero 2", files)
	}
	if got := countRows(t, db, "categorias"); got != 0 {
		t.Fatalf("categorías = %d, quiero 0", got)
	}
	if got := countRows(t, db, "productos"); got != 0 {
		t.Fatalf("productos = %d, quiero 0", got)
	}
	if got := countRows(t, db, "imagenes"); got != 0 {
		t.Fatalf("imágenes = %d, quiero 0", got)
	}
}

func TestUserFindAllLoadsPermissions(t *testing.T) {
	db := newTestDB(t)
	store := NewUserStore(db, auth.NewCryptManager())

	if _, err := store.Create(context.Background(), inputs.UserInput{
		Username: "admin",
		Email:    "admin@example.com",
		Password: testPassword(t),
		Activo:   true,
		Permisos: []string{"buses", "usuarios"},
	}); err != nil {
		t.Fatalf("crear usuario: %v", err)
	}

	users, err := store.FindAll(context.Background())
	if err != nil {
		t.Fatalf("listar usuarios: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("usuarios = %d, quiero 1", len(users))
	}
	if len(users[0].Permisos) != 2 || users[0].Permisos[0] != "buses" || users[0].Permisos[1] != "usuarios" {
		t.Fatalf("permisos = %v, quiero [buses usuarios]", users[0].Permisos)
	}
}

func TestVentaListLoadsItems(t *testing.T) {
	db := newTestDB(t)
	store := NewVentaStore(db)
	ctx := context.Background()

	if _, err := store.Create(ctx, inputs.VentaInput{
		Serie:         "FAC",
		ClienteNombre: "Cliente",
		Moneda:        "PEN",
		Items: []inputs.VentaItemInput{{
			Descripcion:        "Producto",
			Cantidad:           2,
			PrecioUnitario:     10,
			ImpuestoPorcentaje: 18,
		}},
	}, 1); err != nil {
		t.Fatalf("crear venta: %v", err)
	}

	ventas, _, err := store.List(ctx, 0, 10, domain.VentaFilters{})
	if err != nil {
		t.Fatalf("listar ventas: %v", err)
	}
	if len(ventas) != 1 {
		t.Fatalf("ventas = %d, quiero 1", len(ventas))
	}
	if len(ventas[0].Items) != 1 || ventas[0].Items[0].Descripcion != "Producto" {
		t.Fatalf("items = %+v, quiero el ítem de la venta", ventas[0].Items)
	}
}

func TestRequestLogInsert(t *testing.T) {
	db := newTestDB(t)
	logs := NewRequestLogStore(db)

	if err := logs.Insert(context.Background(), store.RequestLogEntry{
		RequestID:  "req-1",
		Method:     "GET",
		Route:      "/buses",
		Path:       "/buses",
		Status:     200,
		DurationMS: 12,
		Bytes:      128,
		IP:         "127.0.0.1",
		UserID:     1,
		UserAgent:  "test",
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("insertar request_log: %v", err)
	}
	if got := countRows(t, db, "request_logs"); got != 1 {
		t.Fatalf("request_logs = %d, quiero 1", got)
	}
}

func TestMigrationsApplyAll(t *testing.T) {
	db := newTestDB(t)

	var versions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&versions); err != nil {
		t.Fatalf("contar migraciones: %v", err)
	}
	if versions < 3 {
		t.Fatalf("migraciones aplicadas = %d, quiero al menos 3", versions)
	}
	if got := countRows(t, db, "request_logs"); got != 0 {
		t.Fatalf("request_logs inicial = %d, quiero 0", got)
	}
}

func TestVentaStockOnEmitAndAnnul(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	productos := NewProductoStore(db)
	ventas := NewVentaStore(db)

	categoria, err := NewCategoriaStore(db).Create(ctx, domain.Categoria{Nombre: "Bebidas", Activo: true})
	if err != nil {
		t.Fatalf("crear categoría: %v", err)
	}
	producto, err := productos.Create(ctx, domain.Producto{
		Nombre: "Agua", Precio: 2.5, Stock: 5, CategoriaID: categoria.ID, Activo: true,
	})
	if err != nil {
		t.Fatalf("crear producto: %v", err)
	}

	venta, err := ventas.Create(ctx, inputs.VentaInput{
		Serie:         "FAC",
		ClienteNombre: "Cliente",
		Moneda:        "PEN",
		Items: []inputs.VentaItemInput{{
			ProductoID:         &producto.ID,
			Descripcion:        "Agua",
			Cantidad:           2,
			PrecioUnitario:     2.5,
			ImpuestoPorcentaje: 18,
		}},
	}, 1)
	if err != nil {
		t.Fatalf("crear venta: %v", err)
	}
	if _, err := ventas.Emit(ctx, venta.ID); err != nil {
		t.Fatalf("emitir venta: %v", err)
	}
	actual, err := productos.FindByID(ctx, producto.ID)
	if err != nil {
		t.Fatalf("buscar producto: %v", err)
	}
	if actual.Stock != 3 {
		t.Fatalf("stock tras emitir = %d, quiero 3", actual.Stock)
	}

	if _, err := ventas.Annul(ctx, venta.ID, "prueba", 1); err != nil {
		t.Fatalf("anular venta: %v", err)
	}
	actual, err = productos.FindByID(ctx, producto.ID)
	if err != nil {
		t.Fatalf("buscar producto tras anular: %v", err)
	}
	if actual.Stock != 5 {
		t.Fatalf("stock tras anular = %d, quiero 5", actual.Stock)
	}
}

func TestVentaEmitRejectsInsufficientStock(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	productos := NewProductoStore(db)
	ventas := NewVentaStore(db)

	categoria, err := NewCategoriaStore(db).Create(ctx, domain.Categoria{Nombre: "Bebidas", Activo: true})
	if err != nil {
		t.Fatalf("crear categoría: %v", err)
	}
	producto, err := productos.Create(ctx, domain.Producto{
		Nombre: "Agua", Precio: 2.5, Stock: 1, CategoriaID: categoria.ID, Activo: true,
	})
	if err != nil {
		t.Fatalf("crear producto: %v", err)
	}
	venta, err := ventas.Create(ctx, inputs.VentaInput{
		Serie:         "FAC",
		ClienteNombre: "Cliente",
		Moneda:        "PEN",
		Items: []inputs.VentaItemInput{{
			ProductoID:         &producto.ID,
			Descripcion:        "Agua",
			Cantidad:           2,
			PrecioUnitario:     2.5,
			ImpuestoPorcentaje: 18,
		}},
	}, 1)
	if err != nil {
		t.Fatalf("crear venta: %v", err)
	}
	if _, err := ventas.Emit(ctx, venta.ID); err == nil {
		t.Fatal("se esperaba error por stock insuficiente")
	}
	actual, err := productos.FindByID(ctx, producto.ID)
	if err != nil {
		t.Fatalf("buscar producto: %v", err)
	}
	if actual.Stock != 1 {
		t.Fatalf("stock = %d, quiero 1 tras el rollback", actual.Stock)
	}
}

func TestMoneyCentsRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	productos := NewProductoStore(db)
	categoria, err := NewCategoriaStore(db).Create(ctx, domain.Categoria{Nombre: "Bebidas", Activo: true})
	if err != nil {
		t.Fatalf("crear categoría: %v", err)
	}
	producto, err := productos.Create(ctx, domain.Producto{
		Nombre: "Agua", Precio: 10.10, Stock: 10, CategoriaID: categoria.ID, Activo: true,
	})
	if err != nil {
		t.Fatalf("crear producto: %v", err)
	}
	actual, err := productos.FindByID(ctx, producto.ID)
	if err != nil {
		t.Fatalf("buscar producto: %v", err)
	}
	if math.Abs(actual.Precio-10.10) > 1e-9 {
		t.Fatalf("precio = %.4f, quiero 10.10", actual.Precio)
	}
}

func TestVentaMoneyUsesCents(t *testing.T) {
	db := newTestDB(t)
	ventas := NewVentaStore(db)
	venta, err := ventas.Create(context.Background(), inputs.VentaInput{
		Serie:         "FAC",
		ClienteNombre: "Cliente",
		Moneda:        "PEN",
		Items: []inputs.VentaItemInput{{
			Descripcion:        "Producto",
			Cantidad:           3,
			PrecioUnitario:     10.10,
			ImpuestoPorcentaje: 18,
		}},
	}, 1)
	if err != nil {
		t.Fatalf("crear venta: %v", err)
	}
	if math.Abs(venta.Subtotal.Float64()-30.30) > 1e-9 {
		t.Fatalf("subtotal = %.4f, quiero 30.30", venta.Subtotal.Float64())
	}
	if math.Abs(venta.Impuesto.Float64()-5.45) > 1e-9 {
		t.Fatalf("impuesto = %.4f, quiero 5.45", venta.Impuesto.Float64())
	}
	if math.Abs(venta.Total.Float64()-35.75) > 1e-9 {
		t.Fatalf("total = %.4f, quiero 35.75", venta.Total.Float64())
	}
}

func TestUniqueBusinessKeys(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	buses := NewBusStore(db)
	bus := domain.Bus{
		Placa: "ABC-123", Nombre: "Bus", Tipo: "BUS", Anio: 2020, Capacidad: 20,
		FechaCompra: time.Now().AddDate(-1, 0, 0), Precio: 1000, Peso: 10,
	}
	if _, err := buses.Create(ctx, bus); err != nil {
		t.Fatalf("crear bus: %v", err)
	}
	if _, err := buses.Create(ctx, bus); err == nil {
		t.Fatal("se esperaba conflicto por placa duplicada")
	}

	categorias := NewCategoriaStore(db)
	if _, err := categorias.Create(ctx, domain.Categoria{Nombre: "Bebidas", Activo: true}); err != nil {
		t.Fatalf("crear categoría: %v", err)
	}
	if _, err := categorias.Create(ctx, domain.Categoria{Nombre: "bebidas", Activo: true}); err == nil {
		t.Fatal("se esperaba conflicto por nombre de categoría duplicado")
	}

	users := NewUserStore(db, auth.NewCryptManager())
	base := inputs.UserInput{Password: testPassword(t), Activo: true}
	base.Username, base.Email = "usuario1", "persona@example.com"
	if _, err := users.Create(ctx, base); err != nil {
		t.Fatalf("crear usuario: %v", err)
	}
	base.Username, base.Email = "usuario2", "PERSONA@example.com"
	if _, err := users.Create(ctx, base); err == nil {
		t.Fatal("se esperaba conflicto por email duplicado")
	}
}

func TestRequestLogDeleteBefore(t *testing.T) {
	db := newTestDB(t)
	logs := NewRequestLogStore(db)
	ctx := context.Background()

	for i, created := range []time.Time{time.Now().AddDate(0, 0, -120), time.Now()} {
		if err := logs.Insert(ctx, store.RequestLogEntry{
			RequestID: fmt.Sprintf("req-%d", i+1),
			Method:    "GET",
			Route:     "/test",
			Path:      "/test",
			Status:    200,
			CreatedAt: created,
		}); err != nil {
			t.Fatalf("insertar request_log: %v", err)
		}
	}

	deleted, err := logs.DeleteBefore(ctx, time.Now().AddDate(0, 0, -90))
	if err != nil {
		t.Fatalf("borrar antiguos: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("borrados = %d, quiero 1", deleted)
	}
	if got := countRows(t, db, "request_logs"); got != 1 {
		t.Fatalf("request_logs = %d, quiero 1", got)
	}
}

func TestRequestLogListAndSummary(t *testing.T) {
	db := newTestDB(t)
	logs := NewRequestLogStore(db)
	ctx := context.Background()
	now := time.Now()

	entries := []store.RequestLogEntry{
		{RequestID: "1", Method: "GET", Route: "/buses", Path: "/buses", Status: 200, DurationMS: 10, CreatedAt: now},
		{RequestID: "2", Method: "GET", Route: "/buses", Path: "/buses", Status: 500, DurationMS: 30, CreatedAt: now},
		{RequestID: "3", Method: "POST", Route: "/ventas", Path: "/ventas", Status: 201, DurationMS: 20, CreatedAt: now},
	}
	for _, entry := range entries {
		if err := logs.Insert(ctx, entry); err != nil {
			t.Fatalf("insertar request_log: %v", err)
		}
	}

	page, err := logs.List(ctx, store.RequestLogFilters{Offset: 0, Limit: 2})
	if err != nil {
		t.Fatalf("listar request_logs: %v", err)
	}
	if page.Total != 3 || len(page.Data) != 2 || !page.HasMore {
		t.Fatalf("page = %+v, quiero total 3, 2 filas y has_more", page)
	}

	summary, err := logs.Summary(ctx, store.RequestLogFilters{})
	if err != nil {
		t.Fatalf("resumen request_logs: %v", err)
	}
	if summary.Total != 3 || summary.MaxDurationMS != 30 {
		t.Fatalf("resumen = %+v, quiero total 3 y max 30", summary)
	}
	if len(summary.TopRoutes) == 0 || len(summary.Errors) != 1 || summary.Errors[0].Status != 500 {
		t.Fatalf("resumen inesperado: %+v", summary)
	}
}

func ptrString(value string) *string { return &value }

// testPassword genera una contraseña válida en runtime para no versionar
// literales que Gitleaks confundiría con credenciales reales.
func testPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("generar contraseña de test: %v", err)
	}
	return "T" + hex.EncodeToString(b)
}
