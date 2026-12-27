package handlers

import (
	"back/infrastructure/auth"
	"back/infrastructure/cache"
	"back/infrastructure/storage"
	"back/services"
	"back/store"
)

type Dependencies struct {
	Config                *services.Config
	JWTManager            *auth.JWTManager
	CryptManager          *auth.CryptManager
	JWTStore              auth.TokenStore
	LoginLimiter          auth.AttemptLimiter
	LoginIPLimiter        auth.RateLimitStore
	CaptchaManager        auth.CaptchaService
	CaptchaFailureLimiter auth.RateLimitStore
	UserStore             store.UserStore
	PermisoStore          store.PermisoStore
	BusStore              store.BusStore
	MensajeStore          store.MensajeStore
	ActivosStore          cache.ActivosCache
	CategoriaStore        store.CategoriaStore
	ProductoStore         store.ProductoStore
	ImagenStore           store.ImagenStore
	ArchivoStore          store.ArchivoStore
	VentaStore            store.VentaStore
	DocumentoStore        store.DocumentoStore
	Storage               *storage.Storage
	SSEHub                *SSEHub
	InstalacionStore      store.InstalacionStore
	SlowQueryStore        store.SlowQueryStore
	RequestLogStore       store.RequestLogStore
	RequestLogWriter      *services.RequestLogWriter
	// JobStateStore comparte el estado de los jobs de documentos entre
	// instancias. Nil = solo memoria local.
	JobStateStore services.JobStateStore
}
