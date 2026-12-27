package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                  string
	ServerPort              string
	DBType                  string
	DBHost                  string
	DBPort                  int
	DBUser                  string
	DBPassword              string
	DBName                  string
	DBPath                  string
	DBSSLMode               string
	JWTSecret               string
	JWTExpirationMin        int
	JWTRenewMin             int
	CookieName              string
	CookieSecure            bool
	CSRFCookieName          string
	CORSOrigin              string
	JWTStoreEnabled         bool
	JWTLoadUserOnRenew      bool
	PublicDir               string
	XAccelRedirectPrefix    string
	ReportSyncTimeout       int
	JobTTLMinutes           int
	SSERevalidateSeconds    int
	SSEMaxMinutes           int
	RequestLogRetentionDays int

	// Estado compartido entre instancias: memory (por defecto) o redis.
	// "redis" cubre cualquier servidor compatible con RESP (Redis 8, Valkey,
	// Dragonfly, Garnet o gestionado). Los overrides vacíos heredan StateBackend.
	StateBackend     string
	JWTStoreBackend  string
	RateLimitBackend string
	CacheBackend     string
	SSEBackend       string
	JobsBackend      string
	CaptchaBackend   string
	RedisURL         string
	RedisKeyPrefix   string

	CaptchaEnabled           bool
	CaptchaSecret            string
	CaptchaTTLSeconds        int
	CaptchaDifficultyBits    int
	CaptchaMaxDifficultyBits int

	CaptchaChallengePerMinute int
	CaptchaChallengeBurst     int
	CaptchaFailurePerMinute   int
	CaptchaFailureBurst       int
	LoginIPPerMinute          int
	LoginIPBurst              int

	// Bootstrap del primer administrador. Si BootstrapAdminPassword está vacío
	// no se crea ningún usuario automáticamente.
	BootstrapAdminUsername string
	BootstrapAdminPassword string
	BootstrapAdminEmail    string

	// Protección contra fuerza bruta en el login.
	LoginMaxAttempts   int
	LoginWindowMinutes int
	LoginBlockMinutes  int
}

func LoadConfig() (*Config, error) {
	// .env es opcional: en producción se esperan variables de entorno reales.
	_ = godotenv.Load()

	cfg := &Config{
		AppEnv:                  getEnv("APP_ENV", "development"),
		ServerPort:              getEnv("SERVER_PORT", ":8080"),
		DBType:                  getEnv("DB_TYPE", "sqlite"),
		DBHost:                  getEnv("DB_HOST", "localhost"),
		DBPort:                  getEnvInt("DB_PORT", 5432),
		DBUser:                  getEnv("DB_USER", "postgres"),
		DBPassword:              getEnv("DB_PASSWORD", ""),
		DBName:                  getEnv("DB_NAME", "template"),
		DBPath:                  getEnv("DB_PATH", filepath.Join("data", "template.db")),
		DBSSLMode:               getEnv("DB_SSLMODE", "disable"),
		JWTSecret:               getEnv("JWT_SECRET", ""),
		JWTExpirationMin:        getEnvInt("JWT_EXPIRATION_MINUTES", 15),
		JWTRenewMin:             getEnvInt("JWT_RENEW_MINUTES", 5),
		CookieName:              getEnv("COOKIE_NAME", "access_token_go"),
		CookieSecure:            getEnvBool("COOKIE_SECURE", false),
		CSRFCookieName:          getEnv("CSRF_COOKIE_NAME", "csrf_token"),
		CORSOrigin:              getEnv("CORS_ORIGIN", "http://localhost:4200"),
		JWTStoreEnabled:         getEnvBool("JWT_STORE_ENABLED", true),
		JWTLoadUserOnRenew:      getEnvBool("JWT_LOAD_USER_ON_RENEW", true),
		PublicDir:               getEnv("PUBLIC_DIR", ""),
		XAccelRedirectPrefix:    getEnv("X_ACCEL_REDIRECT_PREFIX", ""),
		ReportSyncTimeout:       getEnvInt("REPORT_SYNC_TIMEOUT_SECONDS", 60),
		JobTTLMinutes:           getEnvInt("JOB_TTL_MINUTES", 30),
		SSERevalidateSeconds:    getEnvInt("SSE_REVALIDATE_SECONDS", 30),
		SSEMaxMinutes:           getEnvInt("SSE_MAX_MINUTES", 30),
		RequestLogRetentionDays: getEnvInt("REQUEST_LOG_RETENTION_DAYS", 90),

		StateBackend:     getEnv("STATE_BACKEND", "memory"),
		JWTStoreBackend:  getEnv("JWT_STORE_BACKEND", ""),
		RateLimitBackend: getEnv("RATE_LIMIT_BACKEND", ""),
		CacheBackend:     getEnv("CACHE_BACKEND", ""),
		SSEBackend:       getEnv("SSE_BACKEND", ""),
		JobsBackend:      getEnv("JOBS_BACKEND", ""),
		CaptchaBackend:   getEnv("CAPTCHA_BACKEND", ""),
		RedisURL:         getEnv("REDIS_URL", ""),
		RedisKeyPrefix:   getEnv("REDIS_KEY_PREFIX", "template"),

		// USE_CAPTCHA es el interruptor principal y no depende de APP_ENV.
		// CAPTCHA_ENABLED se mantiene como alias de compatibilidad.
		CaptchaEnabled:           getEnvBool("USE_CAPTCHA", getEnvBool("CAPTCHA_ENABLED", true)),
		CaptchaSecret:            getEnv("CAPTCHA_SECRET", ""),
		CaptchaTTLSeconds:        getEnvInt("CAPTCHA_TTL_SECONDS", 120),
		CaptchaDifficultyBits:    getEnvInt("CAPTCHA_DIFFICULTY_BITS", 16),
		CaptchaMaxDifficultyBits: getEnvInt("CAPTCHA_MAX_DIFFICULTY_BITS", 22),

		CaptchaChallengePerMinute: getEnvInt("CAPTCHA_CHALLENGE_PER_MINUTE", 20),
		CaptchaChallengeBurst:     getEnvInt("CAPTCHA_CHALLENGE_BURST", 10),
		CaptchaFailurePerMinute:   getEnvInt("CAPTCHA_FAILURE_PER_MINUTE", 6),
		CaptchaFailureBurst:       getEnvInt("CAPTCHA_FAILURE_BURST", 6),
		LoginIPPerMinute:          getEnvInt("LOGIN_IP_PER_MINUTE", 12),
		LoginIPBurst:              getEnvInt("LOGIN_IP_BURST", 12),

		BootstrapAdminUsername: getEnv("BOOTSTRAP_ADMIN_USERNAME", "admin"),
		BootstrapAdminPassword: getEnv("BOOTSTRAP_ADMIN_PASSWORD", ""),
		BootstrapAdminEmail:    getEnv("BOOTSTRAP_ADMIN_EMAIL", "admin@example.com"),

		LoginMaxAttempts:   getEnvInt("LOGIN_MAX_ATTEMPTS", 5),
		LoginWindowMinutes: getEnvInt("LOGIN_WINDOW_MINUTES", 15),
		LoginBlockMinutes:  getEnvInt("LOGIN_BLOCK_MINUTES", 15),
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate falla rápido ante configuraciones inseguras. Es mejor no arrancar
// que arrancar con un JWT predecible.
func (c *Config) Validate() error {
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET es obligatorio y debe tener al menos 32 caracteres; genera uno con: go run ./cmd/generate_secrets.go")
	}
	if c.CORSOrigin == "" {
		return fmt.Errorf("CORS_ORIGIN es obligatorio")
	}
	if c.DBType != "sqlite" && c.DBType != "postgres" {
		return fmt.Errorf("DB_TYPE no soportado: %q (usa sqlite o postgres)", c.DBType)
	}
	if c.BootstrapAdminPassword != "" {
		if err := ValidatePasswordForUser(c.BootstrapAdminUsername, c.BootstrapAdminPassword); err != nil {
			return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD inválida: %w", err)
		}
	}
	if c.LoginMaxAttempts < 1 {
		c.LoginMaxAttempts = 5
	}
	if c.LoginWindowMinutes < 1 {
		c.LoginWindowMinutes = 15
	}
	if c.LoginBlockMinutes < 1 {
		c.LoginBlockMinutes = 15
	}
	if c.SSERevalidateSeconds < 1 {
		c.SSERevalidateSeconds = 30
	}
	if c.SSEMaxMinutes < 1 {
		c.SSEMaxMinutes = 30
	}
	if c.RequestLogRetentionDays < 0 {
		c.RequestLogRetentionDays = 90
	}
	if c.JWTExpirationMin < 1 {
		return fmt.Errorf("JWT_EXPIRATION_MINUTES debe ser mayor que cero")
	}
	if c.JWTRenewMin < 0 {
		return fmt.Errorf("JWT_RENEW_MINUTES no puede ser negativo")
	}
	if c.CSRFCookieName == "" {
		return fmt.Errorf("CSRF_COOKIE_NAME es obligatorio")
	}
	if err := c.validateSharedState(); err != nil {
		return err
	}

	if c.CaptchaTTLSeconds < 10 {
		c.CaptchaTTLSeconds = 120
	}
	if c.CaptchaTTLSeconds > 600 {
		c.CaptchaTTLSeconds = 600
	}
	if c.CaptchaDifficultyBits < 8 {
		c.CaptchaDifficultyBits = 16
	}
	if c.CaptchaDifficultyBits > 24 {
		c.CaptchaDifficultyBits = 24
	}
	if c.CaptchaMaxDifficultyBits <= 0 {
		c.CaptchaMaxDifficultyBits = 22
	}
	if c.CaptchaMaxDifficultyBits < c.CaptchaDifficultyBits {
		c.CaptchaMaxDifficultyBits = c.CaptchaDifficultyBits
	}
	if c.CaptchaMaxDifficultyBits > 24 {
		c.CaptchaMaxDifficultyBits = 24
	}
	if c.CaptchaChallengePerMinute < 1 {
		c.CaptchaChallengePerMinute = 20
	}
	if c.CaptchaChallengeBurst < 1 {
		c.CaptchaChallengeBurst = 10
	}
	if c.CaptchaFailurePerMinute < 1 {
		c.CaptchaFailurePerMinute = 6
	}
	if c.CaptchaFailureBurst < 1 {
		c.CaptchaFailureBurst = 6
	}
	if c.LoginIPPerMinute < 1 {
		c.LoginIPPerMinute = 12
	}
	if c.LoginIPBurst < 1 {
		c.LoginIPBurst = 12
	}
	if c.CaptchaEnabled {
		if c.CaptchaSecret == "" {
			sum := sha256.Sum256([]byte("captcha:" + c.JWTSecret))
			c.CaptchaSecret = hex.EncodeToString(sum[:])
		}
		if len(c.CaptchaSecret) < 32 {
			return fmt.Errorf("CAPTCHA_SECRET debe tener al menos 32 caracteres")
		}
	}

	if strings.EqualFold(c.AppEnv, "production") {
		if !c.CookieSecure {
			return fmt.Errorf("COOKIE_SECURE debe ser true en produccion")
		}
		if !c.JWTStoreEnabled {
			return fmt.Errorf("JWT_STORE_ENABLED debe ser true en produccion")
		}
		if !c.JWTLoadUserOnRenew {
			return fmt.Errorf("JWT_LOAD_USER_ON_RENEW debe ser true en produccion")
		}
		if c.PublicDir == "" {
			return fmt.Errorf("PUBLIC_DIR es obligatorio en produccion")
		}
		for _, origin := range strings.Split(c.CORSOrigin, ",") {
			origin = strings.TrimSpace(origin)
			if strings.HasPrefix(strings.ToLower(origin), "http://") {
				return fmt.Errorf("CORS_ORIGIN debe usar https en produccion: %q", origin)
			}
		}
		if c.DBType == "postgres" && c.DBSSLMode == "disable" {
			return fmt.Errorf("DB_SSLMODE no puede ser disable en produccion con postgres")
		}
	}
	return nil
}

// normalizeStateBackend acepta los nombres de servidores compatibles con RESP
// porque todos hablan el mismo protocolo; el cliente es el mismo.
func normalizeStateBackend(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "memory":
		return "memory", true
	case "redis", "valkey", "dragonfly", "garnet":
		return "redis", true
	default:
		return "", false
	}
}

func (c *Config) resolveBackend(override string) string {
	raw := override
	if strings.TrimSpace(raw) == "" {
		raw = c.StateBackend
	}
	backend, ok := normalizeStateBackend(raw)
	if !ok {
		// validateSharedState ya rechazó el valor; aquí se vuelve a memoria para
		// que un Config construido a mano en tests no apunte a Redis por accidente.
		return "memory"
	}
	return backend
}

// UseRedisJWTStore indica si la revocación de tokens usa Redis.
func (c *Config) UseRedisJWTStore() bool { return c.resolveBackend(c.JWTStoreBackend) == "redis" }

// UseRedisRateLimit indica si los limitadores de login/captcha usan Redis.
func (c *Config) UseRedisRateLimit() bool { return c.resolveBackend(c.RateLimitBackend) == "redis" }

// UseRedisCache indica si la caché de mensajes activos usa Redis.
func (c *Config) UseRedisCache() bool { return c.resolveBackend(c.CacheBackend) == "redis" }

// UseRedisSSE indica si el fan-out de SSE entre instancias usa Redis Pub/Sub.
func (c *Config) UseRedisSSE() bool { return c.resolveBackend(c.SSEBackend) == "redis" }

// UseRedisJobs indica si el estado de los jobs de documentos se comparte en Redis.
func (c *Config) UseRedisJobs() bool { return c.resolveBackend(c.JobsBackend) == "redis" }

// UseRedisCaptcha indica si los tokens CAPTCHA usados se registran en Redis
// (replay único entre instancias).
func (c *Config) UseRedisCaptcha() bool { return c.resolveBackend(c.CaptchaBackend) == "redis" }

// NeedsRedis centraliza si hay que abrir conexión a Redis al arrancar.
func (c *Config) NeedsRedis() bool {
	if c.JWTStoreEnabled && c.UseRedisJWTStore() {
		return true
	}
	return c.UseRedisRateLimit() || c.UseRedisCache() || c.UseRedisSSE() ||
		c.UseRedisJobs() || c.UseRedisCaptcha()
}

func (c *Config) validateSharedState() error {
	if _, ok := normalizeStateBackend(c.StateBackend); !ok {
		return fmt.Errorf("STATE_BACKEND no soportado: %q (usa memory o redis)", c.StateBackend)
	}
	overrides := map[string]string{
		"JWT_STORE_BACKEND":  c.JWTStoreBackend,
		"RATE_LIMIT_BACKEND": c.RateLimitBackend,
		"CACHE_BACKEND":      c.CacheBackend,
		"SSE_BACKEND":        c.SSEBackend,
		"JOBS_BACKEND":       c.JobsBackend,
		"CAPTCHA_BACKEND":    c.CaptchaBackend,
	}
	for name, value := range overrides {
		if strings.TrimSpace(value) == "" {
			continue
		}
		if _, ok := normalizeStateBackend(value); !ok {
			return fmt.Errorf("%s no soportado: %q (usa memory o redis)", name, value)
		}
	}
	if strings.TrimSpace(c.RedisKeyPrefix) == "" {
		c.RedisKeyPrefix = "template"
	}
	c.RedisKeyPrefix = strings.TrimSpace(c.RedisKeyPrefix)
	if c.NeedsRedis() {
		if strings.TrimSpace(c.RedisURL) == "" {
			return fmt.Errorf("REDIS_URL es obligatorio cuando alguna capacidad usa STATE_BACKEND=redis")
		}
		u, err := url.Parse(c.RedisURL)
		if err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Host == "" {
			return fmt.Errorf("REDIS_URL inválida: usa redis://[usuario:password@]host:puerto/db o rediss://...")
		}
	}
	return nil
}

// PublicPath es la carpeta pública servida por nginx.
// La variable de entorno llega hasta "template"; la subruta "public" es fija
// (a futuro: private, user, etc.).
func (c *Config) PublicPath() string {
	return filepath.Join(c.PublicDir, "public")
}

// ImagesDir es la carpeta privada de imágenes de entidades. nginx no la sirve;
// la API valida el estado de la entidad antes de entregar cada archivo.
func (c *Config) ImagesDir() string {
	return c.PrivateImagesDir()
}

// PublicImagesDir es la carpeta que nginx sirve para imágenes públicas.
func (c *Config) PublicImagesDir() string {
	return filepath.Join(c.PublicPath(), "imagenes")
}

// PrivateImagesDir es la carpeta de imágenes restringidas; solo la sirve Go.
func (c *Config) PrivateImagesDir() string {
	return filepath.Join(c.FilesDir(), "imagenes")
}

// PublicFilesDir es la carpeta de archivos públicos que sirve nginx.
func (c *Config) PublicFilesDir() string {
	return filepath.Join(c.PublicPath(), "archivos")
}

// PrivateFilesDir es la carpeta de archivos restringidos; solo la sirve Go.
func (c *Config) PrivateFilesDir() string {
	return c.FilesDir()
}

// DocumentosDir es la carpeta privada de documentos generados.
func (c *Config) DocumentosDir() string {
	return filepath.Join(c.FilesDir(), "documentos")
}

// FilesDir es la carpeta privada de archivos. Vive dentro de PUBLIC_DIR para
// mantener todo el proyecto junto, pero nginx la bloquea y solo la sirve Go.
func (c *Config) FilesDir() string {
	return filepath.Join(c.PublicDir, "archivos")
}

func (c *Config) DBDSN() string {
	switch c.DBType {
	case "postgres":
		return "postgres://" + c.DBUser + ":" + c.DBPassword + "@" + c.DBHost + ":" + itoa(c.DBPort) + "/" + c.DBName + "?sslmode=" + c.DBSSLMode
	case "sqlite":
		return c.DBPath
	default:
		return ""
	}
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func getEnvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
