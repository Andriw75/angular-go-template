package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"back/infrastructure/auth"
	"back/services"
)

func TestCaptchaChallengeEndpoint(t *testing.T) {
	manager := auth.NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12, 60, 10)
	handler := NewCaptchaHandler(&Dependencies{
		Config:         &services.Config{CaptchaEnabled: true},
		CaptchaManager: manager,
	})

	req := httptest.NewRequest(http.MethodGet, "/auth/captcha", nil)
	req.Header.Set("User-Agent", "test-agent")
	rec := httptest.NewRecorder()
	handler.Challenge(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var body struct {
		Enabled    bool   `json:"enabled"`
		Token      string `json:"token"`
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
		ExpiresIn  int    `json:"expires_in"`
		Visual     struct {
			Image  string `json:"image"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"visual"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Enabled || body.Token == "" || body.Challenge == "" {
		t.Fatalf("respuesta incompleta: %+v", body)
	}
	if body.Difficulty < 8 || body.ExpiresIn != 60 {
		t.Fatalf("dificultad/ttl inesperados: %+v", body)
	}
	if body.Visual.Image == "" || body.Visual.Width != 260 || body.Visual.Height != 90 {
		t.Fatalf("imagen visual inesperada: %+v", body.Visual)
	}
}

func TestCaptchaChallengeDisabled(t *testing.T) {
	handler := NewCaptchaHandler(&Dependencies{
		Config: &services.Config{CaptchaEnabled: false},
	})

	req := httptest.NewRequest(http.MethodGet, "/auth/captcha", nil)
	rec := httptest.NewRecorder()
	handler.Challenge(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Enabled {
		t.Fatal("captcha debia estar deshabilitado")
	}
}

func TestCaptchaStatusEndpoint(t *testing.T) {
	manager := auth.NewCaptchaManager("test-captcha-secret-with-32-chars!!", time.Minute, 8, 12, 60, 10)
	handler := NewCaptchaHandler(&Dependencies{
		Config:         &services.Config{CaptchaEnabled: true},
		CaptchaManager: manager,
	})

	req := httptest.NewRequest(http.MethodGet, "/auth/captcha/status", nil)
	rec := httptest.NewRecorder()
	handler.Status(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Enabled {
		t.Fatal("captcha debia estar habilitado")
	}
}

func TestCaptchaStatusDisabled(t *testing.T) {
	handler := NewCaptchaHandler(&Dependencies{
		Config: &services.Config{CaptchaEnabled: false},
	})

	req := httptest.NewRequest(http.MethodGet, "/auth/captcha/status", nil)
	rec := httptest.NewRecorder()
	handler.Status(rec, req)

	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Enabled {
		t.Fatal("captcha debia estar deshabilitado")
	}
}
