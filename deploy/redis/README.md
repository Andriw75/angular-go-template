# Redis / estado compartido del template

## Estado actual (verificado el 25-dic-2026)

En este equipo Redis ya quedó instalado y corriendo **con Docker Engine dentro
de WSL2 (Ubuntu 24.04)**, sin Docker Desktop y sin necesitar permisos de
administrador:

| Componente | Versión / estado |
| --- | --- |
| WSL | 3.0.5, distro `Ubuntu-24.04`, versión 2, `systemd` activo |
| Docker Engine | 29.10.2 |
| Docker Compose | v5.8.1 |
| Contenedor | `template-redis` con `redis:8.12.2-alpine`, **healthy** |
| Puerto | `127.0.0.1:6379` (reenviado por WSL a Windows; probado desde Windows) |
| Persistencia | `appendonly yes` + `save 900 1`, volumen `template-redis_redis-data` |
| Credenciales | `deploy/redis/.env` (ignorado por git), contraseña por defecto de desarrollo |

Pruebas reales realizadas: `PING` → `PONG`, adaptadores del template
(`RedisTokenStore`, `RedisRateLimiter`, `RedisAttemptLimiter`,
`RedisActivosStore`, `RedisSSEBus`) OK contra Redis 8 real, y arranque del
backend Go con `STATE_BACKEND=redis` (`shared state ready` en el log).

## Cómo se instaló

### 1. WSL2 con Ubuntu

```powershell
wsl --install -d Ubuntu-24.04 --no-launch
```

Se habilitó systemd dentro de la distro (`/etc/wsl.conf`) y se reinició WSL:

```ini
[boot]
systemd=true
```

### 2. Docker Engine + Compose dentro de Ubuntu

```powershell
wsl -d Ubuntu-24.04 -u root -- bash -lc "apt-get update -qq && apt-get install -y -qq ca-certificates curl && curl -fsSL https://get.docker.com -o /tmp/get-docker.sh && sh /tmp/get-docker.sh && systemctl enable --now docker"
```

Verificar:

```powershell
wsl -d Ubuntu-24.04 -u root -- docker --version
wsl -d Ubuntu-24.04 -u root -- docker compose version
```

### 3. WSL siempre disponible (`%USERPROFILE%\.wslconfig`)

WSL apaga la VM/distro tras un rato sin sesiones. Se configuró para no apagarla
mientras Windows esté encendido:

```ini
[wsl2]
memory=4GB
processors=4
swap=2GB
vmIdleTimeout=-1

[general]
instanceIdleTimeout=-1
```

Verificado: tras 70 s sin comandos WSL seguía corriendo y `127.0.0.1:6379`
respondía desde Windows.

> Alternativa con Docker Desktop: `winget install -e --id Docker.DockerDesktop`
> (requiere UAC/administrador y reinicio; incluye el comando `docker` directo en
> PowerShell). No es necesaria para el estado actual.

## Uso diario

Entrar a Ubuntu (donde está el CLI de Docker):

```powershell
wsl -d Ubuntu-24.04 -u root
```

Dentro de Ubuntu:

```bash
cd /mnt/c/<ruta-al-repo>/deploy/redis
docker compose ps
docker compose up -d      # idempotente
docker compose logs -f redis
docker compose down       # detiene sin borrar datos
```

En este equipo la ruta concreta es:

```bash
cd /mnt/c/Users/USUARIO/Desktop/Andriw/01_PROYECTOS/TEMPLATES/angular-go-template/deploy/redis
```

También se puede ejecutar desde PowerShell sin entrar a la shell:

```powershell
wsl -d Ubuntu-24.04 -u root -- bash -lc "cd /mnt/c/Users/USUARIO/Desktop/Andriw/01_PROYECTOS/TEMPLATES/angular-go-template/deploy/redis && docker compose ps"
```

Probar respuesta:

```powershell
wsl -d Ubuntu-24.04 -u root -- bash -lc "cd /mnt/c/Users/USUARIO/Desktop/Andriw/01_PROYECTOS/TEMPLATES/angular-go-template/deploy/redis && docker compose exec -T redis sh -c 'redis-cli --no-auth-warning -a \"\$REDIS_PASSWORD\" ping'"
```

**Después de reiniciar Windows**, WSL no arranca solo hasta que algo lo invoca.
Ejecutar una vez (Docker y el contenedor se levantan por systemd +
`restart: unless-stopped`):

```powershell
wsl -d Ubuntu-24.04 -u root -- bash -lc "cd /mnt/c/Users/USUARIO/Desktop/Andriw/01_PROYECTOS/TEMPLATES/angular-go-template/deploy/redis && docker compose up -d"
```

## Configuración del compose

`compose.yaml` usa variables de `deploy/redis/.env` (copiar de `.env.example`):

```dotenv
REDIS_PASSWORD=template-dev-cambia-esta-clave
REDIS_PORT=6379
REDIS_IMAGE=redis:8.12.2-alpine
REDIS_SERVER_BIN=redis-server
REDIS_CLI_BIN=redis-cli
```

El `.env` ya existe en `deploy/redis/` y está ignorado por git. El puerto se
publica solo en `127.0.0.1`. El contenedor tiene `mem_limit: 320m`; Redis tiene
`maxmemory 192mb` y `maxmemory-policy noeviction` para no desalojar claves de
seguridad (JWT/rate limits).

Para guardar cambios de `compose.yaml`, `redis.conf` o `.env` y recrear:

```bash
docker compose up -d --force-recreate
```

Para resetear datos (sesiones, límites, caché), **solo en desarrollo**:

```bash
docker compose down -v
```

## Variables del backend (`back/.env`)

Añadir en `back/.env` (no está aplicado todavía en tu `.env` local):

```dotenv
STATE_BACKEND=redis
REDIS_URL=redis://:template-dev-cambia-esta-clave@127.0.0.1:6379/0
REDIS_KEY_PREFIX=template
JWT_STORE_ENABLED=true
```

`STATE_BACKEND` acepta `memory` (por defecto) o `redis` (alias `valkey`,
`dragonfly`, `garnet`). Con `redis`, el backend hace `PING` al arrancar y no
inicia si no conecta. Cada capacidad se puede sobrescribir por separado; vacío
hereda `STATE_BACKEND`:

```dotenv
# Ejemplo: solo la revocación JWT en Redis, el resto en memoria
STATE_BACKEND=memory
JWT_STORE_BACKEND=redis
REDIS_URL=redis://:template-dev-cambia-esta-clave@127.0.0.1:6379/0
# RATE_LIMIT_BACKEND=redis
# CACHE_BACKEND=redis
# SSE_BACKEND=redis
```

`REDIS_URL` admite `redis://`, `rediss://` (TLS) y cualquier proveedor
compatible con RESP (Redis, Valkey, Dragonfly, Garnet, gestionados).

## Cambiar a Valkey

En `deploy/redis/.env`:

```dotenv
REDIS_IMAGE=valkey/valkey:9.2.2-alpine
REDIS_SERVER_BIN=valkey-server
REDIS_CLI_BIN=valkey-cli
```

Y `docker compose up -d`. El backend no cambia (`STATE_BACKEND=valkey` también
es válido).

## Consumo medido en este equipo

| Medida | Valor |
| --- | --- |
| Descarga de imagen `redis:8.12.2-alpine` | ~43 MB comprimidos (Docker Hub) |
| Imagen en disco (`docker system df`) | 182.8 MB |
| RAM del contenedor en reposo (`docker stats`) | ~6–8 MiB sobre límite 320 MiB |
| `used_memory` interno de Redis | ~1.4 MB |
| Volumen `/data` vacío | ~20 KB (AOF + RDB) |
| `/var/lib/docker` dentro de WSL | ~125 MB |
| Disco usado por Ubuntu 24.04 + Docker (VHD WSL) | **~2.4 GB** (crece con imágenes/volúmenes) |

El costo principal es la VM de Ubuntu/WSL (~2.4 GB), no Redis. Datos y
contenedores actuales: 1 imagen, 1 contenedor, 1 volumen.

## Seguridad y operación

- No publicar 6379 fuera de `127.0.0.1`; el compose ya lo ata a loopback.
- En producción usar `rediss://`, usuario ACL dedicado con permisos limitados a
  `template:*` y contraseña fuera del repositorio.
- `noeviction`: si Redis se llena, las escrituras fallan; JWT falla cerrado
  (`401`), los limitadores caen a memoria local y SSE sigue local.
- Inspección:
  `docker compose exec redis sh -c 'redis-cli --no-auth-warning -a "$REDIS_PASSWORD" INFO memory'`
- Actualizar imagen: `docker compose pull && docker compose up -d`.
- Detalle de claves y matriz de backends:
  [docs/arquitectura/estado-compartido.md](../../docs/arquitectura/estado-compartido.md).
