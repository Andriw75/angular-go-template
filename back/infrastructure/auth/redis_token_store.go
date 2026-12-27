package auth

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisTokenStore mantiene el registro de jti vigentes en Redis para que la
// revocación sobreviva reinicios y se comparta entre instancias.
//
// Claves:
//   - <prefix>:jwt:token:<jti>  -> userID (con TTL hasta expiresAt)
//   - <prefix>:jwt:user:<id>    -> ZSET de jti con score = expiración en ms
//
// Ante un error de Redis, Exists devuelve false (fail-closed): es preferible
// pedir un login nuevo a aceptar un token que podría estar revocado.
type RedisTokenStore struct {
	client  *redis.Client
	prefix  string
	timeout time.Duration
}

func NewRedisTokenStore(client *redis.Client, prefix string) *RedisTokenStore {
	return &RedisTokenStore{client: client, prefix: prefix, timeout: 2 * time.Second}
}

func (s *RedisTokenStore) tokenKey(jti string) string {
	return s.prefix + ":jwt:token:" + jti
}

func (s *RedisTokenStore) userKey(userID int64) string {
	return s.prefix + ":jwt:user:" + strconv.FormatInt(userID, 10)
}

func (s *RedisTokenStore) context() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), s.timeout)
}

func jwtScore(expiresAt time.Time) float64 {
	if expiresAt.IsZero() {
		return float64(math.MaxInt64)
	}
	return float64(expiresAt.UnixMilli())
}

// Add registra un token vigente hasta expiresAt.
func (s *RedisTokenStore) Add(jti string, userID int64, expiresAt time.Time) {
	if jti == "" {
		return
	}
	ttl := time.Until(expiresAt)
	if !expiresAt.IsZero() && ttl <= 0 {
		return
	}

	ctx, cancel := s.context()
	defer cancel()

	now := time.Now().UnixMilli()
	userKey := s.userKey(userID)
	pipe := s.client.TxPipeline()
	if expiresAt.IsZero() {
		pipe.Set(ctx, s.tokenKey(jti), userID, 0)
	} else {
		pipe.Set(ctx, s.tokenKey(jti), userID, ttl)
	}
	pipe.ZRemRangeByScore(ctx, userKey, "-inf", strconv.FormatInt(now, 10))
	pipe.ZAdd(ctx, userKey, redis.Z{Score: jwtScore(expiresAt), Member: jti})
	// Las entradas de usuario se limpian solas si dejan de usarse.
	pipe.Expire(ctx, userKey, 30*24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("redis jwt store: add failed", "error", err)
	}
}

// Remove revoca una sesión concreta (logout).
func (s *RedisTokenStore) Remove(jti string) {
	if jti == "" {
		return
	}
	ctx, cancel := s.context()
	defer cancel()

	oldUser, err := s.client.Get(ctx, s.tokenKey(jti)).Result()
	if err != nil && err != redis.Nil {
		slog.Warn("redis jwt store: remove lookup failed", "error", err)
	}

	pipe := s.client.TxPipeline()
	pipe.Del(ctx, s.tokenKey(jti))
	if uid, convErr := strconv.ParseInt(oldUser, 10, 64); convErr == nil {
		pipe.ZRem(ctx, s.userKey(uid), jti)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("redis jwt store: remove failed", "error", err)
	}
}

// RemoveUserTokens revoca todas las sesiones de un usuario.
func (s *RedisTokenStore) RemoveUserTokens(userID int64) {
	ctx, cancel := s.context()
	defer cancel()

	userKey := s.userKey(userID)
	members, err := s.client.ZRange(ctx, userKey, 0, -1).Result()
	if err != nil {
		slog.Warn("redis jwt store: list user tokens failed", "error", err)
		return
	}
	if len(members) == 0 {
		return
	}
	pipe := s.client.TxPipeline()
	for _, jti := range members {
		pipe.Del(ctx, s.tokenKey(jti))
	}
	pipe.Del(ctx, userKey)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("redis jwt store: remove user tokens failed", "error", err)
	}
}

// Exists indica si el token sigue vigente. Cada token tiene su propio TTL.
func (s *RedisTokenStore) Exists(jti string) bool {
	if jti == "" {
		return false
	}
	ctx, cancel := s.context()
	defer cancel()

	n, err := s.client.Exists(ctx, s.tokenKey(jti)).Result()
	if err != nil {
		slog.Warn("redis jwt store: exists failed", "error", err)
		return false
	}
	return n > 0
}

// CountUserTokens cuenta las sesiones vigentes de un usuario.
func (s *RedisTokenStore) CountUserTokens(userID int64) int {
	ctx, cancel := s.context()
	defer cancel()

	userKey := s.userKey(userID)
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	if err := s.client.ZRemRangeByScore(ctx, userKey, "-inf", now).Err(); err != nil {
		slog.Warn("redis jwt store: prune user tokens failed", "error", err)
		return 0
	}
	n, err := s.client.ZCard(ctx, userKey).Result()
	if err != nil {
		slog.Warn("redis jwt store: count user tokens failed", "error", err)
		return 0
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int(n)
}

var _ TokenStore = (*RedisTokenStore)(nil)

func (s *RedisTokenStore) String() string {
	return fmt.Sprintf("RedisTokenStore(%s)", s.prefix)
}

// redisRotateScript hace atómica la renovación deslizante: elimina el jti
// viejo, registra el nuevo y actualiza el ZSET del usuario en un solo script.
// Evita el estado intermedio del Remove+Add por separado (un fallo a mitad
// podía dejar el token viejo vigente o el nuevo sin registrar).
var redisRotateScript = redis.NewScript(`
local oldKey = KEYS[1]
local newKey = KEYS[2]
local userKey = KEYS[3]

local userID = ARGV[1]
local now = tonumber(ARGV[2])
local ttlMs = tonumber(ARGV[3])
local score = ARGV[4]
local oldJTI = ARGV[5]
local newJTI = ARGV[6]
local userTTLSec = tonumber(ARGV[7])

if oldJTI ~= '' then
  redis.call('DEL', oldKey)
  redis.call('ZREM', userKey, oldJTI)
end
if newJTI ~= '' then
  if ttlMs > 0 then
    redis.call('SET', newKey, userID, 'PX', ttlMs)
  else
    redis.call('SET', newKey, userID)
  end
  redis.call('ZADD', userKey, score, newJTI)
  redis.call('ZREMRANGEBYSCORE', userKey, '-inf', now)
  redis.call('EXPIRE', userKey, userTTLSec)
end
return 1
`)

// Rotate reemplaza oldJTI por newJTI durante una renovación deslizante de
// forma atómica.
func (s *RedisTokenStore) Rotate(oldJTI, newJTI string, userID int64, expiresAt time.Time) {
	if oldJTI == "" && newJTI == "" {
		return
	}
	ttlMs := int64(0)
	if !expiresAt.IsZero() {
		ttl := time.Until(expiresAt)
		if ttl <= 0 {
			// El token nuevo ya estaría vencido: solo se retira el viejo.
			if oldJTI != "" {
				s.Remove(oldJTI)
			}
			return
		}
		ttlMs = ttl.Milliseconds()
	}
	ctx, cancel := s.context()
	defer cancel()

	if err := redisRotateScript.Run(ctx, s.client,
		[]string{s.tokenKey(oldJTI), s.tokenKey(newJTI), s.userKey(userID)},
		strconv.FormatInt(userID, 10),
		time.Now().UnixMilli(),
		ttlMs,
		strconv.FormatFloat(jwtScore(expiresAt), 'f', -1, 64),
		oldJTI,
		newJTI,
		int64((30*24*time.Hour)/time.Second),
	).Err(); err != nil {
		slog.Warn("redis jwt store: rotate failed", "error", err)
	}
}
