package httpsvc

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/protocol"
)

type recConn struct{}

func (recConn) Send(typ, id int, data any) error { return nil }
func (recConn) Close() error                     { return nil }

func TestHTTPEndpoints(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off", CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478"}
	h := hub.New(cfg, nil)
	srv := httptest.NewServer(Handler(cfg, h))
	defer srv.Close()

	for _, path := range []string{"/healthz", "/readyz"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(body), `"ok":true`) {
			t.Fatalf("%s body %s", path, body)
		}
	}

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "rooms_active") {
		t.Fatalf("metrics %s", body)
	}

	resp, err = http.Get(srv.URL + "/v1/ice")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "ice_servers") {
		t.Fatalf("ice %s", body)
	}
	if strings.Contains(string(body), "turn:") {
		t.Fatalf("/v1/ice must not advertise TURN: %s", body)
	}
	var ice map[string]any
	if err := json.Unmarshal(body, &ice); err != nil {
		t.Fatal(err)
	}

	resp, err = http.Get(srv.URL + "/v1/rooms?game_id=webrtc-enet-module-test")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "rooms") {
		t.Fatalf("rooms %s", body)
	}

	resp, err = http.Get(srv.URL + "/v1/rooms?game_id=bad%20id")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid game_id status %d", resp.StatusCode)
	}

	q := strings.Repeat("a", protocol.MaxQueryBytes+8)
	resp, err = http.Get(srv.URL + "/v1/ice?" + q)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestURITooLong {
		t.Fatalf("oversize query status %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/v1/ice", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS %d", resp.StatusCode)
	}

	locked := httptest.NewServer(Handler(config.Config{Auth: "bearer", AllowAnon: false, CORSOrigin: "*", STUNURL: "stun:127.0.0.1:3478", GameSecrets: map[string]string{"g": "s"}}, hub.New(config.Config{Auth: "bearer"}, nil)))
	defer locked.Close()
	resp, err = http.Get(locked.URL + "/v1/ice?game_id=g")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("locked ice %d", resp.StatusCode)
	}

	host := &hub.Client{GameID: "webrtc-enet-module-test", Conn: recConn{}}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	resp, err = http.Get(srv.URL + "/v1/rooms?game_id=webrtc-enet-module-test")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "room_code") {
		t.Fatalf("rooms after create %s", body)
	}
}
