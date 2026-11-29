package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestRealtimeRelayFixture runs only as a child of the loomnet transport matrix.
// Reuse the real Server and existing test helpers; no second relay protocol.
// stdin EOF shuts the process down, including every registered circuit.
func TestRealtimeRelayFixture(t *testing.T) {
	if os.Getenv("LOOM_REALTIME_RELAY_FIXTURE") != "1" {
		t.Skip("loomnet matrix subprocess only")
	}
	s := testRelay(t)
	s.SetMachineAuthorizer(func(user, machine string) bool {
		return user == "matrix-user" && (machine == "matrix-A" || machine == "matrix-B")
	})
	ws := httptest.NewTLSServer(http.HandlerFunc(s.HandleWebSocket))
	defer ws.Close()
	cert := ws.Certificate().Raw
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		QUIC string
		WSS  string
		SPKI string
		JWT  string
		Cert []byte
	}{s.Addr(), "wss" + strings.TrimPrefix(ws.URL, "https"), s.SPKIFingerprint(), token(t, "matrix-user"), cert}); err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}
