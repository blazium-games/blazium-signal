package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	b, err := Marshal(TypeHello, 0, map[string]any{"signal_id": 1, "fake_ip": "10.66.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	env, err := Unmarshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if env.Type != TypeHello || env.V != Version {
		t.Fatalf("got %+v", env)
	}
	var data map[string]any
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["fake_ip"] != "10.66.0.1" {
		t.Fatalf("data %v", data)
	}
}

func TestRejectsOversizeEnvelope(t *testing.T) {
	huge := []byte(strings.Repeat("x", MaxEnvelopeBytes+1))
	if _, err := Unmarshal(huge); err == nil {
		t.Fatal("expected oversize")
	}
}

func TestRejectsBadVersionAndOversize(t *testing.T) {
	if _, err := Unmarshal([]byte(`{"v":2,"type":8,"id":0,"data":{}}`)); err == nil {
		t.Fatal("expected version error")
	}
	huge := strings.Repeat("a", MaxSDPBytes+1)
	raw, _ := json.Marshal(map[string]any{"sdp": huge})
	if err := PayloadOK(TypeOffer, raw); err == nil {
		t.Fatal("expected sdp limit")
	}
	if err := PayloadOK(TypeRelayDatagram, []byte(`{"payload":""}`)); err == nil {
		t.Fatal("empty relay payload")
	}
	if !StarPair(1, 2) || StarPair(2, 3) || StarPair(1, 1) {
		t.Fatal("star pair")
	}
}

func TestUnmarshalRejectsBadID(t *testing.T) {
	if _, err := Unmarshal([]byte(`{"v":1,"type":18,"id":255,"data":{}}`)); err == nil {
		t.Fatal("id 255")
	}
	if _, err := Unmarshal([]byte(`{"v":1,"type":18,"id":-1,"data":{}}`)); err == nil {
		t.Fatal("id -1")
	}
	if _, err := Unmarshal([]byte(`{"v":1,"type":18,"id":0,"data":{}}`)); err != nil {
		t.Fatal(err)
	}
}

func TestPayloadOKCreateJoinKick(t *testing.T) {
	if err := PayloadOK(TypeCreate, []byte(`{"name":""}`)); err == nil {
		t.Fatal("empty create name")
	}
	if err := PayloadOK(TypeCreate, []byte(`{"name":"ok"}`)); err != nil {
		t.Fatal(err)
	}
	if err := PayloadOK(TypeJoin, []byte(`{"room_code":"bad"}`)); err == nil {
		t.Fatal("short room_code")
	}
	if err := PayloadOK(TypeJoin, []byte(`{"room_code":"ABC234"}`)); err != nil {
		t.Fatal(err)
	}
	if err := PayloadOK(TypeKick, []byte(`{"signal_id":0}`)); err == nil {
		t.Fatal("kick 0")
	}
	if err := PayloadOK(TypeKick, []byte(`{"signal_id":2}`)); err != nil {
		t.Fatal(err)
	}
}

