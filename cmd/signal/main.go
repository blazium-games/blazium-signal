package main

import (
	"log"
	"net/http"
	"time"

	"github.com/blazium-games/blazium-signal/internal/config"
	"github.com/blazium-games/blazium-signal/internal/hub"
	"github.com/blazium-games/blazium-signal/internal/httpsvc"
	"github.com/blazium-games/blazium-signal/internal/turnclient"
)

func main() {
	cfg := config.Parse()
	var turn *turnclient.Client
	if cfg.TurnURL != "" {
		turn = turnclient.New(cfg.TurnURL, cfg.InternalToken)
	}
	h := hub.New(cfg, turn)
	if cfg.IdleTimeoutMS > 0 {
		go func() {
			d := time.Duration(cfg.IdleTimeoutMS/3) * time.Millisecond
			if d < 10*time.Millisecond {
				d = 10 * time.Millisecond
			}
			t := time.NewTicker(d)
			defer t.Stop()
			for range t.C {
				h.SweepIdle()
			}
		}()
	}
	handler := httpsvc.Handler(cfg, h)
	log.Printf("blazium-signal example listening on %s (auth=%s allow-anon=%v)", cfg.Addr, cfg.Auth, cfg.AllowAnon)
	srv := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
