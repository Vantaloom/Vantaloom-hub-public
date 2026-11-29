package relay

// 中继服务器核心：QUIC 监听 + accept 循环 + 流分发。
//
// 中继是 TURN 式密文包转发器，内置进 Hub 主进程（main.go 起一个 goroutine
// 调 Start）。只转字节不做 mTLS：A↔B 的 mTLS 在中继拼出的字节流上跑。
// 阶段 1 不需要信令交换——电路建立全在本协议内完成（HELLO/OPEN/ACCEPT）。
//
// 监听地址来自环境变量 LOOM_RELAY_QUIC_ADDR（如 ":7343"）。ALPN 用
// "loom-relay/1" 与 loomnet 的直连 ALPN("loom/1") 区分。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	quic "github.com/quic-go/quic-go"
	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/netstats"
)

// relayALPN 是中继 QUIC 监听的 ALPN，与 loomnet 直连的 "loom/1" 区分。
const relayALPN = "loom-relay/1"

// Server 是内置中继服务器。一台 Hub 进程最多一个实例。
type Server struct {
	quicAddr string // 监听地址，如 ":7343"

	listener *quic.Listener
	udpConn  *net.UDPConn
	// cancel 在 Start 派生（WithCancel），Close 时先 cancel 让 acceptLoop 的
	// Accept(ctx) 立即返回，而不是 listener 关闭后空转重试刷日志（M4 review）。
	cancel context.CancelFunc

	mu          sync.RWMutex
	controls    map[string]*controlConn   // machineId → 控制连接
	connMachine map[*quic.Conn]string     // QUIC 连接 → machineId 反查（WSS 模式不用）
	pending     map[string]pendingCircuit // circuitId → 等 B 的 ACCEPT 流 + A 的 userID
	// rendezvous 是**匿名会合**登记表：会合键 → 控制连接。临时连接（tempconn）
	// 场景下双方都可能没有 Hub 账号，拿不到 JWT 就登记不进 controls，于是被控端
	// 一旦在 NAT 后面就彻底不可达。会合键是连接码里那把持久密钥的哈希——中继
	// 只做配对，看不到密钥本身，也就无法冒充任何一方。与 controls 分表存放：
	// 两种寻址的信任模型完全不同，混在一张表里迟早会误把匿名连接当账号成员。
	rendezvous map[string]*controlConn

	// spki 是本进程启动时生成的中继自签证书公钥的 SPKI 指纹（hex sha256）。
	// /api/overlay/config 把它下发给客户端用于钉扎中继 QUIC 连接的 TLS（防
	// on-path 伪装中继窃取 HELLO/OPEN 中的用户 Hub JWT，S2 review 2026-08-14）。
	// Start 成功后才非空；未启用/启动失败时为空（客户端据此不钉扎，向后兼容）。
	spki string
	// cert 是同一把自签证书：直连 WSS（wss_direct.go）复用它，客户端用同一个
	// SPKI 指纹钉扎两条传输。
	cert tls.Certificate
	// wssDirectAddr 是直连 WSS 中继的公网坐标（监听起来之后才非空）。
	wssDirectAddr    string
	directBoundAddr  string
	directListenSpec string
	directHTTP       *http.Server
	// directExtra 是直连监听上额外挂的路由（SetDirectHandler，官方渠道网关）。
	directExtra map[string]http.Handler
	// keyFile 是中继私钥落盘的位置（SetKeyFile，relay_key.go）；空 = 每次启动临时生成。
	keyFile string

	// running 仅在 QUIC 监听真正就绪后为 true（Close 后复位）。
	// /api/overlay/config 据此决定是否下发中继坐标——启动失败却照发坐标，
	// 客户端会去连一个没人监听的端口且无从得知原因（禁静默兜底）。
	running bool

	// activeConns 是当前存活的 QUIC 连接数（含尚未 HELLO 的），用于并发
	// 连接上限；原子计数，不进 s.mu（accept 热路径不该抢锁）。
	activeConns atomic.Int64

	// ownsMachine 校验 HELLO 自报的 machineID 是否真属于 JWT 认证的账号，
	// 与信令层 SetMachineAuthorizer 同一不变量（loomnet §2.3/§5）。缺了它，
	// 同账号内任一客户端都能用别人的 machineID 登记控制连接，把真机的连接
	// 顶掉并截走发往它的 INCOMING。nil（单测未接 store）时只强制账号。
	ownsMachine func(userID, machineID string) bool

	// isolated 见 SetIsolationLookup。
	isolated func(machineID string) bool

	// onBytes / onCircuit 供上层统计中继实时速率、月度流量与电路成败归因（可选）。
	onBytes   func(userID string, bytesDelta int64)
	onCircuit func(userID, machineID string, ok bool, reason string)
	stats     *netstats.Tracker

	closeOnce sync.Once
}

// SetTrafficObserver 注册中继流量与电路事件观察回调（并发安全，nil 关闭）。
func (s *Server) SetTrafficObserver(
	onBytes func(userID string, bytesDelta int64),
	onCircuit func(userID, machineID string, ok bool, reason string),
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onBytes = onBytes
	s.onCircuit = onCircuit
}

// SetMachineAuthorizer 安装 machineID 归属校验回调（生产接 store）。
// 传 nil 关闭逐机器归属校验（JWT/账号边界仍然强制）。
func (s *Server) SetMachineAuthorizer(fn func(userID, machineID string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ownsMachine = fn
}

// SetIsolationLookup 安装「这台机器是否处于隔离状态」的查询（机器隔离，2026-10）。
// 隔离机器不能经中继向账号里的别的机器开电路；别的机器向它开电路不受影响。
// nil = 不限制（单测 / 未接 store）。
func (s *Server) SetIsolationLookup(fn func(machineID string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isolated = fn
}

// callerIsolated 报告发起 OPEN 的机器是否处于隔离状态。
func (s *Server) callerIsolated(machineID string) bool {
	if machineID == "" {
		return false
	}
	s.mu.RLock()
	fn := s.isolated
	s.mu.RUnlock()
	return fn != nil && fn(machineID)
}

// machineAuthorized 报告 machineID 是否可由该账号登记（未接授权器 = 只认账号）。
func (s *Server) machineAuthorized(userID, machineID string) bool {
	s.mu.RLock()
	fn := s.ownsMachine
	s.mu.RUnlock()
	return fn == nil || fn(userID, machineID)
}

// NewServer 创建中继服务器。quicAddr 为空时 Start 直接返回 nil（中继未启用）。
func NewServer(quicAddr string) *Server {
	return &Server{
		quicAddr:    quicAddr,
		controls:    make(map[string]*controlConn),
		connMachine: make(map[*quic.Conn]string),
		pending:     make(map[string]pendingCircuit),
		rendezvous:  make(map[string]*controlConn),
	}
}

// Start 绑定 UDP、启动 QUIC 监听并跑 accept 循环。非阻塞：accept 循环在
// 后台 goroutine 中跑。通常由 main.go 调用，Close 由 defer 触发。
func (s *Server) Start(ctx context.Context) error {
	if s.quicAddr == "" {
		return nil // 中继未启用
	}
	// 派生自己的 cancel：Close 时先 cancel（而非取消外部 ctx——它可能属于
	// 整个进程生命周期），acceptLoop 的 Accept(ctx) 随即返回（M4 review）。
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	udpAddr, err := net.ResolveUDPAddr("udp", s.quicAddr)
	if err != nil {
		return fmt.Errorf("解析中继地址 %q: %w", s.quicAddr, err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("绑定 UDP %s: %w", s.quicAddr, err)
	}
	s.udpConn = udpConn

	// 中继不要求客户端 mTLS（中继只转字节）；自签证书即可。客户端通过
	// ALPN 识别中继，并在其上跑 A↔B 的 mTLS。指纹随证书一并生成，供
	// /api/overlay/config 下发给客户端做 TLS 钉扎（S2 review 2026-08-14）。
	if _, err := s.EnsureCertificate(); err != nil {
		udpConn.Close()
		return fmt.Errorf("生成中继 TLS 证书: %w", err)
	}
	s.mu.RLock()
	cert := s.cert
	s.mu.RUnlock()
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{relayALPN},
		MinVersion:   tls.VersionTLS13,
		ClientAuth:   tls.NoClientCert,
	}

	// 端口复用：stunAwareConn 拦截 STUN 包直接回写响应，QUIC 包透传给
	// quic.Listen。这样 UDP 50051 同时跑中继 QUIC + STUN binding。
	// 显式设置 MaxIdleTimeout + KeepAlivePeriod：默认 &quic.Config{} 不发
	// keepalive，长时间空闲的控制连接会被 QUIC idle timeout 关闭，导致 B
	// 侧掉线后无法接收 INCOMING。服务端也发 PING 保持连接活跃。
	listener, err := quic.Listen(&stunAwareConn{PacketConn: udpConn}, tlsConf, &quic.Config{
		MaxIdleTimeout:       60 * time.Second,
		KeepAlivePeriod:      20 * time.Second,
		HandshakeIdleTimeout: 10 * time.Second,
		// 单连接并发流上限交给 QUIC 层背压，应用层不必逐流计数。
		MaxIncomingStreams: maxStreamsPerConnection,
	})
	if err != nil {
		udpConn.Close()
		return fmt.Errorf("QUIC 监听 %s: %w", s.quicAddr, err)
	}
	s.listener = listener
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	log.Printf("[relay] QUIC 监听就绪 %s", s.quicAddr)

	go s.acceptLoop(ctx)
	return nil
}

// acceptLoop 持续接受 QUIC 连接，每条连接交给 handleConn。
// 临时错误（如 too many open files）不退出循环，短睡后重试——否则一次
// 临时错误就永久杀死 relay，所有机器都无法重连。
func (s *Server) acceptLoop(ctx context.Context) {
	for {
		conn, err := s.listener.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("[relay] accept 连接失败: %v", err)
			// 临时错误：短睡后重试，不退出循环
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		// 并发连接上限：握手完成但迟迟不 HELLO 的连接同样占内存，超限即拒。
		if n := s.activeConns.Add(1); n > maxQUICConnections {
			s.activeConns.Add(-1)
			log.Printf("[relay] 并发连接达上限 %d，拒绝新连接", maxQUICConnections)
			s.recordAnomaly(netstats.ChanRelayQUIC, "net_relay_capacity", connHost(conn.RemoteAddr().String()), "QUIC 并发连接达到上限")
			_ = conn.CloseWithError(quic.ApplicationErrorCode(1), "relay at capacity")
			continue
		}
		go s.handleConn(ctx, conn)
	}
}

// handleConn 处理一条 QUIC 连接上的所有流。第一条流必须是 HELLO（控制流），
// 登记后该连接后续流为 OPEN/ACCEPT（电路流）。
func (s *Server) handleConn(ctx context.Context, conn *quic.Conn) {
	// 显式关闭 QUIC 连接，释放 quic-go 内部 connection ID 路由状态。
	// 不关闭会导致半死连接积累，长时间运行后新连接的 Initial 包被丢弃。
	defer func() {
		s.activeConns.Add(-1)
		_ = conn.CloseWithError(quic.ApplicationErrorCode(0), "done")
	}()
	for {
		stream, err := conn.AcceptStream(ctx)
		if err != nil {
			// 连接关闭：清理该连接的控制登记
			if mid, ok := s.machineByConn(conn); ok {
				if cc, ok2 := s.lookupControl(mid); ok2 && cc.conn == conn {
					s.unregisterControl(mid, cc)
					log.Printf("[relay] 控制连接断开 machineId=%s", mid)
				}
			}
			return
		}
		go s.handleStream(conn, stream)
	}
}

// handleStream 处理单条流：读首帧，按 type 分发。
func (s *Server) handleStream(conn *quic.Conn, stream *quic.Stream) {
	r := bufio.NewReader(stream)
	msg, err := decodeFrame(r)
	if err != nil {
		// 空流（对端开了流就关）→ 静默关闭
		_ = stream.Close()
		return
	}

	qs := &quicStream{stream}
	switch msg.Type {
	case MsgHello:
		s.handleHello(conn, qs, conn.RemoteAddr().String(), msg)
	case MsgOpen:
		// 本函数只服务 QUIC 路径（handleConn 调用，conn 恒非空），以连接反查
		// 为权威，绝不信任帧里的 from——同账号内可伪造，B 侧会拿伪造的 fromID
		// 去查 Directory 指纹做 mTLS pin（M1 review 2026-08-13）。WSS 路径的
		// from 处理在 HandleWebSocket 里另做。
		fromMachine, _ := s.machineByConn(conn)
		s.openCircuit(qs, msg, fromMachine, qs.Done())
	case MsgAccept:
		s.acceptCircuit(qs, msg)
	default:
		log.Printf("[relay] 未知消息类型 %q", msg.Type)
		_ = stream.Close()
	}
}

// handleHello 处理控制连接登记：校验 jwt → userID，登记控制流，回 HELLO-OK
// 带反射地址；校验失败回 HELLO-ERR 并关闭流。conn 在 WSS 模式下为 nil
//（WSS 没有 QUIC 连接，不做 connMachine 反查登记）。
func (s *Server) handleHello(conn *quic.Conn, stream relayStream, observed string, msg Message) {
	if msg.Rendezvous != "" {
		s.handleRendezvousHello(conn, stream, observed, msg)
		return
	}
	// ⚠️ 「没带令牌」与「令牌坏了」必须是两句话。它们在这里曾经共用
	// 「无效或过期的令牌」，而客户端把这句原样打进日志——于是排查的人（和 agent）
	// 一路去查令牌有效期，查到的永远是「还有好几天才过期」，真正的原因
	// （帧体里压根是空串）没有任何一处提到过。一句措辞把诊断带偏一整年。
	if strings.TrimSpace(msg.JWT) == "" {
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "HELLO 未携带令牌（不是令牌过期：帧体 jwt 字段为空，且升级时也没有可用的 Authorization 头）"})
		_ = stream.Close()
		return
	}
	claims, err := auth.ValidateToken(msg.JWT)
	if err != nil || claims.UserID == "" {
		s.recordAnomaly(streamChannelID(stream), "net_relay_invalid_token", connHost(observed), "中继 HELLO 令牌无效或已吊销")
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "无效或过期的令牌"})
		_ = stream.Close()
		return
	}
	if msg.MachineID == "" {
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "缺少 machineId"})
		_ = stream.Close()
		return
	}
	// machineID 自报，必须绑定到 JWT 认证的账号：否则同账号内可冒用他机
	// machineID 顶掉真机的控制连接并截走其 INCOMING（与信令层同一不变量）。
	if !s.machineAuthorized(claims.UserID, msg.MachineID) {
		s.recordAnomaly(streamChannelID(stream), "net_relay_unauthorized_machine", connHost(observed), "中继 HELLO 尝试登记非本人名下 machineId="+msg.MachineID)
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "machineId 不属于该账号"})
		_ = stream.Close()
		return
	}
	// 机器令牌只能以它自己那台机器的身份登记。
	if claims.MachineID != "" && claims.MachineID != msg.MachineID {
		s.recordAnomaly(streamChannelID(stream), "net_relay_token_mismatch", connHost(observed), "机器令牌与申报 machineId 不符")
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "机器令牌与 machineId 不符"})
		_ = stream.Close()
		return
	}

	cc := &controlConn{
		userID:    claims.UserID,
		machineID: msg.MachineID,
		stream:    stream,
		conn:      conn,
		writeBuf:  bufio.NewWriter(stream),
	}

	s.mu.Lock()
	s.registerControl(cc)
	s.mu.Unlock()

	if err := encodeFrame(stream, Message{
		Type:         MsgHelloOK,
		ObservedAddr: observed,
	}); err != nil {
		log.Printf("[relay] 写 HELLO-OK 失败: %v", err)
		s.unregisterControl(msg.MachineID, cc)
		_ = stream.Close()
		return
	}
	log.Printf("[relay] 控制连接登记 machineId=%s user=%s observed=%s", msg.MachineID, claims.UserID, observed)

	// 控制流保持打开：后续 INCOMING 通过 writeBuf 推送。阻塞读直到流关闭
	// （客户端不发后续帧；这里 drain 以便对端关闭时及时感知并清理登记）。
	buf := make([]byte, 64)
	for {
		if _, err := stream.Read(buf); err != nil {
			break
		}
	}
	s.unregisterControl(msg.MachineID, cc)
	log.Printf("[relay] 控制流关闭 machineId=%s", msg.MachineID)
}

// handleRendezvousHello 处理**匿名会合**登记：不校验 JWT（临时连接的前提就是
// 双方可能都没有账号），只用会合键占一个位子等待呼入。会合键是连接码里持久密钥
// 的哈希，算得出它就等于握着连接码；真正挡住冒名的是两端 mTLS 的指纹钉扎，中继
// 这一层只负责把两条流对拼起来。
func (s *Server) handleRendezvousHello(conn *quic.Conn, stream relayStream, observed string, msg Message) {
	key := msg.Rendezvous
	if len(key) > maxRendezvousKeyLen {
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "会合键过长"})
		_ = stream.Close()
		return
	}

	cc := &controlConn{
		machineID: "",
		stream:    stream,
		conn:      conn,
		writeBuf:  bufio.NewWriter(stream),
	}

	s.mu.Lock()
	ok := s.registerRendezvous(key, cc)
	s.mu.Unlock()
	if !ok {
		_ = encodeFrame(stream, Message{Type: MsgHelloErr, Reason: "中继繁忙：会合登记已达上限"})
		_ = stream.Close()
		return
	}

	if err := encodeFrame(stream, Message{Type: MsgHelloOK, ObservedAddr: observed}); err != nil {
		log.Printf("[relay] 写会合 HELLO-OK 失败: %v", err)
		s.unregisterRendezvous(key, cc)
		_ = stream.Close()
		return
	}
	log.Printf("[relay] 会合登记 rz=%s observed=%s", shortKey(key), observed)

	// 控制流保持打开：后续 INCOMING 经 writeBuf 推送。阻塞读直到流关闭。
	buf := make([]byte, 64)
	for {
		if _, err := stream.Read(buf); err != nil {
			break
		}
	}
	s.unregisterRendezvous(key, cc)
	log.Printf("[relay] 会合控制流关闭 rz=%s", shortKey(key))
}

// maxRendezvousKeyLen 是会合键的长度上限。键是 sha256 的 base64url（43 字符），
// 留足余量即可——不设顶等于允许用超长键把登记表撑大。
const maxRendezvousKeyLen = 128

// ── WebSocket(WSS)端点 ──
//
// WSS 是 QUIC 不可达时的 TCP 回退路径（经 Cloudflare Tunnel）。每个
// WebSocket 连接 = 一条 relay 流（对应 QUIC 模式的一个 stream）：
//   - 控制流 = 一个持久 WebSocket（HELLO 后保持，读 INCOMING）
//   - 电路流 = 每条电路新开一个 WebSocket（首帧发 OPEN 或 ACCEPT）
//
// WSS 模式下没有 quic.Conn，所以 OPEN 帧需自带 from 字段（客户端的
// machineId），服务端 openCircuit 优先从 msg.From 取。

// quicStream 把 *quic.Stream 适配为 relayStream，补一个 Done() 方法。
type quicStream struct {
	*quic.Stream
}

// Done 返回 QUIC 流关闭时被关闭的 channel。注意 quic-go 的 Stream.Context()
// 只在流被 CancelRead/CancelWrite 或连接关闭时完成——对端正常 Close（FIN）
// 不会触发，因此 A 提前放弃 OPEN 时 openCircuit 会等满 acceptWaitTimeout
//（M3 review 2026-08-13，已知行为）。
func (q *quicStream) Done() <-chan struct{} {
	return q.Context().Done()
}

// wssAllowedOrigins 是 WSS 端点允许的浏览器 Origin（环境变量
// LOOM_RELAY_ALLOWED_ORIGINS，逗号分隔，如 "https://vanta.wcpe.top"）。
// 空 = 只允许非浏览器客户端（vantaloom runtime 的 Go WebSocket 客户端默认
// 不发送 Origin 头）。浏览器跨站 WebSocket 不遵守 CORS/同源策略，CheckOrigin
// 是唯一防线——2026-08-11 review P3。
var wssAllowedOrigins = loadWSSAllowedOrigins()

func loadWSSAllowedOrigins() map[string]bool {
	out := map[string]bool{}
	for _, item := range strings.Split(os.Getenv("LOOM_RELAY_ALLOWED_ORIGINS"), ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

// wssUpgrader 是 WSS 端点的 WebSocket 升级器。
var wssUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			// 非浏览器客户端（Go websocket.Dialer 默认不发送 Origin）
			return true
		}
		if wssAllowedOrigins[origin] {
			return true
		}
		return isDynamicOriginAllowed(origin)
	},
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// HandleWebSocket 处理 WSS 中继连接。从 Authorization header 或 query
// param `jwt` 取 JWT 做升级认证，升级后读首帧（NDJSON）按 type 分发到
// handleHello / openCircuit / acceptCircuit。
func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 鉴权：账号连接凭 JWT；匿名会合连接凭 rz 查询参数（临时连接场景下双方
	// 都可能没有账号）。会合连接进不了 controls，只能按会合键配对——它能做的
	// 事情与 QUIC 路径上任何一个匿名连接完全相同，容量另有上限约束。
	rz := strings.TrimSpace(r.URL.Query().Get("rz"))
	// headerTok 是**升级这一跳已经校验过**的令牌。它必须留到分发那一步：
	// handleHello/openCircuit/acceptCircuit 是两条传输共用的，只认帧里的
	// msg.JWT。这里校验完就丢掉 claims，等于把 WSS 这条路的身份凭据扔了——
	// 客户端若（合理地）认为「header 里给过了就不必再给一遍」，帧里就是空串，
	// handleHello 拿空串去 ValidateToken，回一句「无效或过期的令牌」。
	// 令牌是好的，只是从来没送到校验它的那行代码面前。
	// 2026-09-16 实锤：账号态 WSS 中继自 0.15.37 起从未登记成功过一次，
	// 而用户与 agent 都被这句理由带去查令牌有效期（查出来永远是「没过期」）。
	var headerTok string
	if rz == "" {
		headerTok = wssBearerToken(r)
		if headerTok == "" {
			s.recordAnomaly(wssReqChannelID(r), "net_relay_missing_token", connHost(r.RemoteAddr), "WSS 中继升级未携带令牌")
			http.Error(w, `{"error":"缺少令牌"}`, http.StatusUnauthorized)
			return
		}
		if _, err := auth.ValidateToken(headerTok); err != nil {
			s.recordAnomaly(wssReqChannelID(r), "net_relay_invalid_token", connHost(r.RemoteAddr), "WSS 中继升级携带无效或已吊销令牌")
			http.Error(w, `{"error":"无效或过期的令牌"}`, http.StatusUnauthorized)
			return
		}
	} else if len(rz) > maxRendezvousKeyLen {
		http.Error(w, `{"error":"会合键过长"}`, http.StatusBadRequest)
		return
	}

	ws, err := wssUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[relay] WSS 升级失败: %v", err)
		return
	}

	// 读首帧（NDJSON）：一条 WebSocket 消息 = 一帧
	_, data, err := ws.ReadMessage()
	if err != nil {
		log.Printf("[relay] WSS 读首帧失败: %v", err)
		_ = ws.Close()
		return
	}
	msg, err := decodeFrame(bufio.NewReader(bytes.NewReader(data)))
	if err != nil {
		log.Printf("[relay] WSS 解析首帧失败: %v", err)
		_ = ws.Close()
		return
	}

	// 帧里没带令牌就用升级时那个（已校验）。**只补不覆盖**：帧里自带的一律
	// 优先，这样「帧体才是权威」这条不变量不动，老客户端（帧里带）与新客户端
	// （两处都带）行为完全一致，而「只在 header 带」的那一类不再被误判成过期。
	// 会合连接（rz≠""）没有 headerTok，天然走不到这里。
	if msg.JWT == "" && headerTok != "" {
		msg.JWT = headerTok
	}

	stream := newWSStream(ws)
	stream.direct = isDirectWSSRequest(r)
	observed := r.RemoteAddr

	switch msg.Type {
	case MsgHello:
		s.handleHello(nil, stream, observed, msg)
	case MsgOpen:
		// WSS 模式从 OPEN 帧的 from 字段取 A 的 machineId
		s.openCircuit(stream, msg, msg.From, stream.Done())
	case MsgAccept:
		s.acceptCircuit(stream, msg)
	default:
		log.Printf("[relay] WSS 未知消息类型 %q", msg.Type)
		_ = stream.Close()
	}
}

// wssBearerToken 从 Authorization header 或 query param `jwt` 提取 JWT。
func wssBearerToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		parts := strings.SplitN(h, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
	}
	return r.URL.Query().Get("jwt")
}

// wsStream 把 gorilla/websocket 连接包装成 relayStream。Write 发 BinaryMessage
// （字节管道数据），WriteText 发 TextMessage（NDJSON 控制帧，由 encodeFrame 通过
// textFrameWriter 接口自动选择）。Read 跨消息边界连续返回字节。后台 readLoop
// 持续读消息并投放 rdCh，使 Done() 能在连接断开时及时触发（无需调用方
// 主动 Read）。
type wsStream struct {
	ws      *websocket.Conn
	direct  bool
	done    chan struct{}
	once    sync.Once
	writeMu sync.Mutex // gorilla/websocket 只允许一个并发 writer

	rdCh  chan []byte // readLoop 投放消息数据
	rdBuf []byte      // 当前消息的未读字节
}

// ⚠️ 这里**故意不设读超时**。客户端自 0.17.4 起每 30 秒发一个 WebSocket ping
// （gorilla 默认自动回 pong，所以服务端不需要额外做什么），据此可以想到「加个
// 读超时就能回收死连接」——但**老客户端不发 ping**，给服务端加读超时会把它们
// 的控制连接每隔一个超时周期掐一次，比现在更糟。
// 死连接的实际回收路径是：客户端自己的 pong 超时 → 重连 → registerControl
// 「后来者顶掉先来者」替换掉旧登记。真要加服务端回收，必须先观察到对端确实
// 在发 ping 再开始计时，而不是无条件启用。
//
// newWSStream 创建 wsStream 并启动后台读循环。
func newWSStream(ws *websocket.Conn) *wsStream {
	s := &wsStream{
		ws:    ws,
		done:  make(chan struct{}),
		rdCh:  make(chan []byte, 128),
	}
	go s.readLoop()
	return s
}

// readLoop 持续读 WebSocket 消息并投放 rdCh。读到错误时关闭 done 和 rdCh。
func (s *wsStream) readLoop() {
	defer close(s.rdCh)
	for {
		_, data, err := s.ws.ReadMessage()
		if err != nil {
			s.once.Do(func() { close(s.done) })
			return
		}
		s.rdCh <- data
	}
}

// Read 从 WebSocket 消息流读字节（跨消息拼接成字节流）。
func (s *wsStream) Read(p []byte) (int, error) {
	if len(s.rdBuf) > 0 {
		n := copy(p, s.rdBuf)
		s.rdBuf = s.rdBuf[n:]
		return n, nil
	}
	select {
	case data, ok := <-s.rdCh:
		if !ok {
			return 0, io.EOF
		}
		s.rdBuf = data
		n := copy(p, s.rdBuf)
		s.rdBuf = s.rdBuf[n:]
		return n, nil
	case <-s.done:
		return 0, io.EOF
	}
}

// Write 把字节作为一条 WebSocket 二进制消息发送（字节管道数据）。
func (s *wsStream) Write(p []byte) (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// WriteText 把字节作为一条 WebSocket 文本消息发送（NDJSON 控制帧）。
// 与 Write 区分：控制帧（HELLO-OK/INCOMING/OPEN-ERR）须用 TextMessage，
// 字节管道数据用 BinaryMessage（Write）。encodeFrame 通过 textFrameWriter
// 接口自动选择此方法。
func (s *wsStream) WriteText(p []byte) (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.ws.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close 关闭 WebSocket 连接。
func (s *wsStream) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.ws.Close()
}

// Done 返回连接关闭时被关闭的 channel。
func (s *wsStream) Done() <-chan struct{} {
	return s.done
}

// Addr 返回中继实际监听地址（Start 后可用；用于测试取随机端口的真实地址）。
func (s *Server) Addr() string {
	if s.udpConn != nil {
		return s.udpConn.LocalAddr().String()
	}
	return s.quicAddr
}

// Close 关闭中继监听（幂等）。
func (s *Server) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		// 先 cancel 让 acceptLoop 退出（listener 关闭后 Accept 会持续报错并
		// 空转重试刷日志），再关 listener/udpConn，最后关闭全部已登记控制流
		// 让 handleConn/pipe goroutine 尽早退出（M4 review 2026-08-13）。
		if s.cancel != nil {
			s.cancel()
		}
		if s.listener != nil {
			err = s.listener.Close()
		}
		if s.udpConn != nil {
			_ = s.udpConn.Close()
		}
		// 快照后逐个关，避免持锁调用 Close（会触发 unregisterControl 写锁）。
		s.mu.RLock()
		snapshot := make([]*controlConn, 0, len(s.controls))
		for _, cc := range s.controls {
			snapshot = append(snapshot, cc)
		}
		s.mu.RUnlock()
		for _, cc := range snapshot {
			_ = cc.stream.Close()
		}
	})
	return err
}

// SPKIFingerprint 返回中继自签证书公钥的 SPKI 指纹（hex sha256）。
// /api/overlay/config 把它下发给客户端，客户端用它钉扎中继 QUIC 连接的 TLS
//（防 on-path 伪装中继窃取 HELLO/OPEN 中的用户 Hub JWT，S2 review 2026-08-14）。
// 未启用或启动失败时为 ""（客户端据此不钉扎，向后兼容）。
func (s *Server) SPKIFingerprint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.spki
}

// Running 报告 QUIC 监听是否真正就绪。中继未启用或 Start 失败时为 false，
// /api/overlay/config 据此不下发中继坐标（禁静默兜底：绝不让客户端拿着
// 一个没人监听的地址去连然后无从得知原因）。
func (s *Server) Running() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// selfSignTLSConfig 生成自签 TLS 1.3 证书配置（ALPN=loom-relay/1）。密钥取自 keyFile
// （没有就生成并写进去；空 = 临时密钥，见 relay_key.go），证书每次现签。
// 中继不验证客户端证书——它只转字节，A↔B 的 mTLS 在拼出的字节流上跑。
// 第二个返回值是证书公钥的 SPKI 指纹（hex sha256），供 /api/overlay/config
// 下发给客户端做 TLS 钉扎（S2 review 2026-08-14）。
func selfSignTLSConfig(keyFile string) (*tls.Config, string, error) {
	key, err := loadOrCreateKey(keyFile)
	if err != nil {
		return nil, "", err
	}
	cert, err := selfSignedCertFor(key)
	if err != nil {
		return nil, "", err
	}
	fp, err := certSPKIFingerprint(cert)
	if err != nil {
		return nil, "", err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{relayALPN},
		MinVersion:   tls.VersionTLS13,
		ClientAuth:   tls.NoClientCert,
	}, fp, nil
}

// certSPKIFingerprint 计算证书公钥的 SPKI 指纹：
// x509.MarshalPKIXPublicKey(pub) 后 sha256，hex 编码。与 loomnet 客户端钉扎
// 中继证书用的算法一致（两侧同源，指纹值可直接比对）。
func certSPKIFingerprint(cert tls.Certificate) (string, error) {
	if len(cert.Certificate) == 0 {
		return "", fmt.Errorf("中继证书为空")
	}
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return "", fmt.Errorf("解析中继证书: %w", err)
	}
	der, err := x509.MarshalPKIXPublicKey(parsed.PublicKey)
	if err != nil {
		return "", fmt.Errorf("编码中继证书公钥: %w", err)
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}
