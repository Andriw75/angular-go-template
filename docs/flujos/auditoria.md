# Auditoría de peticiones HTTP

## Resumen

Módulo de solo lectura sobre la tabla `request_logs`. Registra cada petición que
llega a la API y permite consultar rutas más usadas, más lentas y errores.

- Requiere el permiso **`auditoria`**.
- La escritura ocurre en segundo plano; no bloquea la petición original.
- No se guarda la query string para no almacenar filtros con datos personales.
- Retención configurable con `REQUEST_LOG_RETENTION_DAYS` (90 por defecto, `0`
  desactiva la limpieza).

## Endpoints

| Método | Ruta | Permiso | Descripción |
| --- | --- | --- | --- |
| `GET` | `/auditoria` | `auditoria` | Listado paginado con filtros. |
| `GET` | `/auditoria/resumen` | `auditoria` | Totales, top rutas, rutas lentas y errores. |

Filtros comunes:

- `desde`, `hasta` (`YYYY-MM-DD`)
- `method`
- `route` (coincidencia parcial)
- `status`
- `user_id`
- `offset`, `limit` (máximo 200)

## Modelo

`back/store/request_log.go` define `RequestLogEntry`:

| Campo | Descripción |
| --- | --- |
| `request_id` | ID de chi para correlación con logs. |
| `method` | Método HTTP. |
| `route` | Patrón de ruta (`/buses/{id}`). |
| `path` | Path real sin query string. |
| `status` | Código HTTP. |
| `duration_ms` | Duración. |
| `bytes` | Bytes escritos. |
| `ip` | IP del cliente. |
| `user_id` | Usuario autenticado o `0`. |
| `user_agent` | User-Agent truncado. |
| `creado_en` | Fecha UTC. |

## Escritura

`requestLogger` en `back/api/logging.go` crea un `RequestLogEntry` y lo encola en
`services.RequestLogWriter`. El writer escribe con un contexto de 2 segundos y
descarta la fila si el buffer está lleno, para no añadir latencia.

La retención corre al arrancar y cada 24 h (`services.RunRequestLogRetention`).
Borra filas anteriores al corte y registra cuántas eliminó.

## Consultas de ejemplo

```sql
-- Rutas más solicitadas
SELECT route, method, COUNT(*) AS total,
       AVG(duration_ms) AS promedio_ms,
       MAX(duration_ms) AS max_ms
FROM request_logs
GROUP BY route, method
ORDER BY total DESC;

-- Rutas más lentas
SELECT route, method, COUNT(*) AS total,
       AVG(duration_ms) AS promedio_ms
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

## Limpieza manual

```sql
DELETE FROM request_logs WHERE creado_en < '2026-01-01T00:00:00Z';
```

En producción conviene mantener una retención acotada (por ejemplo 90 días) por
privacidad y tamaño de la base.
