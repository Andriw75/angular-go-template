package services

import (
	"strings"
	"testing"
)

func TestSharedStateBackendsAndOverrides(t *testing.T) {
	cfg := &Config{StateBackend: "valkey"}
	if !cfg.UseRedisJWTStore() || !cfg.UseRedisRateLimit() || !cfg.UseRedisCache() || !cfg.UseRedisSSE() {
		t.Fatal("STATE_BACKEND=valkey debe activar Redis en todas las capacidades")
	}

	cfg = &Config{
		StateBackend:     "redis",
		JWTStoreBackend:  "memory",
		RateLimitBackend: "memory",
		CacheBackend:     "memory",
		SSEBackend:       "memory",
		JobsBackend:      "memory",
		CaptchaBackend:   "memory",
		JWTStoreEnabled:  true,
	}
	if cfg.NeedsRedis() {
		t.Fatal("los overrides en memory no deben exigir Redis")
	}
}

func TestSharedStateValidation(t *testing.T) {
	base := func() *Config {
		cfg := validProductionConfig()
		return cfg
	}

	t.Run("state redis exige URL", func(t *testing.T) {
		cfg := base()
		cfg.StateBackend = "redis"
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "REDIS_URL") {
			t.Fatalf("se esperaba error de REDIS_URL, got %v", err)
		}
	})

	t.Run("state valkey acepta redis URL", func(t *testing.T) {
		cfg := base()
		cfg.StateBackend = "valkey"
		cfg.RedisURL = "rediss://user:pass@cache.example.com:6379/0"
		if err := cfg.Validate(); err != nil {
			t.Fatalf("config válida rechazada: %v", err)
		}
		if !cfg.NeedsRedis() {
			t.Fatal("NeedsRedis debe ser true")
		}
	})

	t.Run("backend inválido", func(t *testing.T) {
		cfg := base()
		cfg.StateBackend = "kafka"
		if err := cfg.Validate(); err == nil {
			t.Fatal("se esperaba error para STATE_BACKEND inválido")
		}
	})

	t.Run("override inválido", func(t *testing.T) {
		cfg := base()
		cfg.CacheBackend = "memcached"
		if err := cfg.Validate(); err == nil {
			t.Fatal("se esperaba error para CACHE_BACKEND inválido")
		}
	})

	t.Run("url con esquema inválido", func(t *testing.T) {
		cfg := base()
		cfg.StateBackend = "redis"
		cfg.RedisURL = "http://localhost:6379"
		if err := cfg.Validate(); err == nil {
			t.Fatal("se esperaba error para REDIS_URL con esquema inválido")
		}
	})

	t.Run("memory por defecto no exige URL", func(t *testing.T) {
		cfg := base()
		cfg.StateBackend = ""
		if err := cfg.Validate(); err != nil {
			t.Fatalf("config memory rechazada: %v", err)
		}
	})
}
