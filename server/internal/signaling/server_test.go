package signaling

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
)

func init() {
	// Every test in this package needs the JWT machinery initialized so
	// HandleWebSocket can validate the Bearer token it now requires.
	auth.InitJWTSecret("signaling-test-secret")
}

// wsURLFor builds the WS dial URL for a machineID.
func wsURLFor(srv *httptest.Server, machineID string) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?machineId=" + machineID
}

// dialAuthed connects a fake machine client with a VALID Hub JWT for userID and
// returns the client connection. It fails the test if the handshake is rejected.
func dialAuthed(t *testing.T, srv *httptest.Server, userID, machineID string) *websocket.Conn {
	t.Helper()
	token, err := auth.GenerateToken(userID)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	hdr := http.Header{"Authorization": {"Bearer " + token}}
	conn, resp, err := websocket.DefaultDialer.Dial(wsURLFor(srv, machineID), hdr)
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		t.Fatalf("dial machine %s (account %s): %v (status %d)", machineID, userID, err, code)
	}
	return conn
}

// waitConnected polls until machineID is registered (or times out).
func waitConnected(t *testing.T, s *Server, machineID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.RLock()
		_, ok := s.connections[machineID]
		s.mu.RUnlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("machine %s never registered", machineID)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestCallMachineAPICorrelation verifies that a Hub-originated CallMachineAPI:
//   - delivers an api-request to the target machine's WS,
//   - routes the machine's matching api-response back to the waiting caller
//     (correlated by requestID) instead of forwarding it as a peer relay,
//   - and returns the machine's status + body.
func TestCallMachineAPICorrelation(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	machine := dialAuthed(t, httpSrv, "user-1", "machine-1")
	defer machine.Close()

	// Give the server a moment to register the connection.
	waitConnected(t, s, "machine-1")

	// Machine side: read the relayed api-request, then reply with an api-response
	// echoing the same requestID.
	go func() {
		_, raw, err := machine.ReadMessage()
		if err != nil {
			return
		}
		var msg SignalMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			return
		}
		var env hubRelayEnvelope
		_ = json.Unmarshal(msg.Payload, &env)

		respEnv, _ := json.Marshal(hubRelayEnvelope{
			Kind:      "api-response",
			RequestID: env.RequestID,
			Status:    http.StatusNoContent,
		})
		reply, _ := json.Marshal(SignalMessage{
			Type:    "relay-data",
			Payload: respEnv,
		})
		_ = machine.WriteMessage(websocket.TextMessage, reply)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status, _, err := s.CallMachineAPI(ctx, "machine-1", http.MethodPost, "/v1/agent/hooks/tok/fire", []byte(`{"x":1}`), nil)
	if err != nil {
		t.Fatalf("CallMachineAPI returned error: %v", err)
	}
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", status)
	}

	// The pending entry must be cleaned up.
	s.pendingMu.Lock()
	n := len(s.pending)
	s.pendingMu.Unlock()
	if n != 0 {
		t.Fatalf("pending map not cleaned up: %d entries left", n)
	}
}

// TestCallMachineAPIOffline verifies an offline target yields ErrMachineUnreachable.
func TestCallMachineAPIOffline(t *testing.T) {
	s := NewServer()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, _, err := s.CallMachineAPI(ctx, "nope", http.MethodPost, "/x", nil, nil)
	if err == nil {
		t.Fatal("expected error for offline machine")
	}
	if !IsMachineUnreachable(err) {
		t.Fatalf("expected ErrMachineUnreachable, got %v", err)
	}
}

// TestWebSocketRejectsMissingOrForgedJWT proves the §5 auth fix: the signaling
// WS handshake fails (401) with no token and with a forged/garbage token, and
// succeeds only with a validly-signed Hub JWT.
func TestWebSocketRejectsMissingOrForgedJWT(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	// No Authorization header → 401.
	_, resp, err := websocket.DefaultDialer.Dial(wsURLFor(httpSrv, "m-1"), nil)
	if err == nil {
		t.Fatal("expected handshake failure with no token")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-token: got status %v, want 401", statusOf(resp))
	}

	// Forged/garbage token → 401.
	hdr := http.Header{"Authorization": {"Bearer not-a-real-jwt"}}
	_, resp, err = websocket.DefaultDialer.Dial(wsURLFor(httpSrv, "m-1"), hdr)
	if err == nil {
		t.Fatal("expected handshake failure with forged token")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged-token: got status %v, want 401", statusOf(resp))
	}

	// Valid token → accepted.
	conn := dialAuthed(t, httpSrv, "user-1", "m-1")
	conn.Close()
}

// TestWebSocketRejectsUnownedMachine proves the machineID is bound to the
// authenticated account: with an authorizer wired, a valid JWT that claims a
// machineID it does not own is rejected (403), while an owned one is accepted.
func TestWebSocketRejectsUnownedMachine(t *testing.T) {
	s := NewServer()
	// Only user-1 owns machine-owned.
	s.SetMachineAuthorizer(func(userID, machineID string) bool {
		return userID == "user-1" && machineID == "machine-owned"
	})
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	// Valid JWT for user-1 but claiming a machine user-1 doesn't own → 403.
	token, _ := auth.GenerateToken("user-1")
	hdr := http.Header{"Authorization": {"Bearer " + token}}
	_, resp, err := websocket.DefaultDialer.Dial(wsURLFor(httpSrv, "someone-elses-machine"), hdr)
	if err == nil {
		t.Fatal("expected handshake failure for unowned machine")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unowned: got status %v, want 403", statusOf(resp))
	}

	// The owned machine is accepted.
	conn := dialAuthed(t, httpSrv, "user-1", "machine-owned")
	conn.Close()
}

// TestLoomOfferRelay proves 阶段2 P2P 打洞信令 loom-offer/loom-answer 经 Hub
// 同账号定向转发：A 发 loom-offer 给同账号 B → B 收到；B 回 loom-answer 给 A →
// A 收到。跨账号的 loom-offer 被丢弃（不转发到对方）。
func TestLoomOfferRelay(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-X", "A")
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-X", "B")
	defer b.Close()
	waitConnected(t, s, "A")
	waitConnected(t, s, "B")

	// A → B: loom-offer
	offer, _ := json.Marshal(SignalMessage{Type: "loom-offer", To: "B", Payload: json.RawMessage(`{"reflexiveAddr":"1.2.3.4:5000"}`)})
	if err := a.WriteMessage(websocket.TextMessage, offer); err != nil {
		t.Fatalf("write offer: %v", err)
	}
	// B 必须收到 loom-offer（跳过 presence 欢迎帧）
	msg := readSignalSkipping(t, b, 2*time.Second, "presence")
	if msg == nil {
		t.Fatal("B 未收到 loom-offer")
	}
	if msg.Type != "loom-offer" || msg.From != "A" {
		t.Fatalf("B 收到 %q from %q，期望 loom-offer from A", msg.Type, msg.From)
	}

	// B → A: loom-answer
	answer, _ := json.Marshal(SignalMessage{Type: "loom-answer", To: "A", Payload: json.RawMessage(`{"reflexiveAddr":"5.6.7.8:6000"}`)})
	if err := b.WriteMessage(websocket.TextMessage, answer); err != nil {
		t.Fatalf("write answer: %v", err)
	}
	msg = readSignalSkipping(t, a, 2*time.Second, "presence")
	if msg == nil {
		t.Fatal("A 未收到 loom-answer")
	}
	if msg.Type != "loom-answer" || msg.From != "B" {
		t.Fatalf("A 收到 %q from %q，期望 loom-answer from B", msg.Type, msg.From)
	}
}

// TestDisconnectPresenceBroadcast proves a machine's disconnect is announced to
// same-account peers (WS liveness is the online definition — going offline must
// be broadcast as loudly as coming online).
func TestDisconnectPresenceBroadcast(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-X", "A")
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-X", "B")
	defer b.Close()
	waitConnected(t, s, "A")
	waitConnected(t, s, "B")

	// Drop A; B must receive a presence frame from A with status=disconnected.
	a.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		msg := readSignal(t, b, 300*time.Millisecond)
		if msg == nil {
			continue
		}
		if msg.Type != "presence" || msg.From != "A" {
			continue
		}
		var p struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(msg.Payload, &p) == nil && p.Status == "disconnected" {
			return // got it
		}
	}
	t.Fatal("B never received A's disconnected presence broadcast")
}

// TestCrossAccountIsolated proves no traffic of any kind crosses accounts: B
// (acct-Y) receives neither presence nor any frame triggered by A (acct-X).
func TestCrossAccountIsolated(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-X", "A")
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-Y", "B")
	defer b.Close()
	waitConnected(t, s, "A")
	waitConnected(t, s, "B")

	offer, _ := json.Marshal(SignalMessage{Type: "relay-data", To: "B", Payload: json.RawMessage(`{"kind":"api-request","requestId":"r1"}`)})
	if err := a.WriteMessage(websocket.TextMessage, offer); err != nil {
		t.Fatalf("write: %v", err)
	}
	// B (a different account) must receive nothing at all.
	if msg := readSignal(t, b, 500*time.Millisecond); msg != nil {
		t.Fatalf("cross-account: B unexpectedly received %q from %q", msg.Type, msg.From)
	}
}

// ── small test utilities ──

func statusOf(resp *http.Response) any {
	if resp == nil {
		return "<nil>"
	}
	return resp.StatusCode
}

// readSignal reads one SignalMessage within timeout, or nil on timeout/close.
func readSignal(t *testing.T, c *websocket.Conn, timeout time.Duration) *SignalMessage {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(timeout))
	_, raw, err := c.ReadMessage()
	if err != nil {
		return nil
	}
	var m SignalMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return &m
}

// readSignalSkipping reads SignalMessages until one whose type != skip arrives,
// or the overall timeout elapses. Unlike a timeout-based drain, it never leaves
// the gorilla connection in a read-error state when the awaited message DOES
// arrive (each read uses the shared deadline and returns on the first match).
func readSignalSkipping(t *testing.T, c *websocket.Conn, timeout time.Duration, skip string) *SignalMessage {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = c.SetReadDeadline(deadline)
		_, raw, err := c.ReadMessage()
		if err != nil {
			return nil
		}
		var m SignalMessage
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if m.Type == skip {
			continue
		}
		return &m
	}
	return nil
}

// TestReverseConnectRelayAndNack pins the 0.14.3 反向公网直连 signal semantics:
// a reverse-connect is relayed ONLY to a same-account target (with From stamped
// authentically); an offline target yields an immediate nack keyed by the
// target's id; a cross-account target must NOT receive it (and the sender is
// nacked, indistinguishable from offline — no account-existence oracle).
func TestReverseConnectRelayAndNack(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-1", "m-a")
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-1", "m-b")
	defer b.Close()
	stranger := dialAuthed(t, httpSrv, "acct-2", "m-x")
	defer stranger.Close()
	waitConnected(t, s, "m-a")
	waitConnected(t, s, "m-b")
	waitConnected(t, s, "m-x")

	readOne := func(conn *websocket.Conn, wantType string) SignalMessage {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			conn.SetReadDeadline(deadline)
			var msg SignalMessage
			if err := conn.ReadJSON(&msg); err != nil {
				t.Fatalf("read (want %s): %v", wantType, err)
			}
			if msg.Type == "presence" {
				continue // connection-order presence chatter
			}
			if msg.Type != wantType {
				t.Fatalf("got %s, want %s", msg.Type, wantType)
			}
			return msg
		}
	}

	// 1. Same-account relay: A → B arrives with authentic From.
	if err := a.WriteJSON(SignalMessage{Type: "reverse-connect", To: "m-b", From: "spoofed", Payload: []byte(`{"publicAddr":"1.2.3.4:1"}`)}); err != nil {
		t.Fatal(err)
	}
	got := readOne(b, "reverse-connect")
	if got.From != "m-a" {
		t.Fatalf("relayed From = %q, want m-a (spoof must be overwritten)", got.From)
	}

	// 2. Offline target: immediate nack keyed by the target id.
	if err := a.WriteJSON(SignalMessage{Type: "reverse-connect", To: "m-offline"}); err != nil {
		t.Fatal(err)
	}
	nack := readOne(a, "reverse-connect-nack")
	if nack.From != "m-offline" {
		t.Fatalf("nack From = %q, want m-offline", nack.From)
	}

	// 3. Cross-account target: the stranger must NOT receive it; sender nacked.
	if err := a.WriteJSON(SignalMessage{Type: "reverse-connect", To: "m-x"}); err != nil {
		t.Fatal(err)
	}
	nack2 := readOne(a, "reverse-connect-nack")
	if nack2.From != "m-x" {
		t.Fatalf("cross-account nack From = %q, want m-x", nack2.From)
	}
	stranger.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var leaked SignalMessage
	for {
		if err := stranger.ReadJSON(&leaked); err != nil {
			break // timeout = nothing leaked beyond presence
		}
		if leaked.Type == "reverse-connect" {
			t.Fatal("reverse-connect leaked across accounts")
		}
	}
}

// TestReverseConnectResultRelay（0.14.4 富错误闭环）: the dial-back side's
// result message rides the same same-account directed relay — delivered with
// authentic From; cross-account results never leak.
func TestReverseConnectResultRelay(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-1", "m-a")
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-1", "m-b")
	defer b.Close()
	stranger := dialAuthed(t, httpSrv, "acct-2", "m-x")
	defer stranger.Close()
	waitConnected(t, s, "m-a")
	waitConnected(t, s, "m-b")
	waitConnected(t, s, "m-x")

	readOne := func(conn *websocket.Conn, wantType string) SignalMessage {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			conn.SetReadDeadline(deadline)
			var msg SignalMessage
			if err := conn.ReadJSON(&msg); err != nil {
				t.Fatalf("read (want %s): %v", wantType, err)
			}
			if msg.Type == "presence" {
				continue
			}
			if msg.Type != wantType {
				t.Fatalf("got %s, want %s", msg.Type, wantType)
			}
			return msg
		}
	}

	// B（被请求方）回执失败结果给 A：同账号定向转发、From 防伪盖章。
	if err := b.WriteJSON(SignalMessage{Type: "reverse-connect-result", To: "m-a", From: "spoofed", Payload: []byte(`{"ok":false,"reason":"出站 UDP 被阻断"}`)}); err != nil {
		t.Fatal(err)
	}
	got := readOne(a, "reverse-connect-result")
	if got.From != "m-b" {
		t.Fatalf("result From = %q, want m-b (spoof must be overwritten)", got.From)
	}
	if !strings.Contains(string(got.Payload), "出站 UDP 被阻断") {
		t.Fatalf("result payload = %s, want verbatim reason passthrough", got.Payload)
	}

	// 跨账号 result 不投递（也不 nack——结果回执丢弃即可）。
	if err := b.WriteJSON(SignalMessage{Type: "reverse-connect-result", To: "m-x", Payload: []byte(`{"ok":true}`)}); err != nil {
		t.Fatal(err)
	}
	stranger.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	for {
		var leaked SignalMessage
		if err := stranger.ReadJSON(&leaked); err != nil {
			break
		}
		if leaked.Type == "reverse-connect-result" {
			t.Fatal("reverse-connect-result leaked across accounts")
		}
	}
}

// TestBroadcastMachineRenamed verifies the rename broadcast reaches same-account
// peers (with the new name) while skipping the renamed machine itself and other
// accounts. 2026-08-16: 改名后对端秒级同步 peer 目录（不必等 60s 心跳轮询）。
func TestBroadcastMachineRenamed(t *testing.T) {
	s := NewServer()
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	a := dialAuthed(t, httpSrv, "acct-X", "A") // 被改名机器
	defer a.Close()
	b := dialAuthed(t, httpSrv, "acct-X", "B") // 同账号对端
	defer b.Close()
	c := dialAuthed(t, httpSrv, "acct-Y", "C") // 不同账号
	defer c.Close()
	waitConnected(t, s, "A")
	waitConnected(t, s, "B")
	waitConnected(t, s, "C")

	s.BroadcastMachineRenamed("acct-X", "A", "新名字")

	// B（同账号对端）必须收到 machine-renamed，from=A，payload 含新名。
	got := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		msg := readSignalSkipping(t, b, 300*time.Millisecond, "presence")
		if msg == nil {
			continue
		}
		if msg.Type != "machine-renamed" || msg.From != "A" {
			continue
		}
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(msg.Payload, &p) == nil && p.Name == "新名字" {
			got = true
			break
		}
	}
	if !got {
		t.Fatal("B never received A's rename broadcast with the new name")
	}

	// A（被改名机器自己）与 C（不同账号）都不应收到 machine-renamed。
	if m := readSignalSkipping(t, a, 300*time.Millisecond, "presence"); m != nil && m.Type == "machine-renamed" {
		t.Fatalf("renamed machine A unexpectedly received %q from %q", m.Type, m.From)
	}
	if m := readSignalSkipping(t, c, 300*time.Millisecond, "presence"); m != nil && m.Type == "machine-renamed" {
		t.Fatalf("cross-account C unexpectedly received %q from %q", m.Type, m.From)
	}
}
