# Seguridad — angular-go-template

Documento vivo con las reglas y decisiones de seguridad del proyecto. Aplicar
con criterio: no todas las reglas son obligatorias para todos los entornos.

---

## 1. Modelo de acceso por endpoint

Cada ruta declara **explícitamente** uno de estos niveles. No se pone
`AuthMiddleware(permiso)` por reflejo: se elige el mínimo necesario.

| Nivel | Implementación | Ejemplos |
|---|---|---|
| `public` | Sin middleware | Landing, catálogo público sin PII |
| `authenticated` | `AuthMiddleware()` | `/auth/me`, `/instalaciones` |
| `permission` | `AuthMiddleware("x")` | `/users` → `usuarios` |
| `owner` | `AuthMiddleware()` + comparar `claims.UserID` | `/archivos/{id}` |

Decisiones actuales:
- `/instalaciones`: **solo autenticado** (decisión del equipo). Cualquier
  usuario con sesión puede listar, crear, editar y eliminar instalaciones; no
  hay ownership ni permiso adicional. Es un módulo de demostración del template,
  no un modelo multi-tenant. Riesgo aceptado y documentado en
  [docs/flujos/instalaciones-mapas.md](docs/flujos/instalaciones-mapas.md).
- `/lab`: **solo autenticado** y compartido por diseño. Cualquier usuario puede
  crear tareas, ver las de todos y cancelarlas; los límites de concurrencia son
  la única protección. No debe exponerse en producción tal cual. Ver
  [docs/flujos/laboratorio.md](docs/flujos/laboratorio.md).
- `/documentos`: permiso `documentos`; el recurso es global para quien tenga ese
  permiso. Si en el futuro se requiere aislamiento por usuario, usar `user_id`
  (ya existe en la tabla `documentos`).
- `/documentos/jobs/{id}`: mismo criterio que `/documentos`. El job vive en
  memoria, dura `JOB_TTL_MINUTES` y es compartido para quien tenga el permiso.
- `/archivos`: `publico` sin login, `autenticado` con login y `propietario` solo
  para el dueño.
- `/auditoria`: permiso `auditoria`. Es solo lectura y consulta `request_logs`;
  no expone ni permite borrar filas desde la API.

---

## 2. Secretos y configuración

- `JWT_SECRET` es **obligatorio** y debe tener **32+ caracteres**. El backend
  no arranca si falta o es corto (`services.Config.Validate`).
- Generar con: `go run ./cmd/generate_secrets.go`.
- No hay valores por defecto de contraseñas ni de JWT en código ni en
  `.env.example`.
- `.env` está en `.gitignore` y nunca se commitea.
- `DB_PASSWORD` no tiene valor por defecto (`postgres` fue eliminado).
- `DB_SSLMODE` es configurable: `disable` en local o servidores sin TLS;
  `require`/`verify-full` cuando el servidor lo soporte. **No se fuerza.**
- `APP_ENV=production` activa validaciones estrictas al arrancar:
  `COOKIE_SECURE=true`, `JWT_STORE_ENABLED=true`,
  `JWT_LOAD_USER_ON_RENEW=true`, `PUBLIC_DIR` definido, `CORS_ORIGIN` solo
  HTTPS y `DB_SSLMODE` distinto de `disable` si `DB_TYPE=postgres`.
- No imprimir secretos en logs ni respuestas.

---

## 3. Primer administrador

No existe usuario por defecto. Para una base vacía:

```env
BOOTSTRAP_ADMIN_USERNAME=admin
BOOTSTRAP_ADMIN_PASSWORD=<mínimo 12 caracteres, no común>
BOOTSTRAP_ADMIN_EMAIL=admin@example.com
```

El usuario se crea con `must_change_password=1`; al iniciar sesión se le exige
cambiar la contraseña antes de acceder al resto de la API. Si
`BOOTSTRAP_ADMIN_PASSWORD` está vacío, no se crea ningún admin.

Para una base que ya tiene un admin creado con el seed anterior, rota su
contraseña sin necesitar la vieja:

```bash
cd back
NEW_PASSWORD='...' go run ./cmd/set_password -user USUARIO_ADMIN
```

---

## 4. Contraseñas

- Mínimo **12 caracteres**, máximo **72 bytes** (límite de bcrypt).
- Rechazo de contraseñas comunes (`password`, `admin123`, etc.) y de la
  contraseña igual al usuario (`services.ValidatePasswordForUser`).
- Al crear un usuario o resetear su contraseña, se marca
  `must_change_password` para que la cambie en el primer login.
- El cambio de contraseña revoca todos los tokens del usuario y limpia la cookie.
  Flujo completo: [docs/flujos/cambio-password.md](docs/flujos/cambio-password.md).

---

## 5. Login y fuerza bruta

Dos capas:

1. **nginx** (`deploy/nginx.conf`): `limit_req` 5 r/min con `burst=5` en
   `/template/api/auth/token` y 30 r/s en el resto de la API; `limit_conn` por IP.
2. **Go** (`auth.LoginLimiter`): 5 fallos por `IP + usuario` en 15 minutos →
   bloqueo 15 minutos, con `Retry-After`. Configurable con
   `LOGIN_MAX_ATTEMPTS`, `LOGIN_WINDOW_MINUTES`, `LOGIN_BLOCK_MINUTES`.

La clave incluye el usuario porque nginx no lo conoce. `X-Real-IP` /
`X-Forwarded-For` se usan detrás de nginx; si Go se expone directo, el límite
por usuario sigue protegiendo.

### CAPTCHA visible con PoW invisible

- `USE_CAPTCHA=true` activa el CAPTCHA. Es independiente de `APP_ENV`:
  `USE_CAPTCHA=false` lo apaga también en producción. `CAPTCHA_ENABLED` se acepta
  como alias legado.
- `GET /auth/captcha/status` indica al frontend si debe mostrar la tarjeta
  “No soy un robot” con imagen.
- `GET /auth/captcha` emite un token HMAC con `challenge`, dificultad, expiración
  (`CAPTCHA_TTL_SECONDS`, 120 s) y `SHA256(User-Agent)`. La dificultad base es
  `CAPTCHA_DIFFICULTY_BITS` (16) y escala hasta `CAPTCHA_MAX_DIFFICULTY_BITS`
  (22) por IP.
- El backend genera una imagen PNG con un código de 5 caracteres distorsionado.
  El código no se envía al cliente; se guarda en memoria y un código incorrecto
  consume el desafío para evitar fuerza bruta sobre la imagen.
- El cliente resuelve además `SHA256(challenge + ":" + nonce)` en un Web Worker.
  El servidor comprueba firma, expiración, User-Agent, PoW, código visual y
  consumo one-time. El registro vive en memoria y se limpia al expirar; es por
  proceso. Con varias instancias hace falta un store compartido.
- `CAPTCHA_SECRET` separado es lo recomendado; si está vacío se deriva de
  `JWT_SECRET` con dominio separado.
- Rate limit por IP con token bucket:
  `CAPTCHA_CHALLENGE_PER_MINUTE`/`CAPTCHA_CHALLENGE_BURST` para emitir desafíos,
  `CAPTCHA_FAILURE_PER_MINUTE`/`CAPTCHA_FAILURE_BURST` para fallos de
  honeypot/CAPTCHA y `LOGIN_IP_PER_MINUTE`/`LOGIN_IP_BURST` para intentos de
  login. `LoginLimiter` mantiene el bloqueo por `IP + usuario` solo para fallos
  de contraseña. El formulario incluye un honeypot `website`.

---

## 6. Subidas de archivos

- Límite global de body en `api/middleware.go`: **2 MiB** para JSON y **120 MiB**
  para subidas (`/archivos`, `/{categorias,productos}/{id}/imagenes`). Si se
  excede, la API responde `413 request_too_large`.
- Límite total por petición: 100 MB (`http.MaxBytesReader`) y 100 MB por archivo.
- Máximo 20 archivos por carga; imágenes 64 MB totales y 32 MB por archivo.
- Validación de **extensión + magic bytes** (`http.DetectContentType`).
- **Nombre generado por el servidor** (timestamp + 16 bytes aleatorios); el
  nombre original solo se guarda como metadato.
- `safeFileName` rechaza `..`, separadores y bytes nulos, incluso para filas
  antiguas de la BD.
- La visibilidad es **fail-closed**: si falta se usa `propietario`; un valor
  inválido responde `400`. El listado oculta los `propietario` de otros usuarios.
- Documentos se sirven con `Content-Disposition: attachment` y
  `X-Content-Type-Options: nosniff`.
- nginx bloquea `/template/archivos`; solo Go sirve archivos privados.

---

## 7. Exportaciones

`report.safeCell` neutraliza valores que empiezan por `= + - @` y limpia
caracteres de control en Excel. Aunque excelize escribe strings como shared
strings (no fórmulas), la protección se mantiene para futuros exports CSV.

---

## 8. Sesiones JWT y revocación

- El JWT es stateless; la revocación se apoya en el claim `jti` y en
  `JWTStore` (en memoria). Cada token registra `jti -> userID` y su expiración.
- Con `JWT_STORE_ENABLED=true` (default), el `jti` debe existir en **cada**
  request. Si falta (logout, cambio de contraseña, permisos/estado cambiados,
  usuario eliminado o reinicio del backend) la API responde
  `401 session_expired` y borra la cookie: hay que iniciar sesión de nuevo.
- La renovación deslizante (`JWT_RENEW_MINUTES`) genera un token nuevo y **rota
  el jti**; el anterior se elimina para no acumular entradas.
- Las entradas vencidas se purgan al consultarlas y, en bloque, cuando el mapa
  supera 1024 tokens.
- `OptionalAuthMiddleware` (imágenes y archivos) también valida el `jti`, así
  que un token revocado no accede a recursos `autenticado`/`propietario`.
- Los streams SSE guardan `userID`, `jti` y expiración. Se cierran al logout
  (por `jti`) y al cambiar permisos, estado, contraseña o borrar el usuario
  (por `userID`). Además se revalidan cada `SSE_REVALIDATE_SECONDS` y tienen
  una vida máxima de `SSE_MAX_MINUTES`.
- Limitación: el store es por proceso. Con varias instancias hace falta un store
  compartido (BD/Redis) para revocación global. Reiniciar invalida las sesiones;
  es una decisión de seguridad deliberada.

---

## 9. Servidor Go

`cmd/server/main.go` configura:

```go
ReadHeaderTimeout: 10 * time.Second
ReadTimeout:       30 * time.Second
IdleTimeout:       120 * time.Second
MaxHeaderBytes:    1 << 20
```

`WriteTimeout` queda en 0 por el endpoint SSE de mensajes. Para otros handlers
de larga duración, usar `http.NewResponseController(w).SetWriteDeadline`.

`api/router.go` y `api/middleware.go` añaden:

- `securityHeaders`: `X-Content-Type-Options`, `X-Frame-Options`,
  `Referrer-Policy`, `Permissions-Policy` y CSP (`default-src 'none'`) para la API.
- `limitBody`: 2 MiB por defecto y 120 MiB en subidas; responde `413` con
  `request_too_large`.
- `middleware.Timeout`: 30 s en grupos JSON, 2 min en reportes/documentos y
  5 min en archivos. `/sse` y `/lab` quedan sin timeout por ser largos.
- CORS por allowlist (`CORS_ORIGIN` admite lista separada por comas), con
  `Vary: Origin` y sin reflejar orígenes no configurados.
- Logging: el logger de peticiones registra método, ruta, estado, duración, IP
  y usuario (nunca la query string) para no almacenar búsquedas con PII. La tabla
  `` debe tener una política de retención (por ejemplo, 90 días).
- Respuestas JSON y descargas sensibles llevan `Cache-Control: no-store`.

---

## 10. Dependencias

- Go: toolchain parcheado (`go 1.27.5`) y `govulncheck ./...`.
- Node: `bun audit --omit=dev` sin `high`/`critical`.
- `exceljs 4.4.0` arrastra advisories moderados (`uuid`, `archiver`, `glob`,
  `minimatch`) sin parche upstream. Riesgo aceptado: se usa en el navegador para
  generar archivos, no procesa entradas no confiables en servidor. Revisar al
  actualizar exceljs.
- `vitest` se mantiene en la última 4.x (dev).
- `github.com/golang-jwt/jwt/v5 v5.3.1`: no afectado por
  GHSA-mh63-6h87-95cp / CVE-2025-30204 (corregido en 5.2.2). La validación fija
  `HS256`, exige `exp`, verifica `iat` y rechaza tokens mayores a 4 KiB.
- `jose@6.2.15` (npm) es dependencia transitiva **solo de desarrollo** de
  `@angular/cli`; no entra al bundle de producción y `bun audit` no la marca. El
  aviso no revisado GHSA-m523-xm42-q7ff apunta a `jose@6.0.10` y no aplica.
- Dependabot semanal (`.github/dependabot.yml`) para Go modules, npm y GitHub
  Actions.
- Gitleaks: los secretos de test se generan en runtime; `.gitleaksignore`
  conserva el fingerprint del falso positivo histórico (`auth_test.go`). No se
  permite añadir credenciales reales ni de ejemplo con forma de secreto.
- El toolchain local debe ser **1.27.5+**: `govulncheck` reporta avisos de la
  stdlib corregidos en 1.27.4/1.27.5 (GO-2026-6859, GO-2026-7037/7038/7039,
  GO-2026-7049/7051/7052). Ajustar también el `go-version` del CI al parchear.
- CI: `.github/workflows/security.yml` ejecuta `go vet`, `go test -race ./...`,
  `govulncheck`, `bun audit --omit=dev` y `gitleaks`.

---

## 11. Despliegue (nginx)

- Producción: TLS 1.2+, redirect 80→443, HSTS.
- `client_max_body_size 120M`, timeouts de body/header/send.
- `limit_req` / `limit_conn` en auth y API.
- Bloquear archivos ocultos (`.env`, `.git`) y `/template/archivos`.
- No exponer el puerto de Go directamente a Internet.
- Cabeceras de seguridad activas en el `server`: `X-Content-Type-Options`,
  `X-Frame-Options`, `Referrer-Policy` y `Permissions-Policy`. HSTS vive en el
  bloque TLS. CSP se aplica solo en la API para no romper la SPA.

---

## 12. Si se expone un secreto

1. **Rotarlo primero** (el historial no des-expone nada).
2. Hacer backup: `git bundle create backup.bundle --all`.
3. Reescribir con `git filter-repo --replace-text replacements.txt`.
4. `git push --force --all` y avisar a colaboradores para re-clonar.
5. GitHub conserva objetos antiguos un tiempo; para purga total, borrar/recrear
   el repo o contactar soporte.

---

## 13. Validación de entrada

Los handlers validan en servidor con tres perfiles deliberadamente distintos
(permisivo, estándar y estricto) para que el template muestre varias estrategias.
Las reglas viven en `back/services/validation.go` y
`back/api/handlers/validation.go`. Detalle:
[docs/arquitectura/validaciones.md](docs/arquitectura/validaciones.md).

Las contraseñas **no** se recortan al decodificar JSON ni al perder el foco en
el frontend: un espacio puede formar parte del secreto.

---

## 14. Checklist antes de desplegar

- [ ] `JWT_SECRET` generado y de 32+ caracteres.
- [ ] `APP_ENV=production` con `COOKIE_SECURE`, JWT store/load y TLS de BD.
- [ ] Sin `BOOTSTRAP_ADMIN_PASSWORD` en producción después del primer login.
- [ ] `COOKIE_SECURE=true` y HTTPS/HSTS activos.
- [ ] Un usuario inactivo no puede iniciar sesión y un cambio de permisos
      revoca su sesión y cierra su SSE.
- [ ] CAPTCHA activo: se muestra la imagen, el código visual + PoW son válidos,
      honeypot rechaza bots y reusar un token devuelve `captcha_failed`.
- [ ] `bun audit --omit=dev` y `govulncheck ./...` limpios.
- [ ] Revisar que Dependabot no tenga alertas abiertas de JWT/dependencias.
- [ ] `limit_req` de login probado (429 tras 5 intentos).
- [ ] `go test ./...` (y `-race` en CI) pasa.
- [ ] Reiniciar el backend invalida sesiones (`401 session_expired`).
- [ ] JSON grande devuelve `413` y una subida válida de 100 MB sigue funcionando.
- [ ] Cabeceras de seguridad presentes en SPA y API.
- [ ] Subida rechaza archivo con extensión válida pero contenido falso.
- [ ] `/instalaciones` y documentos revisados con su nivel de acceso.
- [ ] Logs sin secretos ni PII.

---

## 15. Estado compartido (Redis)

Con `STATE_BACKEND=redis` la revocación JWT, los rate limits de login/captcha,
la caché de mensajes activos y el fan-out de SSE pasan a Redis (o cualquier
servidor compatible con RESP). Detalle:
[docs/arquitectura/estado-compartido.md](docs/arquitectura/estado-compartido.md).

- Si alguna capacidad resuelve `redis`, el backend hace `PING` al arrancar y
  **no inicia** sin conexión (fail-fast): seguir en memoria en silencio daría
  una falsa sensación de revocación compartida.
- La contraseña de `REDIS_URL` se redacta antes de escribirla en logs.
- Degradación por capacidad: JWT fail-closed (`401`, pide login nuevo), rate
  limits con fallback local, caché de activos vuelve a la BD, SSE entrega en
  local aunque el bus falle, jobs siguen solo en memoria local si Redis no
  responde al guardar, y el CAPTCHA verifica contra el visual local de la
  instancia emisora.
- El canal Pub/Sub de SSE no lleva firma. En entornos multi-tenant restringir
  con ACLs de Redis 8/Valkey por usuario de conexión.
