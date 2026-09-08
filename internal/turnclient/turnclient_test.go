package turnclient

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPutPostDelete(t *testing.T) {
	var got []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(body))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()
	c := New(ts.URL, "")
	if err := c.PutSession(Session{SessionID: "ABC123", GameID: "g", RoomCode: "ABC123", State: "OPEN"}); err != nil {
		t.Fatal(err)
	}
	if err := c.PostPeer("ABC123", Peer{PeerID: 2, FakeIP: "10.66.0.2"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeletePeer("ABC123", 2); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteSession("ABC123"); err != nil {
		t.Fatal(err)
	}
	if err := c.PatchSeal("ABC123"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"PUT /internal/sessions/ABC123", "POST /internal/sessions/ABC123/peers", "DELETE /internal/sessions/ABC123/peers/2", "DELETE /internal/sessions/ABC123"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	var last map[string]any
	_ = json.Unmarshal([]byte(got[len(got)-1][strings.Index(got[len(got)-1], "{"):]), &last)
	if last["state"] != "SEALED" {
		t.Fatalf("seal payload %v", last)
	}
}

func TestDisabledNoop(t *testing.T) {
	c := New("", "")
	if err := c.PutSession(Session{SessionID: "x"}); err != nil {
		t.Fatal(err)
	}
}
