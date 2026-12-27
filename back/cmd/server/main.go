package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"back/api"
	"back/api/handlers"
	"back/domain"
	"back/infrastructure/auth"
	"back/infrastructure/cache"
	"back/infrastructure/database"
	"back/infrastructure/redisstate"
	"back/infrastructure/storage"
	"back/services"
	"back/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := services.LoadConfig()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	var redisClient *redis.Client
	if cfg.NeedsRedis() {
		redisClient, err = redisstate.Open(ctx, cfg.RedisURL)
		if err != nil {
			slog.Error("failed to connect to shared state", "error", err)
			os.Exit(1)
		}
		defer redisClient.Close()
		slog.Info("shared state ready", "backend", "redis", "url", redisstate.RedactURL(cfg.RedisURL), "prefix", cfg.RedisKeyPrefix)
	}

	var jwtStore auth.TokenStore = auth.NewJWTStore()
	if cfg.JWTStoreEnabled && cfg.UseRedisJWTStore() {
		jwtStore = auth.NewRedisTokenStore(redisClient, cfg.RedisKeyPrefix)
	}
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTExpirationMin, cfg.JWTRenewMin)
	cryptManager := auth.NewCryptManager()
	loginWindow := time.Duration(cfg.LoginWindowMinutes) * time.Minute
	loginBlock := time.Duration(cfg.LoginBlockMinutes) * time.Minute
	var loginLimiter auth.AttemptLimiter = auth.NewLoginLimiter(cfg.LoginMaxAttempts, loginWindow, loginBlock)
	captchaManager := auth.NewCaptchaManager(
		cfg.CaptchaSecret,
		time.Duration(cfg.CaptchaTTLSeconds)*time.Second,
		cfg.CaptchaDifficultyBits,
		cfg.CaptchaMaxDifficultyBits,
		cfg.CaptchaChallengePerMinute,
		cfg.CaptchaChallengeBurst,
	)
	var loginIPLimiter auth.RateLimitStore = auth.NewRateLimiter(cfg.LoginIPPerMinute, cfg.LoginIPBurst)
	var captchaFailureLimiter auth.RateLimitStore = auth.NewRateLimiter(cfg.CaptchaFailurePerMinute, cfg.CaptchaFailureBurst)
	if cfg.UseRedisRateLimit() {
		loginLimiter = auth.NewRedisAttemptLimiter(redisClient, cfg.RedisKeyPrefix, cfg.LoginMaxAttempts, loginWindow, loginBlock)
		loginIPLimiter = auth.NewRedisRateLimiter(redisClient, cfg.RedisKeyPrefix, cfg.LoginIPPerMinute, cfg.LoginIPBurst)
		captchaFailureLimiter = auth.NewRedisRateLimiter(redisClient, cfg.RedisKeyPrefix, cfg.CaptchaFailurePerMinute, cfg.CaptchaFailureBurst)
	}
	if cfg.UseRedisCaptcha() {
		// Emisión de desafíos por IP compartida y respuesta visual one-time en
		// Redis: cualquier instancia puede verificar y el replay entre nodos
		// queda bloqueado (GETDEL atómico).
		captchaManager.SetIssueLimiter(auth.NewRedisRateLimiter(redisClient, cfg.RedisKeyPrefix, cfg.CaptchaChallengePerMinute, cfg.CaptchaChallengeBurst))
		captchaManager.SetVisualStore(redisstate.NewCaptchaVisualStore(redisClient, cfg.RedisKeyPrefix))
	}

	if cfg.JWTStoreEnabled {
		jwtManager.Store = jwtStore
	}

	db, err := database.Open(cfg)
	if err != nil {
		slog.Error("failed to open database", "error", err, "type", cfg.DBType)
		os.Exit(1)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		slog.Error("failed to migrate database schema", "error", err)
		os.Exit(1)
	}
	if err := db.Seed(ctx, cryptManager, cfg); err != nil {
		slog.Error("failed to seed database", "error", err)
		os.Exit(1)
	}
	slog.Info("database ready", "type", db.Type())

	var activos cache.ActivosCache = cache.NewActivosStore()
	if cfg.UseRedisCache() {
		activos = cache.NewRedisActivosStore(redisClient, cfg.RedisKeyPrefix)
	}
	sseHub := handlers.NewSSEHub()
	var stopSSEBus context.CancelFunc
	if cfg.UseRedisSSE() {
		sseHub.SetBus(cache.NewRedisSSEBus(redisClient, cfg.RedisKeyPrefix))
		var sseBusCtx context.Context
		sseBusCtx, stopSSEBus = context.WithCancel(context.Background())
		sseHub.StartBus(sseBusCtx)
	}
	requestLogStore := database.NewRequestLogStore(db)
	requestLogWriter := services.NewRequestLogWriter(requestLogStore, 2048)
	var jobStateStore services.JobStateStore
	if cfg.UseRedisJobs() {
		jobStateStore = redisstate.NewJobStateStore(redisClient, cfg.RedisKeyPrefix)
	}
	retentionCtx, stopRetention := context.WithCancel(context.Background())
	go services.RunRequestLogRetention(retentionCtx, requestLogStore, cfg.RequestLogRetentionDays, 24*time.Hour)

	deps := &handlers.Dependencies{
		Config:                cfg,
		JWTManager:            jwtManager,
		CryptManager:          cryptManager,
		JWTStore:              jwtStore,
		LoginLimiter:          loginLimiter,
		LoginIPLimiter:        loginIPLimiter,
		CaptchaManager:        captchaManager,
		CaptchaFailureLimiter: captchaFailureLimiter,
		UserStore:             database.NewUserStore(db, cryptManager),
		PermisoStore:          database.NewPermisoStore(db),
		BusStore:              database.NewBusStore(db),
		MensajeStore:          database.NewMensajeStore(db),
		ActivosStore:          activos,
		CategoriaStore:        database.NewCategoriaStore(db),
		ProductoStore:         database.NewProductoStore(db),
		ImagenStore:           database.NewImagenStore(db),
		ArchivoStore:          database.NewArchivoStore(db),
		VentaStore:            database.NewVentaStore(db),
		DocumentoStore:        database.NewDocumentoStore(db),
		InstalacionStore:      database.NewInstalacionStore(db),
		SSEHub:                sseHub,
		Storage:               storage.NewStorage(cfg.PrivateImagesDir()),
		SlowQueryStore:        database.NewLabStore(db, handlers.NewLabNotifier(sseHub), 10, 5, 600, 2_000_000),
		RequestLogStore:       requestLogStore,
		RequestLogWriter:      requestLogWriter,
		JobStateStore:         jobStateStore,
	}
	seedActivos(deps.MensajeStore, activos)

	dirs := []string{
		cfg.PublicImagesDir(),
		cfg.PrivateImagesDir(),
		cfg.PublicFilesDir(),
		cfg.PrivateFilesDir(),
		cfg.DocumentosDir(),
	}
	if err := deps.Storage.EnsureDirsFor(dirs...); err != nil {
		slog.Error("failed to create storage dirs", "error", err)
		os.Exit(1)
	}
	// La reparación de ubicación recorre todos los archivos registrados. Se
	// ejecuta en segundo plano para no retrasar el arranque; los handlers ya
	// tienen defensas para mover un archivo cuando se solicita.
	go func() {
		start := time.Now()
		syncPlacement(deps)
		slog.Info("storage placement sync finished", "duration_ms", time.Since(start).Milliseconds())
	}()
	slog.Info("storage dirs ready", "public_images", cfg.PublicImagesDir(), "private_images", cfg.PrivateImagesDir(), "public_files", cfg.PublicFilesDir(), "private_files", cfg.PrivateFilesDir(), "x_accel_redirect", cfg.XAccelRedirectPrefix != "")

	router := api.NewRouter(deps)

	srv := &http.Server{
		Addr:              cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		// WriteTimeout se deja en 0 porque /sse/events es un stream SSE
		// (un stream de larga duración). Los handlers que lo necesiten pueden
		// fijar deadlines por respuesta con http.NewResponseController.
	}

	go func() {
		slog.Info("server starting", "port", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if stopSSEBus != nil {
		stopSSEBus()
	}
	deps.SlowQueryStore.CancelAll(shutdownCtx)

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced to shutdown", "error", err)
	}

	// Vaciar la auditoría pendiente después de que dejen de entrar peticiones.
	stopRetention()
	logCtx, cancelLog := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelLog()
	if err := requestLogWriter.Close(logCtx); err != nil {
		slog.Warn("no se pudo cerrar el escritor de request_logs", "error", err)
	}

	slog.Info("server stopped")
}

func seedActivos(ms store.MensajeStore, activos cache.ActivosCache) {
	mensajes, err := ms.FindAll(context.Background())
	if err != nil {
		slog.Warn("no se pudieron cargar mensajes activos", "error", err)
		return
	}
	pendientes := make([]domain.MensajePendiente, 0, len(mensajes))
	for _, m := range mensajes {
		if m.Estado != "finalizado" {
			pendientes = append(pendientes, m)
		}
	}
	// ReplaceAll siembra y descarta entradas obsoletas de arranques anteriores
	// (en Redis el hash sobrevive reinicios y quedarían zombies).
	activos.ReplaceAll(pendientes)
}

// syncPlacement mueve archivos existentes a la carpeta que les corresponde
// (pública para nginx, privada para la API) al arrancar.
func syncPlacement(deps *handlers.Dependencies) {
	ctx := context.Background()
	imagenes, err := deps.ImagenStore.ListAll(ctx)
	if err != nil {
		slog.Warn("no se pudieron listar imágenes para sincronizar", "error", err)
		return
	}
	for _, img := range imagenes {
		public, err := handlers.ImageIsPublic(ctx, deps, img.Tipo, img.EntidadID)
		if err != nil {
			continue
		}
		src, dst := deps.Config.PrivateImagesDir(), deps.Config.PublicImagesDir()
		if !public {
			src, dst = dst, src
		}
		if err := deps.Storage.MoveFileIfMissing(src, dst, img.FileName); err != nil {
			slog.Warn("no se pudo ubicar imagen", "file", img.FileName, "error", err)
		}
	}

	files, _, err := deps.ArchivoStore.List(ctx, 0, 1000000, "")
	if err != nil {
		return
	}
	for _, a := range files {
		public := a.Visibilidad == domain.VisibilidadPublico
		src, dst := deps.Config.PrivateFilesDir(), deps.Config.PublicFilesDir()
		if !public {
			src, dst = dst, src
		}
		if err := deps.Storage.MoveFileIfMissing(src, dst, a.FileName); err != nil {
			slog.Warn("no se pudo ubicar archivo", "file", a.FileName, "error", err)
		}
	}
}
