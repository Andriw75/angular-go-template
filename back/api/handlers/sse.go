package handlers

import (
	"encoding/json"
	"fmt"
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

type SSEHub struct {
	mu      sync.RWMutex
	clients map[*sseClient]struct{}
}

func NewSSEHub() *SSEHub {
	return &SSEHub{clients: make(map[*sseClient]struct{})}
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

// Broadcast envia el evento solo a los clientes suscritos al canal.
func (h *SSEHub) Broadcast(module, name string, event SSEEvent) {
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
