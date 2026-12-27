// CaptchaVisualStore comparte la respuesta visual del CAPTCHA en Redis y la
// consume una sola vez (GETDEL atómico) para que cualquier instancia pueda
// verificar un desafío y el replay entre nodos quede bloqueado.
package redisstate

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type CaptchaVisualStore struct {
	client  *redis.Client
	prefix  string
	timeout time.Duration
}

func NewCaptchaVisualStore(client *redis.Client, prefix string) *CaptchaVisualStore {
	return &CaptchaVisualStore{client: client, prefix: prefix, timeout: 2 * time.Second}
}

func (s *CaptchaVisualStore) key(tokenID string) string {
	return s.prefix + ":captcha:" + tokenID
}

// Save registra la respuesta con TTL hasta expiresAt. Un token ya vencido no
// se puede registrar.
func (s *CaptchaVisualStore) Save(tokenID, answer string, expiresAt time.Time) error {
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return fmt.Errorf("captcha token vencido")
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	return s.client.Set(ctx, s.key(tokenID), answer, ttl).Err()
}

// Consume devuelve la respuesta y elimina la clave atómicamente. ok=false
// significa que el token ya fue consumido o expiró.
func (s *CaptchaVisualStore) Consume(tokenID string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	answer, err := s.client.GetDel(ctx, s.key(tokenID)).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return answer, true, nil
}
