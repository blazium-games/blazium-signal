package hub

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/ice"
	"github.com/blazium-games/blazium-signal/internal/protocol"
	"github.com/blazium-games/blazium-signal/internal/room"
	"github.com/blazium-games/blazium-signal/internal/sanitize"
	"github.com/blazium-games/blazium-signal/internal/turnclient"
)

type Client struct {
	GameID     string
	Conn       room.Conn
	Room       *room.Room
	Member     *room.Member
	iceRefresh *time.Timer
}

type Hub struct {
	Cfg            config.Config
	Rooms          *room.Store
	Turn           *turnclient.Client
	relayDatagrams atomic.Int64
	signalControl  atomic.Int64
	signalRelay    atomic.Int64
	authFail       atomic.Int64
	wsConns        atomic.Int64

	pairMu  sync.Mutex
	ready   map[string]map[[2]int]bool
	connMu  sync.Mutex
	ipConns map[string]int
}

func New(cfg config.Config, turn *turnclient.Client) *Hub {
	return &Hub{
		Cfg:     cfg,
		Rooms:   room.NewStore(),
		Turn:    turn,
		ready:   map[string]map[[2]int]bool{},
		ipConns: map[string]int{},
	}
}

func pairKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

func (h *Hub) markReady(code string, a, b int) {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	if h.ready[code] == nil {
		h.ready[code] = map[[2]int]bool{}
	}
	h.ready[code][pairKey(a, b)] = true
}

func (h *Hub) isReady(code string, a, b int) bool {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	return h.ready[code][pairKey(a, b)]
}

func (h *Hub) clearReady(code string) {
	h.pairMu.Lock()
	defer h.pairMu.Unlock()
	delete(h.ready, code)
}

func (h *Hub) Metrics() string {
	rooms, members := h.Rooms.Counts()
	return fmt.Sprintf("rooms_active %d\nmembers_active %d\nrelay_datagrams_total %d\nsignal_messages_total{kind=\"control\"} %d\nsignal_messages_total{kind=\"relay\"} %d\nauth_fail_total %d\n",
		rooms, members, h.relayDatagrams.Load(), h.signalControl.Load(), h.signalRelay.Load(), h.authFail.Load())
}

func (h *Hub) NoteAuthFail() { h.authFail.Add(1) }

const maxWSConns = 256
const maxWSPerIP = 16

func (h *Hub) TryAcquireConn(ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	h.connMu.Lock()
	defer h.connMu.Unlock()
	if h.wsConns.Load() >= maxWSConns || h.ipConns[ip] >= maxWSPerIP {
		return false
	}
	h.wsConns.Add(1)
	h.ipConns[ip]++
	return true
}

func (h *Hub) ReleaseConn(ip string) {
	if ip == "" {
		ip = "unknown"
	}
	h.connMu.Lock()
	defer h.connMu.Unlock()
	h.wsConns.Add(-1)
	h.ipConns[ip]--
	if h.ipConns[ip] <= 0 {
		delete(h.ipConns, ip)
	}
}

func (h *Hub) NoteSignal(relay bool) {
	if relay {
		h.signalRelay.Add(1)
	} else {
		h.signalControl.Add(1)
	}
}

func (h *Hub) helloPayload(r *room.Room, m *room.Member) (map[string]any, string) {
	secret := h.Cfg.InternalToken
	if secret == "" {
		secret = "dev-open-secret"
	}
	ttl := h.Cfg.IceTTL
	if ttl <= 0 {
		ttl = time.Hour
	}
	stun := h.Cfg.STUNURL
	if sanitize.ICEURL(stun) != nil {
		stun = "stun:127.0.0.1:3478"
	}
	user, _, servers := ice.Mint(stun, h.Cfg.AdvertisedTURNHost(), "blazium", secret, r.Code, m.SignalID, ttl)
	cleaned := make([]ice.Server, 0, len(servers))
	for _, s := range servers {
		urls := make([]string, 0, len(s.URLs))
		for _, u := range s.URLs {
			if sanitize.ICEURL(u) == nil {
				urls = append(urls, u)
			}
		}
		if len(urls) == 0 {
			continue
		}
		s.URLs = urls
		if s.Username != "" && sanitize.TurnUsername(s.Username) != nil {
			s.Username = ""
			s.Credential = ""
		}
		if sanitize.Credential(s.Credential) != nil {
			s.Credential = ""
		}
		cleaned = append(cleaned, s)
		if len(cleaned) >= protocol.MaxICEServers {
			break
		}
	}
	return map[string]any{
		"signal_id":        m.SignalID,
		"fake_ip":          m.FakeIP,
		"fake_port":        m.FakePort,
		"room_code":        r.Code,
		"ice_servers":      cleaned,
		"protocol_version": protocol.Version,
		"session_id":       r.Code,
	}, user
}

func (h *Hub) scheduleICERefresh(c *Client) {
	if c.iceRefresh != nil {
		c.iceRefresh.Stop()
		c.iceRefresh = nil
	}
	ttl := h.Cfg.IceTTL
	if ttl <= 0 {
		return
	}
	half := ttl / 2
	if half < time.Millisecond {
		return
	}
	c.iceRefresh = time.AfterFunc(half, func() {
		if c.Room == nil || c.Member == nil {
			return
		}
		payload, _ := h.helloPayload(c.Room, c.Member)
		_ = c.Conn.Send(protocol.TypeICEConfig, 0, map[string]any{"ice_servers": payload["ice_servers"]})
		h.scheduleICERefresh(c)
	})
}

func (h *Hub) peerInfo(m *room.Member) map[string]any {
	return map[string]any{
		"signal_id": m.SignalID,
		"fake_ip":   m.FakeIP,
		"fake_port": m.FakePort,
		"role":      m.Role,
		"name":      m.Name,
	}
}

func (h *Hub) Handle(c *Client, env protocol.Envelope) {
	if c.Room != nil && c.Member != nil {
		c.Room.Touch(c.Member.SignalID)
	}
	var data map[string]any
	_ = json.Unmarshal(env.Data, &data)
	switch env.Type {
	case protocol.TypeCreate:
		h.onCreate(c, data)
	case protocol.TypeJoin:
		h.onJoin(c, data)
	case protocol.TypeList:
		h.onList(c)
	case protocol.TypeLeave:
		h.Leave(c)
	case protocol.TypeSeal:
		if c.Room == nil || c.Member == nil {
			return
		}
		if c.Member.SignalID != 1 {
			_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "seal", "message": "host only"})
			return
		}
		c.Room.SetSealed(true)
		c.Room.Broadcast(0, protocol.TypeSeal, 0, map[string]any{})
		if h.Turn != nil {
			_ = h.Turn.PatchSeal(c.Room.Code)
		}
	case protocol.TypeKick:
		if c.Room == nil || c.Member == nil {
			return
		}
		if c.Member.SignalID != 1 {
			_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "kick", "message": "host only"})
			return
		}
		tid := intFrom(data["signal_id"], env.ID)
		if sanitize.SignalID(tid) != nil || tid == c.Member.SignalID {
			return
		}
		if c.Room.GetMember(tid) == nil {
			return
		}
		h.dropMember(c.Room, tid)
	case protocol.TypePeerReady:
		if c.Room == nil || c.Member == nil {
			return
		}
		target := env.ID
		if target == 0 {
			target = intFrom(data["signal_id"], 0)
		}
		if sanitize.SignalID(target) != nil || c.Room.GetMember(target) == nil || !protocol.StarPair(c.Member.SignalID, target) {
			return
		}
		h.markReady(c.Room.Code, c.Member.SignalID, target)
		data["signal_id"] = c.Member.SignalID
		c.Room.SendTo(target, env.Type, c.Member.SignalID, data)
	case protocol.TypeOffer, protocol.TypeAnswer, protocol.TypeCandidate:
		if c.Room == nil || c.Member == nil {
			return
		}
		if env.Type == protocol.TypeOffer || env.Type == protocol.TypeAnswer {
			if sanitize.SDP(fmtString(data["sdp"])) != nil {
				return
			}
		}
		if env.Type == protocol.TypeCandidate {
			if sanitize.Candidate(fmtString(data["candidate"])) != nil {
				return
			}
		}
		target := env.ID
		if target == 0 {
			target = intFrom(data["signal_id"], 0)
		}
		if sanitize.SignalID(target) != nil || c.Room.GetMember(target) == nil || !protocol.StarPair(c.Member.SignalID, target) {
			return
		}
		data["signal_id"] = c.Member.SignalID
		c.Room.SendTo(target, env.Type, c.Member.SignalID, data)
	case protocol.TypeRelayDatagram:
		if c.Room == nil || c.Member == nil {
			return
		}
		to := intFrom(data["to"], env.ID)
		if sanitize.SignalID(to) != nil || to == c.Member.SignalID || c.Room.GetMember(to) == nil || !protocol.StarPair(c.Member.SignalID, to) {
			return
		}
		payload, _ := data["payload"].(string)
		if sanitize.RelayPayloadB64(payload) != nil {
			return
		}
		data["from"] = c.Member.SignalID
		h.relayDatagrams.Add(1)
		c.Room.SendTo(to, protocol.TypeRelayDatagram, c.Member.SignalID, data)
	case protocol.TypePing:
		_ = c.Conn.Send(protocol.TypePing, 0, map[string]any{"t": "pong"})
	}
}

func (h *Hub) onCreate(c *Client, data map[string]any) {
	if c.Room != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "create", "message": "already in a room"})
		return
	}
	if err := sanitize.GameID(c.GameID); err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "create", "message": err.Error()})
		return
	}
	name, err := sanitize.RoomName(fmtString(data["name"]))
	if err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "create", "message": err.Error()})
		return
	}
	max := sanitize.MaxPeers(intFrom(data["max"], protocol.AdvertisedCap))
	pw := fmtString(data["password"])
	if err := sanitize.Password(pw); err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "create", "message": err.Error()})
		return
	}
	hidden, _ := data["hidden"].(bool)
	tags := sanitize.Tags(data["tags"])
	r, err := h.Rooms.Create(c.GameID, name, max, pw, hidden)
	if err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "create", "message": err.Error()})
		return
	}
	r.SetTags(tags)
	m := r.AddHost(c.Conn, name)
	c.Room, c.Member = r, m
	payload, user := h.helloPayload(r, m)
	if h.Turn != nil {
		_ = h.Turn.PutSession(turnclient.Session{
			SessionID: r.Code, GameID: c.GameID, RoomCode: r.Code, State: "OPEN",
			ExpiresAt: time.Now().Add(time.Hour).Unix(), MaxPeers: r.Max,
			Peers: []turnclient.Peer{{PeerID: 1, FakeIP: m.FakeIP, FakePort: 1, Username: user}},
		})
	}
	_ = c.Conn.Send(protocol.TypeHello, 0, payload)
	h.scheduleICERefresh(c)
}

func (h *Hub) onJoin(c *Client, data map[string]any) {
	if c.Room != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "join", "message": "already in a room"})
		return
	}
	code := fmtString(data["room_code"])
	if err := sanitize.RoomCode(code); err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "join", "message": err.Error()})
		return
	}
	pw := fmtString(data["password"])
	if err := sanitize.Password(pw); err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "join", "message": err.Error()})
		return
	}
	r := h.Rooms.Get(c.GameID, code)
	if r == nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "join", "message": "no room"})
		return
	}
	display := ""
	if s := fmtString(data["name"]); s != "" {
		if n, err := sanitize.RoomName(s); err == nil {
			display = n
		}
	}
	m, err := r.AddJoiner(c.Conn, display, pw)
	if err != nil {
		_ = c.Conn.Send(protocol.TypeError, 0, map[string]any{"code": "join", "message": err.Error()})
		return
	}
	c.Room, c.Member = r, m
	payload, user := h.helloPayload(r, m)
	if h.Turn != nil {
		_ = h.Turn.PostPeer(r.Code, turnclient.Peer{PeerID: m.SignalID, FakeIP: m.FakeIP, FakePort: 1, Username: user})
	}
	_ = c.Conn.Send(protocol.TypeHello, 0, payload)
	h.scheduleICERefresh(c)
	info := h.peerInfo(m)
	r.Broadcast(m.SignalID, protocol.TypePeerInfo, m.SignalID, info)
	r.Broadcast(m.SignalID, protocol.TypePeerConnect, m.SignalID, info)
	for _, other := range r.Snapshot() {
		if other.SignalID == m.SignalID {
			continue
		}
		_ = c.Conn.Send(protocol.TypePeerInfo, other.SignalID, h.peerInfo(other))
		if protocol.StarPair(m.SignalID, other.SignalID) {
			h.armICE(r, m.SignalID, other.SignalID)
		}
	}
}

func (h *Hub) SweepIdle() {
	ms := h.Cfg.IdleTimeoutMS
	if ms <= 0 {
		return
	}
	cutoff := time.Now().Add(-time.Duration(ms) * time.Millisecond)
	for _, r := range h.Rooms.Snapshot() {
		ids := r.StaleIDs(cutoff)
		for _, id := range ids {
			if r.GetMember(id) == nil {
				continue
			}
			h.dropMember(r, id)
		}
	}
}

func (h *Hub) armICE(r *room.Room, a, b int) {
	if h.Cfg.ICETimeoutMS <= 0 {
		return
	}
	d := time.Duration(h.Cfg.ICETimeoutMS) * time.Millisecond
	code := r.Code
	time.AfterFunc(d, func() {
		if h.isReady(code, a, b) {
			return
		}
		if r.GetMember(a) == nil || r.GetMember(b) == nil {
			return
		}
		r.SendTo(a, protocol.TypeUseRelay, b, map[string]any{"signal_id": b})
		r.SendTo(b, protocol.TypeUseRelay, a, map[string]any{"signal_id": a})
	})
}

func (h *Hub) onList(c *Client) {
	list := h.Rooms.List(c.GameID)
	rooms := make([]any, 0, len(list))
	for _, r := range list {
		rooms = append(rooms, r.Public())
	}
	_ = c.Conn.Send(protocol.TypeList, 0, map[string]any{"rooms": rooms})
}

func (h *Hub) Leave(c *Client) {
	if c.iceRefresh != nil {
		c.iceRefresh.Stop()
		c.iceRefresh = nil
	}
	if c.Room == nil || c.Member == nil {
		return
	}
	r, id := c.Room, c.Member.SignalID
	h.dropMember(r, id)
	c.Room, c.Member = nil, nil
}

func (h *Hub) dropMember(r *room.Room, id int) {
	m := r.GetMember(id)
	payload := map[string]any{"signal_id": id}
	if m != nil && m.Conn != nil {
		_ = m.Conn.Send(protocol.TypePeerDisconnect, id, payload)
	}
	r.Broadcast(id, protocol.TypePeerDisconnect, id, payload)
	r.Remove(id)
	if h.Turn != nil {
		_ = h.Turn.DeletePeer(r.Code, id)
	}
	if id == 1 || r.Empty() {
		r.CloseAll()
		if h.Turn != nil {
			_ = h.Turn.DeleteSession(r.Code)
		}
		h.Rooms.Delete(r.GameID, r.Code)
		h.clearReady(r.Code)
		log.Printf("room %s closed", r.Code)
		return
	}
	if m != nil && m.Conn != nil {
		_ = m.Conn.Close()
	}
}

func intFrom(v any, def int) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	default:
		return def
	}
}

func fmtString(v any) string {
	s, _ := v.(string)
	return s
}
