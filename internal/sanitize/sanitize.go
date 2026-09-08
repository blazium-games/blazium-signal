package sanitize

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/blazium-games/blazium-signal/internal/protocol"
)

func hasCRLF(s string) bool { return strings.ContainsAny(s, "\r\n") }

func GameID(s string) error {
	if s == "" || len(s) > 64 || hasCRLF(s) {
		return fmt.Errorf("invalid game_id")
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return fmt.Errorf("invalid game_id")
		}
	}
	return nil
}

func RoomCode(s string) error {
	if len(s) != 6 {
		return fmt.Errorf("invalid room_code")
	}
	for _, r := range strings.ToUpper(s) {
		ok := (r >= '0' && r <= '9') || (r >= 'A' && r <= 'H') || (r >= 'J' && r <= 'K') || (r >= 'M' && r <= 'N') || (r >= 'P' && r <= 'T') || (r >= 'V' && r <= 'Z')
		if !ok {
			return fmt.Errorf("invalid room_code")
		}
	}
	return nil
}

func RoomName(s string) (string, error) {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r != 127 && r != '\r' && r != '\n' {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" || len(out) > 64 {
		return "", fmt.Errorf("invalid name")
	}
	return out, nil
}

func Password(s string) error {
	if len(s) > 128 || hasCRLF(s) {
		return fmt.Errorf("invalid password")
	}
	return nil
}

func MaxPeers(n int) int {
	if n < 1 {
		return 1
	}
	if n > protocol.AdvertisedCap {
		return protocol.AdvertisedCap
	}
	return n
}

func SignalID(n int) error {
	if n < 1 || n > protocol.HardCap {
		return fmt.Errorf("invalid signal_id")
	}
	return nil
}

func SessionID(s string) error {
	if s == "" || len(s) > 64 || hasCRLF(s) || strings.ContainsAny(s, "/.\\") {
		return fmt.Errorf("invalid session_id")
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			return fmt.Errorf("invalid session_id")
		}
	}
	return nil
}

func SDP(s string) error {
	if s == "" || len(s) > protocol.MaxSDPBytes || !strings.HasPrefix(s, "v=") {
		return fmt.Errorf("invalid sdp")
	}
	return nil
}

func Candidate(s string) error {
	if s == "" || len(s) > protocol.MaxCandidateBytes {
		return fmt.Errorf("invalid candidate")
	}
	for _, r := range s {
		if r < 32 || r > 126 {
			return fmt.Errorf("invalid candidate")
		}
	}
	return nil
}

func RelayPayloadB64(s string) error {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(s)
	}
	if err != nil {
		return fmt.Errorf("invalid payload")
	}
	if len(raw) == 0 || len(raw) > protocol.MaxRelayBytes {
		return fmt.Errorf("payload size")
	}
	return nil
}

func ICEURL(s string) error {
	if s == "" || len(s) > 256 || hasCRLF(s) || strings.ContainsAny(s, " \t") {
		return fmt.Errorf("invalid ice url")
	}
	lower := strings.ToLower(s)
	var rest string
	switch {
	case strings.HasPrefix(lower, "turns:"):
		rest = s[len("turns:"):]
	case strings.HasPrefix(lower, "turn:"):
		rest = s[len("turn:"):]
	case strings.HasPrefix(lower, "stun:"):
		rest = s[len("stun:"):]
	default:
		return fmt.Errorf("invalid ice url")
	}
	if rest == "" || strings.HasPrefix(rest, "//") {
		return fmt.Errorf("invalid ice url")
	}
	if DeniedURLHost(hostFromHostPort(rest)) {
		return fmt.Errorf("invalid ice url")
	}
	return nil
}

func hostFromHostPort(hp string) string {
	if i := strings.IndexByte(hp, '?'); i >= 0 {
		hp = hp[:i]
	}
	if strings.HasPrefix(hp, "[") {
		end := strings.IndexByte(hp, ']')
		if end <= 1 {
			return ""
		}
		return hp[1:end]
	}
	if i := strings.LastIndexByte(hp, ':'); i >= 0 {
		return hp[:i]
	}
	return hp
}

func looksLikeIP(host string) bool {
	if strings.Contains(host, ":") {
		return true
	}
	parts := strings.Split(host, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

func DeniedURLHost(host string) bool {
	if host == "" {
		return true
	}
	if !looksLikeIP(host) {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return true
	}
	if ip.IsLoopback() {
		return false
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	v4 := ip.To4()
	if v4 != nil && v4[0] == 100 && v4[1] == 100 && v4[2] == 100 && v4[3] == 200 {
		return true
	}
	return false
}

func SignalURL(s string) error {
	if s == "" || len(s) > 1024 || hasCRLF(s) || strings.ContainsAny(s, " \t") {
		return fmt.Errorf("invalid url")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
		return fmt.Errorf("invalid url")
	}
	if DeniedURLHost(u.Hostname()) {
		return fmt.Errorf("invalid url")
	}
	return nil
}

func Role(s string) string {
	if s == "host" || s == "joiner" {
		return s
	}
	return ""
}

func TurnUsername(s string) error {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return fmt.Errorf("invalid turn_username")
	}
	if _, err := strconv.ParseInt(parts[0], 10, 64); err != nil {
		return fmt.Errorf("invalid turn_username")
	}
	if err := SessionID(parts[1]); err != nil {
		return fmt.Errorf("invalid turn_username")
	}
	pid, err := strconv.Atoi(parts[2])
	if err != nil || SignalID(pid) != nil {
		return fmt.Errorf("invalid turn_username")
	}
	return nil
}

func Credential(s string) error {
	if hasCRLF(s) || len(s) > 256 {
		return fmt.Errorf("invalid credential")
	}
	return nil
}

func Tags(v any) []string {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, protocol.MaxICEServers)
	for _, item := range raw {
		s, _ := item.(string)
		if s == "" || len(s) > 32 || GameID(s) != nil {
			continue
		}
		out = append(out, s)
		if len(out) >= 8 {
			break
		}
	}
	return out
}
