// Package redisstate abre la conexión al backend de estado compartido.
// El mismo cliente sirve para Redis 8, Valkey, Dragonfly, Garnet o cualquier
// servicio compatible con RESP que se indique en REDIS_URL.
package redisstate

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/redis/go-redis/v9"
)

// Open valida la URL, crea el cliente y comprueba la conexión con PING.
// Si Redis no responde el backend no arranca: el estado compartido se eligió
// explícitamente y seguir con otro backend en silencio daría una falsa
// sensación de seguridad (por ejemplo, revocación de tokens no compartida).
func Open(ctx context.Context, rawURL string) (*redis.Client, error) {
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL inválida: %w", err)
	}
	if opts.DialTimeout == 0 {
		opts.DialTimeout = 3 * time.Second
	}
	if opts.ReadTimeout == 0 {
		opts.ReadTimeout = 2 * time.Second
	}
	if opts.WriteTimeout == 0 {
		opts.WriteTimeout = 2 * time.Second
	}

	client := redis.NewClient(opts)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("no se pudo conectar a Redis (%s): %w", RedactURL(rawURL), err)
	}
	return client, nil
}

// RedactURL oculta la contraseña antes de escribir la URL en logs.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<url oculta>"
	}
	return u.Redacted()
}
