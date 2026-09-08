package hub

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/protocol"
)

type recConn struct {
	mu   sync.Mutex
	msgs []protocol.Envelope
}

func (r *recConn) Send(typ, id int, data any) error {
	b, err := protocol.Marshal(typ, id, data)
	if err != nil {
		return err
	}
	env, err := protocol.Unmarshal(b)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.msgs = append(r.msgs, env)
	r.mu.Unlock()
	return nil
}
func (r *recConn) Close() error { return nil }

func lastOf(t *testing.T, c *recConn, typ int) map[string]any {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.msgs) - 1; i >= 0; i-- {
		if c.msgs[i].Type == typ {
			var m map[string]any
			_ = json.Unmarshal(c.msgs[i].Data, &m)
			return m
		}
	}
	t.Fatalf("no message type %d", typ)
	return nil
}

func TestCreateJoinRelayList(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R", "max": 8})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	if hello["fake_ip"] != "10.66.0.1" {
		t.Fatalf("hello %v", hello)
	}
	code, _ := hello["room_code"].(string)

	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	jhello := lastOf(t, joinC, protocol.TypeHello)
	if jhello["fake_ip"] != "10.66.0.2" {
		t.Fatalf("joiner hello %v", jhello)
	}
	_ = lastOf(t, hostC, protocol.TypePeerInfo)

	relay, _ := protocol.Marshal(protocol.TypeRelayDatagram, 1, map[string]any{"to": 1, "payload": "AQID"})
	renv, _ := protocol.Unmarshal(relay)
	h.Handle(joiner, renv)
	rd := lastOf(t, hostC, protocol.TypeRelayDatagram)
	if rd["from"] != float64(2) {
		t.Fatalf("relay from %v", rd)
	}

	list, _ := protocol.Marshal(protocol.TypeList, 0, map[string]any{})
	lenv, _ := protocol.Unmarshal(list)
	h.Handle(host, lenv)
	listed := lastOf(t, hostC, protocol.TypeList)
	rooms, _ := listed["rooms"].([]any)
	if len(rooms) != 1 {
		t.Fatalf("rooms %v", listed)
	}
}

func TestRejectBadCreateJoin(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	c := &recConn{}
	host := &Client{GameID: "g", Conn: c}
	empty, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "", "max": 8})
	env, _ := protocol.Unmarshal(empty)
	h.Handle(host, env)
	errMsg := lastOf(t, c, protocol.TypeError)
	if errMsg["code"] != "create" {
		t.Fatalf("empty name %v", errMsg)
	}
	if len(h.Rooms.List("g")) != 0 {
		t.Fatal("no room on bad create")
	}
	huge, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "ok", "max": 999, "password": strings.Repeat("p", 200)})
	env, _ = protocol.Unmarshal(huge)
	h.Handle(host, env)
	_ = lastOf(t, c, protocol.TypeError)

	ok, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "ok", "max": 8})
	env, _ = protocol.Unmarshal(ok)
	h.Handle(host, env)
	hello := lastOf(t, c, protocol.TypeHello)
	joinerC := &recConn{}
	joiner := &Client{GameID: "g", Conn: joinerC}
	bad, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": "!!!!!!"})
	jenv, _ := protocol.Unmarshal(bad)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinerC, protocol.TypeError)
	_ = hello
}

func TestCreateTwiceRejected(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	c := &recConn{}
	host := &Client{GameID: "g", Conn: c}
	ok, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "ok", "max": 8})
	env, _ := protocol.Unmarshal(ok)
	h.Handle(host, env)
	_ = lastOf(t, c, protocol.TypeHello)
	h.Handle(host, env)
	errMsg := lastOf(t, c, protocol.TypeError)
	if errMsg["code"] != "create" {
		t.Fatalf("second create %v", errMsg)
	}
	if len(h.Rooms.List("g")) != 1 {
		t.Fatal("second create must not add a room")
	}
}

func TestKickAndTagsAndSelfRelay(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{
		"name": "R", "max": 8,
		"tags": []any{"ok-tag", "bad tag", "x", StringRepeat("z", 40), "http://no"},
	})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	listed := h.Rooms.List("g")
	if len(listed) != 1 {
		t.Fatal("expected room")
	}
	pub := listed[0].Public()
	tags, _ := pub["tags"].([]string)
	if len(tags) != 2 || tags[0] != "ok-tag" || tags[1] != "x" {
		t.Fatalf("tags %v", tags)
	}

	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code, "name": "  bob  "})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinC, protocol.TypeHello)

	self, _ := protocol.Marshal(protocol.TypeRelayDatagram, 2, map[string]any{"to": 2, "payload": "AQID"})
	senv, _ := protocol.Unmarshal(self)
	before := len(joinC.msgs)
	h.Handle(joiner, senv)
	joinC.mu.Lock()
	after := len(joinC.msgs)
	joinC.mu.Unlock()
	if after != before {
		t.Fatal("self-send must drop")
	}

	badKick, _ := protocol.Marshal(protocol.TypeKick, 99, map[string]any{"signal_id": 99})
	kenv, _ := protocol.Unmarshal(badKick)
	h.Handle(host, kenv)
	if host.Room.GetMember(2) == nil {
		t.Fatal("unknown kick must not drop joiner")
	}

	kick, _ := protocol.Marshal(protocol.TypeKick, 2, map[string]any{"signal_id": 2})
	kenv, _ = protocol.Unmarshal(kick)
	h.Handle(host, kenv)
	_ = lastOf(t, joinC, protocol.TypePeerDisconnect)
	if host.Room != nil && host.Room.GetMember(2) != nil {
		t.Fatal("kicked member still in room")
	}
}

func StringRepeat(s string, n int) string {
	b := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		b = append(b, s...)
	}
	return string(b)
}

func TestUseRelayAfterICETimeout(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off", ICETimeoutMS: 40}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinC, protocol.TypeHello)
	defer h.Leave(host)
	defer h.Leave(joiner)
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		hostC.mu.Lock()
		for _, m := range hostC.msgs {
			if m.Type == protocol.TypeUseRelay {
				hostC.mu.Unlock()
				_ = lastOf(t, joinC, protocol.TypeUseRelay)
				return
			}
		}
		hostC.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected USE_RELAY")
}

func TestPeerReadyCancelsUseRelay(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off", ICETimeoutMS: 40}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinC, protocol.TypeHello)
	ready, _ := protocol.Marshal(protocol.TypePeerReady, 1, map[string]any{"signal_id": 1})
	renv, _ := protocol.Unmarshal(ready)
	h.Handle(joiner, renv)
	defer h.Leave(host)
	defer h.Leave(joiner)
	time.Sleep(80 * time.Millisecond)
	hostC.mu.Lock()
	defer hostC.mu.Unlock()
	for _, m := range hostC.msgs {
		if m.Type == protocol.TypeUseRelay {
			t.Fatal("PEER_READY must cancel USE_RELAY")
		}
	}
}

func TestMetricsAndTurnHost(t *testing.T) {
	h := New(config.Config{
		STUNURL:  "stun:example.invalid:3478",
		TurnURL:  "http://turn:3479",
		TurnHost: "turn.example:3478",
		AllowAnon: true, Auth: "off",
	}, nil)
	hostC := &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	servers, _ := hello["ice_servers"].([]any)
	foundTurn := false
	for _, s := range servers {
		m, _ := s.(map[string]any)
		urls, _ := m["urls"].([]any)
		for _, u := range urls {
			if strings.Contains(fmtString(u), "turn.example:3478") {
				foundTurn = true
			}
		}
	}
	if !foundTurn {
		t.Fatalf("expected advertised turn host in %v", hello["ice_servers"])
	}
	foundUser := false
	for _, s := range servers {
		m, _ := s.(map[string]any)
		u, _ := m["username"].(string)
		if strings.Contains(u, ":") && strings.HasSuffix(u, ":1") {
			foundUser = true
		}
	}
	if !foundUser {
		t.Fatalf("expected turn_username in %v", hello["ice_servers"])
	}
	metrics := h.Metrics()
	if !strings.Contains(metrics, "rooms_active 1") || !strings.Contains(metrics, "members_active 1") {
		t.Fatalf("metrics %s", metrics)
	}
	if !strings.Contains(metrics, "auth_fail_total") {
		t.Fatalf("metrics missing auth_fail %s", metrics)
	}
}

func TestStarDropsJoinerToJoiner(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	hostC, aC, bC := &recConn{}, &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R", "max": 8})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	joinA := &Client{GameID: "g", Conn: aC}
	j1, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	e1, _ := protocol.Unmarshal(j1)
	h.Handle(joinA, e1)
	_ = lastOf(t, aC, protocol.TypeHello)
	joinB := &Client{GameID: "g", Conn: bC}
	j2, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	e2, _ := protocol.Unmarshal(j2)
	h.Handle(joinB, e2)
	_ = lastOf(t, bC, protocol.TypeHello)

	offer, _ := protocol.Marshal(protocol.TypeOffer, 2, map[string]any{"sdp": "v=0", "signal_id": 2})
	oenv, _ := protocol.Unmarshal(offer)
	before := len(aC.msgs)
	h.Handle(joinB, oenv)
	aC.mu.Lock()
	after := len(aC.msgs)
	aC.mu.Unlock()
	if after != before {
		t.Fatal("joiner-joiner offer must not forward")
	}

	relay, _ := protocol.Marshal(protocol.TypeRelayDatagram, 2, map[string]any{"to": 2, "payload": "AQID"})
	renv, _ := protocol.Unmarshal(relay)
	before = len(aC.msgs)
	h.Handle(joinB, renv)
	aC.mu.Lock()
	after = len(aC.msgs)
	aC.mu.Unlock()
	if after != before {
		t.Fatal("joiner-joiner relay must drop")
	}

	hostOffer, _ := protocol.Marshal(protocol.TypeOffer, 1, map[string]any{"sdp": "v=0", "signal_id": 1})
	henv, _ := protocol.Unmarshal(hostOffer)
	h.Handle(joinA, henv)
	_ = lastOf(t, hostC, protocol.TypeOffer)

	toJoiner, _ := protocol.Marshal(protocol.TypeOffer, 2, map[string]any{"sdp": "v=0"})
	tenv, _ := protocol.Unmarshal(toJoiner)
	h.Handle(host, tenv)
	_ = lastOf(t, aC, protocol.TypeOffer)
}

func TestRoomCapAndNonHostKick(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	for i := 0; i < 100; i++ {
		c := &recConn{}
		host := &Client{GameID: "cap", Conn: c}
		create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
		env, _ := protocol.Unmarshal(create)
		h.Handle(host, env)
		_ = lastOf(t, c, protocol.TypeHello)
	}
	overC := &recConn{}
	over := &Client{GameID: "cap", Conn: overC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(over, env)
	errMsg := lastOf(t, overC, protocol.TypeError)
	if errMsg["code"] != "create" {
		t.Fatalf("101st %v", errMsg)
	}

	h2 := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	ok, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	e, _ := protocol.Unmarshal(ok)
	h2.Handle(host, e)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	joiner := &Client{GameID: "g", Conn: joinC}
	j, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	je, _ := protocol.Unmarshal(j)
	h2.Handle(joiner, je)
	_ = lastOf(t, joinC, protocol.TypeHello)
	kick, _ := protocol.Marshal(protocol.TypeKick, 1, map[string]any{"signal_id": 1})
	ke, _ := protocol.Unmarshal(kick)
	h2.Handle(joiner, ke)
	kerr := lastOf(t, joinC, protocol.TypeError)
	if kerr["code"] != "kick" {
		t.Fatalf("non-host kick %v", kerr)
	}
	seal, _ := protocol.Marshal(protocol.TypeSeal, 0, map[string]any{})
	se, _ := protocol.Unmarshal(seal)
	h2.Handle(joiner, se)
	serr := lastOf(t, joinC, protocol.TypeError)
	if serr["code"] != "seal" {
		t.Fatalf("non-host seal %v", serr)
	}
}

func TestTryAcquireConnPerIP(t *testing.T) {
	h := New(config.Config{}, nil)
	for i := 0; i < 16; i++ {
		if !h.TryAcquireConn("1.2.3.4") {
			t.Fatalf("slot %d", i)
		}
	}
	if h.TryAcquireConn("1.2.3.4") {
		t.Fatal("17th same IP must fail")
	}
	if !h.TryAcquireConn("5.6.7.8") {
		t.Fatal("other IP should succeed")
	}
	h.ReleaseConn("1.2.3.4")
	if !h.TryAcquireConn("1.2.3.4") {
		t.Fatal("release should free a slot")
	}
}

func TestSweepIdleDropsMember(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off", IdleTimeoutMS: 30}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)
	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinC, protocol.TypeHello)
	joiner.Member.LastSeen = time.Now().Add(-time.Second)
	h.SweepIdle()
	if host.Room != nil && host.Room.GetMember(2) != nil {
		t.Fatal("idle joiner must be dropped")
	}
}

func TestICEConfigRefresh(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off", IceTTL: 80 * time.Millisecond}, nil)
	hostC := &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	_ = lastOf(t, hostC, protocol.TypeHello)
	defer h.Leave(host)
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		hostC.mu.Lock()
		for _, m := range hostC.msgs {
			if m.Type == protocol.TypeICEConfig {
				hostC.mu.Unlock()
				return
			}
		}
		hostC.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected ICE_CONFIG refresh")
}

func TestPingPongAndLeaveAndDisplayName(t *testing.T) {
	h := New(config.Config{STUNURL: "stun:127.0.0.1:3478", AllowAnon: true, Auth: "off"}, nil)
	hostC, joinC := &recConn{}, &recConn{}
	host := &Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R", "max": 8})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	hello := lastOf(t, hostC, protocol.TypeHello)
	code, _ := hello["room_code"].(string)

	ping, _ := protocol.Marshal(protocol.TypePing, 0, map[string]any{"t": "ping"})
	penv, _ := protocol.Unmarshal(ping)
	h.Handle(host, penv)
	pong := lastOf(t, hostC, protocol.TypePing)
	if pong["t"] != "pong" {
		t.Fatalf("pong %v", pong)
	}

	joiner := &Client{GameID: "g", Conn: joinC}
	join, _ := protocol.Marshal(protocol.TypeJoin, 0, map[string]any{"room_code": code, "name": "  bob  "})
	jenv, _ := protocol.Unmarshal(join)
	h.Handle(joiner, jenv)
	_ = lastOf(t, joinC, protocol.TypeHello)
	info := lastOf(t, hostC, protocol.TypePeerInfo)
	if info["name"] != "bob" {
		t.Fatalf("display name %v", info)
	}

	leave, _ := protocol.Marshal(protocol.TypeLeave, 0, map[string]any{})
	lenv, _ := protocol.Unmarshal(leave)
	h.Handle(joiner, lenv)
	_ = lastOf(t, hostC, protocol.TypePeerDisconnect)
	if host.Room != nil && host.Room.GetMember(2) != nil {
		t.Fatal("left member still in room")
	}
}
