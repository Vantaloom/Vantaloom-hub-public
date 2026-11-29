package relay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// WSS 账号登记的回归闸门（2026-09-16）。
//
// 背景：客户端在 WSS 这条路上曾经**不把 JWT 放进 HELLO 帧体**，理由是
// 「升级握手的 Authorization 头里已经给过了」。而 handleHello 是两条传输
// （QUIC / WSS）共用的，它只认 msg.JWT——HandleWebSocket 校验完 header 就把
// claims 丢了。两边各自都说得通，合起来就是：**账号态的 WSS 中继从 0.15.37
// 起一次都没登记成功过**，而中继回的理由是「无效或过期的令牌」。
//
// 那句理由把所有人带去查令牌有效期，查出来永远是「还没过期」。真实生产日志里
// 它长成「两台机器在 Hub 上互相看得见，就是连不上，重启一下又好了」——因为
// 只有 QUIC/UDP 通的时候才走得通，UDP 一断就掉进这条从来没通过的回退路。
//
// 下面两个测试钉住的是**这条路上的完整链路**，不是某一处的实现细节：
// 只带 header 的 HELLO 必须能登记；帧体自带的令牌必须优先于 header。

// dialWSSHello 拨 WSS 中继端点、发一帧 HELLO、返回中继的回帧**与仍然打开的连接**。
// bodyJWT 为空 = 模拟「只在 header 带令牌」的客户端。
//
// ⚠️ 连接必须由调用方持有到断言做完。这里一度是 `defer ws.Close()`，于是
// 「登记了没有」的断言与服务端的注销赛跑：单测跑绿、进全量套就红（控制流一关，
// handleHello 的 drain 循环立刻 unregisterControl）。登记是在写 HELLO-OK
// **之前**完成的，所以只要连接还在，读到 HELLO-OK 就意味着登记已经发生——
// 不关连接，这个断言才是确定的。
func dialWSSHello(t *testing.T, srv *httptest.Server, headerJWT, bodyJWT, machineID string) (Message, *websocket.Conn) {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/loom-relay"
	header := http.Header{}
	if headerJWT != "" {
		header.Set("Authorization", "Bearer "+headerJWT)
	}
	ws, _, err := websocket.DefaultDialer.Dial(url, header)
	if err != nil {
		t.Fatalf("WSS 拨号失败: %v", err)
	}
	t.Cleanup(func() { ws.Close() })

	frame := map[string]string{"type": MsgHello, "machineId": machineID}
	if bodyJWT != "" {
		frame["jwt"] = bodyJWT
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("组装 HELLO: %v", err)
	}
	if err := ws.WriteMessage(websocket.TextMessage, append(raw, '\n')); err != nil {
		t.Fatalf("发 HELLO: %v", err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("读 HELLO 回帧: %v", err)
	}
	var reply Message
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &reply); err != nil {
		t.Fatalf("解析回帧 %q: %v", data, err)
	}
	return reply, ws
}

// newWSSTestServer 起一个只挂中继 WSS 端点的 httptest 服务器。
func newWSSTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	s := NewServer("") // 不起 QUIC 监听：这组测试只走 WSS
	mux := http.NewServeMux()
	mux.HandleFunc("/api/loom-relay", s.HandleWebSocket)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return s, srv
}

// TestWSSHelloAcceptsHeaderOnlyToken 是这次故障的直接回归：
// 令牌只在 Authorization 头里、HELLO 帧体的 jwt 为空时，必须登记成功。
func TestWSSHelloAcceptsHeaderOnlyToken(t *testing.T) {
	s, srv := newWSSTestServer(t)

	reply, _ := dialWSSHello(t, srv, token(t, "user-1"), "", "m-A")
	if reply.Type != MsgHelloOK {
		t.Fatalf("只带 header 令牌的 HELLO 回 %q（%s），want HELLO-OK。\n"+
			"这正是生产上那条从未通过的路：客户端认为 header 里给过了，"+
			"而 handleHello 只读帧体——两边各自都对，合起来账号态 WSS 中继全灭。",
			reply.Type, reply.Reason)
	}

	s.mu.RLock()
	_, registered := s.controls["m-A"]
	s.mu.RUnlock()
	if !registered {
		t.Error("回了 HELLO-OK 却没有登记控制连接——登记表里找不到 m-A")
	}
}

// TestWSSHelloBodyTokenWins 钉住「只补不覆盖」：帧体自带令牌时以帧体为准。
// 否则「帧体才是权威」这条不变量会被 header 悄悄改写，QUIC 与 WSS 两条路的
// 身份语义就分了家。
func TestWSSHelloBodyTokenWins(t *testing.T) {
	_, srv := newWSSTestServer(t)

	// header 是 user-1 的合法令牌，帧体是一段垃圾。帧体优先 ⇒ 必须被拒。
	reply, _ := dialWSSHello(t, srv, token(t, "user-1"), "not-a-jwt", "m-A")
	if reply.Type != MsgHelloErr {
		t.Fatalf("帧体带坏令牌却回 %q，want HELLO-ERR——header 覆盖了帧体，"+
			"「帧体才是权威」的不变量被破坏了", reply.Type)
	}
}

// TestWSSHelloMissingTokenReasonIsDistinct 钉住措辞：「没带令牌」不能再说成
// 「无效或过期的令牌」。
//
// 这不是文案洁癖。上一次就是这句话把排查带偏的：日志里写着令牌过期，于是所有人
// （包括 agent）去查有效期，查到的永远是「还有好几天」，而真正的原因是帧体里
// 压根是空串——没有任何一处提到过它。同样的教训在 0.17.3 的审批超时上刚吃过一次。
func TestWSSHelloMissingTokenReasonIsDistinct(t *testing.T) {
	_, srv := newWSSTestServer(t)

	// 走会合参数进来（rz 路径没有 header 令牌可补），再发一帧账号态 HELLO：
	// 这是唯一能在 WSS 上造出「帧体与 header 都没有令牌」的形状。
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/loom-relay?rz=probe-key"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("WSS 拨号失败: %v", err)
	}
	defer ws.Close()
	if err := ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"HELLO","machineId":"m-A"}`+"\n")); err != nil {
		t.Fatalf("发 HELLO: %v", err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("读回帧: %v", err)
	}
	var reply Message
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &reply); err != nil {
		t.Fatalf("解析回帧 %q: %v", data, err)
	}
	if reply.Type != MsgHelloErr {
		t.Fatalf("回 %q，want HELLO-ERR", reply.Type)
	}
	if strings.Contains(reply.Reason, "过期") && !strings.Contains(reply.Reason, "未携带") {
		t.Errorf("「没带令牌」的理由写成了 %q——它会把排查的人带去查有效期，"+
			"而有效期永远是好的。这两种失败必须是两句话。", reply.Reason)
	}
}
