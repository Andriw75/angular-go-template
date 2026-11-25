package services

import (
	"strings"
	"testing"
)

func validProductionConfig() *Config {
	return &Config{
		AppEnv:             "production",
		JWTSecret:          strings.Repeat("x", 32),
		JWTExpirationMin:   15,
		JWTRenewMin:        5,
		CookieSecure:       true,
		JWTStoreEnabled:    true,
		JWTLoadUserOnRenew: true,
		CSRFCookieName:     "csrf_token",
		CORSOrigin:         "https://example.com",
		DBType:             "sqlite",
		DBSSLMode:          "disable",
		PublicDir:          "C:/srv/template",
		CaptchaEnabled:     true,
	}
}

func TestConfigProductionAcceptsSecureDefaults(t *testing.T) {
	cfg := validProductionConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("configuracion de produccion valida rechazada: %v", err)
	}
}

func TestConfigProductionRejectsInsecureSettings(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "cookie insegura", mutate: func(c *Config) { c.CookieSecure = false }},
		{name: "jwt store apagado", mutate: func(c *Config) { c.JWTStoreEnabled = false }},
		{name: "recarga de usuario apagada", mutate: func(c *Config) { c.JWTLoadUserOnRenew = false }},
		{name: "public dir vacio", mutate: func(c *Config) { c.PublicDir = "" }},
		{name: "cors http", mutate: func(c *Config) { c.CORSOrigin = "http://example.com" }},
		{name: "postgres sin ssl", mutate: func(c *Config) { c.DBType = "postgres"; c.DBSSLMode = "disable" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validProductionConfig()
			tc.mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("se esperaba error de validacion")
			}
		})
	}
}

func TestConfigDevelopmentAllowsLocalDefaults(t *testing.T) {
	cfg := &Config{
		AppEnv:             "development",
		JWTSecret:          strings.Repeat("x", 32),
		JWTExpirationMin:   15,
		JWTRenewMin:        5,
		CookieSecure:       false,
		JWTStoreEnabled:    false,
		JWTLoadUserOnRenew: false,
		CSRFCookieName:     "csrf_token",
		CORSOrigin:         "http://localhost:4200",
		DBType:             "sqlite",
		PublicDir:          "",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("configuracion de desarrollo rechazada: %v", err)
	}
}

func TestConfigCaptchaDerivesSecretAndDefaults(t *testing.T) {
	cfg := &Config{
		AppEnv:           "development",
		JWTSecret:        strings.Repeat("x", 32),
		JWTExpirationMin: 15,
		JWTRenewMin:      5,
		CSRFCookieName:   "csrf_token",
		CORSOrigin:       "http://localhost:4200",
		DBType:           "sqlite",
		CaptchaEnabled:   true,
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("configuracion valida rechazada: %v", err)
	}
	if len(cfg.CaptchaSecret) < 32 {
		t.Fatalf("se esperaba un secreto derivado de 32+ caracteres, se obtuvo %d", len(cfg.CaptchaSecret))
	}
	if cfg.CaptchaTTLSeconds != 120 {
		t.Fatalf("ttl = %d, se esperaba 120", cfg.CaptchaTTLSeconds)
	}
	if cfg.CaptchaDifficultyBits != 16 || cfg.CaptchaMaxDifficultyBits != 22 {
		t.Fatalf("dificultades = %d/%d, se esperaba 16/22", cfg.CaptchaDifficultyBits, cfg.CaptchaMaxDifficultyBits)
	}
}

func TestConfigCaptchaRejectsShortSecret(t *testing.T) {
	cfg := &Config{
		AppEnv:           "development",
		JWTSecret:        strings.Repeat("x", 32),
		JWTExpirationMin: 15,
		JWTRenewMin:      5,
		CSRFCookieName:   "csrf_token",
		CORSOrigin:       "http://localhost:4200",
		DBType:           "sqlite",
		CaptchaEnabled:   true,
		CaptchaSecret:    "corto",
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("se esperaba error por secreto de captcha corto")
	}
}

func TestConfigProductionAllowsCaptchaDisabled(t *testing.T) {
	cfg := validProductionConfig()
	cfg.CaptchaEnabled = false
	cfg.CaptchaSecret = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("USE_CAPTCHA=false no debe atarse a produccion: %v", err)
	}
}
