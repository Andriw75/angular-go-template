# angular-go-template

Template full-stack con **Go + chi** en el backend y **Angular 21 standalone +
signals** en el frontend. Incluye autenticación con JWT en cookie, permisos,
SSE, archivos públicos/privados, tienda, ventas, documentos y reportes.

## Stack

| Carpeta | Tecnología | Rol |
| --- | --- | --- |
| `back/` | Go 1.26, chi, JWT, bcrypt, SQLite/PostgreSQL | API REST en `:8080` |
| `front/` | Angular 21 standalone, signals, Vitest | SPA servida bajo `/template/` |
| `deploy/` | nginx | SPA, estáticos y proxy `/template/api/` |

## Requisitos

- Go 1.26+
- Node.js 22+
- nginx (solo para despliegue)
- SQLite (por defecto) o PostgreSQL

## Quickstart (SQLite)

```bash
cd back
cp .env.example .env
# edita .env y define JWT_SECRET (32+ caracteres) y BOOTSTRAP_ADMIN_PASSWORD
go run ./cmd/generate_secrets.go
go run ./cmd/server
```

En otra terminal:

```bash
cd front
bun install
bun run start
```

La SPA queda en `http://localhost:4200` y consume la API según
`front/src/environments/environment.ts`.

No hay usuario por defecto: el primer admin se crea con
`BOOTSTRAP_ADMIN_USERNAME` / `BOOTSTRAP_ADMIN_PASSWORD` y debe cambiar la
contraseña en el primer login.

## Comandos útiles

```bash
# backend
cd back
go build ./...
go vet ./...
go test ./...

# frontend
cd front
bun run test
bun run build
```

Con `air` (backend) y `ng serve` (frontend) los cambios se recargan solos.

## Configuración

- Variables del backend: `back/.env.example`.
- Entorno de desarrollo del frontend: `front/src/environments/environment.ts`.
- Build de producción: `front/src/environments/environment.prod.ts` (rutas
  relativas `/template/api` y `/template/public`, sustituido por
  `angular.json`).
- Despliegue con nginx: `deploy/README.md`.

## Documentación

- Arquitectura y checklist para módulos nuevos:
  [docs/arquitectura/modulos.md](docs/arquitectura/modulos.md).
- Validaciones y perfiles (permisivo/estándar/estricto):
  [docs/arquitectura/validaciones.md](docs/arquitectura/validaciones.md).
- Migraciones, claves únicas y auditoría de peticiones:
  [docs/arquitectura/migraciones.md](docs/arquitectura/migraciones.md).
- Flujos de negocio: [docs/flujos/](docs/flujos/).
- Reglas y decisiones de seguridad: [SECURITY.md](SECURITY.md).
- Diagramas: [docs/diagramas/README.md](docs/diagramas/README.md).

## Decisiones intencionales del template

- **Laboratorio** y **mapas** son módulos compartidos: cualquier usuario
  autenticado puede usarlos. Está documentado como riesgo aceptado; no los
  expongas en producción sin añadir permisos, ownership o un flag de entorno.
- Los archivos `autenticado` requieren sesión; los `propietario`, solo su dueño.
- Las contraseñas no se recortan ni se registran.
- Las validaciones de servidor son la fuente de verdad; el frontend solo mejora
  la experiencia.

## Licencia

Ver [LICENSE](LICENSE).
