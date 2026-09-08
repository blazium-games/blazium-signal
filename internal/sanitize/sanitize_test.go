package sanitize

import "testing"

func TestTables(t *testing.T) {
	if err := GameID("webrtc-enet-module-test"); err != nil {
		t.Fatal(err)
	}
	if err := GameID("bad\nid"); err == nil {
		t.Fatal("crlf")
	}
	if err := GameID("has space"); err == nil {
		t.Fatal("space")
	}
	if _, err := RoomName("  ok  "); err != nil {
		t.Fatal(err)
	}
	if _, err := RoomName(""); err == nil {
		t.Fatal("empty name")
	}
	if err := RoomCode("ABC234"); err != nil {
		t.Fatal(err)
	}
	if err := RoomCode("abcI23"); err == nil {
		t.Fatal("I not crockford")
	}
	if err := SessionID("../x"); err == nil {
		t.Fatal("path")
	}
	if err := SDP("v=0"); err != nil {
		t.Fatal(err)
	}
	if err := SDP("o=no"); err == nil {
		t.Fatal("sdp prefix")
	}
	if MaxPeers(999) != 8 || MaxPeers(0) != 1 {
		t.Fatal("clamp")
	}
	if err := ICEURL("stun:127.0.0.1:3478"); err != nil {
		t.Fatal(err)
	}
	if err := ICEURL("STUN:127.0.0.1:3478"); err != nil {
		t.Fatal(err)
	}
	if err := ICEURL("turn:example.com:3478?transport=udp"); err != nil {
		t.Fatal(err)
	}
	if err := ICEURL("http://evil"); err == nil {
		t.Fatal("http ice")
	}
	if err := ICEURL("stun:x\r\nHost: h"); err == nil {
		t.Fatal("crlf ice")
	}
	if err := ICEURL("stun://example.com:3478"); err == nil {
		t.Fatal("stun://")
	}
	if err := ICEURL("stun:127.0.0.1:3478"); err != nil {
		t.Fatal(err)
	}
	if err := ICEURL("stun:169.254.169.254:80"); err == nil {
		t.Fatal("link-local ice")
	}
	if err := ICEURL("stun:0.0.0.0:3478"); err == nil {
		t.Fatal("unspecified ice")
	}
	if err := ICEURL("stun:has space"); err == nil {
		t.Fatal("space")
	}
	if err := ICEURL("stun:100.100.100.200:3478"); err == nil {
		t.Fatal("special host ice")
	}
	if err := ICEURL("stun:224.0.0.1:3478"); err == nil {
		t.Fatal("multicast ice")
	}
	if err := ICEURL("stun:[::1]:3478"); err != nil {
		t.Fatal(err)
	}
	if err := ICEURL("stun:::3478"); err == nil {
		t.Fatal("malformed ipv6 ice")
	}
	if err := TurnUsername("1700000000:ABC234:2"); err != nil {
		t.Fatal(err)
	}
	if err := TurnUsername("not-a-user"); err == nil {
		t.Fatal("bad turn user")
	}
	if Role("host") != "host" || Role("evil") != "" {
		t.Fatal("role")
	}
	tags := Tags([]any{"ok-tag", "bad tag", "x", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", "http://no"})
	if len(tags) != 2 || tags[0] != "ok-tag" || tags[1] != "x" {
		t.Fatalf("tags %v", tags)
	}
}
