package ice

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"time"
)

type Server struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

func Mint(stunURL, turnHost, realm, secret, sessionID string, peerID int, ttl time.Duration) (username, credential string, servers []Server) {
	expiry := time.Now().Add(ttl).Unix()
	username = fmt.Sprintf("%d:%s:%d", expiry, sessionID, peerID)
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(username))
	credential = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	servers = []Server{{URLs: []string{stunURL}}}
	if turnHost != "" {
		servers = append(servers, Server{
			URLs: []string{
				"turn:" + turnHost + "?transport=udp",
				"turn:" + turnHost + "?transport=tcp",
			},
			Username:   username,
			Credential: credential,
		})
	}
	return username, credential, servers
}
