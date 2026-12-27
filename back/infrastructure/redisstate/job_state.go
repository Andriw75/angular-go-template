// JobStateStore comparte el estado de los jobs de documentos entre instancias.
// La ejecución sigue siendo local (goroutine y canal Done en la instancia que
// crea el job); este registro permite que las demás instancias lean el progreso
// y el resultado sin replicar la ejecución.
package redisstate

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"back/services"
)

type JobStateStore struct {
	client  *redis.Client
	prefix  string
	timeout time.Duration
}

func NewJobStateStore(client *redis.Client, prefix string) *JobStateStore {
	return &JobStateStore{client: client, prefix: prefix, timeout: 2 * time.Second}
}

func (s *JobStateStore) key(id string) string {
	return s.prefix + ":job:" + id
}

// Save persiste el snapshot con TTL hasta su expiración. Un snapshot ya
// vencido se elimina en lugar de guardarse.
func (s *JobStateStore) Save(snap services.JobSnapshot) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	ttl := time.Until(snap.ExpiraEn)
	if ttl <= 0 {
		return s.Delete(snap.ID)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal job %s: %w", snap.ID, err)
	}
	return s.client.Set(ctx, s.key(snap.ID), data, ttl).Err()
}

// Load devuelve el snapshot compartido si existe y no está vencido.
func (s *JobStateStore) Load(id string) (services.JobSnapshot, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	raw, err := s.client.Get(ctx, s.key(id)).Result()
	if err == redis.Nil {
		return services.JobSnapshot{}, false
	}
	if err != nil {
		return services.JobSnapshot{}, false
	}
	var snap services.JobSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return services.JobSnapshot{}, false
	}
	if time.Now().After(snap.ExpiraEn) {
		return services.JobSnapshot{}, false
	}
	return snap, true
}

// Delete elimina el registro compartido de un job.
func (s *JobStateStore) Delete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	return s.client.Del(ctx, s.key(id)).Err()
}
