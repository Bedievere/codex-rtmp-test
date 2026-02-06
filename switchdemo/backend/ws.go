package main

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

type Hub struct {
	mu      sync.Mutex
	clients map[*websocket.Conn]struct{}
}

func NewHub() *Hub {
	return &Hub{clients: make(map[*websocket.Conn]struct{})}
}

func (h *Hub) Broadcast(evt Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		_ = c.WriteJSON(evt)
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	s.hub.mu.Lock()
	s.hub.clients[conn] = struct{}{}
	s.hub.mu.Unlock()

	snapshot := Event{Type: "snapshot", Payload: s.mgr.ListSessions()}
	_ = conn.WriteJSON(snapshot)

	go func() {
		defer func() {
			s.hub.mu.Lock()
			delete(s.hub.clients, conn)
			s.hub.mu.Unlock()
			_ = conn.Close()
		}()

		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var payload map[string]interface{}
			_ = json.Unmarshal(msg, &payload)
		}
	}()
}
