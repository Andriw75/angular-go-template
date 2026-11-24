package auth

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"
)

func solveTestCaptcha(t *testing.T, challenge string, difficulty int) string {
	t.Helper()

	for i := 0; i < 1_000_000; i++ {
		nonce := fmt.Sprintf("%x", i)
		sum := sha256.Sum256([]byte(challenge + ":" + nonce))
		if hasLeadingZeroBits(sum[:], difficulty) {
			return nonce
		}
	}
	t.Fatalf("no se encontro nonce para dificultad %d", difficulty)
	return ""
}

func TestCaptchaChallengeVerifyAndReplay(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)

	token, challenge, difficulty, expiresIn, err := manager.Challenge("1.2.3.4", "test-agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	if difficulty != 8 {
		t.Fatalf("difficulty = %d, se esperaba 8", difficulty)
	}
	if expiresIn != 60 {
		t.Fatalf("expiresIn = %d, se esperaba 60", expiresIn)
	}

	nonce := solveTestCaptcha(t, challenge, difficulty)
	if err := manager.Verify(token, nonce, "test-agent"); err != nil {
		t.Fatalf("verify valido: %v", err)
	}
	if err := manager.Verify(token, nonce, "test-agent"); !errors.Is(err, ErrCaptchaUsed) {
		t.Fatalf("replay = %v, se esperaba ErrCaptchaUsed", err)
	}
}

func TestCaptchaRejectsWrongUserAgent(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)
	token, challenge, difficulty, _, err := manager.Challenge("1.2.3.4", "agent-a")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge, difficulty)

	if err := manager.Verify(token, nonce, "agent-b"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaRejectsExpiredToken(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Second, 8, 12)
	token, challenge, difficulty, _, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge, difficulty)
	time.Sleep(1200 * time.Millisecond)

	if err := manager.Verify(token, nonce, "agent"); !errors.Is(err, ErrCaptchaExpired) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaExpired", err)
	}
}

func TestCaptchaRejectsWrongNonce(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)
	token, _, _, _, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}

	if err := manager.Verify(token, "zz", "agent"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaRejectsTamperedToken(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)
	token, challenge, difficulty, _, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge, difficulty)

	tampered := token[:len(token)-1] + "x"
	if err := manager.Verify(tampered, nonce, "agent"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaDifficultyEscalates(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)

	var difficulty int
	for i := 0; i < 6; i++ {
		_, _, difficulty, _, _ = manager.Challenge("1.2.3.4", "agent")
	}
	if difficulty != 10 {
		t.Fatalf("difficulty = %d, se esperaba 10 tras varios desafios", difficulty)
	}
}

func TestCaptchaChallengeRateLimit(t *testing.T) {
	manager := NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12)
	for i := 0; i < captchaRateMax; i++ {
		if _, _, _, _, err := manager.Challenge("1.2.3.4", "agent"); err != nil {
			t.Fatalf("challenge %d: %v", i, err)
		}
	}
	if allowed, _ := manager.AllowChallenge("1.2.3.4"); allowed {
		t.Fatal("se esperaba bloqueo por rate limit")
	}
}
