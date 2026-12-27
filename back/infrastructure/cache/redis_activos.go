package cache

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"back/domain"
)

// RedisActivosStore guarda los mensajes pendientes activos en un hash de Redis
// (<prefix>:activos) para compartirlos entre instancias del backend.
type RedisActivosStore struct {
	client  *redis.Client
	key     string
	timeout time.Duration
}

func NewRedisActivosStore(client *redis.Client, prefix string) *RedisActivosStore {
	return &RedisActivosStore{
		client:  client,
		key:     prefix + ":activos",
		timeout: 2 * time.Second,
	}
}

func (s *RedisActivosStore) Set(m domain.MensajePendiente) {
	data, err := json.Marshal(m)
	if err != nil {
		slog.Warn("redis activos cache: marshal failed", "error", err, "id", m.ID)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	if err := s.client.HSet(ctx, s.key, strconv.FormatInt(m.ID, 10), data).Err(); err != nil {
		slog.Warn("redis activos cache: set failed", "error", err, "id", m.ID)
	}
}

func (s *RedisActivosStore) Delete(id int64) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	if err := s.client.HDel(ctx, s.key, strconv.FormatInt(id, 10)).Err(); err != nil {
		slog.Warn("redis activos cache: delete failed", "error", err, "id", id)
	}
}

func (s *RedisActivosStore) GetAll() []domain.MensajePendiente {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	values, err := s.client.HGetAll(ctx, s.key).Result()
	if err != nil {
		slog.Warn("redis activos cache: get all failed", "error", err)
		return []domain.MensajePendiente{}
	}
	result := make([]domain.MensajePendiente, 0, len(values))
	for _, raw := range values {
		var m domain.MensajePendiente
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			slog.Warn("redis activos cache: invalid entry skipped", "error", err)
			continue
		}
		result = append(result, m)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].HoraSolicitada.After(result[j].HoraSolicitada)
	})
	return result
}

func (s *RedisActivosStore) GetByID(id int64) (domain.MensajePendiente, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	raw, err := s.client.HGet(ctx, s.key, strconv.FormatInt(id, 10)).Result()
	if err == redis.Nil {
		return domain.MensajePendiente{}, false
	}
	if err != nil {
		slog.Warn("redis activos cache: get failed", "error", err, "id", id)
		return domain.MensajePendiente{}, false
	}
	var m domain.MensajePendiente
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		slog.Warn("redis activos cache: invalid entry", "error", err, "id", id)
		return domain.MensajePendiente{}, false
	}
	return m, true
}

var _ ActivosCache = (*RedisActivosStore)(nil)
var _ ActivosCache = (*ActivosStore)(nil)

// ReplaceAll reemplaza el hash completo: elimina la clave y vuelve a sembrar
// desde la lista, descartando entradas obsoletas de arranques anteriores.
func (s *RedisActivosStore) ReplaceAll(mensajes []domain.MensajePendiente) {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	values := make(map[string]interface{}, len(mensajes))
	for _, m := range mensajes {
		data, err := json.Marshal(m)
		if err != nil {
			slog.Warn("redis activos cache: marshal failed", "error", err, "id", m.ID)
			continue
		}
		values[strconv.FormatInt(m.ID, 10)] = data
	}

	pipe := s.client.TxPipeline()
	pipe.Del(ctx, s.key)
	if len(values) > 0 {
		pipe.HSet(ctx, s.key, values)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("redis activos cache: replace all failed", "error", err)
	}
}
