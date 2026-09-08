package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/blazium-games/blazium-signal/internal/config"
)

func TestOpenModeAcceptsNoToken(t *testing.T) {
	cfg := config.Config{AllowAnon: true, Auth: "off"}
	r := httptest.NewRequest(http.MethodGet, "/v1/signal?game_id=demo", nil)
	if err := Authorize(cfg, r, "demo"); err != nil {
		t.Fatal(err)
	}
}

func TestLockedModeRejectsMissingToken(t *testing.T) {
	cfg := config.Config{AllowAnon: false, Auth: "bearer", GameSecrets: map[string]string{"demo": "s3cret"}}
	r := httptest.NewRequest(http.MethodGet, "/v1/signal?game_id=demo", nil)
	if err := Authorize(cfg, r, "demo"); err == nil {
		t.Fatal("expected unauthorized")
	}
	r.Header.Set("Authorization", "Bearer s3cret")
	if err := Authorize(cfg, r, "demo"); err != nil {
		t.Fatal(err)
	}
}
