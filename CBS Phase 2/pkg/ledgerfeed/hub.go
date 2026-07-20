// Package ledgerfeed provides a WebSocket broadcast of settled ledger entries
// for the Phase 8 dashboard's live feed. It is a pure fan-out: the hub holds
// no state beyond its current subscriber set, and a slow/stuck subscriber
// never blocks delivery to anyone else.
package ledgerfeed

import "sync"

// Hub fans out broadcast messages to every currently-registered subscriber.
type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

// NewHub creates an empty hub.
func NewHub() *Hub {
	return &Hub{clients: make(map[chan []byte]struct{})}
}

// Register creates and registers a new subscriber channel.
func (h *Hub) Register() chan []byte {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unregister removes and closes a subscriber channel.
func (h *Hub) Unregister(ch chan []byte) {
	h.mu.Lock()
	if _, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(ch)
	}
	h.mu.Unlock()
}

// Broadcast sends payload to every registered subscriber. A subscriber whose
// buffer is full is skipped for this message rather than blocking the
// broadcast for everyone else.
func (h *Hub) Broadcast(payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- payload:
		default:
		}
	}
}
