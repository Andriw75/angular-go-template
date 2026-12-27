package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

const maxSSEClientsPerUser = 5

// SSEEvent es el sobre unico que viaja por el SSE global.
type SSEEvent struct {
	Module string      `json:"module"`
	Name   string      `json:"name"`
	Type   string      `json:"type"`
	Data   interface{} `json:"data"`
}

type sseChannel struct {
	Module string
	Name   string
}

type sseClient struct {
	ch       chan SSEEvent
	channels map[sseChannel]struct{}
	userID   int64
	jti      string
	expires  time.Time
}

// SSEBus abstrae el transporte entre instancias (Redis Pub/Sub en producción;
// nil cuando solo hay una instancia y el hub entrega en local).
type SSEBus interface {
	Publish(payload []byte) error
	Subscribe(ctx context.Context, onMessage func([]byte))
}

type sseEnvelope struct {
	Origin string   `json:"origin"`
	Module string   `json:"module"`
	Name   string   `json:"name"`
	Event  SSEEvent `json:"event"`
}

type SSEHub struct {
	mu         sync.RWMutex
	clients    map[*sseClient]struct{}
	bus        SSEBus
	instanceID string
}

func NewSSEHub() *SSEHub {
	return &SSEHub{
		clients:    make(map[*sseClient]struct{}),
		instanceID: newSSEInstanceID(),
	}
}

func newSSEInstanceID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return fmt.Sprintf("inst-%d", time.Now().UnixNano())
}

// SetBus configura el bus compartido. Debe llamarse antes de StartBus.
func (h *SSEHub) SetBus(bus SSEBus) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bus = bus
}

// StartBus escucha eventos de otras instancias. Los eventos propios se ignoran
// porque Broadcast ya los entregó en local antes de publicarlos.
func (h *SSEHub) StartBus(ctx context.Context) {
	h.mu.RLock()
	bus := h.bus
	h.mu.RUnlock()
	if bus == nil {
		return
	}
	go bus.Subscribe(ctx, func(payload []byte) {
		var env sseEnvelope
		if err := json.Unmarshal(payload, &env); err != nil {
			slog.Warn("sse bus: invalid envelope", "error", err)
			return
		}
		if env.Origin == h.instanceID {
			return
		}
		h.broadcastLocal(env.Module, env.Name, env.Event)
	})
}

// Register crea un cliente suscrito a los canales indicados. Devuelve false si
// el usuario supera el limite de conexiones simultaneas.
func (h *SSEHub) Register(channels []sseChannel, userID int64, jti string, expires time.Time) (*sseClient, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(channels) == 0 {
		return nil, false
	}

	count := 0
	for c := range h.clients {
		if c.userID == userID {
			count++
		}
	}
	if count >= maxSSEClientsPerUser {
		return nil, false
	}

	set := make(map[sseChannel]struct{}, len(channels))
	for _, c := range channels {
		set[c] = struct{}{}
	}

	client := &sseClient{
		ch:       make(chan SSEEvent, 64),
		channels: set,
		userID:   userID,
		jti:      jti,
		expires:  expires,
	}
	h.clients[client] = struct{}{}
	return client, true
}

// SetChannels actualiza los canales de un cliente ya registrado.
func (h *SSEHub) SetChannels(client *sseClient, channels []sseChannel) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[client]; !ok {
		return
	}
	set := make(map[sseChannel]struct{}, len(channels))
	for _, c := range channels {
		set[c] = struct{}{}
	}
	client.channels = set
}

// CloseUser cierra todos los streams de un usuario.
func (h *SSEHub) CloseUser(userID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for client := range h.clients {
		if client.userID != userID {
			continue
		}
		delete(h.clients, client)
		close(client.ch)
	}
}

// CloseJTI cierra los streams asociados a una sesion concreta.
func (h *SSEHub) CloseJTI(jti string) {
	if jti == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	for client := range h.clients {
		if client.jti != jti {
			continue
		}
		delete(h.clients, client)
		close(client.ch)
	}
}

func (h *SSEHub) Unregister(client *sseClient) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[client]; !ok {
		return
	}
	delete(h.clients, client)
	close(client.ch)
}

// Broadcast entrega el evento a los clientes locales y lo publica en el bus
// compartido para que las demás instancias lo entreguen a los suyos.
func (h *SSEHub) Broadcast(module, name string, event SSEEvent) {
	h.broadcastLocal(module, name, event)

	h.mu.RLock()
	bus := h.bus
	instanceID := h.instanceID
	h.mu.RUnlock()
	if bus == nil {
		return
	}
	payload, err := json.Marshal(sseEnvelope{Origin: instanceID, Module: module, Name: name, Event: event})
	if err != nil {
		slog.Warn("sse bus: marshal failed", "error", err)
		return
	}
	if err := bus.Publish(payload); err != nil {
		slog.Warn("sse bus: publish failed", "error", err)
	}
}

// broadcastLocal envia el evento solo a los clientes suscritos al canal.
func (h *SSEHub) broadcastLocal(module, name string, event SSEEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	key := sseChannel{Module: module, Name: name}
	for client := range h.clients {
		if _, ok := client.channels[key]; !ok {
			continue
		}
		select {
		case client.ch <- event:
		default:
			// cliente lento: se descarta y se resincroniza al reconectar
		}
	}
}

func sseWriteEvent(w http.ResponseWriter, flusher http.Flusher, event SSEEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}
