package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"testing"
	"time"
)

const testCaptchaSecret = "test-captcha-secret-with-32-chars!!"

func newTestCaptchaManager(ttl time.Duration, difficulty, maxDifficulty int) *CaptchaManager {
	return NewCaptchaManager(testCaptchaSecret, ttl, difficulty, maxDifficulty, 60, 10)
}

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

func answerFor(t *testing.T, manager *CaptchaManager, token string) string {
	t.Helper()
	payload, err := manager.parse(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	manager.mu.Lock()
	defer manager.mu.Unlock()
	visual, ok := manager.visuals[payload.ID]
	if !ok {
		t.Fatal("no se encontro la respuesta visual")
	}
	return visual.answer
}

func TestCaptchaChallengeVerifyAndReplay(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)

	challenge, err := manager.Challenge("1.2.3.4", "test-agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	if challenge.Difficulty != 8 || challenge.ExpiresIn != 60 {
		t.Fatalf("challenge inesperado: %+v", challenge)
	}
	if !strings.HasPrefix(challenge.Visual.Image, "data:image/png;base64,") {
		t.Fatal("la imagen visual no es un PNG embebido")
	}

	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)
	answer := answerFor(t, manager, challenge.Token)
	if err := manager.Verify(challenge.Token, nonce, answer, "test-agent"); err != nil {
		t.Fatalf("verify valido: %v", err)
	}
	if err := manager.Verify(challenge.Token, nonce, answer, "test-agent"); !errors.Is(err, ErrCaptchaUsed) {
		t.Fatalf("replay = %v, se esperaba ErrCaptchaUsed", err)
	}
}

func TestCaptchaVisualImageIsValidPNG(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}

	encoded := strings.TrimPrefix(challenge.Visual.Image, "data:image/png;base64,")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png: %v", err)
	}
	if img.Bounds().Dx() != captchaVisualWidth || img.Bounds().Dy() != captchaVisualHeight {
		t.Fatalf("dimensiones = %v, se esperaban %dx%d", img.Bounds(), captchaVisualWidth, captchaVisualHeight)
	}
}

func TestCaptchaRejectsWrongUserAgent(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent-a")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)
	answer := answerFor(t, manager, challenge.Token)

	if err := manager.Verify(challenge.Token, nonce, answer, "agent-b"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaRejectsExpiredToken(t *testing.T) {
	manager := newTestCaptchaManager(time.Second, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)
	answer := answerFor(t, manager, challenge.Token)
	time.Sleep(1200 * time.Millisecond)

	if err := manager.Verify(challenge.Token, nonce, answer, "agent"); !errors.Is(err, ErrCaptchaExpired) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaExpired", err)
	}
}

func TestCaptchaRejectsWrongNonce(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	answer := answerFor(t, manager, challenge.Token)

	if err := manager.Verify(challenge.Token, "zz", answer, "agent"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaRejectsWrongVisualAnswerAndConsumesToken(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)
	answer := answerFor(t, manager, challenge.Token)

	if err := manager.Verify(challenge.Token, nonce, "ZZZZZ", "agent"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
	if err := manager.Verify(challenge.Token, nonce, answer, "agent"); !errors.Is(err, ErrCaptchaUsed) {
		t.Fatalf("reintento = %v, se esperaba ErrCaptchaUsed", err)
	}
}

func TestCaptchaRejectsTamperedToken(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)
	challenge, err := manager.Challenge("1.2.3.4", "agent")
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	nonce := solveTestCaptcha(t, challenge.Challenge, challenge.Difficulty)
	answer := answerFor(t, manager, challenge.Token)

	parts := strings.Split(challenge.Token, ".")
	first := "A"
	if strings.HasPrefix(parts[1], "A") {
		first = "B"
	}
	tampered := parts[0] + "." + first + parts[1][1:] + "." + parts[2]
	if err := manager.Verify(tampered, nonce, answer, "agent"); !errors.Is(err, ErrCaptchaInvalid) {
		t.Fatalf("verify = %v, se esperaba ErrCaptchaInvalid", err)
	}
}

func TestCaptchaDifficultyEscalates(t *testing.T) {
	manager := newTestCaptchaManager(time.Minute, 8, 12)

	var difficulty int
	for i := 0; i < 6; i++ {
		challenge, err := manager.Challenge("1.2.3.4", "agent")
		if err != nil {
			t.Fatalf("challenge %d: %v", i, err)
		}
		difficulty = challenge.Difficulty
	}
	if difficulty != 10 {
		t.Fatalf("difficulty = %d, se esperaba 10 tras varios desafios", difficulty)
	}
}

func TestCaptchaChallengeRateLimit(t *testing.T) {
	manager := NewCaptchaManager(testCaptchaSecret, time.Minute, 8, 12, 20, 2)
	if allowed, _ := manager.AllowChallenge("1.2.3.4"); !allowed {
		t.Fatal("primer desafio debia permitirse")
	}
	if allowed, _ := manager.AllowChallenge("1.2.3.4"); !allowed {
		t.Fatal("segundo desafio debia permitirse por burst")
	}
	if allowed, retry := manager.AllowChallenge("1.2.3.4"); allowed {
		t.Fatal("tercer desafio debia estar limitado")
	} else if retry <= 0 {
		t.Fatal("se esperaba Retry-After positivo")
	}
}
