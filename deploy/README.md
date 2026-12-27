# Deploy — Template (back + front)

Configuración de despliegue para el proyecto **template**.

```
template/
├── back/            # API Go (chi) — puerto 8080
├── front/           # Angular 21 (standalone) — build /template/
└── deploy/
    ├── nginx.conf   # server block para nginx (puerto 5000)
    └── README.md
```

---

## 1. Entorno del frontend

### Desarrollo (local)

`front/src/environments/environment.ts` se usa con `ng serve` y apunta a la API
directa:

```ts
export const environment = {
  API_URL: 'http://localhost:8080', // Go API directa (CORS → localhost:4200)
  MEDIA_URL: 'http://localhost:5000/template/public',
};
```

> La API se consume directo en `localhost:8080` (sin pasar por nginx). Lo
> público (archivos `publico` e imágenes de entidades activas) lo sirve nginx
> desde `PUBLIC_DIR/public`; lo restringido lo sirve la API.

### Producción / Deploy

El build de producción reemplaza `environment.ts` por
`front/src/environments/environment.prod.ts` (configurado en `angular.json`).
Ese archivo usa rutas relativas, así que funciona detrás de nginx sin editar
IPs ni recompilar:

```ts
export const environment = {
  API_URL: '/template/api',
  MEDIA_URL: '/template/public',
};
```

Si la API vive en otro origen, edita `environment.prod.ts` antes del build.

> En deploy **todo** pasa por nginx (puerto 5000): el frontend, los archivos
> públicos y la API vía `/template/api/` (nginx hace proxy a `127.0.0.1:8080`).

---

## 2. Backend (Go)

```powershell
cd back
go build -o server.exe ./cmd/server
```

Variables de entorno (`back/.env`) mínimas:

```
SERVER_PORT=:8080
DB_TYPE=sqlite          # sqlite | postgres
DB_PATH=data/template.db
PUBLIC_DIR=<RUTA_NGINX>\html\template
```

Para usar PostgreSQL:

```
DB_TYPE=postgres
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=
DB_NAME=template
DB_SSLMODE=disable
```

> Al arrancar, el backend crea las tablas si no existen y siembra los permisos
> base. **No crea ningún usuario por defecto**: define
> `BOOTSTRAP_ADMIN_USERNAME` / `BOOTSTRAP_ADMIN_PASSWORD` en `.env` para el
> primer administrador. La contraseña debe tener 12+ caracteres y se fuerza el
> cambio en el primer login. No hay modo mock.
>
> `PUBLIC_DIR` llega **hasta `template`**. Lo público vive en
> `PUBLIC_DIR/public` y lo sirve nginx:
>
> - Imágenes de entidades activas → `public/imagenes`.
> - Archivos `publico` → `public/archivos`.
>
> Lo restringido vive en `PUBLIC_DIR/archivos`, que nginx bloquea, y lo sirve
> Go:
>
> - Imágenes de entidades inactivas → `archivos/imagenes`.
> - Archivos `autenticado`/`propietario` → `archivos`.
>
> El servidor crea todas las carpetas automáticamente y mueve los archivos al
> cambiar la visibilidad o el estado de la entidad.

Ejecutar:

```powershell
.\server.exe
```

---

## 3. Frontend (Angular)

```powershell
cd front
bun install
# build con base-href para que funcione bajo /template/
bun run build -- --base-href=/template/
```

Copiar el resultado a la carpeta que sirve nginx:

```powershell
# el build genera front/dist/front
Copy-Item -Recurse -Force .\dist\front\* "<RUTA_NGINX>\html\template\"
```

> El build de producción usa `environment.prod.ts`; no necesitas editar
> `environment.ts` para deploy.

---

## 4. nginx

1. Copia el contenido de `deploy/nginx.conf` dentro del bloque `http { ... }` de tu
   `nginx.conf` (o en un include).
2. Recarga la configuración:

```powershell
nginx -s reload
```

### Rutas servidas (puerto 5000)

| Ruta                        | Origen                                     |
| --------------------------- | ------------------------------------------ |
| `/template/`                | Frontend (`html/template`)                 |
| `/template/public/`         | Estáticos (`html/template/public/`)        |
| `/template/public/imagenes/`| Imágenes públicas (entidades activas)      |
| `/template/public/archivos/`| Archivos públicos (`visibilidad=publico`)  |
| `/template/api/`            | Proxy → `127.0.0.1:8080` (Go API)          |

> `proxy_pass http://127.0.0.1:8080/;` (con `/` final) hace que
> `/template/api/auth/token` llegue al backend como `/auth/token`, tal como están
> registradas las rutas del router Go.

### Seguridad HTTP

- nginx añade `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy` y
  `Permissions-Policy` en el `server` y en `/template/public/`. HSTS va en el
  bloque TLS.
- La API añade las mismas cabeceras más CSP (`default-src 'none'`); no se aplica
  CSP a la SPA para no romper Angular.
- CORS lo aplica Go con allowlist: `CORS_ORIGIN` admite una lista separada por
  comas. Los orígenes no configurados no reciben cabeceras CORS.
- Límite de body: `client_max_body_size 120M` en nginx; en Go, 2 MiB para JSON y
  120 MiB para subidas (`413 request_too_large`).
- Timeouts por grupo en Go: 30 s JSON, 2 min reportes/documentos, 5 min archivos.
  `/sse` y `/lab` quedan sin timeout por ser operaciones largas.

---

## Estado compartido (opcional)

`deploy/redis/` contiene un compose con Redis 8 (o Valkey cambiando `.env`)
para compartir entre instancias la revocación JWT, los rate limits, la caché de
mensajes activos y el fan-out de SSE. Ver [redis/README.md](redis/README.md) y
[docs/arquitectura/estado-compartido.md](../docs/arquitectura/estado-compartido.md).
Sin `STATE_BACKEND=redis` el template sigue funcionando con estado en memoria.

---

## Flujo resumido

| Modo    | API_URL                     | MEDIA_URL                              | Imágenes activas / públicas          | Imágenes restringidas              |
| ------- | --------------------------- | -------------------------------------- | ------------------------------------ | ---------------------------------- |
| Dev     | `http://localhost:8080`     | `http://localhost:5000/template/public`| `PUBLIC_DIR\public\imagenes`         | `PUBLIC_DIR\archivos\imagenes`     |
| Deploy  | `http://IP:5000/template/api` | `http://IP:5000/template/public`      | `PUBLIC_DIR\public\imagenes`         | `PUBLIC_DIR\archivos\imagenes`     |

> Archivos: los `publico` van a `PUBLIC_DIR\public\archivos` (nginx); los
> `autenticado`/`propietario` a `PUBLIC_DIR\archivos` (API).
