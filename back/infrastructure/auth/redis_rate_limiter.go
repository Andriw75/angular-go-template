package auth

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisTokenBucketScript implementa el mismo token bucket que RateLimiter de
// forma atómica en Redis. Para evitar el drift de punto flotante al acumular
// recargas, los tokens se almacenan en microtokens enteros (1 token = 1e6).
// Recibe la tasa en tokens/segundo, el burst, el timestamp en milisegundos y
// el TTL de la clave.
var redisTokenBucketScript = redis.NewScript(`
local key = KEYS[1]
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

local scale = 1000000
local rateU = math.floor(rate * scale + 0.5)
if rateU < 1 then rateU = 1 end
local burstU = math.floor(burst * scale + 0.5)

local data = redis.call('HMGET', key, 'tokens', 'last')
local tokens = tonumber(data[1])
local last = tonumber(data[2])
if tokens == nil or last == nil then
  tokens = burstU
  last = now
end

local elapsed = now - last
if elapsed < 0 then elapsed = 0 end
tokens = tokens + math.floor(elapsed * rateU / 1000)
if tokens > burstU then tokens = burstU end

local allowed = 0
local retry = 0
if tokens >= scale then
  tokens = tokens - scale
  allowed = 1
else
  retry = math.ceil((scale - tokens) * 1000 / rateU)
  if retry < 1 then retry = 1 end
end

redis.call('HSET', key, 'tokens', tostring(tokens), 'last', tostring(now))
redis.call('PEXPIRE', key, ttl)
return {allowed, retry}
`)

// RedisRateLimiter es un token bucket compartido entre instancias. Si Redis
// falla en una petición, cae a un limitador local para no dejar el login sin
// protección; esa degradación se registra en el log.
type RedisRateLimiter struct {
	client   *redis.Client
	prefix   string
	rate     float64
	burst    float64
	ttl      time.Duration
	timeout  time.Duration
	fallback *RateLimiter
}

func NewRedisRateLimiter(client *redis.Client, prefix string, perMinute, burst int) *RedisRateLimiter {
	if perMinute < 1 {
		perMinute = 10
	}
	if burst < 1 {
		burst = perMinute
	}
	rate := float64(perMinute) / 60.0
	refillSeconds := math.Ceil(float64(burst) / rate)
	ttl := time.Duration(refillSeconds+60) * time.Second
	if ttl < 10*time.Minute {
		ttl = 10 * time.Minute
	}
	return &RedisRateLimiter{
		client:   client,
		prefix:   prefix,
		rate:     rate,
		burst:    float64(burst),
		ttl:      ttl,
		timeout:  2 * time.Second,
		fallback: NewRateLimiter(perMinute, burst),
	}
}

func (l *RedisRateLimiter) key(key string) string {
	return l.prefix + ":rl:" + strings.ToLower(strings.TrimSpace(key))
}

// Allow consume un token. Si no hay, devuelve el tiempo estimado de espera.
func (l *RedisRateLimiter) Allow(key string) (bool, time.Duration) {
	normalized := strings.ToLower(strings.TrimSpace(key))
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()

	result, err := redisTokenBucketScript.Run(ctx, l.client,
		[]string{l.key(normalized)},
		l.rate, l.burst, time.Now().UnixMilli(), l.ttl.Milliseconds(),
	).Slice()
	if err != nil || len(result) != 2 {
		slog.Warn("redis rate limiter: fallback local", "error", err)
		return l.fallback.Allow(normalized)
	}
	allowed, _ := result[0].(int64)
	retryMs, _ := result[1].(int64)
	if allowed == 1 {
		return true, 0
	}
	retry := time.Duration(retryMs) * time.Millisecond
	if retry < time.Second {
		retry = time.Second
	}
	return false, retry
}

// Reset elimina el estado de una clave.
func (l *RedisRateLimiter) Reset(key string) {
	normalized := strings.ToLower(strings.TrimSpace(key))
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()
	if err := l.client.Del(ctx, l.key(normalized)).Err(); err != nil {
		slog.Warn("redis rate limiter: reset failed, fallback local", "error", err)
	}
	l.fallback.Reset(normalized)
}

var _ RateLimitStore = (*RedisRateLimiter)(nil)
