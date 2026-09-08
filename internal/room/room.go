package room

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/blazium-games/blazium-signal/internal/protocol"
)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

type Conn interface {
	Send(typ, id int, data any) error
	Close() error
}

type Member struct {
	SignalID int
	FakeIP   string
	FakePort int
	Name     string
	Role     string
	Conn     Conn
	LastSeen time.Time
}

type Room struct {
	Code       string
	GameID     string
	Name       string
	Max        int
	Hidden     bool
	Password   string // sha256 hex, never sent
	HostID     int
	Created    time.Time
	Tags       []string
	mu         sync.Mutex
	sealed     bool
	Members    map[int]*Member
	nextID     int
	generation int
}

func (r *Room) Sealed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sealed
}

func (r *Room) SetSealed(v bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sealed = v
}

func (r *Room) SetTags(tags []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Tags = append([]string(nil), tags...)
}

type Store struct {
	mu    sync.Mutex
	rooms map[string]*Room // gameID\x00code
}

func NewStore() *Store {
	return &Store{rooms: map[string]*Room{}}
}

func key(game, code string) string { return game + "\x00" + code }

func FakeIP(id int) string { return fmt.Sprintf("10.66.0.%d", id) }

func RandomCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	out := make([]byte, 6)
	for i := range out {
		out[i] = crockford[int(b[i])%len(crockford)]
	}
	return string(out)
}

func HashPassword(pw, salt string) string {
	if pw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(salt + "\x00" + pw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) Create(gameID, name string, max int, password string, hidden bool) (*Room, error) {
	if max <= 0 || max > protocol.AdvertisedCap {
		max = protocol.AdvertisedCap
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, existing := range s.rooms {
		if existing.GameID == gameID {
			n++
		}
	}
	if n >= protocol.MaxListRooms {
		return nil, fmt.Errorf("too many rooms")
	}
	var code string
	for i := 0; i < 8; i++ {
		code = RandomCode()
		if _, ok := s.rooms[key(gameID, code)]; !ok {
			break
		}
	}
	r := &Room{
		Code:     code,
		GameID:   gameID,
		Name:     name,
		Max:      max,
		Hidden:   hidden,
		Password: HashPassword(password, code),
		HostID:   1,
		Created:  time.Now(),
		Members:  map[int]*Member{},
		nextID:   2,
	}
	s.rooms[key(gameID, code)] = r
	return r, nil
}

func (s *Store) Get(gameID, code string) *Room {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rooms[key(gameID, code)]
}

func (s *Store) Delete(gameID, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rooms, key(gameID, code))
}

func (s *Store) List(gameID string) []*Room {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Room
	for _, r := range s.rooms {
		if r.GameID == gameID && !r.Hidden && !r.Sealed() {
			out = append(out, r)
			if len(out) >= protocol.MaxListRooms {
				break
			}
		}
	}
	return out
}

func (s *Store) Counts() (rooms, members int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rooms = len(s.rooms)
	for _, r := range s.rooms {
		members += r.MemberCount()
	}
	return
}

func (r *Room) AddHost(c Conn, name string) *Member {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := &Member{SignalID: 1, FakeIP: FakeIP(1), FakePort: 1, Name: name, Role: "host", Conn: c, LastSeen: time.Now()}
	r.Members[1] = m
	return m
}

func (r *Room) AddJoiner(c Conn, name, password string) (*Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sealed {
		return nil, fmt.Errorf("room sealed")
	}
	if r.Password != "" && HashPassword(password, r.Code) != r.Password {
		return nil, fmt.Errorf("bad password")
	}
	if len(r.Members) >= r.Max {
		return nil, fmt.Errorf("room full")
	}
	if r.nextID > protocol.HardCap {
		return nil, fmt.Errorf("hard cap")
	}
	id := r.nextID
	r.nextID++
	m := &Member{SignalID: id, FakeIP: FakeIP(id), FakePort: 1, Name: name, Role: "joiner", Conn: c, LastSeen: time.Now()}
	r.Members[id] = m
	return m, nil
}

func (r *Room) Remove(id int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.Members, id)
}

func (r *Room) GetMember(id int) *Member {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Members[id]
}

func (r *Room) MemberCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Members)
}

func (r *Room) Snapshot() []*Member {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Member, 0, len(r.Members))
	for _, m := range r.Members {
		cp := *m
		out = append(out, &cp)
	}
	return out
}

func (r *Room) Broadcast(from, typ, id int, data any) {
	r.mu.Lock()
	targets := make([]Conn, 0, len(r.Members))
	for _, m := range r.Members {
		if m.SignalID == from || m.Conn == nil {
			continue
		}
		targets = append(targets, m.Conn)
	}
	r.mu.Unlock()
	for _, c := range targets {
		_ = c.Send(typ, id, data)
	}
}

func (r *Room) SendTo(id, typ, envelopeID int, data any) {
	r.mu.Lock()
	var c Conn
	if m := r.Members[id]; m != nil {
		c = m.Conn
	}
	r.mu.Unlock()
	if c != nil {
		_ = c.Send(typ, envelopeID, data)
	}
}

func (r *Room) Touch(id int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m := r.Members[id]; m != nil {
		m.LastSeen = time.Now()
	}
}

func (r *Room) StaleIDs(cutoff time.Time) []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []int
	for id, m := range r.Members {
		if m.LastSeen.Before(cutoff) {
			out = append(out, id)
		}
	}
	return out
}

func (s *Store) Snapshot() []*Room {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Room, 0, len(s.rooms))
	for _, r := range s.rooms {
		out = append(out, r)
	}
	return out
}

func (r *Room) Empty() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Members) == 0
}

func (r *Room) CloseAll() {
	r.mu.Lock()
	conns := make([]Conn, 0, len(r.Members))
	for _, m := range r.Members {
		if m.Conn != nil {
			conns = append(conns, m.Conn)
		}
	}
	r.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

func (r *Room) Public() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]any{
		"room_code": r.Code,
		"name":      r.Name,
		"max":       r.Max,
		"members":   len(r.Members),
	}
	if len(r.Tags) > 0 {
		out["tags"] = append([]string(nil), r.Tags...)
	}
	return out
}
