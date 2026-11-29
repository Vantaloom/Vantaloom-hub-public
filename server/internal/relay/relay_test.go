package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	quic "github.com/quic-go/quic-go"

	"github.com/vantaloom/hub/internal/auth"
)

func init() {
	// 测试需要真实 JWT 密钥（auth.ValidateToken 用全局 secret）。
	auth.InitJWTSecret("relay-test-secret")
}

// token 为 userID 签发一个有效 JWT。
func token(t *testing.T, userID string) string {
	t.Helper()
	tok, err := auth.GenerateToken(userID)
	if err != nil {
		t.Fatalf("生成令牌: %v", err)
	}
	return tok
}

// ── 协议帧编解码 ──

func TestEncodeDecodeFrame(t *testing.T) {
	var buf bytes.Buffer
	msgs := []Message{
		{Type: MsgHello, MachineID: "m-A", JWT: "tok"},
		{Type: MsgHelloOK, ObservedAddr: "1.2.3.4:5678"},
		{Type: MsgHelloErr, Reason: "坏令牌"},
		{Type: MsgOpen, CircuitID: "c1", Target: "m-B", JWT: "tok"},
		{Type: MsgIncoming, CircuitID: "c1", From: "m-A"},
		{Type: MsgAccept, CircuitID: "c1", JWT: "tok"},
		{Type: MsgOpenErr, Reason: "目标不在线"},
	}
	for _, m := range msgs {
		if err := encodeFrame(&buf, m); err != nil {
			t.Fatalf("encode %s: %v", m.Type, err)
		}
	}

	r := bufio.NewReader(&buf)
	for i, want := range msgs {
		got, err := decodeFrame(r)
		if err != nil {
			t.Fatalf("decode #%d: %v", i, err)
		}
		if got.Type != want.Type {
			t.Errorf("msg #%d type = %q, want %q", i, got.Type, want.Type)
		}
		if got.MachineID != want.MachineID {
			t.Errorf("msg #%d machineId = %q, want %q", i, got.MachineID, want.MachineID)
		}
		if got.CircuitID != want.CircuitID {
			t.Errorf("msg #%d circuitId = %q, want %q", i, got.CircuitID, want.CircuitID)
		}
		if got.Reason != want.Reason {
			t.Errorf("msg #%d reason = %q, want %q", i, got.Reason, want.Reason)
		}
		if got.ObservedAddr != want.ObservedAddr {
			t.Errorf("msg #%d observedAddr = %q, want %q", i, got.ObservedAddr, want.ObservedAddr)
		}
	}
}

func TestDecodeFrameEmptyStream(t *testing.T) {
	r := bufio.NewReader(strings.NewReader(""))
	if _, err := decodeFrame(r); err != io.EOF {
		t.Fatalf("空流应返回 io.EOF，got %v", err)
	}
}

// ── 端到端电路配对 ──
//
// 以下测试用 loopback UDP 跑真实 QUIC：起一个中继 Server（127.0.0.1:0），
// 用 quic-go 客户端拨号、发帧、验证字节对拼。

// testRelay 起一个中继并返回其真实监听地址；t.Cleanup 自动关闭。
func testRelay(t *testing.T) *Server {
	t.Helper()
	s := NewServer("127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := s.Start(ctx); err != nil {
		t.Fatalf("中继启动: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// dialRelay 拨号中继 QUIC，返回一条连接。客户端跳过证书校验（自签）。
func dialRelay(t *testing.T, addr string) *quic.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, addr, &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{relayALPN},
		MinVersion:         tls.VersionTLS13,
	}, &quic.Config{HandshakeIdleTimeout: 3 * time.Second})
	if err != nil {
		t.Fatalf("拨号中继 %s: %v", addr, err)
	}
	t.Cleanup(func() { conn.CloseWithError(0, "test done") })
	return conn
}

// sendFrame 在流上写一帧并 Flush（流自带缓冲则无需）。
func sendFrame(t *testing.T, stream *quic.Stream, msg Message) {
	t.Helper()
	if err := encodeFrame(stream, msg); err != nil {
		t.Fatalf("发送 %s: %v", msg.Type, err)
	}
}

// readFrame 从流读一帧。
func readFrame(t *testing.T, stream *quic.Stream) Message {
	t.Helper()
	r := bufio.NewReader(stream)
	msg, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读取帧: %v", err)
	}
	return msg
}

// helloAs 发送 HELLO 并断言收到 HELLO-OK；返回控制连接。
func helloAs(t *testing.T, conn *quic.Conn, machineID, jwt string) *quic.Stream {
	t.Helper()
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开控制流: %v", err)
	}
	sendFrame(t, stream, Message{Type: MsgHello, MachineID: machineID, JWT: jwt})
	ok := readFrame(t, stream)
	if ok.Type != MsgHelloOK {
		t.Fatalf("HELLO 回复 = %q, want HELLO-OK (reason=%q)", ok.Type, ok.Reason)
	}
	if ok.ObservedAddr == "" {
		t.Errorf("HELLO-OK observedAddr 为空")
	}
	return stream
}

// TestHelloRejectsForeignMachine 验证 HELLO 自报的 machineID 必须属于 JWT 账号：
// 缺了这道校验，同账号内任一客户端都能冒用他机 machineID 顶掉真机的控制连接
// 并截走发往它的 INCOMING（与信令层 ownsMachine 同一不变量）。
func TestHelloRejectsForeignMachine(t *testing.T) {
	s := testRelay(t)
	s.SetMachineAuthorizer(func(userID, machineID string) bool {
		return userID == "user-1" && machineID == "m-own"
	})

	conn := dialRelay(t, s.Addr())
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开控制流: %v", err)
	}
	sendFrame(t, stream, Message{Type: MsgHello, MachineID: "m-someone-else", JWT: token(t, "user-1")})
	reply := readFrame(t, stream)
	if reply.Type != MsgHelloErr {
		t.Fatalf("HELLO 回复 = %q, want HELLO-ERR（machineId 不属于该账号）", reply.Type)
	}
	if _, ok := s.lookupControl("m-someone-else"); ok {
		t.Error("被拒的 machineId 不应留下控制连接登记")
	}

	// 同一账号下自己的机器仍然放行。
	ownStream := helloAs(t, dialRelay(t, s.Addr()), "m-own", token(t, "user-1"))
	defer ownStream.Close()
}

// TestPendingCircuitPerUserCap 验证单账号待配对电路上限：中继是公网暴露面，
// 一个账号不设顶就能用无数并发 OPEN 把 Hub 的 map + goroutine 撑爆。
func TestPendingCircuitPerUserCap(t *testing.T) {
	prev := acceptWaitTimeout
	acceptWaitTimeout = 2 * time.Second // 够长：占满配额期间不让它们自己超时退场
	t.Cleanup(func() { acceptWaitTimeout = prev })

	s := testRelay(t)
	connA := dialRelay(t, s.Addr())
	connB := dialRelay(t, s.Addr())
	ctrlA := helloAs(t, connA, "m-A", token(t, "user-1"))
	ctrlB := helloAs(t, connB, "m-B", token(t, "user-1"))
	defer ctrlA.Close()
	defer ctrlB.Close()

	// 占满配额：B 收到 INCOMING 但一律不 ACCEPT，电路全部悬在 pending。
	for i := 0; i < maxPendingCircuitsPerUser; i++ {
		stream, err := connA.OpenStreamSync(context.Background())
		if err != nil {
			t.Fatalf("开第 %d 条 OPEN 流: %v", i, err)
		}
		sendFrame(t, stream, Message{
			Type:      MsgOpen,
			CircuitID: fmt.Sprintf("circ-%d", i),
			Target:    "m-B",
			JWT:       token(t, "user-1"),
		})
		_ = readFrame(t, ctrlB) // 收下 INCOMING，不 ACCEPT
	}

	// 再来一条必须被拒（而不是继续无限增长）。
	over, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开越界 OPEN 流: %v", err)
	}
	sendFrame(t, over, Message{
		Type:      MsgOpen,
		CircuitID: "circ-over",
		Target:    "m-B",
		JWT:       token(t, "user-1"),
	})
	reply, err := decodeFrame(bufio.NewReader(over))
	if err != nil {
		t.Fatalf("读越界回复: %v", err)
	}
	if reply.Type != MsgOpenErr {
		t.Fatalf("越界回复 = %q, want OPEN-ERR", reply.Type)
	}
	if !strings.Contains(reply.Reason, "上限") {
		t.Errorf("OPEN-ERR reason = %q, want 含「上限」", reply.Reason)
	}
}

// TestControlConnectionRegistration 验证 HELLO 登记成功并回 HELLO-OK。
func TestControlConnectionRegistration(t *testing.T) {
	s := testRelay(t)
	conn := dialRelay(t, s.Addr())
	ctrl := helloAs(t, conn, "m-A", token(t, "user-1"))
	defer ctrl.Close()

	// 登记后 controls 应有 m-A
	cc, ok := s.lookupControl("m-A")
	if !ok {
		t.Fatal("控制连接未登记 m-A")
	}
	if cc.userID != "user-1" {
		t.Errorf("登记 userID = %q, want user-1", cc.userID)
	}
}

// TestHelloRejectsBadJWT 验证无效令牌回 HELLO-ERR 并关闭流。
func TestHelloRejectsBadJWT(t *testing.T) {
	s := testRelay(t)
	conn := dialRelay(t, s.Addr())
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("开流: %v", err)
	}
	sendFrame(t, stream, Message{Type: MsgHello, MachineID: "m-X", JWT: "not-a-jwt"})
	r := bufio.NewReader(stream)
	msg, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读取帧: %v", err)
	}
	if msg.Type != MsgHelloErr {
		t.Fatalf("回复 = %q, want HELLO-ERR", msg.Type)
	}
	// 流应被中继关闭：再读应 EOF
	if _, err := r.ReadBytes('\n'); err == nil {
		t.Error("HELLO-ERR 后流未关闭")
	}
}

// TestCircuitPairingSameAccount 验证同账号 A↔B 电路配对成功且字节对拼。
func TestCircuitPairingSameAccount(t *testing.T) {
	s := testRelay(t)
	const sameUser = "user-1"

	// A、B 各拨一条连接并 HELLO
	connA := dialRelay(t, s.Addr())
	connB := dialRelay(t, s.Addr())
	ctrlA := helloAs(t, connA, "m-A", token(t, sameUser))
	ctrlB := helloAs(t, connB, "m-B", token(t, sameUser))
	defer ctrlA.Close()
	defer ctrlB.Close()

	circuitID := "circ-same"

	// A 开电路流发 OPEN
	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	sendFrame(t, openStream, Message{
		Type:      MsgOpen,
		CircuitID: circuitID,
		Target:    "m-B",
		JWT:       token(t, sameUser),
	})

	// B 应在控制流上收到 INCOMING
	incoming := readFrame(t, ctrlB)
	if incoming.Type != MsgIncoming {
		t.Fatalf("B 收到 = %q, want INCOMING", incoming.Type)
	}
	if incoming.CircuitID != circuitID || incoming.From != "m-A" {
		t.Errorf("INCOMING circuitId=%q from=%q, want %s/m-A", incoming.CircuitID, incoming.From, circuitID)
	}

	// B 开新流发 ACCEPT
	acceptStream, err := connB.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("B 开 ACCEPT 流: %v", err)
	}
	sendFrame(t, acceptStream, Message{Type: MsgAccept, CircuitID: circuitID, JWT: token(t, sameUser)})

	// 配对成功必须先给 A 一帧 OPEN-OK：A 据此立刻进入 mTLS，不靠「等一会儿
	// 没收到 OPEN-ERR」猜。这一帧之后 openStream 才是纯字节管道。
	aReader := bufio.NewReader(openStream)
	ack, err := decodeFrame(aReader)
	if err != nil {
		t.Fatalf("A 读电路回执: %v", err)
	}
	if ack.Type != MsgOpenOK {
		t.Fatalf("A 收到 = %q, want OPEN-OK", ack.Type)
	}
	if ack.CircuitID != circuitID {
		t.Errorf("OPEN-OK circuitId = %q, want %q", ack.CircuitID, circuitID)
	}

	// 配对已建立：A 经 openStream 写的字节应到 B 的 acceptStream，反之亦然。
	ping := []byte("ping-from-A\n")
	if _, err := openStream.Write(ping); err != nil {
		t.Fatalf("A 写: %v", err)
	}
	got := make([]byte, len(ping))
	if _, err := io.ReadFull(acceptStream, got); err != nil {
		t.Fatalf("B 读: %v", err)
	}
	if !bytes.Equal(got, ping) {
		t.Errorf("A→B 字节 = %q, want %q", got, ping)
	}

	pong := []byte("pong-from-B\n")
	if _, err := acceptStream.Write(pong); err != nil {
		t.Fatalf("B 写: %v", err)
	}
	got2 := make([]byte, len(pong))
	// 从 aReader 读：OPEN-OK 之后可能已有管道字节被缓冲进去。
	if _, err := io.ReadFull(aReader, got2); err != nil {
		t.Fatalf("A 读: %v", err)
	}
	if !bytes.Equal(got2, pong) {
		t.Errorf("B→A 字节 = %q, want %q", got2, pong)
	}
}

// TestCircuitPairingCrossAccountRejected 验证跨账号电路被拒绝（OPEN-ERR）。
func TestCircuitPairingCrossAccountRejected(t *testing.T) {
	s := testRelay(t)

	connA := dialRelay(t, s.Addr())
	connB := dialRelay(t, s.Addr())
	ctrlA := helloAs(t, connA, "m-A", token(t, "user-1"))
	ctrlB := helloAs(t, connB, "m-B", token(t, "user-2")) // 不同账号
	defer ctrlA.Close()
	defer ctrlB.Close()

	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	sendFrame(t, openStream, Message{
		Type:      MsgOpen,
		CircuitID: "circ-cross",
		Target:    "m-B",
		JWT:       token(t, "user-1"),
	})

	// A 应收到 OPEN-ERR（目标机器不属于同一账号）
	r := bufio.NewReader(openStream)
	msg, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读取帧: %v", err)
	}
	if msg.Type != MsgOpenErr {
		t.Fatalf("回复 = %q, want OPEN-ERR", msg.Type)
	}
	if !strings.Contains(msg.Reason, "同一账号") {
		t.Errorf("OPEN-ERR reason = %q, want 含「同一账号」", msg.Reason)
	}
}

// TestAcceptCircuitCrossAccountRejected 验证 ACCEPT 的连接与 OPEN 发起方不是同一
// 账号时被拒绝（review C1 防御纵深）：openCircuit 登记时虽已校验 target==B 同账号，
// ACCEPT 仍须用 B 自己的 JWT 再确认 userID_B == pending 里的 userID_A——否则同账号
// 的第三方连接在知道 circuitId 时能抢先接受他人电路。
func TestAcceptCircuitCrossAccountRejected(t *testing.T) {
	s := testRelay(t)

	// 手动登记 A 打开的 pending（user-1 呼叫 m-B）
	acceptCh := make(chan relayStream, 1)
	s.mu.Lock()
	s.pending["circ-c1"] = pendingCircuit{acceptCh: acceptCh, userID: "user-1"}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, "circ-c1")
		s.mu.Unlock()
	}()

	// C（user-2）用自己账号的 JWT 发 ACCEPT
	attacker, _ := newMemPipePair()
	s.acceptCircuit(attacker, Message{Type: MsgAccept, CircuitID: "circ-c1", JWT: token(t, "user-2")})

	// 断言 1：C 的 ACCEPT 流被中继关闭（Read 立即返回错误而非阻塞）
	readRes := make(chan error, 1)
	go func() {
		_, err := attacker.Read(make([]byte, 1))
		readRes <- err
	}()
	select {
	case err := <-readRes:
		if err == nil {
			t.Fatal("跨账号 ACCEPT 流未被关闭（未拒绝）")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("跨账号 ACCEPT 流读未返回（流未关闭）")
	}

	// 断言 2：pending 的 acceptCh 绝不能收到任何流
	select {
	case <-acceptCh:
		t.Fatal("跨账号 ACCEPT 竟然被投递给了 A")
	case <-time.After(300 * time.Millisecond):
	}
}

// TestConcurrentOpenSameTarget 验证两个并发 OPEN 呼叫同一目标时 pushIncoming
// 不产生数据竞争（S1 review）：每个 OPEN 一条 goroutine，共享 B 的控制流
// writeBuf，修复前 bufio.Writer 并发写会竞态（用 -race 跑本测试可复现）。
func TestConcurrentOpenSameTarget(t *testing.T) {
	s := testRelay(t)
	const user = "user-1"

	connA1 := dialRelay(t, s.Addr())
	connA2 := dialRelay(t, s.Addr())
	connB := dialRelay(t, s.Addr())
	helloAs(t, connA1, "m-A1", token(t, user))
	helloAs(t, connA2, "m-A2", token(t, user))
	ctrlB := helloAs(t, connB, "m-B", token(t, user))
	defer ctrlB.Close()

	// 两个主叫（同一账号两台机器）并发 OPEN 同一目标 m-B
	var wg sync.WaitGroup
	for i, conn := range []*quic.Conn{connA1, connA2} {
		wg.Add(1)
		go func(n int, c *quic.Conn) {
			defer wg.Done()
			stream, err := c.OpenStreamSync(context.Background())
			if err != nil {
				t.Errorf("开 OPEN 流: %v", err)
				return
			}
			sendFrame(t, stream, Message{
				Type:      MsgOpen,
				CircuitID: fmt.Sprintf("circ-%d", n),
				Target:    "m-B",
				JWT:       token(t, user),
			})
		}(i, conn)
	}

	// B 应收到两条不同的 INCOMING（并发写不丢帧、不交错）。用持久
	// bufio.Reader 读控制流——两条 INCOMING 几乎同时到达时，第一次底层 Read
	// 可能把两条一起预读进缓冲，readFrame 每次新建 reader 会把第二条丢在旧
	// reader 里（bufio 预读坑，非生产缺陷）。
	r := bufio.NewReader(ctrlB)
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		if err := ctrlB.SetReadDeadline(time.Now().Add(8 * time.Second)); err != nil {
			t.Fatalf("设置读超时: %v", err)
		}
		incoming, err := decodeFrame(r)
		if err != nil {
			t.Fatalf("读取帧: %v", err)
		}
		if incoming.Type != MsgIncoming {
			t.Fatalf("B 收到 %q, want INCOMING", incoming.Type)
		}
		if incoming.CircuitID == "" || seen[incoming.CircuitID] {
			t.Fatalf("INCOMING circuitId 重复或为空: %+v", incoming)
		}
		seen[incoming.CircuitID] = true
	}
	wg.Wait()
}

// TestCircuitOpenTargetOffline 验证 B 不在线时 OPEN 超时返回 OPEN-ERR。
func TestCircuitOpenTargetOffline(t *testing.T) {
	s := testRelay(t)

	// 只有 A 在线，B 从未 HELLO
	connA := dialRelay(t, s.Addr())
	ctrlA := helloAs(t, connA, "m-A", token(t, "user-1"))
	defer ctrlA.Close()

	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	start := time.Now()
	sendFrame(t, openStream, Message{
		Type:      MsgOpen,
		CircuitID: "circ-offline",
		Target:    "m-B",
		JWT:       token(t, "user-1"),
	})

	r := bufio.NewReader(openStream)
	msg, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读取帧: %v", err)
	}
	if msg.Type != MsgOpenErr {
		t.Fatalf("回复 = %q, want OPEN-ERR", msg.Type)
	}
	// B 不在线应立即返回（不等 10s 超时）
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("B 离线时 OPEN-ERR 耗时 %s, 应立即返回", elapsed)
	}
	if !strings.Contains(msg.Reason, "不在线") {
		t.Errorf("OPEN-ERR reason = %q, want 含「不在线」", msg.Reason)
	}
}

// TestCircuitOpenAcceptTimeout 验证 B 在线但不 ACCEPT 时 OPEN 超时返回 OPEN-ERR。
// 超时量注入成 300ms：守护的是「超时会回 OPEN-ERR」这条行为，真等 10s 墙钟
// 只是把测试拖慢（并让断言窗口被 CI 抖动挤脆）。
func TestCircuitOpenAcceptTimeout(t *testing.T) {
	prev := acceptWaitTimeout
	acceptWaitTimeout = 300 * time.Millisecond
	t.Cleanup(func() { acceptWaitTimeout = prev })

	s := testRelay(t)

	connA := dialRelay(t, s.Addr())
	connB := dialRelay(t, s.Addr())
	ctrlA := helloAs(t, connA, "m-A", token(t, "user-1"))
	ctrlB := helloAs(t, connB, "m-B", token(t, "user-1")) // 同账号但 B 不响应
	defer ctrlA.Close()
	defer ctrlB.Close()

	openStream, err := connA.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("A 开 OPEN 流: %v", err)
	}
	start := time.Now()
	sendFrame(t, openStream, Message{
		Type:      MsgOpen,
		CircuitID: "circ-noaccept",
		Target:    "m-B",
		JWT:       token(t, "user-1"),
	})

	// B 收到 INCOMING 但故意不 ACCEPT
	_ = readFrame(t, ctrlB)

	r := bufio.NewReader(openStream)
	msg, err := decodeFrame(r)
	if err != nil {
		t.Fatalf("读取帧: %v", err)
	}
	if msg.Type != MsgOpenErr {
		t.Fatalf("回复 = %q, want OPEN-ERR", msg.Type)
	}
	// 必须是「等到超时」才回错，而不是立刻失败（后者说明配对逻辑走错分支）。
	if elapsed := time.Since(start); elapsed < acceptWaitTimeout {
		t.Errorf("ACCEPT 超时耗时 %s, want ≥ %s", elapsed, acceptWaitTimeout)
	}
	if !strings.Contains(msg.Reason, "超时") {
		t.Errorf("OPEN-ERR reason = %q, want 含「超时」", msg.Reason)
	}
}

// memPipe 是内存中的 relayStream（io.Pipe 包装 + Done()），用于 pipe idle
// watchdog 的单元测试（不依赖真实 QUIC/WebSocket）。
type memPipe struct {
	r    *io.PipeReader
	w    *io.PipeWriter
	done chan struct{}
	once sync.Once
}

func (p *memPipe) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *memPipe) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *memPipe) Close() error {
	p.once.Do(func() { close(p.done) })
	// 同时关读端（让对端 Read 立即返回，而非阻塞到超时）和写端。
	_ = p.r.CloseWithError(io.ErrClosedPipe)
	return p.w.Close()
}
func (p *memPipe) Done() <-chan struct{} { return p.done }

// newMemPipePair 返回一对互通的 relayStream（一端写另一端读）。
func newMemPipePair() (relayStream, relayStream) {
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	return &memPipe{r: r1, w: w2, done: make(chan struct{})},
		&memPipe{r: r2, w: w1, done: make(chan struct{})}
}

// TestPipeIdleTimeout 回归测试（P2 review）：pipe 对拼时任一方挂起（不读写
// 也不关闭），idle watchdog 应在超时后关闭双方并返回——修复前 io.Copy 永久
// 阻塞直到 QUIC idle（30s），openCircuit 的 goroutine 泄漏。
func TestPipeIdleTimeout(t *testing.T) {
	a1, _ := newMemPipePair()
	b1, _ := newMemPipePair()

	s := &Server{}
	done := make(chan struct{})
	go func() {
		s.pipe(a1, b1, 150*time.Millisecond)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("pipe 未在 idle 超时后返回（watchdog 未生效）")
	}
}

// TestPipeActivityKeepsAlive 验证正常活动（持续双向读写，模拟 yamux
// keepalive 流量）不会触发 idle 超时误杀。
func TestPipeActivityKeepsAlive(t *testing.T) {
	a1, a2 := newMemPipePair()
	b1, b2 := newMemPipePair()

	s := &Server{}
	done := make(chan struct{})
	go func() {
		s.pipe(a1, b1, 200*time.Millisecond)
		close(done)
	}()

	// a2 写 → a1 读 → io.Copy → b1 写 → b2 读（a→b 方向）；b2 写反向（b→a）。
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // a→b 方向
		defer wg.Done()
		for i := 0; i < 40; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := a2.Write([]byte("ping")); err != nil {
				return
			}
			if _, err := b2.Read(make([]byte, 16)); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	go func() { // b→a 方向
		defer wg.Done()
		for i := 0; i < 40; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := b2.Write([]byte("pong")); err != nil {
				return
			}
			if _, err := a2.Read(make([]byte, 16)); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	wg.Wait()
	close(stop)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("pipe 应在数据流结束后返回")
	}
}

// TestWSSCheckOrigin 回归测试（review P3）：WSS 端点 CheckOrigin 必须拒绝
// 跨站浏览器 Origin——浏览器 WebSocket 不遵守 CORS/同源策略，CheckOrigin 是
// 唯一防线。无 Origin（vantaloom runtime 的 Go 客户端）放行；未允许的
// Origin 拒绝；LOOM_RELAY_ALLOWED_ORIGINS 配置的 Origin 放行。
func TestWSSCheckOrigin(t *testing.T) {
	// 无 Origin（非浏览器客户端，Go websocket.Dialer 默认不发送）→ 放行
	if !wssUpgrader.CheckOrigin(&http.Request{}) {
		t.Fatal("无 Origin 应放行（非浏览器客户端）")
	}
	// 未允许的 Origin → 拒绝（默认允许列表为空）
	req := &http.Request{Header: http.Header{}}
	req.Header.Set("Origin", "https://evil.example.com")
	if wssUpgrader.CheckOrigin(req) {
		t.Fatal("未允许的 Origin 应拒绝")
	}
	// 允许列表内的 Origin → 放行（临时配置 + 重载）
	prev := wssAllowedOrigins
	defer func() { wssAllowedOrigins = prev }()
	t.Setenv("LOOM_RELAY_ALLOWED_ORIGINS", "https://hub.example.com")
	wssAllowedOrigins = loadWSSAllowedOrigins()
	req2 := &http.Request{Header: http.Header{}}
	req2.Header.Set("Origin", "https://hub.example.com")
	if !wssUpgrader.CheckOrigin(req2) {
		t.Fatal("允许列表内的 Origin 应放行")
	}
}
