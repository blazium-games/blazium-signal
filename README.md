# blazium-signal

Open-source Go reference for the [Blazium Engine](https://github.com/blazium-games/blazium) WebRTC-ENet lobby and signaling contract. Not a hosted product. Copy the protocol, room model, ICE payload, and TURN session handoff into your own service.

- Engine module: `games_enet_webrtc` in [blazium](https://github.com/blazium-games/blazium)
- Companion TURN: [blazium-turn](https://github.com/blazium-games/blazium-turn)
- Module tests: [games_enet_webrtc_module_tests](https://github.com/blazium-games/games_enet_webrtc_module_tests)

## Run

```text
go run ./cmd/signal
```

Defaults (open / local): `127.0.0.1:8080`, `-allow-anon=true`, `-auth=off`, plain `ws://`, CORS `*`, TURN optional.

```text
ws://127.0.0.1:8080/v1/signal?game_id=mygame
```

```text
go test ./...
```

## Production flags

These defaults are for local examples. A production fork should lock them down.

| Flag | Production |
|------|------------|
| `-allow-anon=false` | Require a token |
| `-auth=bearer` | Check `Authorization: Bearer` against `-game-secrets` |
| `-turn-required` | Fail room create if TURN is down |
| `-turn-host` | Host:port advertised in ICE `turn:` URLs |
| `-ice-timeout-ms` | Send `USE_RELAY` if a pair is not `PEER_READY` |
| `-internal-token` | Must match [blazium-turn](https://github.com/blazium-games/blazium-turn). If empty, both services use a shared development default. Set a matching token on any non-local deploy. |
| `-cors-origin` | Explicit origin |

TLS is not served by this binary. Put Caddy or nginx in front for `wss://`. See [deploy/caddy.example](deploy/caddy.example).

## HTTP

| Path | Role |
|------|------|
| `GET /healthz` `/readyz` `/metrics` | Ops |
| `GET /v1/ice` | STUN + session-scoped TURN credentials |
| `GET /v1/rooms?game_id=` | Visible rooms |
| `WS /v1/signal` | Lobby + SDP/ICE |
| `WS /v1/relay` | Fallback datagrams |

Envelope: `{ "v": 1, "type": N, "id": 0, "data": { ... } }`. Host is always `signal_id=1` / `10.66.0.1:1`.

## Docker

Clone [blazium-turn](https://github.com/blazium-games/blazium-turn) as a sibling of this repository, then:

```text
docker compose -f deploy/docker-compose.yml up --build
```

Expected layout:

```text
parent/
  blazium-signal/
  blazium-turn/
```

## License

MIT — see [LICENSE](LICENSE).
