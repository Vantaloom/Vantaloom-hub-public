package relay

import (
	"context"
	"strings"
	"testing"
)

// 机器隔离（2026-10）：隔离机器不能经中继向账号里的别的机器开电路；
// 反方向（别的机器连隔离机器）照常配对。
func TestIsolatedMachineCannotOpenCircuitOutward(t *testing.T) {
	s := testRelay(t)
	s.SetIsolationLookup(func(machineID string) bool { return machineID == "m-iso" })

	connIso := dialRelay(t, s.Addr())
	connPeer := dialRelay(t, s.Addr())
	ctrlIso := helloAs(t, connIso, "m-iso", token(t, "user-1"))
	ctrlPeer := helloAs(t, connPeer, "m-peer", token(t, "user-1"))
	defer ctrlIso.Close()
	defer ctrlPeer.Close()

	// 隔离机器 → 普通机器：拒。
	out, err := connIso.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开 OPEN 流: %v", err)
	}
	sendFrame(t, out, Message{Type: MsgOpen, CircuitID: "circ-out", Target: "m-peer", JWT: token(t, "user-1")})
	if msg := readFrame(t, out); msg.Type != MsgOpenErr || !strings.Contains(msg.Reason, "隔离") {
		t.Fatalf("isolated OPEN outward = %q (%q), want OPEN-ERR mentioning isolation", msg.Type, msg.Reason)
	}

	// 普通机器 → 隔离机器：隔离机器的控制流照常收到 INCOMING。
	in, err := connPeer.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开 OPEN 流: %v", err)
	}
	sendFrame(t, in, Message{Type: MsgOpen, CircuitID: "circ-in", Target: "m-iso", JWT: token(t, "user-1")})
	if msg := readFrame(t, ctrlIso); msg.Type != MsgIncoming || msg.CircuitID != "circ-in" {
		t.Fatalf("isolated machine must still receive inbound circuits, got %q", msg.Type)
	}
}
