package relay

// 电路配对逻辑：控制连接注册表 + 电路 OPEN/ACCEPT 配对 + 字节级对拼。
//
// 配对模型（TURN 式密文包转发）：
//   - A 在新流上发 OPEN{circuitId, target=B, jwt} → 中继校验 A 的 jwt，
//     查 B 的控制流是否存在且 userID_B == userID_A（同账号才配对），
//     向 B 的控制流推 INCOMING{circuitId, from=A}，并在 pending[circuitId]
//     上等 B 的 ACCEPT 流（10s 超时）。
//   - B 开新流发 ACCEPT{circuitId, jwt} → 中继校验 B 的 jwt 确认同账号，
//     把 B 的 ACCEPT 流投递给 pending[circuitId]。
//   - A 侧拿到 B 的流后做字节级双向 io.Copy 对拼；中继不再干预内容
//     （A↔B 在其上跑 mTLS + yamux）。任一方流关闭则另一方也关闭。

import (
	"bufio"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	quic "github.com/quic-go/quic-go"

	"github.com/vantaloom/hub/internal/auth"
)

// relayStream 是中继流的抽象接口。QUIC 流（*quic.Stream）和 WebSocket
// 连接（*wsStream）都实现它，使控制流登记、电路配对、字节对拼等逻辑
// 能同时适用于 QUIC 和 WSS 两种传输方式。
type relayStream interface {
	io.ReadWriteCloser
	// Done 返回一个 channel，在流关闭时被关闭。用于 openCircuit 等待
	// A 侧主动断开（QUIC 用 stream.Context().Done()，WSS 用 wsStream.done）。
	// 注意：quic-go 的 Stream.Context() 只在流被 CancelRead/CancelWrite 或
	// 连接关闭时完成，对端正常 Close（FIN）不会触发——A 提前放弃 OPEN 时
	// openCircuit 会等满 acceptWaitTimeout 才清理（M3 review 2026-08-13，
	// 已知行为，不做 drain 读是因为它会与配对成功后 pipe 的读竞争）。
	Done() <-chan struct{}
}

// pendingCircuit 是 OPEN 等待 ACCEPT 的登记项：acceptCh 收 B 的 ACCEPT 流，
// userID 是 A 的账号（openCircuit 已校验过 target==B 且同账号，acceptCircuit
// 再做一次 userID_B == userID_A 防御纵深校验——ACCEPT 来自任何持有合法
// JWT 的连接，不能只信任 open 时的登记）。
type pendingCircuit struct {
	acceptCh chan relayStream
	userID   string
	// rendezvous 非空 = 这是一条**匿名会合**电路（tempconn，双方都可能没有 Hub
	// 账号）。此时 userID 是 rendezvousOwner(rz) 这个哨兵，只用来复用「单账号
	// 待配对上限」那道闸；真正的认领校验看这个字段。
	rendezvous string
	// closed 在 openCircuit 退出时关闭，acceptCircuit 用它竞争投递：A 侧已
	// 超时/关闭时不再把 B 的流投进无人接收的 channel（M2 review 2026-08-13）。
	closed chan struct{}
}

// rendezvousOwner 把会合键映射成 pendingCircuit.userID 的哨兵值。带前缀是为了
// 让它永远不可能与真实 userID 相撞——否则一个匿名会合就能挤占某个真实账号的
// 待配对配额，或反过来被它挤占。
func rendezvousOwner(key string) string { return "rz:" + key }

// acceptWaitTimeout 是 A 发出 OPEN 后等待 B 的 ACCEPT 流的最长时间。
// 超时即在 A 的 OPEN 流上回 OPEN-ERR 并关闭。测试可临时改短避免真墙钟等待。
var acceptWaitTimeout = 10 * time.Second

// 中继是公网暴露面，容量必须有硬上限。这里只限「并发数」——带宽整形留待
// 真实过载出现后按实测加（阶段 1 不做投机限速）。
const (
	// maxPendingCircuits 是全局待配对电路上限。
	maxPendingCircuits = 512
	// maxPendingCircuitsPerUser 是单账号待配对电路上限：一个账号被攻陷/写坏
	// 也打不满全局配额，其他账号仍可用。
	maxPendingCircuitsPerUser = 32
	// maxQUICConnections 是并发 QUIC 连接上限（含尚未 HELLO 的）。超限直接
	// 拒绝新连接，避免未认证连接堆积耗尽内存。
	maxQUICConnections = 1024
	// maxRendezvousControls 是匿名会合登记的全局上限。会合登记不需要账号，
	// 是本服务上唯一的未认证长连接面，必须单独设顶——否则任何人都能靠海量
	// 随机会合键把 map 撑爆，把真实用户的中继一起拖垮。
	maxRendezvousControls = 512
	// maxStreamsPerConnection 交给 QUIC 层强制（quic.Config.MaxIncomingStreams）：
	// 单条连接上的并发流上限，超出由协议层背压，不需要应用层计数。
	maxStreamsPerConnection = 128
)

// controlConn 是一台机器登记的控制连接。控制流用于接收中继推送的
// INCOMING 通知；电路数据走各自独立的新流。
type controlConn struct {
	userID    string
	machineID string
	stream    relayStream // 控制流（用于推 INCOMING）；QUIC=*quic.Stream, WSS=*wsStream
	conn      *quic.Conn  // QUIC 连接（WSS 模式下为 nil）
	// writeBuf 给控制流的帧写提供一个 bufio 缓冲，避免每条 INCOMING
	// 都触发一次小包写入。控制流只写不读（HELLO 之后不再读）。
	writeBuf *bufio.Writer
	// writeMu 保护 QUIC 模式 writeBuf 的并发写：openCircuit 每流一个
	// goroutine，多个并发 OPEN 呼叫同一 target 时共享同一 controlConn 的
	// writeBuf，bufio.Writer 非并发安全（S1 review 2026-08-13）。
	writeMu sync.Mutex
}

// registerControl 登记一台机器的控制连接。若该 machineId 已有控制连接，
// 旧连接被替换并关闭（同一机器重连）。同时登记 conn→machineId 反查表，
// 供后续该 QUIC 连接上的电路流（OPEN/ACCEPT）取回主叫/被叫 machineId。
// caller 已持有 s.mu 写锁。
func (s *Server) registerControl(cc *controlConn) {
	if old, ok := s.controls[cc.machineID]; ok {
		// 旧控制流关闭；其电路 pending 由各自 OPEN 流的关闭清理。
		_ = old.stream.Close()
		if old.conn != nil {
			delete(s.connMachine, old.conn)
		}
		log.Printf("[relay] 控制连接替换 machineId=%s", cc.machineID)
	}
	s.controls[cc.machineID] = cc
	if cc.conn != nil {
		s.connMachine[cc.conn] = cc.machineID
	}
}

// unregisterControl 移除控制连接登记。仅在 machineId 对应的当前登记正是
// cc 时才移除，避免重连竞态下误删新连接。
func (s *Server) unregisterControl(machineID string, cc *controlConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.controls[machineID]; ok && cur == cc {
		delete(s.controls, machineID)
		if cc.conn != nil {
			delete(s.connMachine, cc.conn)
		}
	}
}

// HasControl 报告这台机器此刻有没有登记中的控制连接。Hub 的中继看门狗用它找出
// 「信令在线、中继却不在」的机器（api/relay_reactivate.go）。
func (s *Server) HasControl(machineID string) bool {
	_, ok := s.lookupControl(machineID)
	return ok
}

// ActiveControlCount 返回当前已登记的机器控制连接总数。
func (s *Server) ActiveControlCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.controls)
}

// DisconnectMachine 强制关闭指定机器的中继控制连接。
func (s *Server) DisconnectMachine(machineID string) {
	s.mu.Lock()
	cc, ok := s.controls[machineID]
	if ok {
		delete(s.controls, machineID)
		if cc.conn != nil {
			delete(s.connMachine, cc.conn)
		}
	}
	s.mu.Unlock()
	if ok && cc != nil {
		_ = cc.stream.Close()
	}
}

// DisconnectUser 强制关闭指定账号名下全部机器的中继控制连接（删号 / 禁用 / 吊销）。
func (s *Server) DisconnectUser(userID string) int {
	if userID == "" {
		return 0
	}
	var closed []*controlConn
	s.mu.Lock()
	for mid, cc := range s.controls {
		if cc.userID == userID {
			delete(s.controls, mid)
			if cc.conn != nil {
				delete(s.connMachine, cc.conn)
			}
			closed = append(closed, cc)
		}
	}
	s.mu.Unlock()
	for _, cc := range closed {
		_ = cc.stream.Close()
	}
	return len(closed)
}

// DisconnectAll 强制关闭全部机器的中继控制连接（全站应急吊销）。
func (s *Server) DisconnectAll() int {
	var closed []*controlConn
	s.mu.Lock()
	for mid, cc := range s.controls {
		delete(s.controls, mid)
		if cc.conn != nil {
			delete(s.connMachine, cc.conn)
		}
		closed = append(closed, cc)
	}
	s.mu.Unlock()
	for _, cc := range closed {
		_ = cc.stream.Close()
	}
	return len(closed)
}

// lookupControl 返回 machineId 对应的控制连接（读锁）。
func (s *Server) lookupControl(machineID string) (*controlConn, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cc, ok := s.controls[machineID]
	return cc, ok
}

// registerRendezvous 登记一条匿名会合控制连接。同一会合键已有登记时旧连接被
// 替换并关闭（与 registerControl 同语义：机器重连要能顶掉自己的僵尸连接）。
//
// 「后来者顶掉先来者」在这里是安全的：会合键只有握着连接码的人算得出来，而知道
// 连接码本来就等于握着这次授信的全部凭据；能顶掉登记的人本就能直接兑换。真正
// 挡住冒名的是 A 侧对 B 的 SPKI 指纹钉扎——顶掉登记只能让人拒绝服务，冒不了名。
// 返回 false 表示超出全局上限。caller 已持有 s.mu 写锁。
func (s *Server) registerRendezvous(key string, cc *controlConn) bool {
	old, exists := s.rendezvous[key]
	if !exists && len(s.rendezvous) >= maxRendezvousControls {
		return false
	}
	if exists {
		_ = old.stream.Close()
		if old.conn != nil {
			delete(s.connMachine, old.conn)
		}
		log.Printf("[relay] 会合登记替换 rz=%s", shortKey(key))
	}
	s.rendezvous[key] = cc
	return true
}

// unregisterRendezvous 移除会合登记（仅当当前登记正是 cc，避免重连竞态误删）。
func (s *Server) unregisterRendezvous(key string, cc *controlConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.rendezvous[key]; ok && cur == cc {
		delete(s.rendezvous, key)
	}
}

// lookupRendezvous 返回会合键对应的控制连接（读锁）。
func (s *Server) lookupRendezvous(key string) (*controlConn, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cc, ok := s.rendezvous[key]
	return cc, ok
}

// shortKey 截断会合键用于日志——完整键进日志等于把配对能力写进日志文件。
func shortKey(key string) string {
	if len(key) <= 8 {
		return key
	}
	return key[:8] + "…"
}

// machineByConn 返回某 QUIC 连接登记的 machineId（读锁）。电路流通过
// 其所属连接反查主叫/被叫 machineId（OPEN 的 INCOMING.from 需要 A 的
// machineId，而 OPEN 帧本身不带它）。
func (s *Server) machineByConn(conn *quic.Conn) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	mid, ok := s.connMachine[conn]
	return mid, ok
}

// pushIncoming 向被叫方 B 的控制流推送 INCOMING 通知。控制流的写入由
// controlConn.writeBuf 缓冲；写完立即 Flush 以便 B 尽快收到。
// WSS 模式下须绕过 bufio.Writer 直接写 wsStream.WriteText，使 NDJSON 帧
// 作为完整的 TextMessage 发送（bufio 会把帧拆成多次 Write → 多个 BinaryMessage）。
func (s *Server) pushIncoming(cc *controlConn, circuitID, fromMachine string) error {
	msg := Message{
		Type:      MsgIncoming,
		CircuitID: circuitID,
		From:      fromMachine,
	}
	if wss, ok := cc.stream.(*wsStream); ok {
		return encodeFrame(wss, msg)
	}
	// QUIC 控制流：writeBuf 被所有并发 OPEN 的 pushIncoming 共享，bufio.Writer
	// 非并发安全——必须持 writeMu（S1 review 2026-08-13）。
	cc.writeMu.Lock()
	defer cc.writeMu.Unlock()
	if err := encodeFrame(cc.writeBuf, msg); err != nil {
		return err
	}
	return cc.writeBuf.Flush()
}

// openCircuit 处理 A 侧的 OPEN：校验 jwt、查 B、推 INCOMING、等 ACCEPT 流。
// aStream 是 A 发 OPEN 的那条流；fromMachine 是 A 的 machineId（QUIC 模式由
// 连接反查得到，WSS 模式从 OPEN 帧的 from 字段取）；done 在 A 主动关闭流时
// 触发（QUIC=stream.Context().Done()，WSS=wsStream.Done()）。函数返回时若
// 配对成功，aStream 已与 B 的 ACCEPT 流对拼完成并关闭；若失败，aStream 已
// 回 OPEN-ERR 并关闭。
func (s *Server) openCircuit(aStream relayStream, msg Message, fromMachine string, done <-chan struct{}) {
	// circuitId 必须非空
	if msg.CircuitID == "" {
		s.failOpen(aStream, "缺少 circuitId")
		return
	}

	// 两种寻址：匿名会合（凭会合键，双方都可能无账号）与账号内寻址（凭 JWT +
	// machineId）。会合分支刻意不碰 JWT——tempconn 的整个前提就是没有账号。
	var (
		userIDA string
		bCC     *controlConn
	)
	if msg.Rendezvous != "" {
		cc, ok := s.lookupRendezvous(msg.Rendezvous)
		if !ok {
			s.failOpen(aStream, "对方未在中继登记会合（可能未在等待连接，或连接码已失效）")
			return
		}
		bCC = cc
		userIDA = rendezvousOwner(msg.Rendezvous)
	} else {
		// 校验 A 的 jwt → userID_A
		claims, err := auth.ValidateToken(msg.JWT)
		if err != nil || claims.UserID == "" {
			s.failOpen(aStream, "无效或过期的令牌")
			return
		}
		userIDA = claims.UserID

		// 隔离机器连不出去（单向隔离）：发起方优先认机器令牌里绑定的那台，
		// 没有再认它登记控制连接时的 machineId。
		caller := claims.MachineID
		if caller == "" {
			caller = fromMachine
		}
		if caller != msg.Target && s.callerIsolated(caller) {
			s.recordAnomaly(streamChannelID(aStream), "net_relay_isolated_blocked", caller, "隔离状态机器尝试跨机发起中继电路 target="+msg.Target)
			s.failOpen(aStream, "本机处于隔离状态，不能连接账号里的其他机器")
			return
		}

		// 查 B 的控制流
		cc, ok := s.lookupControl(msg.Target)
		if !ok {
			s.emitOutcome(userIDA, fromMachine, false, "target_offline")
			s.failOpen(aStream, "目标机器不在线")
			return
		}
		// 同账号才配对
		if cc.userID != userIDA {
			s.emitOutcome(userIDA, fromMachine, false, "account_mismatch")
			s.failOpen(aStream, "目标机器不属于同一账号")
			return
		}
		bCC = cc
	}

	// 登记 pending，等 B 的 ACCEPT 流。circuitId 由客户端自选，不设顶的话
	// 一个账号就能用无数并发 OPEN 把 Hub 的 map + goroutine 撑爆（公网暴露
	// 面必须有上限）。全局与单账号两道闸，超限直接拒绝并说明原因。
	acceptCh := make(chan relayStream, 1)
	pc := pendingCircuit{acceptCh: acceptCh, userID: userIDA, rendezvous: msg.Rendezvous, closed: make(chan struct{})}
	s.mu.Lock()
	if _, dup := s.pending[msg.CircuitID]; dup {
		s.mu.Unlock()
		s.failOpen(aStream, "circuitId 已存在")
		return
	}
	if len(s.pending) >= maxPendingCircuits {
		s.mu.Unlock()
		s.failOpen(aStream, "中继繁忙：待配对电路已达上限")
		return
	}
	userPending := 0
	for _, p := range s.pending {
		if p.userID == userIDA {
			userPending++
		}
	}
	if userPending >= maxPendingCircuitsPerUser {
		s.mu.Unlock()
		s.failOpen(aStream, "待配对电路超出单账号上限")
		return
	}
	s.pending[msg.CircuitID] = pc
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, msg.CircuitID)
		s.mu.Unlock()
		// 通知 acceptCircuit 竞争投递的 closed 分支（M2 review）。
		close(pc.closed)
		// 若 B 的 ACCEPT 流已在投递竞态中落入缓冲而无人接收，关闭它防悬挂。
		select {
		case s := <-acceptCh:
			_ = s.Close()
		default:
		}
	}()

	// 向 B 推 INCOMING
	if err := s.pushIncoming(bCC, msg.CircuitID, fromMachine); err != nil {
		s.emitOutcome(userIDA, fromMachine, false, "notify_peer_failed")
		s.failOpen(aStream, "通知被叫方失败")
		return
	}

	// 等 B 的 ACCEPT 流（超时）
	timer := time.NewTimer(acceptWaitTimeout)
	defer timer.Stop()
	select {
	case bStream, ok := <-acceptCh:
		if !ok {
			s.emitOutcome(userIDA, fromMachine, false, "circuit_cancelled")
			s.failOpen(aStream, "电路被取消")
			return
		}
		// 配对成功先给 A 一帧 OPEN-OK 再对拼：A 据此立即进入 mTLS，不必靠
		// 「等一会儿没收到 OPEN-ERR」来猜。写失败说明 A 已经走了，直接收摊
		// 并把 B 的流一起关掉（否则 B 挂在一条永远没有对端的流上）。
		if err := encodeFrame(aStream, Message{Type: MsgOpenOK, CircuitID: msg.CircuitID}); err != nil {
			log.Printf("[relay] 写 OPEN-OK 失败 circuitId=%s: %v", msg.CircuitID, err)
			_ = aStream.Close()
			_ = bStream.Close()
			return
		}
		if msg.Rendezvous != "" {
			log.Printf("[relay] 会合电路配对成功 circuitId=%s rz=%s", msg.CircuitID, shortKey(msg.Rendezvous))
		} else {
			log.Printf("[relay] 电路配对成功 circuitId=%s A=%s B=%s", msg.CircuitID, fromMachine, msg.Target)
			s.emitOutcome(userIDA, fromMachine, true, "")
		}
		s.pipeTracked(userIDA, fromMachine, aStream, bStream, pipeIdleTimeout)
	case <-timer.C:
		s.emitOutcome(userIDA, fromMachine, false, "accept_timeout")
		s.recordAnomaly(streamChannelID(aStream), "net_relay_accept_timeout", fromMachine, "中继电路等待被叫方 ACCEPT 超时 target="+msg.Target)
		s.failOpen(aStream, "等待被叫方接受超时")
	case <-done:
		// A 主动关闭了 OPEN 流
	}
}

// acceptCircuit 处理 B 侧的 ACCEPT：校验 jwt、确认同账号、把 B 的流投递
// 给 pending[circuitId]。返回后调用方负责关闭 bStream（投递失败时由本
// 函数关闭；成功时由对拼逻辑关闭）。
func (s *Server) acceptCircuit(bStream relayStream, msg Message) {
	// 会合电路不带 JWT——先取 pending 再按其类型选校验方式。
	s.mu.Lock()
	pc, ok := s.pending[msg.CircuitID]
	s.mu.Unlock()
	if !ok {
		log.Printf("[relay] ACCEPT 无对应电路 circuitId=%s", msg.CircuitID)
		_ = bStream.Close()
		return
	}

	if pc.rendezvous != "" {
		// 会合电路：认领者必须报出同一个会合键。circuitId 是 A 自选的，光靠它
		// 不能证明认领者就是被叫方——会合键才是那把凭据（且只有握着连接码的
		// 人算得出来）。
		if msg.Rendezvous != pc.rendezvous {
			log.Printf("[relay] ACCEPT 会合键不匹配 circuitId=%s", msg.CircuitID)
			_ = bStream.Close()
			return
		}
	} else {
		claims, err := auth.ValidateToken(msg.JWT)
		if err != nil || claims.UserID == "" {
			log.Printf("[relay] ACCEPT 令牌校验失败: %v", err)
			_ = bStream.Close()
			return
		}
		// 防御纵深（2026-08 review C1）：ACCEPT 可能来自任何持有合法 JWT 的连接
		// ——pending 登记时虽已校验过 target==B 且与 A 同账号，但这里仍须对 B 的
		// JWT 再确认一次 userID_B == userID_A（同账号的第三方连接在知道 circuitId
		// 时不能抢先接受他人电路）。
		if claims.UserID != pc.userID {
			log.Printf("[relay] ACCEPT 账号不匹配 circuitId=%s userID_B=%s userID_A=%s", msg.CircuitID, claims.UserID, pc.userID)
			_ = bStream.Close()
			return
		}
	}

	// 投递 B 的流给等待的 A 侧。A 侧退出时 closed 触发，不再把 B 的流投进
	// 无人接收的 channel——否则 bStream 悬挂到连接级 idle 回收（M2 review）。
	select {
	case pc.acceptCh <- bStream:
		// 投递成功，bStream 归 A 侧对拼逻辑所有。
	case <-pc.closed:
		// A 侧已超时/关闭退出
		log.Printf("[relay] ACCEPT 时 A 侧已退出 circuitId=%s", msg.CircuitID)
		_ = bStream.Close()
	}
}

// pipeIdleTimeout 是中继电路对拼的空闲超时。任一方应用层挂起（不读写也不
// 关闭）时 io.Copy 会永久阻塞 → openCircuit 的 goroutine 挂到 QUIC idle
//（30s）才回收，积累即泄漏。正常 yamux 会话每 30s 发 keepalive（经中继转发），
// 90s 无双向活动 = 连接确定挂起，关闭双方回收。2026-08-11 review 发现。
const pipeIdleTimeout = 90 * time.Second

// activityStream 包装 relayStream，在 Read/Write 时刷新共享活动时间戳，
// 供 pipe 的 idle watchdog 判断连接是否仍有数据流动，并按需统计转发字节数。
type activityStream struct {
	relayStream
	touch   func()
	onBytes func(int64)
}

func (w *activityStream) Read(p []byte) (int, error) {
	n, err := w.relayStream.Read(p)
	if n > 0 {
		w.touch()
		if w.onBytes != nil {
			w.onBytes(int64(n))
		}
	}
	return n, err
}

func (w *activityStream) Write(p []byte) (int, error) {
	n, err := w.relayStream.Write(p)
	if n > 0 {
		w.touch()
	}
	return n, err
}

func (s *Server) emitOutcome(userID, machineID string, ok bool, code string) {
	if userID == "" || len(userID) > 3 && userID[:3] == "rz:" {
		return
	}
	s.mu.RLock()
	fn := s.onCircuit
	s.mu.RUnlock()
	if fn != nil {
		fn(userID, machineID, ok, code)
	}
}

func (s *Server) emitBytes(userID string, n int64) {
	if n <= 0 || userID == "" || len(userID) > 3 && userID[:3] == "rz:" {
		return
	}
	s.mu.RLock()
	fn := s.onBytes
	s.mu.RUnlock()
	if fn != nil {
		fn(userID, n)
	}
}

func (s *Server) pipe(a, b relayStream, idleTimeout time.Duration) {
	s.pipeTracked("", "", a, b, idleTimeout)
}

func (s *Server) pipeTracked(userID, machineID string, a, b relayStream, idleTimeout time.Duration) {
	done := make(chan struct{}, 2)
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	touch := func() { lastActivity.Store(time.Now().UnixNano()) }

	chID := streamChannelID(a)
	tr := s.statsTracker()
	if tr != nil {
		tr.ConnOpened(chID)
		defer tr.ConnClosed(chID)
	}

	reportA := func(n int64) {
		if tr != nil {
			tr.AddRx(chID, n)
		}
		if userID != "" && !(len(userID) > 3 && userID[:3] == "rz:") {
			s.emitBytes(userID, n)
		}
	}
	reportB := func(n int64) {
		if tr != nil {
			tr.AddTx(chID, n)
		}
		if userID != "" && !(len(userID) > 3 && userID[:3] == "rz:") {
			s.emitBytes(userID, n)
		}
	}

	// 包装后 io.Copy 走通用 Read/Write 路径（activityStream 不实现
	// ReaderFrom/WriterTo），每次读写都刷新活动时间。只统计两侧 Read 即可覆盖双向总字节，不重复计。
	wa := &activityStream{relayStream: a, touch: touch, onBytes: reportA}
	wb := &activityStream{relayStream: b, touch: touch, onBytes: reportB}

	// a → b
	go func() {
		_, _ = io.Copy(wb, wa)
		// 通知 b 侧不再有数据写入（单向关闭写端）
		_ = b.Close()
		done <- struct{}{}
	}()
	// b → a
	go func() {
		_, _ = io.Copy(wa, wb)
		_ = a.Close()
		done <- struct{}{}
	}()

	// idle watchdog：超过 idleTimeout 无双向活动 → 关闭双方。
	// 检查周期自适应：默认 10s，idleTimeout 更短时用 idleTimeout/3
	//（短超时用于测试；生产 90s 用 10s 周期，误差可忽略）。
	checkEvery := 10 * time.Second
	if idleTimeout < 3*checkEvery {
		checkEvery = idleTimeout / 3
	}
	if checkEvery < 10*time.Millisecond {
		checkEvery = 10 * time.Millisecond
	}
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			<-done
			return
		case <-ticker.C:
			if time.Since(time.Unix(0, lastActivity.Load())) > idleTimeout {
				_ = a.Close()
				_ = b.Close()
			}
		}
	}
}

// failOpen 在 A 的 OPEN 流上回 OPEN-ERR 并关闭流。
func (s *Server) failOpen(stream relayStream, reason string) {
	_ = encodeFrame(stream, Message{Type: MsgOpenErr, Reason: reason})
	_ = stream.Close()
	log.Printf("[relay] 电路建立失败: %s", reason)
}
