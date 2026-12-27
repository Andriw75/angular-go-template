package auth

import (
	"testing"
	"time"

	"back/infrastructure/redisstate"
)

func TestCaptchaVisualStoreConsumeOnce(t *testing.T) {
	mr, client := newTestRedis(t)
	store := redisstate.NewCaptchaVisualStore(client, "test")
	exp := time.Now().Add(time.Minute)

	if err := store.Save("token-1", "ABC12", exp); err != nil {
		t.Fatalf("save: %v", err)
	}
	answer, ok, err := store.Consume("token-1")
	if err != nil || !ok || answer != "ABC12" {
		t.Fatalf("primer consume: answer=%q ok=%v err=%v", answer, ok, err)
	}
	if _, ok, err := store.Consume("token-1"); err != nil || ok {
		t.Fatalf("replay: ok=%v err=%v, esperado (false, nil)", ok, err)
	}

	// Un token vencido no se puede registrar.
	if err := store.Save("token-2", "XYZ99", time.Now().Add(-time.Second)); err == nil {
		t.Fatal("token vencido debería rechazarse")
	}

	// Pasada la expiración la clave se libera sola.
	store.Save("token-3", "QWERT", time.Now().Add(time.Minute))
	mr.FastForward(2 * time.Minute)
	if _, ok, _ := store.Consume("token-3"); ok {
		t.Fatal("token expirado no debería poder consumirse")
	}
}

func TestCaptchaVerifyAndReplayAcrossInstances(t *testing.T) {
	_, client := newTestRedis(t)

	// Instancia A emite el desafío (la respuesta viaja al store compartido).
	managerA := newTestCaptchaManager(time.Minute, 8, 12)
	managerA.SetVisualStore(redisstate.NewCaptchaVisualStore(client, "test"))
	challenge, err := managerA.Challenge("1.2.3.4", "test-agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)

	// Instancia B verifica sin conocer el visual local: lo consume del store.
	managerB := newTestCaptchaManager(time.Minute, 8, 12)
	managerB.SetVisualStore(redisstate.NewCaptchaVisualStore(client, "test"))
	answer := answerFor(t, managerA, challenge.Token)
	if err := managerB.Verify(challenge.Token, nonce, answer, "test-agent"); err != nil {
		t.Fatalf("verify en la instancia B: %v", err)
	}

	// Replay en la misma instancia B.
	if err := managerB.Verify(challenge.Token, nonce, answer, "test-agent"); err != ErrCaptchaUsed {
		t.Fatalf("replay en B: err=%v, esperado ErrCaptchaUsed", err)
	}
	// Replay desde la instancia A (emisora): el token ya se consumió en el store.
	if err := managerA.Verify(challenge.Token, nonce, answer, "test-agent"); err != ErrCaptchaUsed {
		t.Fatalf("replay en A: err=%v, esperado ErrCaptchaUsed", err)
	}
}

func TestCaptchaVisualStoreFallbackLocalOnError(t *testing.T) {
	// Un miniredis cerrado simula la caída del store: la instancia emisora
	// sigue pudiendo verificar contra su visual local y el mapa local sigue
	// bloqueando replays en esa instancia.
	mr, client := newTestRedis(t)
	store := redisstate.NewCaptchaVisualStore(client, "test")

	manager := newTestCaptchaManager(time.Minute, 8, 12)
	manager.SetVisualStore(store)
	challenge, err := manager.Challenge("1.2.3.4", "test-agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	answer := answerFor(t, manager, challenge.Token)
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)

	mr.Close()
	if err := manager.Verify(challenge.Token, nonce, answer, "test-agent"); err != nil {
		t.Fatalf("primer verify con store caído: %v", err)
	}
	if err := manager.Verify(challenge.Token, nonce, answer, "test-agent"); err != ErrCaptchaUsed {
		t.Fatalf("replay local con store caído: err=%v, esperado ErrCaptchaUsed", err)
	}
}
