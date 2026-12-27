package auth

import (
	"math"
	"strings"
	"sync"
	"time"
)

// RateLimiter aplica un token bucket en memoria por clave. Es adecuado para
// limitar la emisión de desafíos, fallos de CAPTCHA y intentos de login por IP.
// RateLimitStore abstrae el limitador de tasa para permitir implementaciones
// en memoria (una instancia) o compartidas (Redis compatible).
type RateLimitStore interface {
	Allow(key string) (bool, time.Duration)
	Reset(key string)
}

type RateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*rateBucket
	rate      float64 // tokens por segundo
	burst     float64
	ttl       time.Duration
	lastPrune time.Time
}

type rateBucket struct {
	tokens   float64
	last     time.Time
	lastSeen time.Time
}

func NewRateLimiter(perMinute, burst int) *RateLimiter {
	if perMinute < 1 {
		perMinute = 10
	}
	if burst < 1 {
		burst = perMinute
	}
	return &RateLimiter{
		buckets: make(map[string]*rateBucket),
		rate:    float64(perMinute) / 60.0,
		burst:   float64(burst),
		ttl:     10 * time.Minute,
	}
}

// Allow consume un token. Si no hay, devuelve el tiempo estimado hasta el
// siguiente token disponible.
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	key = strings.ToLower(strings.TrimSpace(key))
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.pruneLocked(now)

	bucket := l.buckets[key]
	if bucket == nil {
		bucket = &rateBucket{tokens: l.burst, last: now}
		l.buckets[key] = bucket
	} else if elapsed := now.Sub(bucket.last).Seconds(); elapsed > 0 {
		bucket.tokens = math.Min(l.burst, bucket.tokens+elapsed*l.rate)
	}
	bucket.last = now
	bucket.lastSeen = now

	if bucket.tokens >= 1 {
		bucket.tokens--
		return true, 0
	}

	seconds := math.Ceil((1 - bucket.tokens) / l.rate)
	if seconds < 1 {
		seconds = 1
	}
	return false, time.Duration(seconds) * time.Second
}

// Reset elimina el estado de una clave.
func (l *RateLimiter) Reset(key string) {
	key = strings.ToLower(strings.TrimSpace(key))
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
}

func (l *RateLimiter) pruneLocked(now time.Time) {
	if len(l.buckets) < 1024 && now.Sub(l.lastPrune) < time.Minute {
		return
	}
	l.lastPrune = now
	for key, bucket := range l.buckets {
		if now.Sub(bucket.lastSeen) > l.ttl {
			delete(l.buckets, key)
		}
	}
}
