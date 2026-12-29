package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/stats"
)

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	patterns := []string{"wails", "wails.*", "wails.localhost", "wails.localhost:*", "127.0.0.1:*", "localhost:*"}
	if r.Host != "" {
		patterns = append(patterns, r.Host)
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns})
	if err != nil {
		s.logger.Warn("websocket accept failed", "origin", r.Header.Get("Origin"), "host", r.Host, "err", err)
		return
	}
	client := &wsClient{
		conn: conn,
		send: make(chan []byte, 32),
	}
	s.wsMu.Lock()
	s.clients[client] = struct{}{}
	s.wsMu.Unlock()

	ctx, cancel := context.WithCancel(r.Context())
	defer func() {
		cancel()
		s.wsMu.Lock()
		delete(s.clients, client)
		s.wsMu.Unlock()
		close(client.send)
		_ = conn.CloseNow()
	}()

	// Dedicated writer goroutine isolates slow clients from blocking broadcasts.
	go func() {
		for payload := range client.send {
			wctx, wcancel := context.WithTimeout(ctx, 2*time.Second)
			err := conn.Write(wctx, websocket.MessageText, payload)
			wcancel()
			if err != nil {
				return
			}
		}
	}()

	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}

func (s *Server) closeAllWS() {
	s.wsMu.Lock()
	conns := make([]*wsClient, 0, len(s.clients))
	for c := range s.clients {
		conns = append(conns, c)
	}
	s.wsMu.Unlock()
	for _, c := range conns {
		_ = c.conn.Close(websocket.StatusGoingAway, "server shutting down")
	}
}

func (s *Server) broadcastEvent(ev controller.Event) {
	if s.cfg.Stats != nil && ev.Type == controller.EventAlarm {
		if err := s.cfg.Stats.RecordAlarm(stats.AlarmEntry{
			Code:    ev.Code,
			Message: ev.Message,
		}); err != nil {
			s.logger.Warn("record alarm failed", "err", err)
		}
	}
	s.broadcastJSON(ev)
}

func (s *Server) broadcastJSON(v any) {
	payload, err := json.Marshal(v)
	if err != nil {
		s.logger.Warn("marshal broadcast failed", "err", err)
		return
	}
	s.wsMu.Lock()
	for c := range s.clients {
		select {
		case c.send <- payload:
		default:
			// Drop frame for stalled client rather than blocking DRO updates.
		}
	}
	s.wsMu.Unlock()
}
