package turnclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

type Session struct {
	SessionID string `json:"session_id"`
	GameID    string `json:"game_id"`
	RoomCode  string `json:"room_code"`
	State     string `json:"state"`
	ExpiresAt int64  `json:"expires_at"`
	MaxPeers  int    `json:"max_peers"`
	Peers     []Peer `json:"peers"`
}

type Peer struct {
	PeerID    int    `json:"peer_id"`
	FakeIP    string `json:"fake_ip"`
	FakePort  int    `json:"fake_port"`
	Username  string `json:"turn_username"`
	Key       string `json:"turn_key"`
}

func New(base, token string) *Client {
	return &Client{Base: base, Token: token, HTTP: &http.Client{Timeout: 3 * time.Second}}
}

func (c *Client) enabled() bool { return c != nil && c.Base != "" }

func (c *Client) do(method, path string, body any) error {
	if !c.enabled() {
		return nil
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.Base+path, rdr)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		slurp, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("turn %s: %s", resp.Status, slurp)
	}
	return nil
}

func (c *Client) PutSession(s Session) error {
	return c.do(http.MethodPut, "/internal/sessions/"+s.SessionID, s)
}

func (c *Client) PostPeer(sessionID string, p Peer) error {
	return c.do(http.MethodPost, "/internal/sessions/"+sessionID+"/peers", p)
}

func (c *Client) DeletePeer(sessionID string, peerID int) error {
	return c.do(http.MethodDelete, fmt.Sprintf("/internal/sessions/%s/peers/%d", sessionID, peerID), nil)
}

func (c *Client) DeleteSession(sessionID string) error {
	return c.do(http.MethodDelete, "/internal/sessions/"+sessionID, nil)
}

func (c *Client) PatchSeal(sessionID string) error {
	return c.do(http.MethodPut, "/internal/sessions/"+sessionID, map[string]any{"state": "SEALED"})
}
