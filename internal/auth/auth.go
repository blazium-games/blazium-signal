package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/blazium-games/blazium-signal/internal/config"
)

func GameID(r *http.Request) string {
	if g := r.Header.Get("X-Game-Id"); g != "" {
		return g
	}
	return r.URL.Query().Get("game_id")
}

func Authorize(cfg config.Config, r *http.Request, gameID string) error {
	if cfg.Auth == "off" || cfg.AllowAnon {
		return nil
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	if token == "" {
		return errAuth
	}
	secret, ok := cfg.GameSecrets[gameID]
	if !ok || secret == "" {
		return errAuth
	}
	if cfg.Auth == "bearer" {
		if subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
			return errAuth
		}
		return nil
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(gameID))
	expect := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(token), []byte(expect)) != 1 {
		return errAuth
	}
	return nil
}

var errAuth = authError("unauthorized")

type authError string

func (e authError) Error() string { return string(e) }
