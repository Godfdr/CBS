package ledgerfeed

import (
	"net/http"
	"time"

	"github.com/cbs/core/pkg/auth"
	"github.com/gorilla/websocket"
	"github.com/rs/zerolog/log"
)

const (
	pingInterval = 30 * time.Second
	writeTimeout = 10 * time.Second
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Demo-grade: the dashboard is served from a different origin (Vite dev
	// server) than the API, so this must allow cross-origin upgrades. Tighten
	// to an explicit allow-list before any real deployment.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Handler upgrades HTTP requests to WebSocket connections and streams
// broadcasts from the hub to each connected client.
type Handler struct {
	hub        *Hub
	authSecret string
}

func NewHandler(hub *Hub, authSecret string) *Handler {
	return &Handler{hub: hub, authSecret: authSecret}
}

// ServeHTTP handles GET /api/v1/ledger/stream.
// The auth token arrives as ?token=... because the browser WebSocket API
// cannot set an Authorization header on the handshake request, so this route
// is exempted from the standard header-based auth middleware and verifies
// the token itself.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if _, err := auth.VerifyToken(token, h.authSecret); err != nil {
		http.Error(w, `{"error":"unauthorized","message":"missing or invalid token"}`, http.StatusUnauthorized)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Warn().Err(err).Msg("ledgerfeed: websocket upgrade failed")
		return
	}
	defer conn.Close() //nolint:errcheck

	ch := h.hub.Register()
	defer h.hub.Unregister(ch)

	// The only thing we read from the client is close/ping frames; a broken
	// or closed connection surfaces here so we can stop the writer below.
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.NextReader(); err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-closed:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			conn.SetWriteDeadline(time.Now().Add(writeTimeout)) //nolint:errcheck
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(writeTimeout)) //nolint:errcheck
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
