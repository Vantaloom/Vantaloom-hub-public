package signaling

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// 机器隔离（2026-10）：隔离机器收不到同账号别的机器的在线 / 改名广播，
// 别的机器照常收到隔离机器的在线状态；切换隔离时双方都收到 machine-isolation。
func TestIsolatedMachineGetsNoPeerPresence(t *testing.T) {
	s := NewServer()
	s.SetIsolationLookup(func(machineID string) bool { return machineID == "ISO" })
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	iso := dialAuthed(t, httpSrv, "acct-X", "ISO")
	defer iso.Close()
	waitConnected(t, s, "ISO")
	normal := dialAuthed(t, httpSrv, "acct-X", "N")
	defer normal.Close()
	waitConnected(t, s, "N")

	// 普通机器照常收到隔离机器的在线状态。
	if err := iso.WriteMessage(websocket.TextMessage, []byte(`{"type":"presence","payload":{"status":"connected","name":"customer"}}`)); err != nil {
		t.Fatal(err)
	}
	if !waitSignal(t, normal, "presence", "ISO") {
		t.Fatal("normal machine must still see the isolated machine's presence")
	}

	// 普通机器上线 / 改名的广播都到不了隔离机器：发完这些再切隔离，隔离机器收到的
	// **第一条**必须就是 machine-isolation（发送队列是先进先出的）。
	if err := normal.WriteMessage(websocket.TextMessage, []byte(`{"type":"presence","payload":{"status":"connected","name":"office-pc"}}`)); err != nil {
		t.Fatal(err)
	}
	s.BroadcastMachineRenamed("acct-X", "N", "office-pc-2")
	time.Sleep(100 * time.Millisecond) // 让 N 的 presence 先被读循环处理
	s.SetMachineIsolated("ISO", false)
	s.BroadcastMachineIsolation("acct-X", "ISO", false)
	if first := readSignal(t, iso, 2*time.Second); first == nil || first.Type != "machine-isolation" {
		t.Fatalf("isolated machine received %+v before the isolation notice (peer broadcasts leaked)", first)
	}
	if !waitSignal(t, normal, "machine-isolation", "ISO") {
		t.Fatal("the other machines must be told the isolation changed too")
	}

	// 取消隔离之后它重新收得到广播。
	s.BroadcastMachineRenamed("acct-X", "N", "office-pc-3")
	if !waitSignal(t, iso, "machine-renamed", "N") {
		t.Fatal("an un-isolated machine must receive broadcasts again")
	}
}

// 隔离机器不能经信令**发起**连接（反拨请求 / 打洞 offer）；别人发起、它回应的那一半照常。
// 拒绝的 nack 不看目标在不在线——在线状态正是隔离机器不该知道的。
func TestIsolatedMachineCannotInitiateViaSignaling(t *testing.T) {
	s := NewServer()
	s.SetIsolationLookup(func(machineID string) bool { return machineID == "ISO" })
	httpSrv := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpSrv.Close()

	iso := dialAuthed(t, httpSrv, "acct-X", "ISO")
	defer iso.Close()
	waitConnected(t, s, "ISO")
	normal := dialAuthed(t, httpSrv, "acct-X", "N")
	defer normal.Close()
	waitConnected(t, s, "N")

	nackReason := func(target string) string {
		t.Helper()
		if err := iso.WriteJSON(SignalMessage{Type: "reverse-connect", To: target, Payload: []byte(`{"publicAddr":"203.0.113.9:1"}`)}); err != nil {
			t.Fatal(err)
		}
		m := readSignal(t, iso, 2*time.Second)
		if m == nil || m.Type != "reverse-connect-nack" || m.From != target {
			t.Fatalf("isolated sender must get a nack for %s, got %+v", target, m)
		}
		var p struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(m.Payload, &p)
		return p.Reason
	}
	online, offline := nackReason("N"), nackReason("GONE")
	if online != offline {
		t.Fatalf("the nack must not reveal whether the target is online: %q vs %q", online, offline)
	}

	// 打洞 offer 被丢弃。先发 offer 再发一条会回 nack 的反拨请求：读循环按序处理，
	// 收到 nack 就说明 offer 已经处理过了；之后给 N 的第一条必须是下面的标记广播。
	if err := iso.WriteJSON(SignalMessage{Type: "loom-offer", To: "N", Payload: []byte(`{"reflexiveAddr":"203.0.113.9:2"}`)}); err != nil {
		t.Fatal(err)
	}
	nackReason("N")
	s.BroadcastMachineRenamed("acct-X", "ISO", "marker")
	if first := readSignal(t, normal, 2*time.Second); first == nil || first.Type != "machine-renamed" {
		t.Fatalf("an isolated machine's connection attempt reached a peer: %+v", first)
	}

	// 反方向（普通机器连隔离机器）照常：请求送达、回应送回。
	for _, step := range []struct {
		from     *websocket.Conn
		to, typ  string
		recv     *websocket.Conn
		recvFrom string
	}{
		{normal, "ISO", "reverse-connect", iso, "N"},
		{iso, "N", "reverse-connect-result", normal, "ISO"},
		{normal, "ISO", "loom-offer", iso, "N"},
		{iso, "N", "loom-answer", normal, "ISO"},
	} {
		if err := step.from.WriteJSON(SignalMessage{Type: step.typ, To: step.to, Payload: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		if !waitSignal(t, step.recv, step.typ, step.recvFrom) {
			t.Fatalf("%s from %s must still be relayed", step.typ, step.recvFrom)
		}
	}
}

// waitSignal reads until a frame of the given type from the given sender arrives
// (true) or 2s pass (false — the connection is unusable after that).
func waitSignal(t *testing.T, c *websocket.Conn, typ, from string) bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	_ = c.SetReadDeadline(deadline)
	for time.Now().Before(deadline) {
		_, raw, err := c.ReadMessage()
		if err != nil {
			return false
		}
		var m SignalMessage
		if json.Unmarshal(raw, &m) == nil && m.Type == typ && m.From == from {
			return true
		}
	}
	return false
}
