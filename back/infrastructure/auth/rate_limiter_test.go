package auth

import (
	"testing"
	"time"
)

func TestRateLimiterBurstAndRefill(t *testing.T) {
	limiter := NewRateLimiter(60, 2)

	if allowed, _ := limiter.Allow("ip"); !allowed {
		t.Fatal("primer token debia permitirse")
	}
	if allowed, _ := limiter.Allow("ip"); !allowed {
		t.Fatal("segundo token debia permitirse")
	}
	if allowed, retry := limiter.Allow("ip"); allowed {
		t.Fatal("tercer token debia rechazarse")
	} else if retry < time.Second {
		t.Fatalf("retry = %v, se esperaba >= 1s", retry)
	}

	time.Sleep(1100 * time.Millisecond)
	if allowed, _ := limiter.Allow("ip"); !allowed {
		t.Fatal("el bucket debia recargar un token")
	}
}

func TestRateLimiterKeysAreIndependent(t *testing.T) {
	limiter := NewRateLimiter(60, 1)

	if allowed, _ := limiter.Allow("a"); !allowed {
		t.Fatal("a debia permitirse")
	}
	if allowed, _ := limiter.Allow("b"); !allowed {
		t.Fatal("b debia permitirse")
	}
	if allowed, _ := limiter.Allow("a"); allowed {
		t.Fatal("a debia estar agotado")
	}
}

func TestRateLimiterReset(t *testing.T) {
	limiter := NewRateLimiter(60, 1)
	if allowed, _ := limiter.Allow("ip"); !allowed {
		t.Fatal("primer token debia permitirse")
	}
	if allowed, _ := limiter.Allow("ip"); allowed {
		t.Fatal("segundo token debia rechazarse")
	}
	limiter.Reset("ip")
	if allowed, _ := limiter.Allow("ip"); !allowed {
		t.Fatal("tras Reset debia permitirse")
	}
}
