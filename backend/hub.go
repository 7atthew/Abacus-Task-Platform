package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	clientBuffer = 32
	writeTimeout = 5 * time.Second
	pingInterval = 30 * time.Second
)

type client struct {
	userID  string
	session string
	send    chan []byte
	cancel  context.CancelFunc
}

// Hub passes task changes to every open board. Each client has its own queue,
// so one slow connection cannot hold up anyone else.
type Hub struct {
	mu      sync.Mutex
	clients map[*client]struct{}
}

func NewHub() *Hub {
	return &Hub{clients: make(map[*client]struct{})}
}

func (h *Hub) register(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, c)
}

func (h *Hub) Broadcast(event string, payload any) {
	data, err := json.Marshal(map[string]any{"event": event, "data": payload})
	if err != nil {
		log.Printf("encode %s: %v", event, err)
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.send <- data:
		default:
			// Too far behind. The browser reconnects and reloads the board.
			c.cancel()
			delete(h.clients, c)
		}
	}
}

// Disconnect closes every connection that matches.
func (h *Hub) Disconnect(match func(*client) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if match(c) {
			c.cancel()
			delete(h.clients, c)
		}
	}
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.originHosts})
	if err != nil {
		log.Printf("websocket accept: %v", err)
		return
	}
	defer conn.CloseNow()

	// The browser never sends messages, so CloseRead handles pings and closes.
	ctx, cancel := context.WithCancel(conn.CloseRead(context.Background()))
	defer cancel()

	session := currentSession(r)
	c := &client{
		userID:  session.User.ID,
		session: session.token,
		send:    make(chan []byte, clientBuffer),
		cancel:  cancel,
	}
	s.hub.register(c)
	defer s.hub.unregister(c)

	// The session may have ended between the login check and registering.
	if _, err := s.findSession(ctx, session.token); err != nil {
		return
	}

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-c.send:
			if err := withTimeout(ctx, func(ctx context.Context) error {
				return conn.Write(ctx, websocket.MessageText, data)
			}); err != nil {
				return
			}
		case <-ping.C:
			if err := withTimeout(ctx, conn.Ping); err != nil {
				return
			}
		}
	}
}

func withTimeout(ctx context.Context, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return fn(ctx)
}
