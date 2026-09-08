package relay

import (
	"testing"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/protocol"
)

type rec struct{ n int }

func (r *rec) Send(typ, id int, data any) error {
	r.n++
	return nil
}
func (r *rec) Close() error { return nil }

func TestUnknownToDropped(t *testing.T) {
	h := hub.New(config.Config{AllowAnon: true, Auth: "off", STUNURL: "stun:127.0.0.1:3478"}, nil)
	hostC, joinC := &rec{}, &rec{}
	host := &hub.Client{GameID: "g", Conn: hostC}
	create, _ := protocol.Marshal(protocol.TypeCreate, 0, map[string]any{"name": "R"})
	env, _ := protocol.Unmarshal(create)
	h.Handle(host, env)
	joiner := &hub.Client{GameID: "g", Conn: joinC}
	// no join — relay from a client not in a room is ignored
	relay, _ := protocol.Marshal(protocol.TypeRelayDatagram, 99, map[string]any{"to": 99, "payload": "AA"})
	renv, _ := protocol.Unmarshal(relay)
	before := hostC.n
	h.Handle(joiner, renv)
	if hostC.n != before {
		t.Fatal("unknown destination must not be forwarded")
	}
}
