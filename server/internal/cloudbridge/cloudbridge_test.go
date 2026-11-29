package cloudbridge

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// 隧道满载时机器的 pong 会排在大量数据后面晚到。收到数据本身就说明隧道活着，
// 不能因为 pong 迟到就把一条正在传数据的隧道判死；数据也停了才按超时断开。
func TestTunnelStaysUpWhileFramesFlowWithoutPongs(t *testing.T) {
	old := pongWait
	pongWait = 300 * time.Millisecond
	defer func() { pongWait = old }()

	reg := NewRegistry()
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = reg.Attach("u", "m", ws)
	}))
	defer srv.Close()

	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.SetPingHandler(func(string) error { return nil }) // 从不回 pong
	go func() {
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()

	deadline := time.Now().Add(4 * pongWait)
	for time.Now().Before(deadline) {
		if err := c.WriteMessage(websocket.TextMessage, []byte(`{"type":"data","stream":"gone"}`)); err != nil {
			t.Fatalf("隧道在数据持续流动时被断开了: %v", err)
		}
		time.Sleep(pongWait / 6)
	}
	if !reg.HasTunnel("m") {
		t.Fatal("数据持续流动、只是没有 pong，隧道不该被判死")
	}

	stop := time.Now().Add(5 * pongWait)
	for reg.HasTunnel("m") && time.Now().Before(stop) {
		time.Sleep(pongWait / 6)
	}
	if reg.HasTunnel("m") {
		t.Fatal("什么都收不到了，隧道应当按超时断开")
	}
}

// 流控：Hub 按读到的字节回累计 ack，机器据此限制「已写未确认」。读到的越多，ack 的
// 累计数越大，且最终等于实际读到的总字节数（最后一个 ack 不能丢）。
func TestTunnelAcksBytesRead(t *testing.T) {
	reg := NewRegistry()
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = reg.Attach("u", "m", ws)
	}))
	defer srv.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	payload := []byte(`{"type":"data","stream":"gone","body":"` + strings.Repeat("QUFB", 2048) + `"}`)
	var sent int64
	for sent < 8*ackEvery {
		if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
			t.Fatal(err)
		}
		sent += int64(len(payload))
	}
	var last int64
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for last < sent-ackEvery {
		var f frame
		if err := c.ReadJSON(&f); err != nil {
			t.Fatalf("等 ack 时出错（最后确认到 %d / 已发 %d）: %v", last, sent, err)
		}
		if f.Type != "ack" {
			continue
		}
		if f.Bytes < last {
			t.Fatalf("ack 的累计数倒退了：%d → %d", last, f.Bytes)
		}
		last = f.Bytes
	}
	if last > sent {
		t.Fatalf("ack 的累计数 %d 超过了实际发出的 %d", last, sent)
	}
}

// 逐流流控（#223）：Hub 按「写给浏览器的」字节逐流回 sack——累计、单调、最终追上
// 实际写出的总量；机器据此只卡慢的那条流。
func TestProxySendsStreamAcksForDeliveredBytes(t *testing.T) {
	reg := NewRegistry()
	upgrader := websocket.Upgrader{}
	tunnelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, UpgradeHeader())
		if err != nil {
			return
		}
		_ = reg.Attach("u", "m", ws)
	}))
	defer tunnelSrv.Close()
	machine, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(tunnelSrv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer machine.Close()
	if !strings.Contains(resp.Header.Get(FeaturesHeader), FeatureStreamAck) {
		t.Fatalf("升级响应没有声明 %s：%q", FeatureStreamAck, resp.Header.Get(FeaturesHeader))
	}
	for !reg.HasTunnel("m") {
		time.Sleep(10 * time.Millisecond)
	}

	browserSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := reg.Proxy(w, r, "m", r.URL.Path); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	}))
	defer browserSrv.Close()

	const chunks = 12
	chunk := strings.Repeat("x", 32<<10)
	total := int64(chunks * len(chunk))
	got := make(chan int64, 1)
	go func() {
		r, err := http.Get(browserSrv.URL + "/big")
		if err != nil {
			got <- -1
			return
		}
		defer r.Body.Close()
		n, _ := io.Copy(io.Discard, r.Body)
		got <- n
	}()

	var req frame
	_ = machine.SetReadDeadline(time.Now().Add(5 * time.Second))
	for req.Type != "req" {
		if err := machine.ReadJSON(&req); err != nil {
			t.Fatalf("等请求帧: %v", err)
		}
	}
	_ = machine.WriteJSON(frame{Type: "resp", Stream: req.Stream, Status: 200})
	for i := 0; i < chunks; i++ {
		_ = machine.WriteJSON(frame{Type: "data", Stream: req.Stream, Body: []byte(chunk)})
	}
	_ = machine.WriteJSON(frame{Type: "end", Stream: req.Stream})

	var last int64
	for last < total-streamAckEvery {
		var f frame
		if err := machine.ReadJSON(&f); err != nil {
			t.Fatalf("等 sack 时出错（最后确认到 %d / 共 %d）: %v", last, total, err)
		}
		if f.Type != "sack" {
			continue
		}
		if f.Stream != req.Stream || f.Bytes < last || f.Bytes > total || f.Frames <= 0 || f.Frames > chunks {
			t.Fatalf("sack 不对：stream=%s bytes=%d frames=%d（上次 %d，共 %d）", f.Stream, f.Bytes, f.Frames, last, total)
		}
		last = f.Bytes
	}
	if n := <-got; n != total {
		t.Fatalf("浏览器收到 %d 字节，应为 %d", n, total)
	}
}

// 响应写到一半出事（机器报错 / 隧道断 / 背压溢出）：中止连接，浏览器读到的是错误，
// 而不是一个「正常结束」的半截文件（#223：没有长度头，正常收尾就是完整的 chunked 结尾）。
func TestProxyCutsBrowserResponseWhenStreamFailsMidway(t *testing.T) {
	reg := NewRegistry()
	upgrader := websocket.Upgrader{}
	tunnelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, UpgradeHeader())
		if err != nil {
			return
		}
		_ = reg.Attach("u", "m", ws)
	}))
	defer tunnelSrv.Close()
	machine, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(tunnelSrv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer machine.Close()
	for !reg.HasTunnel("m") {
		time.Sleep(10 * time.Millisecond)
	}
	browserSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := reg.Proxy(w, r, "m", r.URL.Path); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	}))
	defer browserSrv.Close()

	result := make(chan error, 1)
	go func() {
		r, err := http.Get(browserSrv.URL + "/half")
		if err != nil {
			result <- err
			return
		}
		defer r.Body.Close()
		_, err = io.Copy(io.Discard, r.Body)
		result <- err
	}()
	var req frame
	_ = machine.SetReadDeadline(time.Now().Add(5 * time.Second))
	for req.Type != "req" {
		if err := machine.ReadJSON(&req); err != nil {
			t.Fatalf("等请求帧: %v", err)
		}
	}
	_ = machine.WriteJSON(frame{Type: "resp", Stream: req.Stream, Status: 200})
	_ = machine.WriteJSON(frame{Type: "data", Stream: req.Stream, Body: []byte(strings.Repeat("x", 4096))})
	_ = machine.WriteJSON(frame{Type: "error", Stream: req.Stream, Error: "boom"})
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("响应中途出错，浏览器却读到了一个正常结束的响应——半截文件会被当成完整的")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("浏览器一直没读完")
	}
}
