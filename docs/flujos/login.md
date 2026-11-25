# Flujo de login

## Resumen

El frontend envía `username` y `password` a `POST /auth/token`. Antes de validar
la contraseña, el backend puede exigir un **CAPTCHA** (proof-of-work firmado +
honeypot) que el navegador resuelve en un Web Worker. El widget visible es un
checkbox “No soy un robot”; el puzzle criptográfico ocurre en segundo plano. Si
el desafío es válido, valida la contraseña contra el hash bcrypt almacenado y, si
es correcta, responde con los datos del usuario y establece una cookie
**HttpOnly** con el JWT.

> Importante: la contraseña **no** se guarda en cookies ni en el frontend.
> Se envía en el cuerpo del request y se descarta. Lo que persiste es el token
> JWT en una cookie HttpOnly, inaccesible para JavaScript.

## Secuencia (login inicial)

```
Usuario            LoginComponent        AuthService             API Go
  |                     |                    |                     |
  |-- usuario/clave --->|                    |                     |
  |                     |-- login(u,p) ----->|                     |
  |                     |                    |-- POST /auth/token ->|
  |                     |                    |   (form-urlencoded) |
  |                     |                    |                     |-- bcrypt.Compare
  |                     |                    |                     |-- genera JWT
  |                     |                    |<-- 200 + Set-Cookie -|
  |                     |<-- UserResponse ---|                     |
  |                     |-- user.set(u)      |                     |
  |                     |-- navigate(/dashboard o /change-password)|
  |                     |                    |                     |
  |          authGuard ve user != null y permite sin llamar a la API
```

## Backend

1. Rutas: `GET /auth/captcha/status` (interruptor público),
   `GET /auth/captcha` (desafío público) y `POST /auth/token`
   (`back/api/router.go`), sin autenticación previa.
2. Handler `AuthHandler.Token` (`back/api/handlers/auth.go`):
   - Lee `username` y `password` con `r.PostFormValue` (el frontend envía
     `application/x-www-form-urlencoded`); las credenciales en la query se
     rechazan para no dejarlas en logs.
   - Si falta alguno, responde `400`.
   - Si el campo honeypot `website` llega con valor, responde `401`.
   - Si `USE_CAPTCHA=true`, exige `captcha_token` + `captcha_nonce`;
     un fallo responde `400 captcha_required` o `400 captcha_failed`.
   - Valida credenciales con `UserStore.IsValidPassword`:
     - Busca el usuario por `username`.
     - Compara con `bcrypt.CompareHashAndPassword`.
     - Si el usuario no existe, la contraseña no coincide o `activo=false`,
       responde `401 {"error":"invalid credentials"}`.
   - Genera el JWT con `JWTManager.Generate`.
   - Escribe la cookie y responde `200` con `UserResponse`
     (`id`, `username`, `email`, `activo`, `permisos`, `must_change_password`);
     el hash nunca se expone.
3. JWT (`back/infrastructure/auth/jwt.go`):
   - Firma `HS256` con `JWT_SECRET`.
   - Claims: `user_id`, `username`, `email`, `activo`, `permisos`,
     `must_change_password` y `jti`.
   - Expiración: `JWT_EXPIRATION_MINUTES` (15 por defecto).
   - Validación: solo `HS256`, `exp` obligatorio, `iat` verificado y tamaño
     máximo de 4 KiB (descarta `alg=none`, otras variantes HMAC y tokens
     sobredimensionados).
   - El `jti` se registra en `JWTStore` en memoria si `JWT_STORE_ENABLED=true`.
4. Cookie de sesión:
   - Nombre: `COOKIE_NAME` (por defecto `access_token_go`).
   - `HttpOnly: true`, `Path: /`, `SameSite: Strict`.
   - `Secure` según `COOKIE_SECURE` (`false` en local, `true` detrás de HTTPS).
   - `Expires = ahora + JWT_EXPIRATION_MINUTES`.

## CAPTCHA visual con PoW invisible

Sin servicios de terceros. `USE_CAPTCHA` es el único interruptor y no depende de
`APP_ENV`. El usuario ve una tarjeta “No soy un robot” con:

- una imagen PNG generada en el backend con un código de 5 caracteres
  distorsionado (fondo, ruido, líneas, colores y onda);
- un input para escribir el código;
- un botón para cambiar la imagen.

El proof-of-work se resuelve en un Web Worker al enviar el login, invisible para
el usuario.

1. El login consulta `GET /auth/captcha/status` para saber si mostrar la tarjeta.
2. Si está activa, pide `GET /auth/captcha`. El backend genera:
   - `id`, `challenge` aleatorio y dificultad (16 bits base, máximo 22);
   - código visual, lo renderiza a PNG y guarda la respuesta en memoria;
   - firma HMAC-SHA256 con `CAPTCHA_SECRET`.
3. La respuesta incluye `token`, `challenge`, `difficulty`, `expires_in`
   (`CAPTCHA_TTL_SECONDS`, 120 s) y `visual.image` como
   `data:image/png;base64,...`. El código **no** viaja al cliente.
4. Al enviar, el frontend resuelve el PoW:
   `SHA256(challenge + ":" + nonce)` con `difficulty` bits iniciales en cero.
5. `POST /auth/token` envía `captcha_token`, `captcha_nonce` y
   `captcha_answer`. El backend comprueba firma, expiración, propósito,
   **User-Agent**, PoW, código visual y que el `id` no se haya usado antes.
6. Un código incorrecto consume el desafío para evitar fuerza bruta sobre la
   imagen; el usuario recibe una imagen nueva.
7. El registro de tokens y respuestas visuales vive **en memoria** y se limpia
   al expirar. Es válido para una instancia; con varias instancias haría falta un
   store compartido (BD/Redis).
8. `USE_CAPTCHA=false` desactiva la exigencia y oculta la tarjeta; el endpoint de
   estado responde `{ "enabled": false }`.
9. Rate limit por IP con token bucket:
   - `CAPTCHA_CHALLENGE_PER_MINUTE` / `CAPTCHA_CHALLENGE_BURST` para emitir
     desafíos;
   - `CAPTCHA_FAILURE_PER_MINUTE` / `CAPTCHA_FAILURE_BURST` para fallos de
     honeypot/CAPTCHA;
   - `LOGIN_IP_PER_MINUTE` / `LOGIN_IP_BURST` para intentos de login por IP;
   - `LoginLimiter` sigue bloqueando por `IP + usuario` tras varios fallos de
     contraseña. Los fallos de CAPTCHA ya **no** bloquean la cuenta de un usuario
     concreto.

## Frontend

1. Ruta `/login` (`front/src/app/app.routes.ts`) protegida por `loginGuard`.
2. `LoginComponent` (`front/src/app/components/login/login.ts`):
   - Signals `username`, `password`, `honeypot`, `error`, `isLoading`,
     `captchaEnabled`, `captchaAnswer`, `captchaLoading`, `captchaError`.
   - `ngOnInit` consulta `CaptchaService.checkEnabled()` y, si está activo,
     carga la imagen visual con `loadChallenge()`.
   - `refreshCaptcha()` invalida el reto y pide una imagen nueva.
   - `handleSubmit` exige el código visual, resuelve el PoW y llama a
     `AuthService.login(user, pass, { captcha, honeypot })`.
   - Éxito: invalida el CAPTCHA, `auth.user.set(u)` y navega a
     `/change-password` si `must_change_password` es `true`; si no, a
     `/dashboard`.
   - Error: si el código empieza por `captcha_`, muestra que falló la
     verificación anti-bot; si es `too_many_attempts`, muestra el aviso de
     espera; si no, `Usuario o contraseña incorrectos`.
   - El campo honeypot `website` está oculto y no es accesible por teclado; si
     llega con valor, el backend rechaza el login.
3. `AuthService` (`front/src/app/services/auth.service.ts`):
   - `login()` hace `POST ${API_URL}/auth/token` con `URLSearchParams`,
      `Content-Type: application/x-www-form-urlencoded` y los campos
      `captcha_token`/`captcha_nonce`/`captcha_answer`/`website` cuando aplican.
   - `me()` hace `GET /auth/me` para restaurar la sesión desde la cookie.
   - `logout()` hace `POST /auth/logout`.
   - `user` es un signal en memoria (se pierde al recargar).
4. CAPTCHA (`front/src/app/services/captcha.service.ts`):
   - `loadChallenge()` pide el desafío, guarda la imagen y la mantiene en
     memoria hasta `expires_in - 5s`.
   - `solve(answer)` resuelve el PoW en `captcha.worker.ts` y devuelve
     `token`, `nonce` y `answer`.
   - `loadChallenge()` es single-flight: dos clics no generan dos desafíos.
   - `captcha.sha256.ts` implementa SHA-256 propio y
     `captcha.solver.ts` contiene el bucle de nonces. No hay dependencias
     externas.
5. Interceptores (`front/src/app/app.config.ts`):
   - `credentialsInterceptor`: añade `withCredentials: true` a **todas** las
     peticiones para que el navegador envíe la cookie.
   - `errorInterceptor`: ante `401` en endpoints protegidos (excepto
     `/auth/token` y `/auth/me`), limpia `auth.user` y redirige a `/login`.
     También escucha `403` con código `password_change_required` y navega a
     `/change-password`.

## Navegación en la SPA vs recarga completa

Este es el punto clave: **los guards se ejecutan antes de instanciar el
componente** y consultan primero el signal `auth.user`. Si el usuario ya está
en memoria, no se llama a la API.

### Dentro de la SPA (sin recargar)

- Después del login exitoso, `LoginComponent` hace `auth.user.set(u)` y navega a
  `/change-password` si `u.must_change_password` es `true`; si no, a
  `/dashboard`.
- `authGuard` (protege `/dashboard` y `/change-password`) ve `auth.user()` no
  nulo y devuelve `of(true)` **sin llamar a `/auth/me`**. Si el flag está activo
  y el destino no es `/change-password`, redirige allí.
- Si el usuario ya logueado navega manualmente a `/login`, `loginGuard` ve el
  signal y redirige a `/change-password` o `/dashboard` según el flag **sin
  llamar a la API**. `LoginComponent` ni siquiera llega a crearse.

### Al refrescar (F5) o abrir en una pestaña nueva

- El signal `user` es solo memoria, por lo que se pierde.
- El guard correspondiente encuentra `auth.user() === null` y llama a
  `GET /auth/me` para intentar restaurar la sesión desde la cookie HttpOnly.
- Si la cookie es válida: repuebla `auth.user` y continúa (o redirige a
  `/change-password`/`/dashboard` si estaba en `/login`).
- Si falla: `authGuard` redirige a `/login`; `loginGuard` deja mostrar el login.

### Tabla de escenarios

| Escenario                          | `auth.user()` | ¿Llama `/auth/me`? | Resultado                                      |
| ---------------------------------- | ------------- | ------------------ | ---------------------------------------------- |
| Login exitoso sin flag             | asignado      | No                 | `authGuard` permite `/dashboard`               |
| Login exitoso con `must_change`    | asignado      | No                 | redirige a `/change-password`                  |
| Ya logueado → `/login`             | asignado      | No                 | `loginGuard` redirige a dashboard o cambio     |
| F5 en `/dashboard`                 | `null`        | Sí                 | restaura sesión o redirige a login             |
| F5 en `/login` con cookie válida   | `null`        | Sí                 | restaura y redirige a dashboard o cambio       |

> `errorInterceptor` excluye `/auth/token` y `/auth/me` para no duplicar
> redirecciones durante el login o la restauración de sesión.

### Cambio obligatorio de contraseña

Si el usuario nace con `must_change_password=true` (bootstrap, alta por admin o
reset de contraseña), el login no termina en el dashboard: el frontend navega a
`/change-password` y `AuthMiddleware` bloquea el resto de rutas con
`403 password_change_required`. El detalle está en
[cambio-password.md](./cambio-password.md).

## Renovación del token

En cada request autenticada, `AuthMiddleware`:

1. Lee y valida la cookie.
2. Si `JWT_STORE_ENABLED`, exige que el `jti` exista. Si no existe (logout,
   revocación, usuario eliminado o reinicio del backend), responde
   `401 session_expired` y borra la cookie: hay que iniciar sesión de nuevo.
3. Si pasaron `JWT_RENEW_MINUTES` (5 por defecto) desde `iat`, genera un token
   nuevo, **rota el `jti`** (elimina el anterior) y actualiza la cookie. Con
   `JWT_LOAD_USER_ON_RENEW=true` recarga permisos y estado desde la BD y rechaza
   cuentas inactivas.
4. Verifica el permiso requerido por la ruta (si aplica).
5. Inyecta los claims en el contexto (`WithClaims`).

## CORS y cookies

- El backend responde con `Access-Control-Allow-Origin` igual al origen de la
  petición **solo si está en la allowlist** de `CORS_ORIGIN` (lista separada por
  comas) y con `Access-Control-Allow-Credentials: true`. Añade `Vary: Origin`.
- En desarrollo, el frontend (`:4200`) consume la API vía nginx (`:5000`) o
  directo (`:8080`); el origen debe coincidir exactamente con una entrada de
  `CORS_ORIGIN`.
- `SameSite=Strict` funciona porque front y API comparten sitio (localhost o
  mismo dominio tras nginx).

## Errores esperados

| Caso                                   | Respuesta                            |
| -------------------------------------- | ------------------------------------ |
| Faltan usuario o contraseña            | `400`                                |
| Falta CAPTCHA                          | `400 captcha_required`               |
| CAPTCHA inválido, expirado o reusado   | `400 captcha_failed`                 |
| Honeypot relleno                       | `401 invalid credentials`            |
| Credenciales inválidas                 | `401 invalid credentials`            |
| Demasiados intentos de login           | `429 too_many_attempts` + `Retry-After` |
| Demasiados desafíos desde una IP       | `429 too_many_attempts` + `Retry-After` |
| Sin cookie en ruta protegida           | `401 not authenticated`              |
| Token inválido/expirado                | `401 invalid token`                  |
| Sesión revocada o jti ausente          | `401 session_expired`                |
| Sin permiso para la ruta               | `403 forbidden`                      |
| Flag de cambio de contraseña activo    | `403 password_change_required`       |

## Archivos involucrados

| Capa     | Archivo                                                 |
| -------- | ------------------------------------------------------- |
| Backend  | `back/api/router.go`                                    |
| Backend  | `back/api/handlers/auth.go`                             |
| Backend  | `back/infrastructure/auth/jwt.go`                       |
| Backend  | `back/infrastructure/auth/jwt_store.go`                 |
| Backend  | `back/infrastructure/auth/crypt.go`                     |
| Backend  | `back/infrastructure/auth/captcha.go`                   |
| Backend  | `back/api/handlers/captcha.go`                          |
| Backend  | `back/services/config.go`                               |
| Frontend | `front/src/app/components/login/login.ts`               |
| Frontend | `front/src/app/components/login/login.html`             |
| Frontend | `front/src/app/services/captcha.service.ts`             |
| Frontend | `front/src/app/services/captcha.worker.ts`              |
| Frontend | `front/src/app/services/captcha.sha256.ts`              |
| Frontend | `front/src/app/services/captcha.solver.ts`              |
| Frontend | `front/src/app/components/change-password/change-password.ts` |
| Frontend | `front/src/app/services/auth.service.ts`                |
| Frontend | `front/src/app/guards/auth.guard.ts`                    |
| Frontend | `front/src/app/guards/login.guard.ts`                   |
| Frontend | `front/src/app/interceptors/credentials.interceptor.ts` |
| Frontend | `front/src/app/interceptors/error.interceptor.ts`       |
| Frontend | `front/src/app/app.config.ts`                           |

## Variables de entorno relevantes

```
JWT_SECRET=...
JWT_EXPIRATION_MINUTES=15
JWT_RENEW_MINUTES=5
JWT_STORE_ENABLED=true
JWT_LOAD_USER_ON_RENEW=true
COOKIE_NAME=access_token_go
COOKIE_SECURE=false
CORS_ORIGIN=http://localhost:4200
USE_CAPTCHA=true
CAPTCHA_SECRET=
CAPTCHA_TTL_SECONDS=120
CAPTCHA_DIFFICULTY_BITS=16
CAPTCHA_MAX_DIFFICULTY_BITS=22
CAPTCHA_CHALLENGE_PER_MINUTE=20
CAPTCHA_CHALLENGE_BURST=10
CAPTCHA_FAILURE_PER_MINUTE=6
CAPTCHA_FAILURE_BURST=6
LOGIN_IP_PER_MINUTE=12
LOGIN_IP_BURST=12
```

## Ver también

- [Cambio obligatorio de contraseña](./cambio-password.md): flag
  `must_change_password`, bloqueo y revocación.
- [Logout y revocación](./logout.md): revocación del token y sincronización de
  permisos con sesión activa.
- [Contador de sesión](./sesion-contador.md): tiempo restante y auto-logout.
- [Usuarios y permisos](./usuarios-permisos.md): origen del catálogo de
  permisos, CRUD de usuarios y hook `RemoveUserTokens`.
