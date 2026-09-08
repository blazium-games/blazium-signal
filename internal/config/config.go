package config

import (
	"flag"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr           string
	AllowAnon      bool
	Auth           string // off | bearer | shared-secret
	TLS            bool
	CORSOrigin     string
	TurnURL        string
	TurnHost       string
	TurnRequired   bool
	InternalToken  string
	GameSecrets    map[string]string
	ICETimeoutMS   int
	IdleTimeoutMS  int
	IceTTL         time.Duration
	STUNURL        string
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// AdvertisedTURNHost is the host:port put in ICE urls. Prefer TurnHost; otherwise
// derive it from STUNURL when a TURN control URL is configured.
func (c Config) AdvertisedTURNHost() string {
	if c.TurnHost != "" {
		if strings.ContainsAny(c.TurnHost, "\r\n") {
			return ""
		}
		return c.TurnHost
	}
	if c.TurnURL == "" {
		return ""
	}
	u := c.STUNURL
	for _, p := range []string{"stun:", "turn:", "turns:"} {
		if strings.HasPrefix(u, p) {
			u = strings.TrimPrefix(u, p)
			break
		}
	}
	if i := strings.IndexByte(u, '?'); i >= 0 {
		u = u[:i]
	}
	if u == "" || strings.ContainsAny(u, "\r\n /") {
		return ""
	}
	return u
}

func Parse() Config {
	c := Config{
		Addr:          envOr("SIGNAL_ADDR", "127.0.0.1:8080"),
		AllowAnon:     envBool("SIGNAL_ALLOW_ANON", true),
		Auth:          envOr("SIGNAL_AUTH", "off"),
		TLS:           envBool("SIGNAL_TLS", false),
		CORSOrigin:    envOr("SIGNAL_CORS_ORIGIN", "*"),
		TurnURL:       envOr("SIGNAL_TURN_URL", ""),
		TurnHost:      envOr("SIGNAL_TURN_HOST", ""),
		TurnRequired:  envBool("SIGNAL_TURN_REQUIRED", false),
		InternalToken: envOr("SIGNAL_INTERNAL_TOKEN", ""),
		ICETimeoutMS:  envInt("SIGNAL_ICE_TIMEOUT_MS", 8000),
		IdleTimeoutMS: envInt("SIGNAL_IDLE_TIMEOUT_MS", 45000),
		IceTTL:        time.Duration(envInt("SIGNAL_ICE_TTL_SEC", 3600)) * time.Second,
		STUNURL:       envOr("SIGNAL_STUN_URL", "stun:127.0.0.1:3478"),
		GameSecrets:   map[string]string{},
	}
	flag.StringVar(&c.Addr, "addr", c.Addr, "listen address")
	flag.BoolVar(&c.AllowAnon, "allow-anon", c.AllowAnon, "allow connections without a token")
	flag.StringVar(&c.Auth, "auth", c.Auth, "off | bearer | shared-secret")
	flag.BoolVar(&c.TLS, "tls", c.TLS, "serve TLS (wss)")
	flag.StringVar(&c.CORSOrigin, "cors-origin", c.CORSOrigin, "Access-Control-Allow-Origin")
	flag.StringVar(&c.TurnURL, "turn-url", c.TurnURL, "blazium-turn control base URL")
	flag.StringVar(&c.TurnHost, "turn-host", c.TurnHost, "host:port advertised in ICE turn: URLs")
	flag.BoolVar(&c.TurnRequired, "turn-required", c.TurnRequired, "fail room create if TURN is down")
	flag.StringVar(&c.InternalToken, "internal-token", c.InternalToken, "shared token for TURN control API")
	flag.IntVar(&c.ICETimeoutMS, "ice-timeout-ms", c.ICETimeoutMS, "send USE_RELAY if a pair is not PEER_READY after this many ms")
	flag.IntVar(&c.IdleTimeoutMS, "idle-timeout-ms", c.IdleTimeoutMS, "drop a member with no messages for this many ms; 0 disables")
	iceTTLSec := int(c.IceTTL / time.Second)
	flag.IntVar(&iceTTLSec, "ice-ttl-sec", iceTTLSec, "ICE credential lifetime; ICE_CONFIG is refreshed at half TTL")
	secrets := envOr("SIGNAL_GAME_SECRETS", "")
	flag.StringVar(&secrets, "game-secrets", secrets, "game_id=secret,game_id=secret")
	flag.Parse()
	if iceTTLSec > 0 {
		c.IceTTL = time.Duration(iceTTLSec) * time.Second
	}
	if c.IceTTL <= 0 {
		c.IceTTL = time.Hour
	}
	if secrets != "" {
		for _, part := range strings.Split(secrets, ",") {
			kv := strings.SplitN(part, "=", 2)
			if len(kv) == 2 {
				c.GameSecrets[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
			}
		}
	}
	return c
}
