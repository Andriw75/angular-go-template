package handlers

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

type fakeSSEBus struct {
	mu        sync.Mutex
	published [][]byte
	handler   func([]byte)
}

func (f *fakeSSEBus) Publish(payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]byte, len(payload))
	copy(cp, payload)
	f.published = append(f.published, cp)
	return nil
}

func (f *fakeSSEBus) Subscribe(ctx context.Context, onMessage func([]byte)) {
	f.mu.Lock()
	f.handler = onMessage
	f.mu.Unlock()
	<-ctx.Done()
}

func (f *fakeSSEBus) deliver(payload []byte) {
	f.mu.Lock()
	handler := f.handler
	f.mu.Unlock()
	if handler != nil {
		handler(payload)
	}
}

func (f *fakeSSEBus) waitSubscribed(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		ok := f.handler != nil
		f.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("el bus falso no recibió Subscribe")
}

func (f *fakeSSEBus) publishedCopy() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]byte, len(f.published))
	copy(out, f.published)
	return out
}

func TestSSEHubBroadcastPublishesAndDispatchesRemoteEvents(t *testing.T) {
	hub := NewSSEHub()
	bus := &fakeSSEBus{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hub.SetBus(bus)
	hub.StartBus(ctx)
	bus.waitSubscribed(t)

	client, ok := hub.Register([]sseChannel{{Module: "mensajes_pendientes", Name: "activos"}}, 1, "jti-1", time.Time{})
	if !ok {
		t.Fatal("Register falló")
	}
	defer hub.Unregister(client)

	event := SSEEvent{Module: "mensajes_pendientes", Name: "activos", Type: "created", Data: map[string]int{"id": 1}}
	hub.Broadcast("mensajes_pendientes", "activos", event)

	select {
	case got := <-client.ch:
		if got.Type != "created" {
			t.Fatalf("evento local = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no llegó el evento local")
	}

	published := bus.publishedCopy()
	if len(published) != 1 {
		t.Fatalf("publicados = %d, esperado 1", len(published))
	}
	var env sseEnvelope
	if err := json.Unmarshal(published[0], &env); err != nil {
		t.Fatalf("envelope inválido: %v", err)
	}
	if env.Origin != hub.instanceID || env.Module != "mensajes_pendientes" || env.Event.Type != "created" {
		t.Fatalf("envelope inesperado: %+v", env)
	}

	// El eco de la propia instancia se ignora para no duplicar el evento local.
	bus.deliver(published[0])
	select {
	case extra := <-client.ch:
		t.Fatalf("el eco propio no debe reenviarse: %+v", extra)
	default:
	}

	// Un evento de otra instancia sí llega a los clientes locales.
	remote, err := json.Marshal(sseEnvelope{
		Origin: "otra-instancia",
		Module: "mensajes_pendientes",
		Name:   "activos",
		Event:  SSEEvent{Module: "mensajes_pendientes", Name: "activos", Type: "updated", Data: map[string]int{"id": 2}},
	})
	if err != nil {
		t.Fatalf("marshal remoto: %v", err)
	}
	bus.deliver(remote)
	select {
	case got := <-client.ch:
		if got.Type != "updated" {
			t.Fatalf("evento remoto = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no llegó el evento remoto")
	}
}
