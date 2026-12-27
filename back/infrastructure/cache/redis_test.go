package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"back/domain"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return mr, client
}

func TestRedisActivosStoreCRUDAndOrder(t *testing.T) {
	_, client := newTestRedis(t)
	store := NewRedisActivosStore(client, "test")

	older := domain.MensajePendiente{ID: 1, Telefono: "111", HoraSolicitada: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), Estado: "pendiente"}
	newer := domain.MensajePendiente{ID: 2, Telefono: "222", HoraSolicitada: time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC), Estado: "pendiente"}
	store.Set(older)
	store.Set(newer)

	got, ok := store.GetByID(2)
	if !ok || got.Telefono != "222" {
		t.Fatalf("GetByID = %+v, ok=%v", got, ok)
	}
	if _, ok := store.GetByID(99); ok {
		t.Fatal("GetByID de un id inexistente debe devolver false")
	}

	all := store.GetAll()
	if len(all) != 2 || all[0].ID != 2 || all[1].ID != 1 {
		t.Fatalf("GetAll debe devolver ordenado por HoraSolicitada desc: %+v", all)
	}

	store.Delete(1)
	if _, ok := store.GetByID(1); ok {
		t.Fatal("Delete debe eliminar la entrada")
	}
}

func TestRedisSSEBusPublishSubscribe(t *testing.T) {
	_, client := newTestRedis(t)
	bus := NewRedisSSEBus(client, "test")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	received := make(chan string, 1)
	go bus.Subscribe(ctx, func(payload []byte) {
		received <- string(payload)
	})

	// Dar tiempo a que la suscripción quede registrada en Redis.
	time.Sleep(100 * time.Millisecond)
	if err := bus.Publish([]byte("hola")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	select {
	case msg := <-received:
		if msg != "hola" {
			t.Fatalf("mensaje = %q, esperado hola", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no se recibió el mensaje publicado")
	}
}
