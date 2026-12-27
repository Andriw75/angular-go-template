package redisstate_test

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"back/infrastructure/redisstate"
	"back/services"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return mr, client
}

func TestJobStateStoreLifecycle(t *testing.T) {
	mr, client := newTestRedis(t)
	store := redisstate.NewJobStateStore(client, "test")

	snap := services.JobSnapshot{
		ID:       "job-1",
		Tipo:     "documento_buses",
		Estado:   "generando",
		ExpiraEn: time.Now().Add(time.Minute),
	}
	if err := store.Save(snap); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, ok := store.Load("job-1")
	if !ok || got.ID != "job-1" || got.Estado != "generando" {
		t.Fatalf("load: ok=%v got=%+v", ok, got)
	}

	if err := store.Delete("job-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := store.Load("job-1"); ok {
		t.Fatal("job eliminado debería desaparecer")
	}

	// Un snapshot vencido se elimina en Save y no se puede cargar.
	expired := services.JobSnapshot{ID: "job-2", ExpiraEn: time.Now().Add(-time.Minute)}
	if err := store.Save(expired); err != nil {
		t.Fatalf("save expirado: %v", err)
	}
	if _, ok := store.Load("job-2"); ok {
		t.Fatal("job vencido no debería cargarse")
	}

	// La expiración por TTL de Redis también libera la clave.
	store.Save(services.JobSnapshot{ID: "job-3", ExpiraEn: time.Now().Add(time.Minute)})
	mr.FastForward(2 * time.Minute)
	if _, ok := store.Load("job-3"); ok {
		t.Fatal("job expirado por TTL no debería cargarse")
	}
}

func TestJobStoreSharesStateAcrossInstances(t *testing.T) {
	_, client := newTestRedis(t)
	store := redisstate.NewJobStateStore(client, "test")

	// Instancia A: crea y ejecuta el job.
	a := services.NewJobStore(time.Minute)
	a.SetStateStore(store)
	job := a.Create("documento_buses", func(j *services.Job) {
		a.Update(j, "listo", 100, "", nil, false)
	})
	select {
	case <-job.Wait():
	case <-time.After(5 * time.Second):
		t.Fatal("el job no terminó a tiempo")
	}

	// Instancia B: sin el job en memoria, lo lee del registro compartido.
	b := services.NewJobStore(time.Minute)
	b.SetStateStore(store)
	snap, ok := b.Get(job.ID)
	if !ok {
		t.Fatal("la instancia B debería ver el job compartido")
	}
	if snap.Estado != "listo" || snap.Progreso != 100 {
		t.Fatalf("snapshot compartido inesperado: %+v", snap)
	}
}
