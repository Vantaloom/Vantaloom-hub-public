// Package cloudbridge is the Hub side of the "cloud space" relay data plane.
//
// 设计见主仓 docs/hub-cloud-space-design.md §2.2-1 / §5.2 / §6（relay-only v1）。
//
// 浏览器打开云空间的独立源（HUB_SPACE_HOST，与控制台不同源），Hub 作为浏览器这一侧的 TLS
// 终结点，把它的 HTTP/SSE 请求通过一条**机器常驻的多路复用隧道**派进机器、再把
// 响应（含流式）原样回传。这条隧道就是 cloudbridge：
//
//	浏览器 ──HTTPS/SSE──▶ Hub（独立源上按根路径反代）──cloudbridge WS──▶ 机器（本机 HTTP server）
//
// 为什么不是 signaling.CallMachineAPI：那条是**单次、15s 超时、响应体封顶**的一来
// 一回，扛不住 SSE / 大包 / 并发流。cloudbridge 在一条 WS 上做 streamID 多路复用，
// 响应分块即时 flush（SSE 就靠这个），是独立的数据面。
//
// ── 接缝（本版只实现 Hub 这一半）──
//
// 机器侧 cloudbridge 客户端在**主仓**（apps/api/internal/hubconn 一侧，opt-in 才起），
// 本版不含它。它按下面的线协议说话即可对接；没有它连上时云空间的 Proxy 诚实返回
// 503（禁静默兜底）。阶段 2 的 WebRTC 直连（浏览器↔机器绕开 Hub，Vantaloom#224）的信令
// 就走这条隧道，Hub 不参与：见本文件末尾 UpgradeSeam 的注释。
//
// ── 线协议（JSON 文本帧，一条 WS 承载多条 stream）──
//
// 机器连上 GET /api/cloudbridge/connect?machineId=<id>（Bearer JWT + 属主 + 已开放），
// Hub 升级 WS 并把这条隧道按 machineID 登记。此后每个浏览器请求 = 一条 stream：
//
//	Hub → 机器:
//	  {"type":"req","stream":"<id>","method":"GET","path":"/v1/...","query":"a=b",
//	   "headers":{"X-Vantaloom-Cloud-Space":["1"],...},"body":"<base64>"}
//	  {"type":"cancel","stream":"<id>"}                      // 浏览器断开，机器应中止
//
//	机器 → Hub:
//	  {"type":"resp","stream":"<id>","status":200,"headers":{...}}   // 响应头（尚无 body）
//	  {"type":"data","stream":"<id>","body":"<base64>"}              // 一块响应体（立即 flush）
//	  {"type":"end","stream":"<id>"}                                 // 响应完成
//	  {"type":"error","stream":"<id>","error":"..."}                 // 机器侧产生响应时出错
//
//	Hub → 机器（流控）:
//	  {"type":"ack","stream":"*","bytes":<n>}   // Hub 至今从这条隧道读到的总字节数（累计）
//	  {"type":"sack","stream":"<id>","bytes":<n>,"frames":<k>}
//	                                            // 这条流至今写给浏览器的响应体字节数 / data 帧数（累计）
//
// 流控：机器到 Hub 这一跳中间隔着 CDN 边缘，边缘收得快、往 Hub 转得慢，机器看不到拥塞，
// 会一口气把几 MB 数据塞进边缘的缓冲——之后任何新请求的响应头都排在它们后面（实测
// 小请求 26~36 秒才拿到头）。所以 Hub 按读到的字节回累计 ack，机器把「已写未确认」
// 限制在一个窗口里，响应头不受窗口限制。老机器不认 ack，忽略即可；机器收到第一个 ack
// 才启用窗口，所以老 Hub 照旧能用。
//
// 逐流流控（sack，Vantaloom#223）：隧道级 ack 按「读到」算，管的是 CDN 边缘那层缓冲；
// 机器改走直连入口后，机器这一段比浏览器那一段快一个数量级，读到的数据堆在这条流的
// 事件缓冲里（满了就整条流报错断掉——大文件下载必断）。所以 Hub 再按「写给浏览器的」
// 字节逐流回 sack，机器给每条流单独一个窗口：慢的那条流只卡它自己，其余流照常。
// Hub 在升级响应头 FeaturesHeader 里声明支持；没声明（老 Hub）机器就不启用逐流窗口。
//
// Hub 在每个请求上注入它为这次会话背书的身份（见 api 侧 cloudspace.go）：
//
//	X-Vantaloom-Cloud-Space: 1            这是一条云空间代理请求
//	X-Vantaloom-Cloud-Space-User: <uid>   被授权的用户
//
// 机器认「这是远程操作者」靠的是请求从隧道进来（主仓给每个隧道请求打 ctx 标记），
// 不靠这些头。权限与在机器上操作一样（用户 2026-10-19 拍板），Hub 不注入权限姿态。
package cloudbridge

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// pongWait 是隧道上多久收不到任何一帧（数据或 pong）就判它死了；测试里会调短。
var pongWait = 60 * time.Second

const (
	writeWait  = 10 * time.Second
	pingPeriod = 30 * time.Second

	// MaxTunnels 是全进程并发隧道上限（新公网暴露面要有硬上限，对标 relay 的
	// maxQUICConnections）。超了拒绝新机器连入。
	MaxTunnels = 512
	// maxStreamsPerTunnel 限制单条隧道上的并发浏览器请求数。
	maxStreamsPerTunnel = 128
	// streamEventBuffer 是单条 stream 的事件缓冲。满了（浏览器收得太慢、拖垮整条
	// 隧道的风险）就**错误掉这一条 stream**——宁可响亮地断一条，也不让一个慢浏览器
	// 把同隧道其它流一起卡死（head-of-line）。
	streamEventBuffer = 256
	// headTimeout 是等机器回第一帧（resp/error）的上限。
	headTimeout = 30 * time.Second
	// MaxRequestBody 是浏览器→机器请求体上限（v1 整体内联，不做分块上传）。
	MaxRequestBody = 16 << 20
	// ackEvery：每从隧道读到这么多字节就回一次累计 ack（机器侧窗口远大于它）。
	ackEvery = 32 << 10
	// streamAckEvery / streamAckFrames：一条流每写给浏览器这么多字节、或这么多帧，就回
	// 一次 sack（机器侧逐流窗口远大于它们）。
	streamAckEvery  = 64 << 10
	streamAckFrames = 32
)

// FeaturesHeader 是隧道升级响应上声明 Hub 支持哪些隧道特性的头（逗号分隔）。
const FeaturesHeader = "X-Vantaloom-Cloudbridge"

// FeatureStreamAck：Hub 按流回 sack（写给浏览器的累计字节），机器可以启用逐流窗口。
const FeatureStreamAck = "stream-ack"

// UpgradeHeader 是接隧道时要带在 WS 升级响应上的头。
func UpgradeHeader() http.Header {
	return http.Header{FeaturesHeader: []string{FeatureStreamAck}}
}

// frame 是隧道上的一帧（两个方向共用）。Body 用 []byte —— Go 的 encoding/json 自动
// base64 编解码。Headers 用 http.Header（map[string][]string），保真。
type frame struct {
	Type    string      `json:"type"`
	Stream  string      `json:"stream"`
	Method  string      `json:"method,omitempty"`
	Path    string      `json:"path,omitempty"`
	Query   string      `json:"query,omitempty"`
	Headers http.Header `json:"headers,omitempty"`
	Status  int         `json:"status,omitempty"`
	Body    []byte      `json:"body,omitempty"`
	Error   string      `json:"error,omitempty"`
	// Bytes 只用于 ack / sack：ack 是 Hub 至今从这条隧道读到的总字节数，sack 是这条流
	// 至今写给浏览器的响应体字节数。
	Bytes int64 `json:"bytes,omitempty"`
	// Frames 只用于 sack：这条流至今写给浏览器的 data 帧数（机器也按帧数设窗口——一小块
	// 一小块写的流字节不多，帧数却能先把事件缓冲占满）。
	Frames int64 `json:"frames,omitempty"`
}

// Registry 按 machineID 持有所有活跃隧道。
type Registry struct {
	mu      sync.RWMutex
	tunnels map[string]*tunnel
}

// NewRegistry 建一个空注册表。
func NewRegistry() *Registry {
	return &Registry{tunnels: make(map[string]*tunnel)}
}

// Count 返回当前活跃隧道数。
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.tunnels)
}

// HasTunnel 报告某台机器当前是否有活跃的 cloudbridge 隧道（= 云空间数据面是否就绪）。
func (r *Registry) HasTunnel(machineID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.tunnels[machineID]
	return ok
}

// ErrNoTunnel 表示目标机器没有活跃的 cloudbridge 隧道（机器侧客户端未连）。
// 云空间反代把它映射成 503（禁静默兜底：机器 cloudbridge 没就绪就明说，不假装能用）。
var ErrNoTunnel = fmt.Errorf("该机器的云空间隧道未连接")

// ErrTunnelFull 表示隧道并发流已达上限。
var ErrTunnelFull = fmt.Errorf("云空间隧道并发已达上限")

// ErrCapacity 表示全进程隧道数已达上限（Attach 时拒绝）。
var ErrCapacity = fmt.Errorf("云空间隧道总数已达上限")

// Attach 接管一条机器连上来的 WS 隧道，阻塞直到隧道关闭（从 HTTP 处理器 goroutine
// 调用）。调用方在调用前必须已完成 JWT + 属主 + 已开放的鉴权。
func (r *Registry) Attach(userID, machineID string, ws *websocket.Conn) error {
	r.mu.Lock()
	if len(r.tunnels) >= MaxTunnels {
		r.mu.Unlock()
		return ErrCapacity
	}
	// 同机器旧隧道先替换掉（重连）。
	if old, ok := r.tunnels[machineID]; ok {
		old.close()
	}
	t := &tunnel{
		ws:        ws,
		userID:    userID,
		machineID: machineID,
		send:      make(chan []byte, 64),
		ackKick:   make(chan struct{}, 1),
		streams:   make(map[string]*stream),
		done:      make(chan struct{}),
	}
	r.tunnels[machineID] = t
	r.mu.Unlock()

	log.Printf("[cloudbridge] machine %s tunnel attached (account %s)", machineID, userID)

	defer func() {
		r.mu.Lock()
		if cur, ok := r.tunnels[machineID]; ok && cur == t {
			delete(r.tunnels, machineID)
		}
		r.mu.Unlock()
		t.close()
		log.Printf("[cloudbridge] machine %s tunnel detached", machineID)
	}()

	go t.writePump()
	t.readPump()
	return nil
}

// DisconnectMachine 强制关闭一台机器的隧道（opt-out / 删除机器 / 管理员停用）。
func (r *Registry) DisconnectMachine(machineID string) {
	r.mu.Lock()
	t, ok := r.tunnels[machineID]
	if ok {
		delete(r.tunnels, machineID)
	}
	r.mu.Unlock()
	if ok {
		t.close()
		log.Printf("[cloudbridge] machine %s tunnel force-closed", machineID)
	}
}

// Proxy 把一个浏览器请求通过目标机器的隧道派进去，并把响应（含流式）写进 w。
//
// 调用方（api/cloudspace_host.go → cloudspace.go）在调用前已：验 cookie 会话、定好机器侧
// 路径（独立源上原样）、剥掉浏览器伪造的 X-Vantaloom-* 头、注入身份头（云空间标记 +
// 用户 + 会话 + 机器）。本函数不做鉴权，只搬运。
//
// 返回非 nil error 表示在**写出任何响应之前**就失败了（无隧道/满/机器出错），调用方据此
// 回一个干净的状态页；返回 nil 表示响应已经（至少部分）写给浏览器了。
func (r *Registry) Proxy(w http.ResponseWriter, req *http.Request, machineID, targetPath string) error {
	r.mu.RLock()
	t := r.tunnels[machineID]
	r.mu.RUnlock()
	if t == nil {
		return ErrNoTunnel
	}
	return t.proxy(w, req, targetPath)
}

// ── 隧道 ──

type tunnel struct {
	ws        *websocket.Conn
	userID    string
	machineID string
	send      chan []byte
	mu        sync.Mutex
	streams   map[string]*stream
	seq       uint64
	done      chan struct{}
	closeOnce sync.Once

	// recvBytes 是至今从隧道读到的总字节数（readPump 写，writePump 读着回 ack）。
	// ackKick 合并通知：读循环绝不为回 ack 阻塞，最后一个 ack 也绝不会丢。
	recvBytes atomic.Int64
	ackKick   chan struct{}
}

type stream struct {
	id        string
	events    chan *frame
	aborted   chan struct{}
	abortOnce sync.Once
	abortMsg  string
}

func (st *stream) abort(msg string) {
	st.abortOnce.Do(func() {
		st.abortMsg = msg
		close(st.aborted)
	})
}

func (t *tunnel) close() {
	t.closeOnce.Do(func() {
		close(t.done)
		t.ws.Close()
	})
}

// enqueue 把一帧排进写队列；隧道已关或队列满（10s 都写不出去）返回 false。
func (t *tunnel) enqueue(f *frame) bool {
	b, err := json.Marshal(f)
	if err != nil {
		return false
	}
	select {
	case t.send <- b:
		return true
	case <-t.done:
		return false
	case <-time.After(writeWait):
		return false
	}
}

func (t *tunnel) registerStream() (*stream, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.streams) >= maxStreamsPerTunnel {
		return nil, ErrTunnelFull
	}
	t.seq++
	st := &stream{
		id:      fmt.Sprintf("s%d", t.seq),
		events:  make(chan *frame, streamEventBuffer),
		aborted: make(chan struct{}),
	}
	t.streams[st.id] = st
	return st, nil
}

func (t *tunnel) unregisterStream(id string) {
	t.mu.Lock()
	delete(t.streams, id)
	t.mu.Unlock()
}

func (t *tunnel) lookupStream(id string) *stream {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.streams[id]
}

func (t *tunnel) proxy(w http.ResponseWriter, req *http.Request, targetPath string) error {
	st, err := t.registerStream()
	if err != nil {
		return err
	}
	defer t.unregisterStream(st.id)

	// 读请求体（有界内联；v1 不做分块上传）。
	var body []byte
	if req.Body != nil {
		body, err = io.ReadAll(io.LimitReader(req.Body, MaxRequestBody+1))
		if err != nil {
			return fmt.Errorf("读取请求体失败: %w", err)
		}
		if len(body) > MaxRequestBody {
			return fmt.Errorf("请求体超过 %d 字节上限", MaxRequestBody)
		}
	}

	if !t.enqueue(&frame{
		Type:    "req",
		Stream:  st.id,
		Method:  req.Method,
		Path:    targetPath,
		Query:   req.URL.RawQuery,
		Headers: req.Header,
		Body:    body,
	}) {
		return ErrNoTunnel
	}

	ctx := req.Context()
	headSent := false
	var flusher http.Flusher
	if f, ok := w.(http.Flusher); ok {
		flusher = f
	}

	headTimer := time.NewTimer(headTimeout)
	defer headTimer.Stop()
	// delivered / sacked：这条流写给浏览器的响应体字节数（帧数），与上次 sack 报到哪儿了。
	var delivered, sacked, deliveredFrames, sackedFrames int64

	for {
		select {
		case <-ctx.Done():
			// 浏览器走了：让机器中止这条 stream。
			t.enqueue(&frame{Type: "cancel", Stream: st.id})
			if !headSent {
				return ctx.Err()
			}
			return nil
		case <-t.done:
			if !headSent {
				return ErrNoTunnel
			}
			cutResponse(st.id, "隧道断开")
		case <-st.aborted:
			if !headSent {
				return fmt.Errorf("云空间隧道流中断: %s", st.abortMsg)
			}
			cutResponse(st.id, st.abortMsg)
		case <-headTimer.C:
			if !headSent {
				t.enqueue(&frame{Type: "cancel", Stream: st.id})
				return fmt.Errorf("等待机器响应超时")
			}
			// 头已发，后续分块没有独立超时上限（SSE 可以长时间无数据）；靠 ctx/done 收尾。
		case f := <-st.events:
			switch f.Type {
			case "resp":
				if headSent {
					continue
				}
				writeProxyHead(w, f)
				headSent = true
				if flusher != nil {
					flusher.Flush()
				}
			case "data":
				if !headSent {
					// 协议违例：data 先于 resp。当作错误。
					return fmt.Errorf("机器先发了响应体却没有响应头")
				}
				if len(f.Body) > 0 {
					if _, werr := w.Write(f.Body); werr != nil {
						t.enqueue(&frame{Type: "cancel", Stream: st.id})
						return nil // 浏览器写失败 = 它走了
					}
					if flusher != nil {
						flusher.Flush()
					}
					delivered += int64(len(f.Body))
					deliveredFrames++
					if delivered-sacked >= streamAckEvery || deliveredFrames-sackedFrames >= streamAckFrames {
						sacked, sackedFrames = delivered, deliveredFrames
						t.enqueue(&frame{Type: "sack", Stream: st.id, Bytes: delivered, Frames: deliveredFrames})
					}
				}
			case "end":
				return nil
			case "error":
				if !headSent {
					return fmt.Errorf("机器返回错误: %s", f.Error)
				}
				cutResponse(st.id, "机器报错: "+f.Error)
			}
		}
	}
}

// cutResponse 中止一条已经开始往浏览器写的响应（隧道断了 / 这条流背压溢出 / 机器中途
// 报错）。不能正常收尾：响应头里没有长度（逐跳头剥掉了），正常收尾就是一个完整的 chunked
// 结尾——浏览器会把半截文件当成完整的收下（#223 实测：12MB 的下载 416KB 就「成功」了）。
// 中止连接，浏览器才知道这次下载失败了。net/http 认得 ErrAbortHandler，不打堆栈。
func cutResponse(stream, reason string) {
	log.Printf("[cloudbridge] stream %s cut mid-response: %s", stream, reason)
	panic(http.ErrAbortHandler)
}

// writeProxyHead 把机器回的响应头与状态写给浏览器。去掉逐跳头与 Hub 预置的
// Content-Type（ServeHTTP 给所有响应预置了 application/json，这里必须让位给机器的真实类型）。
func writeProxyHead(w http.ResponseWriter, f *frame) {
	h := w.Header()
	h.Del("Content-Type")
	for k, vs := range f.Headers {
		// 机器不许往浏览器上种 cookie：独立源与 Hub 控制台同站，机器回的 Set-Cookie
		// 可以写到父域、落到控制台上（会话 cookie 由 Hub 自己管）。
		// 跨域头也不转：独立源上的页面只跟自己同源说话，用不着 CORS；机器对回环来源的
		// 回显到了独立源上只会多开一扇门。
		if isHopByHop(k) || http.CanonicalHeaderKey(k) == "Set-Cookie" || isSharedCacheHeader(k) || isCORSHeader(k) {
			continue
		}
		h.Del(k)
		for _, v := range vs {
			h.Add(k, v)
		}
	}
	// 只许浏览器自己缓存：这里的每个响应都属于一个登录会话，而隧道前面的 CDN 按扩展名
	// 缓存静态类型、缓存键不含 cookie——机器上的私人文件（图片 / PDF）一旦被边缘缓存，
	// 任何人拿着 URL、不带 cookie 也能取走。
	h.Set("Cache-Control", privateCacheControl(h.Values("Cache-Control")))
	// 云空间是私下入口，不该被搜索引擎收录。
	if h.Get("X-Robots-Tag") == "" {
		h.Set("X-Robots-Tag", "noindex")
	}
	status := f.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
}

// isSharedCacheHeader 报告 k 是不是只给共享缓存（CDN）看的缓存指令——它们会越过
// Cache-Control 的 private 让边缘照样缓存，机器回的一律不转。
func isSharedCacheHeader(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Cdn-Cache-Control", "Cloudflare-Cdn-Cache-Control", "Surrogate-Control":
		return true
	}
	return false
}

// privateCacheControl 把机器回的 Cache-Control 收成「只许浏览器缓存」：去掉 public 与
// 只对共享缓存生效的指令，补上 private；其余（max-age / no-store / immutable…）原样保留，
// 浏览器侧的缓存行为不变。
func privateCacheControl(values []string) string {
	out := []string{"private"}
	for _, v := range values {
		for _, d := range strings.Split(v, ",") {
			d = strings.TrimSpace(d)
			name := strings.ToLower(d)
			if i := strings.IndexByte(name, '='); i >= 0 {
				name = strings.TrimSpace(name[:i])
			}
			switch name {
			case "", "public", "private", "s-maxage", "proxy-revalidate":
				continue
			}
			out = append(out, d)
		}
	}
	return strings.Join(out, ", ")
}

// isCORSHeader 报告 k 是不是 CORS 响应头（Access-Control-*）。
func isCORSHeader(k string) bool {
	return strings.HasPrefix(http.CanonicalHeaderKey(k), "Access-Control-")
}

func isHopByHop(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length":
		return true
	}
	return false
}

func (t *tunnel) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		t.ws.Close()
	}()
	for {
		select {
		case <-t.done:
			return
		case b, ok := <-t.send:
			if !ok {
				return
			}
			t.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := t.ws.WriteMessage(websocket.TextMessage, b); err != nil {
				return
			}
		case <-t.ackKick:
			b, _ := json.Marshal(&frame{Type: "ack", Stream: "*", Bytes: t.recvBytes.Load()})
			t.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := t.ws.WriteMessage(websocket.TextMessage, b); err != nil {
				return
			}
		case <-ticker.C:
			t.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := t.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (t *tunnel) readPump() {
	defer t.close()
	t.ws.SetReadLimit(MaxRequestBody + (1 << 20))
	t.ws.SetReadDeadline(time.Now().Add(pongWait))
	t.ws.SetPongHandler(func(string) error {
		t.ws.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	var ackedAt int64
	for {
		_, msg, err := t.ws.ReadMessage()
		if err != nil {
			return
		}
		if total := t.recvBytes.Add(int64(len(msg))); total-ackedAt >= ackEvery {
			ackedAt = total
			select {
			case t.ackKick <- struct{}{}:
			default: // 已经有一个在排：它发出时取的是最新的累计数
			}
		}
		// 收到任何一帧都说明隧道活着。只在 pong 时续期是错的：隧道满载时，机器回的 pong
		// 排在几 MB 响应数据后面，晚于 pongWait 才到——数据明明在流，隧道却被判死、
		// 强行断开（实测满载下约每 60 秒断一次，在途的响应全被截断）。
		t.ws.SetReadDeadline(time.Now().Add(pongWait))
		var f frame
		if err := json.Unmarshal(msg, &f); err != nil {
			continue
		}
		st := t.lookupStream(f.Stream)
		if st == nil {
			continue // stream 已结束/未知，丢弃
		}
		select {
		case <-st.aborted:
			continue
		default:
		}
		// 非阻塞投递：满了就错误掉这一条 stream（不卡整条隧道），并让机器中止它。
		fcopy := f
		select {
		case st.events <- &fcopy:
		default:
			st.abort("浏览器消费过慢，背压溢出")
			t.enqueue(&frame{Type: "cancel", Stream: st.id})
		}
	}
}

// UpgradeSeam 原是阶段 2（WebRTC 直连升级）的挂载点占位。
//
// 阶段 2 已在机器侧实现（Vantaloom#224），而且**没有用到这里**：信令不经 Hub 的 signaling，
// 而是走中继本身——浏览器把 offer 作为一条普通的云空间请求经本包的隧道发到机器
// （/v1/cloud-space/rtc/offer），机器回 answer。准入因此天然由 Hub 的会话 cookie 背书，
// Hub 不需要撮合 SDP / ICE，也不需要每会话能力令牌；会话被吊销时，浏览器经中继的续命请求
// 过不了 Hub，机器宽限期后关掉直连。中继模式仍是地板：直连不通或断开就回到这里。
// 类型留着只为不动外部引用。
type UpgradeSeam struct{}
