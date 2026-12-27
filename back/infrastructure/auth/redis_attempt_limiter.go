package auth

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

var redisAttemptAllowedScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local blocked = tonumber(redis.call('HGET', key, 'blocked'))
if blocked and blocked > now then
  return {0, blocked - now}
end
return {1, 0}
`)

var redisAttemptFailScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local block = tonumber(ARGV[3])
local maxAttempts = tonumber(ARGV[4])
local ttl = tonumber(ARGV[5])

local first = tonumber(redis.call('HGET', key, 'first'))
local count = tonumber(redis.call('HGET', key, 'count'))
if not first or not count or (now - first) > window then
  first = now
  count = 1
  redis.call('HSET', key, 'first', tostring(first), 'count', tostring(count), 'blocked', tostring(0))
else
  count = count + 1
  redis.call('HSET', key, 'count', tostring(count))
  if count >= maxAttempts then
    redis.call('HSET', key, 'blocked', tostring(now + block))
  end
end
redis.call('PEXPIRE', key, ttl)
return 1
`)

// RedisAttemptLimiter implementa AttemptLimiter (intentos fallidos por
// usuario+IP con ventana y bloqueo) compartido entre instancias.
type RedisAttemptLimiter struct {
	client   *redis.Client
	prefix   string
	max      int
	window   time.Duration
	block    time.Duration
	timeout  time.Duration
	fallback *LoginLimiter
}

func NewRedisAttemptLimiter(client *redis.Client, prefix string, max int, window, block time.Duration) *RedisAttemptLimiter {
	if max < 1 {
		max = 5
	}
	if window <= 0 {
		window = 15 * time.Minute
	}
	if block <= 0 {
		block = 15 * time.Minute
	}
	return &RedisAttemptLimiter{
		client:   client,
		prefix:   prefix,
		max:      max,
		window:   window,
		block:    block,
		timeout:  2 * time.Second,
		fallback: NewLoginLimiter(max, window, block),
	}
}

func (l *RedisAttemptLimiter) key(key string) string {
	return l.prefix + ":login:" + key
}

// Allowed indica si el intento puede continuar.
func (l *RedisAttemptLimiter) Allowed(key string) (bool, time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()

	result, err := redisAttemptAllowedScript.Run(ctx, l.client,
		[]string{l.key(key)}, time.Now().UnixMilli(),
	).Slice()
	if err != nil || len(result) != 2 {
		slog.Warn("redis attempt limiter: fallback local", "error", err)
		return l.fallback.Allowed(key)
	}
	allowed, _ := result[0].(int64)
	retryMs, _ := result[1].(int64)
	if allowed == 1 {
		return true, 0
	}
	return false, time.Duration(retryMs) * time.Millisecond
}

// Fail registra un intento fallido y bloquea al superar el máximo.
func (l *RedisAttemptLimiter) Fail(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()

	now := time.Now()
	ttl := l.window + l.block + time.Minute
	if err := redisAttemptFailScript.Run(ctx, l.client,
		[]string{l.key(key)},
		now.UnixMilli(), l.window.Milliseconds(), l.block.Milliseconds(), l.max, ttl.Milliseconds(),
	).Err(); err != nil {
		slog.Warn("redis attempt limiter: fail fallback local", "error", err)
		l.fallback.Fail(key)
	}
}

// Reset limpia los intentos tras un login exitoso.
func (l *RedisAttemptLimiter) Reset(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()
	if err := l.client.Del(ctx, l.key(key)).Err(); err != nil {
		slog.Warn("redis attempt limiter: reset failed, fallback local", "error", err)
	}
	l.fallback.Reset(key)
}

var _ AttemptLimiter = (*RedisAttemptLimiter)(nil)
