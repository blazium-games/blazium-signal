package ws

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/blazium-games/blazium-signal/internal/auth"
	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/protocol"
	"github.com/blazium-games/blazium-signal/internal/sanitize"
	"github.com/gorilla/websocket"
)

type socketConn struct {
	c  *websocket.Conn
	mu chan struct{}
}

func newSocketConn(c *websocket.Conn) *socketConn {
	return &socketConn{c: c, mu: make(chan struct{}, 1)}
}

func (s *socketConn) Send(typ, id int, data any) error {
	b, err := protocol.Marshal(typ, id, data)
	if err != nil {
		return err
	}
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	_ = s.c.SetWriteDeadline(time.Now().Add(60 * time.Second))
	return s.c.WriteMessage(websocket.TextMessage, b)
}

func (s *socketConn) Close() error { return s.c.Close() }

type window struct {
	mu      sync.Mutex
	control []time.Time
	relay   []time.Time
}

func (w *window) allow(relay bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	cut := now.Add(-time.Second)
	prune := func(in []time.Time) []time.Time {
		i := 0
		for i < len(in) && !in[i].After(cut) {
			i++
		}
		if i == 0 {
			return in
		}
		return in[i:]
	}
	if relay {
		w.relay = prune(w.relay)
		if len(w.relay) >= protocol.MaxRelayPerSec {
			return false
		}
		w.relay = append(w.relay, now)
		return true
	}
	w.control = prune(w.control)
	if len(w.control) >= protocol.MaxControlPerSec {
		return false
	}
	w.control = append(w.control, now)
	return true
}

func peerHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func Handler(cfg config.Config, h *hub.Hub) http.HandlerFunc {
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		if cfg.CORSOrigin == "" || cfg.CORSOrigin == "*" {
			return true
		}
		o := r.Header.Get("Origin")
		if o == "" {
			return true
		}
		return o == cfg.CORSOrigin
	}}
	return func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > protocol.MaxQueryBytes {
			http.Error(w, "query too long", http.StatusRequestURITooLong)
			return
		}
		gameID := auth.GameID(r)
		if err := sanitize.GameID(gameID); err != nil {
			http.Error(w, "invalid game_id", http.StatusBadRequest)
			return
		}
		if err := auth.Authorize(cfg, r, gameID); err != nil {
			h.NoteAuthFail()
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ip := peerHost(r)
		if !h.TryAcquireConn(ip) {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			h.ReleaseConn(ip)
			return
		}
		sc := newSocketConn(conn)
		client := &hub.Client{GameID: gameID, Conn: sc}
		lim := &window{}
		defer func() {
			h.Leave(client)
			conn.Close()
			h.ReleaseConn(ip)
		}()
		conn.SetReadLimit(protocol.MaxEnvelopeBytes)
		const idle = 60 * time.Second
		_ = conn.SetReadDeadline(time.Now().Add(idle))
		_ = conn.SetWriteDeadline(time.Now().Add(idle))
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if mt != websocket.TextMessage {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(idle))
			_ = conn.SetWriteDeadline(time.Now().Add(idle))
			env, err := protocol.Unmarshal(msg)
			if err != nil {
				continue
			}
			if err := protocol.PayloadOK(env.Type, env.Data); err != nil {
				_ = sc.Send(protocol.TypeError, 0, map[string]any{"code": "limit", "message": err.Error()})
				continue
			}
			if !lim.allow(env.Type == protocol.TypeRelayDatagram) {
				_ = sc.Send(protocol.TypeError, 0, map[string]any{"code": "rate", "message": "rate limited"})
				continue
			}
			h.NoteSignal(env.Type == protocol.TypeRelayDatagram)
			h.Handle(client, env)
		}
	}
}
