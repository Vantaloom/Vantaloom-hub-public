package relay

// 匿名会合（rendezvous）配对的回归测试。会合是**未认证**面：临时连接的双方
// 都可能没有 Hub 账号，所以这些用例刻意一个 JWT 都不带——它们同时也是「不带
// 令牌也能配对」这个设计的可执行说明。

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	quic "github.com/quic-go/quic-go"
)

// helloRendezvous 用会合键登记一条控制连接（无 JWT、无 machineId）。
func helloRendezvous(t *testing.T, conn *quic.Conn, key string) *bufio.Reader {
	t.Helper()
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开会合控制流: %v", err)
	}
	sendFrame(t, stream, Message{Type: MsgHello, Rendezvous: key})
	r := bufio.NewReader(stream)
	resp, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读会合 HELLO 响应: %v", err)
	}
	if resp.Type != MsgHelloOK {
		t.Fatalf("会合 HELLO 回 %q（%s），want HELLO-OK", resp.Type, resp.Reason)
	}
	return r
}

// TestRendezvousPairingWithoutJWT 是本能力的核心用例：两端都没有账号，只凭
// 同一把会合键就能配对出一条双向字节管道。
func TestRendezvousPairingWithoutJWT(t *testing.T) {
	s := testRelay(t)
	const key = "rz-key-abc"

	connB := dialRelay(t, s.Addr())
	ctrlB := helloRendezvous(t, connB, key)

	connA := dialRelay(t, s.Addr())
	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	// 注意：A 既没 HELLO 也没 JWT——它只是知道会合键。
	sendFrame(t, openStream, Message{Type: MsgOpen, CircuitID: "circ-rz", Rendezvous: key})

	incoming, err := decodeFrame(ctrlB)
	if err != nil {
		t.Fatalf("B 读 INCOMING: %v", err)
	}
	if incoming.Type != MsgIncoming || incoming.CircuitID != "circ-rz" {
		t.Fatalf("B 收到 %q/%q，want INCOMING/circ-rz", incoming.Type, incoming.CircuitID)
	}

	acceptStream, err := connB.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("B 开 ACCEPT 流: %v", err)
	}
	sendFrame(t, acceptStream, Message{Type: MsgAccept, CircuitID: "circ-rz", Rendezvous: key})

	aReader := bufio.NewReader(openStream)
	ack, err := decodeFrame(aReader)
	if err != nil {
		t.Fatalf("A 读回执: %v", err)
	}
	if ack.Type != MsgOpenOK {
		t.Fatalf("A 收到 %q（%s），want OPEN-OK", ack.Type, ack.Reason)
	}

	ping := []byte("ping-rz\n")
	if _, err := openStream.Write(ping); err != nil {
		t.Fatalf("A 写: %v", err)
	}
	got := make([]byte, len(ping))
	if _, err := io.ReadFull(acceptStream, got); err != nil {
		t.Fatalf("B 读: %v", err)
	}
	if !bytes.Equal(got, ping) {
		t.Errorf("A→B = %q, want %q", got, ping)
	}
}

// TestRendezvousUnknownKeyFails 验证键对不上时给出明确失败，而不是干等超时。
func TestRendezvousUnknownKeyFails(t *testing.T) {
	s := testRelay(t)

	conn := dialRelay(t, s.Addr())
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开 OPEN 流: %v", err)
	}
	sendFrame(t, stream, Message{Type: MsgOpen, CircuitID: "circ-x", Rendezvous: "nobody-home"})

	resp, err := decodeFrame(bufio.NewReader(stream))
	if err != nil {
		t.Fatalf("读回执: %v", err)
	}
	if resp.Type != MsgOpenErr {
		t.Fatalf("收到 %q，want OPEN-ERR", resp.Type)
	}
	if !strings.Contains(resp.Reason, "会合") {
		t.Errorf("失败原因 = %q，应说明是会合登记不存在", resp.Reason)
	}
}

// TestRendezvousAcceptWrongKeyRejected 验证认领电路必须报出同一把会合键——
// circuitId 是主叫方自选的，光知道它不足以证明自己就是被叫方。
func TestRendezvousAcceptWrongKeyRejected(t *testing.T) {
	s := testRelay(t)
	const key = "rz-key-guarded"

	connB := dialRelay(t, s.Addr())
	ctrlB := helloRendezvous(t, connB, key)

	connA := dialRelay(t, s.Addr())
	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	sendFrame(t, openStream, Message{Type: MsgOpen, CircuitID: "circ-guard", Rendezvous: key})
	if _, err := decodeFrame(ctrlB); err != nil {
		t.Fatalf("B 读 INCOMING: %v", err)
	}

	// 第三方拿着 circuitId 抢认领，但报的是别的键。
	connX := dialRelay(t, s.Addr())
	xStream, err := connX.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("X 开 ACCEPT 流: %v", err)
	}
	sendFrame(t, xStream, Message{Type: MsgAccept, CircuitID: "circ-guard", Rendezvous: "wrong-key"})

	// A 不应因此配对成功：读回执应超时或拿到 OPEN-ERR，绝不是 OPEN-OK。
	_ = openStream.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	ack, err := decodeFrame(bufio.NewReader(openStream))
	if err == nil && ack.Type == MsgOpenOK {
		t.Fatal("键不匹配的第三方竟然认领成功")
	}
}

// TestRendezvousRegistrationCap 验证会合登记有全局上限——它是本服务上唯一的
// 未认证长连接面，没有上限等于把 map 敞开给任何人。
func TestRendezvousRegistrationCap(t *testing.T) {
	s := testRelay(t)
	s.mu.Lock()
	for i := 0; i < maxRendezvousControls; i++ {
		s.rendezvous[string(rune('a'+i%26))+string(rune(i))] = &controlConn{}
	}
	full := len(s.rendezvous)
	ok := s.registerRendezvous("one-too-many", &controlConn{})
	s.mu.Unlock()

	if full != maxRendezvousControls {
		t.Fatalf("预置登记数 = %d, want %d", full, maxRendezvousControls)
	}
	if ok {
		t.Error("超出上限仍接受了新的会合登记")
	}
}
