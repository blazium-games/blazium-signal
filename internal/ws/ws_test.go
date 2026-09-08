package ws

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/protocol"
	"github.com/gorilla/websocket"
)

func TestWebsocketCreateJoinHello(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/signal?game_id=demo"
	host, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R", "max": 8})
	if err := host.WriteMessage(websocket.TextMessage, create); err != nil {
		t.Fatal(err)
	}
	_, msg, err := host.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	env, err := protocol.Unmarshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if env.Type != protocol.TypeHello {
		t.Fatalf("type %d", env.Type)
	}
	var hello map[string]any
	if err := json.Unmarshal(env.Data, &hello); err != nil {
		t.Fatal(err)
	}

	joiner, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer joiner.Close()
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": hello["room_code"]})
	if err := joiner.WriteMessage(websocket.TextMessage, join); err != nil {
		t.Fatal(err)
	}
	_, jmsg, err := joiner.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	jenv, err := protocol.Unmarshal(jmsg)
	if err != nil {
		t.Fatal(err)
	}
	if jenv.Type != protocol.TypeHello {
		t.Fatalf("joiner type %d", jenv.Type)
	}
}

func TestReadLimit(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/signal?game_id=demo"
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	blob := make([]byte, protocol.MaxEnvelopeBytes+64)
	for i := range blob {
		blob[i] = 'x'
	}
	if err := c.WriteMessage(websocket.TextMessage, blob); err != nil {
		return
	}
	_, _, err = c.ReadMessage()
	if err == nil {
		t.Fatal("expected close after oversize")
	}
}

func TestControlRateLimit(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/signal?game_id=demo"
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	list, _ := protocol.Marshal(protocol.TypeList, 0, map[string]any{})
	gotRate := false
	for i := 0; i < protocol.MaxControlPerSec+8; i++ {
		if err := c.WriteMessage(websocket.TextMessage, list); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	c.SetReadDeadline(deadline)
	for time.Now().Before(deadline) {
		_, msg, err := c.ReadMessage()
		if err != nil {
			break
		}
		env, err := protocol.Unmarshal(msg)
		if err != nil {
			continue
		}
		if env.Type == protocol.TypeError {
			var m map[string]any
			_ = json.Unmarshal(env.Data, &m)
			if m["code"] == "rate" {
				gotRate = true
				break
			}
		}
	}
	if !gotRate {
		t.Fatal("expected rate limit error")
	}
}

func TestOriginRejected(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "https://game.example", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/signal?game_id=demo"
	hdr := http.Header{}
	hdr.Set("Origin", "https://evil.example")
	_, _, err := websocket.DefaultDialer.Dial(url, hdr)
	if err == nil {
		t.Fatal("expected origin reject")
	}
	hdr.Set("Origin", "https://game.example")
	c, _, err := websocket.DefaultDialer.Dial(url, hdr)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestBinaryFrameDropped(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/signal?game_id=demo"
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.WriteMessage(websocket.BinaryMessage, []byte("not-text")); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("binary frame should close the socket")
	}
}

func TestInvalidGameIDAndRelayUpgradeAndPerIPCap(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()
	base := "ws" + strings.TrimPrefix(srv.URL, "http")

	_, resp, err := websocket.DefaultDialer.Dial(base+"/v1/signal", nil)
	if err == nil {
		t.Fatal("missing game_id should fail")
	}
	if resp != nil && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing game_id status %d", resp.StatusCode)
	}

	_, resp, err = websocket.DefaultDialer.Dial(base+"/v1/signal?game_id=bad%20id", nil)
	if err == nil {
		t.Fatal("invalid game_id should fail")
	}
	if resp != nil && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid game_id status %d", resp.StatusCode)
	}

	relay, _, err := websocket.DefaultDialer.Dial(base+"/v1/relay?game_id=demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	relay.Close()

	var conns []*websocket.Conn
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	for i := 0; i < 16; i++ {
		c, _, err := websocket.DefaultDialer.Dial(base+"/v1/signal?game_id=demo", nil)
		if err != nil {
			t.Fatalf("conn %d: %v", i, err)
		}
		conns = append(conns, c)
	}
	_, resp, err = websocket.DefaultDialer.Dial(base+"/v1/signal?game_id=demo", nil)
	if err == nil {
		t.Fatal("17th conn same IP should be busy")
	}
	if resp != nil && resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("busy status %d", resp.StatusCode)
	}
}
