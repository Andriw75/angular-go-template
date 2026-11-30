# Migraciones y evolución del esquema

El backend aplica migraciones versionadas al arrancar (`DB.Migrate`). Ya no se
depende solo de `CREATE TABLE IF NOT EXISTS`: cada cambio queda registrado en
`schema_migrations`.

## Versiones actuales

| Versión | Nombre | Contenido |
| --- | --- | --- |
| 1 | `initial_schema` | Todas las tablas e índices base. |
| 2 | `unique_business_keys` | Claves únicas de placa, username, email y nombre de categoría. |
| 3 | `request_logs` | Tabla e índices de auditoría HTTP. |
| 4 | `money_cents` | Convierte importes históricos a céntimos. |

La migración 1 usa `schema()` como definición base para que una base nueva
nazca completa. Las migraciones 2-4 son idempotentes o están pensadas para
aplicarse una sola vez. Si una base antigua tiene duplicados en las claves
únicas, la migración fallará: limpia los duplicados o recrea la base.

> **Bases anteriores a este sistema de migraciones:** no se actualizan solas.
> Si una base vieja no tiene `schema_migrations` y le faltan columnas, el
> arranque falla en `ValidateSchema`. En desarrollo/pruebas, borra
> `back/data/template.db` y vuelve a arrancar. Si hay datos que conservar, crea
> una migración de compatibilidad específica antes de la validación.

> Para desarrollo/pruebas se puede borrar `back/data/template.db`; el template
> vuelve a crear el esquema y siembra los permisos.

## Añadir una migración

En `back/infrastructure/database/migrations.go`, añade una entrada con la
siguiente versión:

```go
{
    Version: 5,
    Name:    "descripcion_corta",
    Up: func(ctx context.Context, tx *sql.Tx) error {
        _, err := tx.ExecContext(ctx, `ALTER TABLE ...`)
        return err
    },
},
```

Reglas:

- No reordenar ni reutilizar versiones ya publicadas.
- Usar SQL compatible con SQLite y PostgreSQL o ramificar por `d.dialect`.
- Una migración debe ser transaccional y tolerar bases nuevas.
- Después de migrar se ejecuta `ValidateSchema`; si falta una tabla/columna, el
  backend no arranca.

## Claves únicas

Se crean índices únicos sobre expresiones `LOWER(...)`:

- `buses.placa`
- `users.username`
- `users.email`
- `categorias.nombre`

Los handlers normalizan placas a mayúsculas y los stores traducen la violación
de unicidad a `409 conflict`.

## Auditoría de peticiones

`request_logs` guarda una fila por petición HTTP:

| Columna | Contenido |
| --- | --- |
| `request_id` | ID de chi para correlación. |
| `method` | Método HTTP. |
| `route` | Patrón de ruta (`/buses/{id}`), no solo la URL. |
| `path` | Path real sin query string. |
| `status` | Código HTTP. |
| `duration_ms` | Duración en milisegundos. |
| `bytes` | Bytes escritos. |
| `ip` | IP del cliente (cabeceras de nginx o `RemoteAddr`). |
| `user_id` | Usuario autenticado, `0` si es anónimo. |
| `user_agent` | User-Agent truncado. |
| `creado_en` | Fecha UTC en formato ISO. |

No se guarda la query string para no almacenar filtros con datos personales.
La escritura es asíncrona con buffer; si la base está lenta, se descartan filas
y se avisa por log en lugar de añadir latencia a la petición.

Consultas útiles:

```sql
-- Rutas más solicitadas (pasa :desde como fecha ISO UTC)
SELECT route, method, COUNT(*) AS total,
       AVG(duration_ms) AS promedio_ms,
       MAX(duration_ms) AS max_ms
FROM request_logs
WHERE creado_en >= :desde
GROUP BY route, method
ORDER BY total DESC;

-- Rutas más lentas
SELECT route, method, COUNT(*) AS total,
       ROUND(AVG(duration_ms), 2) AS promedio_ms
FROM request_logs
GROUP BY route, method
HAVING COUNT(*) >= 10
ORDER BY promedio_ms DESC;

-- Errores por ruta
SELECT route, status, COUNT(*) AS total
FROM request_logs
WHERE status >= 500
GROUP BY route, status
ORDER BY total DESC;
```

Se recomienda una política de retención (por ejemplo, borrar filas con más de
90 días) si el volumen crece.

## Dinero en céntimos

Las columnas monetarias (`buses.precio`, `productos.precio`, totales de ventas e
ítems) se guardan como `BIGINT` en céntimos. `domain.Money` centraliza la
conversión y el redondeo; la API sigue exponiendo números decimales para el
frontend. La migración 4 convierte datos existentes de unidades a céntimos.
