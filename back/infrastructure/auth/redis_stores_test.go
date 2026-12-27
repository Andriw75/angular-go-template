package auth

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return mr, client
}

func TestRedisTokenStoreLifecycle(t *testing.T) {
	mr, client := newTestRedis(t)
	store := NewRedisTokenStore(client, "test")

	exp := time.Now().Add(time.Minute)
	store.Add("jti-1", 7, exp)
	if !store.Exists("jti-1") {
		t.Fatal("token recién agregado debe existir")
	}
	if got := store.CountUserTokens(7); got != 1 {
		t.Fatalf("CountUserTokens = %d, esperado 1", got)
	}

	store.Rotate("jti-1", "jti-2", 7, exp)
	if store.Exists("jti-1") {
		t.Fatal("el token rotado no debe existir")
	}
	if !store.Exists("jti-2") {
		t.Fatal("el token nuevo debe existir")
	}
	if got := store.CountUserTokens(7); got != 1 {
		t.Fatalf("CountUserTokens tras rotar = %d, esperado 1", got)
	}

	store.Add("jti-3", 7, exp)
	if got := store.CountUserTokens(7); got != 2 {
		t.Fatalf("CountUserTokens con dos tokens = %d, esperado 2", got)
	}

	store.Remove("jti-3")
	if store.Exists("jti-3") {
		t.Fatal("token removido debe dejar de existir")
	}
	if !store.Exists("jti-2") {
		t.Fatal("remover un token no debe afectar a los demás")
	}

	mr.FastForward(2 * time.Minute)
	if store.Exists("jti-2") {
		t.Fatal("el token debe expirar con su TTL")
	}

	// CountUserTokens poda el ZSET con el reloj de Go; se usa un TTL corto real
	// para comprobar que la entrada vencida deja de contarse.
	store.Add("jti-short", 8, time.Now().Add(50*time.Millisecond))
	time.Sleep(60 * time.Millisecond)
	if got := store.CountUserTokens(8); got != 0 {
		t.Fatalf("CountUserTokens tras expirar = %d, esperado 0", got)
	}

	store.Add("jti-a", 9, exp)
	store.Add("jti-b", 9, exp)
	store.RemoveUserTokens(9)
	if store.Exists("jti-a") || store.Exists("jti-b") {
		t.Fatal("RemoveUserTokens debe revocar todas las sesiones del usuario")
	}
}

func TestRedisRateLimiterMatchesBucket(t *testing.T) {
	_, client := newTestRedis(t)
	limiter := NewRedisRateLimiter(client, "test", 60, 2) // 1 token/s, burst 2

	if ok, _ := limiter.Allow("login|ip"); !ok {
		t.Fatal("primer token debe permitirse")
	}
	if ok, _ := limiter.Allow("login|ip"); !ok {
		t.Fatal("segundo token (burst) debe permitirse")
	}
	if ok, retry := limiter.Allow("login|ip"); ok || retry <= 0 {
		t.Fatalf("tercer token debe rechazarse con retry > 0; ok=%v retry=%v", ok, retry)
	}

	limiter.Reset("login|ip")
	if ok, _ := limiter.Allow("login|ip"); !ok {
		t.Fatal("tras Reset debe permitirse de nuevo")
	}
}

func TestRedisAttemptLimiterBlocksAfterMax(t *testing.T) {
	_, client := newTestRedis(t)
	limiter := NewRedisAttemptLimiter(client, "test", 3, time.Minute, time.Minute)

	key := "ip|user"
	limiter.Fail(key)
	limiter.Fail(key)
	if ok, _ := limiter.Allowed(key); !ok {
		t.Fatal("con 2 de 3 intentos todavía debe permitirse")
	}
	limiter.Fail(key)
	if ok, retry := limiter.Allowed(key); ok || retry <= 0 {
		t.Fatalf("al superar el máximo debe bloquear; ok=%v retry=%v", ok, retry)
	}

	limiter.Reset(key)
	if ok, _ := limiter.Allowed(key); !ok {
		t.Fatal("Reset debe desbloquear la clave")
	}
}
