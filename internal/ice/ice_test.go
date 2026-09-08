package ice

import (
	"strings"
	"testing"
	"time"
)

func TestMintShape(t *testing.T) {
	user, cred, servers := Mint("stun:127.0.0.1:3478", "127.0.0.1:3478", "blazium", "dev-secret", "ROOM1", 2, time.Hour)
	if cred == "" {
		t.Fatal("empty credential")
	}
	if !strings.Contains(user, ":ROOM1:2") {
		t.Fatalf("username %s", user)
	}
	if strings.Contains(cred, "dev-secret") {
		t.Fatal("static secret leaked into client payload")
	}
	if len(servers) < 1 {
		t.Fatal("expected stun")
	}
}

func TestMintSTUNOnlyWhenTurnHostEmpty(t *testing.T) {
	_, cred, servers := Mint("stun:127.0.0.1:3478", "", "blazium", "dev-secret", "ROOM1", 2, time.Hour)
	if cred == "" {
		t.Fatal("empty credential")
	}
	if len(servers) != 1 {
		t.Fatalf("expected single STUN server, got %d", len(servers))
	}
	if len(servers[0].URLs) != 1 || !strings.HasPrefix(servers[0].URLs[0], "stun:") {
		t.Fatalf("urls %v", servers[0].URLs)
	}
	if servers[0].Username != "" || servers[0].Credential != "" {
		t.Fatalf("STUN-only must not include TURN creds %+v", servers[0])
	}
	for _, s := range servers {
		for _, u := range s.URLs {
			if strings.Contains(u, "turn:") {
				t.Fatalf("turn url %s", u)
			}
		}
	}
}
