package protocol

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	Version = 1

	TypeJoin            = 0
	TypeID              = 1
	TypePeerConnect     = 2
	TypePeerDisconnect  = 3
	TypeOffer           = 4
	TypeAnswer          = 5
	TypeCandidate       = 6
	TypeSeal            = 7
	TypeHello           = 8
	TypePeerInfo        = 9
	TypeCreate          = 10
	TypeList            = 11
	TypeLeave           = 12
	TypePeerReady       = 13
	TypeUseRelay        = 14
	TypeRelayDatagram   = 15
	TypeICEConfig       = 16
	TypeError           = 17
	TypePing            = 18
	TypeKick            = 19

	MaxSDPBytes       = 8 * 1024
	MaxCandidateBytes = 2 * 1024
	MaxEnvelopeBytes  = 16 * 1024
	MaxRelayBytes     = 1400
	AdvertisedCap     = 8
	HardCap           = 254
	MaxListRooms      = 100
	MaxControlPerSec  = 32
	MaxRelayPerSec    = 200
	MaxICEServers     = 8
	MaxQueryBytes     = 512
)

type Envelope struct {
	V    int             `json:"v"`
	Type int             `json:"type"`
	ID   int             `json:"id"`
	Data json.RawMessage `json:"data"`
}

func Marshal(typ, id int, data any) ([]byte, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{V: Version, Type: typ, ID: id, Data: raw})
}

func Unmarshal(b []byte) (Envelope, error) {
	var env Envelope
	if len(b) > MaxEnvelopeBytes {
		return env, fmt.Errorf("envelope too large")
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return env, err
	}
	if env.V != Version {
		return env, fmt.Errorf("unsupported protocol version %d", env.V)
	}
	if env.Type < 0 || env.Type > TypeKick {
		return env, fmt.Errorf("unknown type %d", env.Type)
	}
	if env.ID != 0 && (env.ID < 1 || env.ID > HardCap) {
		return env, fmt.Errorf("invalid id %d", env.ID)
	}
	if len(env.Data) == 0 {
		env.Data = []byte("{}")
	}
	return env, nil
}

func StarPair(a, b int) bool {
	return (a == 1 || b == 1) && a != b && a >= 1 && b >= 1 && a <= HardCap && b <= HardCap
}

func PayloadOK(typ int, data json.RawMessage) error {
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	switch typ {
	case TypeOffer, TypeAnswer:
		s, _ := m["sdp"].(string)
		if s == "" || len(s) > MaxSDPBytes || len(s) < 2 || s[:2] != "v=" {
			return fmt.Errorf("invalid sdp")
		}
	case TypeCandidate:
		s, _ := m["candidate"].(string)
		if s == "" || len(s) > MaxCandidateBytes {
			return fmt.Errorf("invalid candidate")
		}
	case TypeRelayDatagram:
		s, _ := m["payload"].(string)
		if s == "" || len(s) > MaxRelayBytes*2 {
			return fmt.Errorf("invalid payload")
		}
	case TypeCreate:
		name, _ := m["name"].(string)
		if name == "" || len(name) > 64 || strings.ContainsAny(name, "\r\n") {
			return fmt.Errorf("invalid name")
		}
		if err := passwordOK(m["password"]); err != nil {
			return err
		}
	case TypeJoin:
		code, _ := m["room_code"].(string)
		if len(code) != 6 {
			return fmt.Errorf("invalid room_code")
		}
		if err := passwordOK(m["password"]); err != nil {
			return err
		}
	case TypeKick:
		id := asInt(m["signal_id"])
		if id < 1 || id > HardCap {
			return fmt.Errorf("invalid signal_id")
		}
	}
	return nil
}

func passwordOK(v any) error {
	s, _ := v.(string)
	if len(s) > 128 || strings.ContainsAny(s, "\r\n") {
		return fmt.Errorf("invalid password")
	}
	return nil
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	default:
		return 0
	}
}
