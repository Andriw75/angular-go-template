# Estado compartido entre instancias

## Qué resuelve

Por defecto el backend usa estado en memoria (`STATE_BACKEND=memory`): sirve
para una sola instancia y se pierde al reiniciar. Para varias instancias o para
conservar sesiones/revocaciones entre reinicios, el template puede usar Redis
(o cualquier servidor compatible con RESP) por variables de entorno.

| Capacidad | En memoria (`memory`) | Compartida (`redis`) |
| --- | --- | --- |
| Revocación JWT (`JWT_STORE_ENABLED`) | `auth.JWTStore`; se pierde al reiniciar | `auth.RedisTokenStore`; TTL por token y ZSET por usuario |
| Login por usuario+IP (`AttemptLimiter`) | `auth.LoginLimiter` | `auth.RedisAttemptLimiter` (Lua atómico) |
| Rate limit por IP y fallos de CAPTCHA | `auth.RateLimiter` | `auth.RedisRateLimiter` (token bucket en Lua) |
| Caché de mensajes activos | `cache.ActivosStore` (mapa) | `cache.RedisActivosStore` (hash `template:activos`) |
| Fan-out SSE entre instancias | `SSEHub` solo local | `SSEHub` + `cache.RedisSSEBus` (Pub/Sub `template:sse:events`) |
| Estado de jobs de documentos | `services.JobStore` en memoria | `redisstate.JobStateStore` (`template:job:<id>` con TTL; la ejecución sigue en la instancia que crea el job) |
| CAPTCHA | respuesta visual y consumo por instancia | `redisstate.CaptchaVisualStore` (`template:captcha:<id>`, GETDEL atómico): cualquier instancia verifica y el replay entre nodos queda bloqueado |

El `CaptchaManager` degrada al visual local si Redis falla al verificar; el
límite de emisión de desafíos por IP también se comparte con
`RedisRateLimiter` cuando `CAPTCHA_BACKEND=redis`.

## Variables

| Variable | Valores | Descripción |
| --- | --- | --- |
| `STATE_BACKEND` | `memory` (defecto) \| `redis` | Backend global. Acepta `valkey`, `dragonfly` y `garnet` como alias de `redis` porque comparten protocolo |
| `JWT_STORE_BACKEND` | vacío \| `memory` \| `redis` | Override para la revocación JWT; vacío hereda `STATE_BACKEND` |
| `RATE_LIMIT_BACKEND` | vacío \| `memory` \| `redis` | Override para limitadores de login/captcha |
| `CACHE_BACKEND` | vacío \| `memory` \| `redis` | Override para la caché de mensajes activos |
| `SSE_BACKEND` | vacío \| `memory` \| `redis` | Override para el bus SSE entre instancias |
| `JOBS_BACKEND` | vacío \| `memory` \| `redis` | Override para el estado compartido de los jobs de documentos |
| `CAPTCHA_BACKEND` | vacío \| `memory` \| `redis` | Override para la respuesta visual y el consumo one-time del CAPTCHA |
| `REDIS_URL` | `redis://...` \| `rediss://...` | Obligatoria si alguna capacidad resuelve `redis`; admite usuario, contraseña, DB y TLS |
| `REDIS_KEY_PREFIX` | defecto `template` | Prefijo de todas las claves del template |

`NeedsRedis()` solo es verdadero si alguna capacidad activa resuelve `redis`
(la revocación JWT requiere además `JWT_STORE_ENABLED=true`). En ese caso
`main` abre el cliente, hace `PING` y falla rápido si no hay conexión.

## Claves en Redis

| Clave | Tipo | Uso |
| --- | --- | --- |
| `<prefix>:jwt:token:<jti>` | string con TTL | userID dueño del token vigente |
| `<prefix>:jwt:user:<id>` | ZSET | jti del usuario con score = expiración en ms |
| `<prefix>:rl:<clave>` | hash con TTL | token bucket (`tokens`, `last`) |
| `<prefix>:login:<ip>\|<usuario>` | hash con TTL | intentos fallidos (`first`, `count`, `blocked`) |
| `<prefix>:activos` | hash | id del mensaje → JSON de `domain.MensajePendiente` |
| `<prefix>:sse:events` | Pub/Sub | sobres JSON `{origin, module, name, event}` |
| `<prefix>:job:<id>` | string con TTL | JSON de `services.JobSnapshot` (estado compartido de jobs) |
| `<prefix>:captcha:<id>` | string con TTL | respuesta visual; se consume con GETDEL (one-time) |

## Seguridad del canal y ACLs

El canal Pub/Sub (`<prefix>:sse:events`) es de confianza dentro del cluster: el
sobre `{origin, module, name, event}` no lleva firma. Si el Redis se comparte
con terceros (multi-tenant) o el canal queda accesible a más de un servicio,
usar las ACLs de Redis 8 (o Valkey) para restringir por usuario: solo el
backend del template debe poder acceder a `<prefix>:sse:*`, `<prefix>:jwt:*`,
`<prefix>:rl:*`, `<prefix>:login:*` y `<prefix>:activos`.

## Degradación ante fallos de Redis

- **JWT**: `Exists` devuelve `false` (fail-closed); la petición responde `401`
  y obliga a iniciar sesión de nuevo.
- **Rate limits**: caen a un limitador local en memoria para no dejar el login
  sin protección mientras Redis no responde.
- **Caché de activos**: las lecturas devuelven vacío/false y se registra un
  warning; la base de datos sigue siendo la fuente de verdad.
- **SSE**: el `SSEHub` entrega primero en local y luego publica; si Redis falla,
  los clientes de la misma instancia siguen recibiendo eventos.

## Verificación

- Tests unitarios con `miniredis`: `go test ./infrastructure/auth ./infrastructure/cache ./services ./api/handlers`.
- **Verificado con Redis 8.12.2 real** (Docker Engine en WSL2 Ubuntu 24.04,
  `127.0.0.1:6379`): `PING`/`PONG`, los cinco adaptadores, y arranque del
  backend con `STATE_BACKEND=redis` (log `shared state ready`).
- Prueba manual: arrancar el compose de [deploy/redis](../../deploy/redis/README.md),
  poner `STATE_BACKEND=redis` en `back/.env`, iniciar sesión, reiniciar el
  backend y comprobar que la sesión sigue viva (con `memory` se invalidaría).
