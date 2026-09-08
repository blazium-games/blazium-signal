package httpsvc

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/blazium-games/blazium-signal/internal/auth"
	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/ice"
	"github.com/blazium-games/blazium-signal/internal/protocol"
	"github.com/blazium-games/blazium-signal/internal/sanitize"
	"github.com/blazium-games/blazium-signal/internal/ws"
)

func Handler(cfg config.Config, h *hub.Hub) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(h.Metrics()))
	})
	mux.HandleFunc("/v1/ice", func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > protocol.MaxQueryBytes {
			http.Error(w, "query too long", http.StatusRequestURITooLong)
			return
		}
		gameID := auth.GameID(r)
		if err := sanitize.GameID(gameID); err != nil && gameID != "" {
			http.Error(w, "invalid game_id", http.StatusBadRequest)
			return
		}
		if err := auth.Authorize(cfg, r, gameID); err != nil {
			h.NoteAuthFail()
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		secret := cfg.InternalToken
		if secret == "" {
			secret = "dev-open-secret"
		}
		stun := cfg.STUNURL
		if sanitize.ICEURL(stun) != nil {
			stun = "stun:127.0.0.1:3478"
		}
		ttl := cfg.IceTTL
		if ttl <= 0 {
			ttl = time.Hour
		}
		_, _, servers := ice.Mint(stun, "", "blazium", secret, "anon", 0, ttl)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ice_servers": servers})
	})
	mux.HandleFunc("/v1/rooms", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if len(r.URL.RawQuery) > protocol.MaxQueryBytes {
			http.Error(w, "query too long", http.StatusRequestURITooLong)
			return
		}
		gameID := auth.GameID(r)
		if err := sanitize.GameID(gameID); err != nil {
			http.Error(w, "invalid game_id", http.StatusBadRequest)
			return
		}
		list := h.Rooms.List(gameID)
		rooms := make([]any, 0, len(list))
		for _, rm := range list {
			rooms = append(rooms, rm.Public())
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"rooms": rooms})
	})
	mux.HandleFunc("/v1/signal", ws.Handler(cfg, h))
	mux.HandleFunc("/v1/relay", ws.Handler(cfg, h))
	return withCORS(cfg.CORSOrigin, mux)
}

func withCORS(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Game-Id")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
