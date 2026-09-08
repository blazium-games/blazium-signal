package room

import "testing"

type nopConn struct{}

func (nopConn) Send(int, int, any) error { return nil }
func (nopConn) Close() error             { return nil }

func TestCreateJoinListHiddenSealPassword(t *testing.T) {
	s := NewStore()
	r, err := s.Create("game", "Room", 8, "pw", false)
	if err != nil {
		t.Fatal(err)
	}
	host := r.AddHost(nopConn{}, "h")
	if host.FakeIP != "10.66.0.1" || host.SignalID != 1 {
		t.Fatalf("host %+v", host)
	}
	if _, err := r.AddJoiner(nopConn{}, "j", "wrong"); err == nil {
		t.Fatal("expected bad password")
	}
	j, err := r.AddJoiner(nopConn{}, "j", "pw")
	if err != nil {
		t.Fatal(err)
	}
	if j.FakeIP != "10.66.0.2" {
		t.Fatalf("joiner ip %s", j.FakeIP)
	}
	if HashPassword("pw", r.Code) != r.Password {
		t.Fatal("password stored as hash")
	}
	if HashPassword("pw", "OTHER1") == r.Password {
		t.Fatal("hash must be salted with room code")
	}
	list := s.List("game")
	if len(list) != 1 {
		t.Fatalf("list %d", len(list))
	}
	hidden, _ := s.Create("game", "secret", 8, "", true)
	_ = hidden
	if len(s.List("game")) != 1 {
		t.Fatal("hidden room leaked")
	}
	r.SetSealed(true)
	if _, err := r.AddJoiner(nopConn{}, "x", "pw"); err == nil {
		t.Fatal("expected sealed")
	}
	pub := r.Public()
	if _, ok := pub["password"]; ok {
		t.Fatal("password must not appear on the wire")
	}
}

func TestListCap(t *testing.T) {
	st := NewStore()
	for i := 0; i < 100; i++ {
		if _, err := st.Create("game", "R", 8, "", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Create("game", "R", 8, "", false); err == nil {
		t.Fatal("101st create must fail")
	}
	if n := len(st.List("game")); n != 100 {
		t.Fatalf("list cap %d", n)
	}
}
