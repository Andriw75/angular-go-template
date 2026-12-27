package cache

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisSSEBus publica y recibe eventos SSE por Redis Pub/Sub para que todas las
// instancias del backend entreguen a sus clientes los eventos de cualquier otra.
type RedisSSEBus struct {
	client  *redis.Client
	channel string
	timeout time.Duration
}

func NewRedisSSEBus(client *redis.Client, prefix string) *RedisSSEBus {
	return &RedisSSEBus{
		client:  client,
		channel: prefix + ":sse:events",
		timeout: 2 * time.Second,
	}
}

// Publish envía un evento al canal compartido.
func (b *RedisSSEBus) Publish(payload []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), b.timeout)
	defer cancel()
	return b.client.Publish(ctx, b.channel, payload).Err()
}

// Subscribe escucha el canal hasta que se cancele ctx. Si la suscripción se
// cae, reintenta cada 3 segundos.
func (b *RedisSSEBus) Subscribe(ctx context.Context, onMessage func([]byte)) {
	for ctx.Err() == nil {
		pubsub := b.client.Subscribe(ctx, b.channel)
		if _, err := pubsub.Receive(ctx); err != nil {
			_ = pubsub.Close()
			if ctx.Err() != nil {
				return
			}
			slog.Warn("redis sse bus: subscribe failed, retrying", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}

		messages := pubsub.Channel()
		closed := false
		for !closed {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return
			case msg, ok := <-messages:
				if !ok {
					closed = true
					break
				}
				onMessage([]byte(msg.Payload))
			}
		}
		_ = pubsub.Close()
	}
}
