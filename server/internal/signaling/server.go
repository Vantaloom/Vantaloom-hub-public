package signaling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
)

// ErrMachineUnreachable is returned by CallMachineAPI when the target machine
// has no live signaling connection (so the request can't be delivered at all).
// Callers map it to a 502.
var ErrMachineUnreachable = errors.New("机器离线或未连接")

// IsMachineUnreachable reports whether err indicates the target machine had no
// live signaling connection.
func IsMachineUnreachable(err error) bool {
	return errors.Is(err, ErrMachineUnreachable)
}

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second
	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second
	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = 30 * time.Second
	// Default timeout for a Hub-originated CallMachineAPI request.
	hubCallTimeout = 15 * time.Second
)

// Server manages WebSocket connections for machine-to-machine signaling.
//
// Connection flow for multi-machine collaboration:
//
//  1. Both machines connect to /api/ws/signal with their machine IDs
//  2. Machine A sends an "offer" message targeted at Machine B
//  3. Hub relays the offer to Machine B's WebSocket
//  4. Machine B sends back an "answer" message
//  5. ICE candidates are exchanged through the signaling channel
//  6. Once the P2P connection is established, the signaling channel
//     becomes a fallback for metadata and presence updates
//
// Connectivity strategies:
//
//   - Direct: Both machines have public IPs — connect directly via TCP/QUIC
//   - P2P: NAT traversal using ICE/STUN — signaling server facilitates exchange
//   - Relay: All traffic routes through the Hub server (high latency, last resort)
type Server struct {
	upgrader websocket.Upgrader
	mu       sync.RWMutex
	// machineID → connection
	connections map[string]*machineConn

	// ownsMachine, when non-nil, authorizes a WebSocket's claimed machineID: it
	// must return true only if machineID is owned by the JWT-authenticated userID.
	// This binds the self-reported machineID to the authenticated account (a machine
	// can't masquerade as a machineID in another account). When nil (e.g. unit tests
	// that don't wire a store), only the JWT — i.e. the account — is enforced and the
	// machineID is trusted within that account. Set via SetMachineAuthorizer.
	ownsMachine func(userID, machineID string) bool

	// isolatedFn 报告一台机器是否处于隔离状态（机器隔离，2026-10）。隔离机器
	// 收不到同账号其它机器的在线 / 改名广播——它不该知道别的机器叫什么、在不在线。
	// nil = 没有隔离机器（单测）。连接建立时读一次，之后由 SetMachineIsolated 更新。
	isolatedFn func(machineID string) bool

	// Hub-originated relay calls (CallMachineAPI): requestID → channel awaiting
	// the matching api-response. This lets the Hub SERVER itself send an
	// api-request to a connected machine and await its reply, in addition to the
	// existing machine↔machine forwarding. An incoming api-response is routed
	// here first (by requestID); only if no Hub call is waiting is it forwarded
	// to a peer machine as before.
	pendingMu sync.Mutex
	pending   map[string]chan hubCallResult

	// lastGone 记每台机器最近一次断开信令的时刻（mu 保护）。官方渠道判「这台机器
	// 在不在线」时给短暂断线留宽限（Vantaloom-hub#6）：WS 重连的那几秒里发出的请求
	// 不该被拒。
	lastGone map[string]time.Time
}

// MachineOnline 报告一台机器现在是否在线，或者断开还不到 grace。返回它连接所属的账号
// （断开期间返回断开前的账号）。
func (s *Server) MachineOnline(machineID string, grace time.Duration) (userID string, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if conn, live := s.connections[machineID]; live {
		return conn.userID, true
	}
	if at, seen := s.lastGone[machineID]; seen && grace > 0 && time.Since(at) < grace {
		return "", true
	}
	return "", false
}

// hubCallResult carries the outcome of a Hub-originated relay call back to the
// waiting CallMachineAPI goroutine.
type hubCallResult struct {
	status   int
	respBody []byte
	errMsg   string
}

// hubRelayEnvelope is the subset of the relay envelope (mirrors
// apps/api/internal/hubconn.RelayEnvelope) the Hub server builds for an
// api-request and parses from an api-response.
type hubRelayEnvelope struct {
	Kind      string            `json:"kind"`
	RequestID string            `json:"requestId"`
	Method    string            `json:"method,omitempty"`
	Path      string            `json:"path,omitempty"`
	Query     map[string]string `json:"query,omitempty"`
	Body      json.RawMessage   `json:"body,omitempty"`
	Status    int               `json:"status,omitempty"`
	RespBody  json.RawMessage   `json:"respBody,omitempty"`
	Error     string            `json:"error,omitempty"`
}

type machineConn struct {
	ws        *websocket.Conn
	machineID string
	// userID is the JWT-authenticated account this connection belongs to (derived
	// from the validated Bearer token, NOT from any self-reported query param). All
	// presence grouping and relay routing is scoped to this value.
	userID       string
	isolated     bool // 见 Server.isolatedFn；读写都在 Server.mu 下
	send         chan []byte
	lastPresence []byte // last presence message for welcoming new peers
}

// SignalMessage represents a message exchanged through the signaling channel.
type SignalMessage struct {
	Type    string          `json:"type"`    // presence, relay-data, reverse-connect(-nack|-result); legacy: offer/answer/ice-candidate/loom-*
	From    string          `json:"from"`    // sender machine ID (server overwrites with the authenticated sender)
	To      string          `json:"to"`      // target machine ID
	Payload json.RawMessage `json:"payload"` // type-specific data (opaque passthrough for reverse-connect)
	// Workgroup is a legacy, ignored field. Account scoping is now derived from the
	// connection's JWT-authenticated userID, not this wire value. Kept only so older
	// clients that still populate it round-trip harmlessly.
	Workgroup string `json:"workgroup,omitempty"`
}

func NewServer() *Server {
	return &Server{
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // In production, validate origin
			},
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		},
		connections: make(map[string]*machineConn),
		pending:     make(map[string]chan hubCallResult),
	}
}

// SetMachineAuthorizer installs the callback that authorizes a WebSocket's
// claimed machineID against its JWT-authenticated account. In production this is
// wired to the store (a machine must be owned by the token's user). Passing nil
// disables the per-machine ownership check (JWT/account is still enforced).
func (s *Server) SetMachineAuthorizer(fn func(userID, machineID string) bool) {
	s.ownsMachine = fn
}

// SetIsolationLookup installs the per-machine isolation lookup consulted when a
// machine connects. Wire it before serving.
func (s *Server) SetIsolationLookup(fn func(machineID string) bool) {
	s.isolatedFn = fn
}

// SetMachineIsolated updates a live connection's isolation state (the settings
// toggle) so the broadcast filters follow immediately.
func (s *Server) SetMachineIsolated(machineID string, isolated bool) {
	s.mu.Lock()
	if conn, ok := s.connections[machineID]; ok {
		conn.isolated = isolated
	}
	s.mu.Unlock()
}

// BroadcastMachineIsolation tells every online machine of the account —
// including the toggled one — that a machine's isolation changed, so each
// refreshes its peer directory right away (trust set, dial targets, its own
// isolated notice) instead of waiting for the 60s poll. Older clients log an
// unknown type and fall back to that poll.
func (s *Server) BroadcastMachineIsolation(userID, machineID string, isolated bool) {
	payload, _ := json.Marshal(map[string]any{"machineId": machineID, "isolated": isolated})
	msg, _ := json.Marshal(SignalMessage{Type: "machine-isolation", From: machineID, Payload: payload})
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, conn := range s.connections {
		if conn.userID != userID {
			continue
		}
		select {
		case conn.send <- msg:
		default:
		}
	}
}

// BroadcastOfficial 通知在线机器官方渠道有变化（Vantaloom-hub#8）：msgType 是
// "official-catalog-changed"（目录 / 价格 / 套餐变了，userID 为空 = 所有账号）或
// "official-subscription-changed"（某个账号的订阅变了，只发给这个账号的机器）。
// 客户端收到后立刻重新拉目录；旧客户端走 unknown type 分支，靠自己的轮询兜底。
// 发送队列满了就丢（客户端还有轮询），绝不阻塞管理员的请求。
func (s *Server) BroadcastOfficial(msgType, userID string) {
	msg, _ := json.Marshal(SignalMessage{Type: msgType})
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, conn := range s.connections {
		if userID != "" && conn.userID != userID {
			continue
		}
		select {
		case conn.send <- msg:
		default:
		}
	}
}

// BroadcastToUser 给某个账号的全部在线机器发一条只有类型的通知（例如
// "connection-prefs-changed"）。userID 为空时什么都不发——绝不退化成全量广播。
func (s *Server) BroadcastToUser(msgType, userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	s.BroadcastOfficial(msgType, userID)
}

// bearerToken extracts the Hub JWT from the request: the "Authorization: Bearer"
// header first, then a `token` query param (proxies occasionally drop the
// Authorization header on WebSocket Upgrade; the mobile client sends both). The
// token is still cryptographically validated, so accepting it via query is safe
// — unlike the OLD machineId/userId query params, which asserted identity with
// no proof and are no longer trusted.
func bearerToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		parts := strings.SplitN(h, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
	}
	return r.URL.Query().Get("token")
}

// HandleWebSocket handles incoming WebSocket connections from Vantaloom clients.
//
// Auth (loomnet §2.3/§5 security fix): the connection MUST present a valid Hub
// JWT. The account (userID) is derived from the VALIDATED token — the previously
// trusted `?userId=` query param is ignored entirely. The self-reported
// `?machineId=` is still read, but (when an authorizer is wired) must be owned by
// the token's account or the connection is rejected. All of this happens BEFORE
// the WebSocket upgrade so an unauthenticated client gets a clean HTTP 401/403.
func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
		return
	}
	claims, err := auth.ValidateToken(token)
	if err != nil || claims.UserID == "" {
		http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
		return
	}
	userID := claims.UserID

	machineID := r.URL.Query().Get("machineId")
	if machineID == "" {
		http.Error(w, `{"error":"machineId query parameter required"}`, http.StatusBadRequest)
		return
	}
	// Bind the self-reported machineID to the authenticated account: it must be a
	// machine this user owns. Rejects cross-account machineID impersonation (which
	// could otherwise kick the real owner's connection or intercept its relays).
	if s.ownsMachine != nil && !s.ownsMachine(userID, machineID) {
		http.Error(w, `{"error":"machine not registered to this account"}`, http.StatusForbidden)
		return
	}
	// 机器令牌只能以它自己那台机器的身份上线。
	if claims.MachineID != "" && claims.MachineID != machineID {
		http.Error(w, `{"error":"machine token does not match machineId"}`, http.StatusForbidden)
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[signaling] upgrade error: %v", err)
		return
	}

	conn := &machineConn{
		ws:        ws,
		machineID: machineID,
		userID:    userID,
		isolated:  s.isolatedFn != nil && s.isolatedFn(machineID),
		send:      make(chan []byte, 256),
	}

	s.register(conn)
	defer s.unregisterConn(conn)

	log.Printf("[signaling] machine %s connected (account %s)", machineID, userID)

	// Configure WebSocket keepalive
	ws.SetReadDeadline(time.Now().Add(pongWait))
	ws.SetPongHandler(func(string) error {
		ws.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	// Announce presence to same-account peers
	s.broadcastPresence(machineID, "connected")

	// Send existing peers' last presence to this newly connected machine
	s.sendExistingPeers(machineID)

	// Start writer goroutine (handles queued messages + pings)
	go conn.writePump()

	// Read messages
	for {
		_, message, err := ws.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("[signaling] read error from %s: %v", machineID, err)
			}
			break
		}

		var msg SignalMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("[signaling] invalid message from %s: %v", machineID, err)
			continue
		}

		msg.From = machineID // Ensure sender is authentic

		// Re-marshal with corrected From for all relayed messages
		correctedMsg, _ := json.Marshal(msg)

		switch msg.Type {
		case "relay-data":
			// The ONLY remaining relay-data use: an api-response answering a
			// Hub-originated CallMachineAPI (external hook fire). The machine↔
			// machine WS-envelope bridge was DELETED with the 2026-07 network-
			// layer rebuild — a peer-addressed envelope (an older client's
			// legacy-bridge fallback) gets an immediate undeliverable notice so
			// its call fails fast and loud instead of being silently forwarded.
			if s.resolveHubPending(msg.Payload) {
				continue
			}
			s.notifyRelayUndeliverable(machineID, msg.To, msg.Payload)

		case "presence":
			// Store last presence and broadcast to same-account peers.
			s.storeLastPresence(machineID, correctedMsg)
			s.broadcastToAccount(userID, correctedMsg, machineID)

		case "reverse-connect":
			// 反向公网直连信令（0.14.3）：From 拨不通 To、请求 To 反拨 From。
			// Hub 只做同账号内的定向转发（payload 不解析、看不到任何流量，
			// 信任仍由两端 mTLS 指纹钉扎保证）；目标离线时立刻回 nack 让请求
			// 方快速失败并展示原因，而不是干等超时。
			if s.isolatedInitiator(machineID, msg.To) {
				// 不看目标在不在线就回 nack：在线状态正是隔离机器不该知道的。
				log.Printf("[signaling] reverse-connect %s → %s refused (sender isolated)", machineID, msg.To)
				s.sendReverseConnectNack(machineID, msg.To, "本机处于隔离状态，不能请账号里的其他机器反拨")
				continue
			}
			if s.relayToAccountMachine(userID, msg.To, correctedMsg) {
				log.Printf("[signaling] reverse-connect %s → %s relayed", machineID, msg.To)
			} else {
				log.Printf("[signaling] reverse-connect %s → %s nacked (target offline)", machineID, msg.To)
				s.sendReverseConnectNack(machineID, msg.To, "对方当前没有信令连接（离线或未升级），无法请其反拨")
			}

		case "reverse-connect-result":
			// 反拨结果回执（0.14.4 富错误闭环）：被请求方把 DialBack 成败与
			// 原样失败原因回执给请求方。同一条同账号定向转发原语；请求方
			// 离线时无事可做（它已放弃等待），只记日志。
			if s.relayToAccountMachine(userID, msg.To, correctedMsg) {
				log.Printf("[signaling] reverse-connect-result %s → %s relayed", machineID, msg.To)
			} else {
				log.Printf("[signaling] reverse-connect-result %s → %s dropped (requester offline)", machineID, msg.To)
			}

		case "loom-offer", "loom-answer":
			// P2P 打洞信令（阶段2）：A 发 loom-offer（含 A 的 reflexive candidate）
			// → B 回 loom-answer（含 B 的 reflexive candidate）。Hub 只做同账号内
			// 的定向转发（payload 不解析、看不到任何流量，信任仍由两端 mTLS
			// 指纹钉扎保证）；目标离线时丢弃（打洞有超时兜底，不需要 nack）。
			if msg.Type == "loom-offer" && s.isolatedInitiator(machineID, msg.To) {
				log.Printf("[signaling] loom-offer %s → %s dropped (sender isolated)", machineID, msg.To)
				continue
			}
			if s.relayToAccountMachine(userID, msg.To, correctedMsg) {
				log.Printf("[signaling] %s %s → %s relayed", msg.Type, machineID, msg.To)
			} else {
				log.Printf("[signaling] %s %s → %s dropped (target offline)", msg.Type, machineID, msg.To)
			}

		default:
			// offer/answer/ice-candidate (WebRTC era) and loom-offer/loom-answer
			// (hole-punch era) land here now that both features are deleted.
			log.Printf("[signaling] unknown message type from %s: %s", machineID, msg.Type)
		}
	}
}

func (s *Server) register(conn *machineConn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close existing connection if any
	if old, ok := s.connections[conn.machineID]; ok {
		close(old.send)
		old.ws.Close()
	}

	s.connections[conn.machineID] = conn
}

// unregisterConn removes conn from the table ONLY if it is still the current
// connection for its machineID. Identity-aware on purpose: when a reconnect
// replaces a half-dead connection, the OLD handler's deferred cleanup fires
// after `register` already swapped in the new conn — a plain by-ID unregister
// would tear down the replacement (an observed reconnect-flap bug). On actual
// removal it broadcasts a "disconnected" presence to same-account peers, so
// peer tables update the moment a machine drops (WS liveness IS the online
// definition — going offline must be announced as loudly as coming online).
func (s *Server) unregisterConn(conn *machineConn) {
	s.mu.Lock()
	cur, ok := s.connections[conn.machineID]
	if !ok || cur != conn {
		s.mu.Unlock()
		return
	}
	close(conn.send)
	conn.ws.Close()
	delete(s.connections, conn.machineID)
	if s.lastGone == nil {
		s.lastGone = map[string]time.Time{}
	}
	s.lastGone[conn.machineID] = time.Now()
	s.mu.Unlock()

	log.Printf("[signaling] machine %s disconnected", conn.machineID)
	s.broadcastPresenceGone(conn.machineID, conn.userID)
}

// DisconnectMachine forcefully disconnects a machine's signaling connection
// (machine deleted from the account, admin kick).
func (s *Server) DisconnectMachine(machineID string) {
	s.mu.Lock()
	conn, ok := s.connections[machineID]
	if ok {
		close(conn.send)
		conn.ws.Close()
		delete(s.connections, machineID)
	}
	// 强制断开（删机器 / 管理员踢）不给宽限。
	delete(s.lastGone, machineID)
	s.mu.Unlock()
	if ok {
		log.Printf("[signaling] machine %s disconnected (forced)", machineID)
		s.broadcastPresenceGone(machineID, conn.userID)
	}
}

// DisconnectUser 强制断开某个账号名下全部在线信令连接（删号 / 禁用 / 吊销令牌）。
func (s *Server) DisconnectUser(userID string) int {
	if userID == "" {
		return 0
	}
	var kicked []string
	s.mu.Lock()
	for mid, conn := range s.connections {
		if conn.userID == userID {
			close(conn.send)
			conn.ws.Close()
			delete(s.connections, mid)
			delete(s.lastGone, mid)
			kicked = append(kicked, mid)
		}
	}
	s.mu.Unlock()
	for _, mid := range kicked {
		log.Printf("[signaling] machine %s disconnected (user %s revoked)", mid, userID)
		s.broadcastPresenceGone(mid, userID)
	}
	return len(kicked)
}

// DisconnectAll 强制断开全站全部在线信令连接（安全应急全站令牌吊销）。
func (s *Server) DisconnectAll() int {
	s.mu.Lock()
	count := len(s.connections)
	for mid, conn := range s.connections {
		close(conn.send)
		conn.ws.Close()
		delete(s.connections, mid)
		delete(s.lastGone, mid)
	}
	s.mu.Unlock()
	if count > 0 {
		log.Printf("[signaling] disconnected all %d machine connections (global revoke)", count)
	}
	return count
}

// relayToMachine forwards a message to the target machine's signaling
// connection WITHOUT an account check. It is the raw primitive used only by
// Hub-ORIGINATED paths (CallMachineAPI, notifyRelayUndeliverable) where the Hub
// itself is the trusted sender. Machine↔machine forwarding must use
// relayToAccountMachine instead. Returns true if the message was queued for
// delivery, false if the target has no live connection (or its send buffer is
// full). Callers use the result to notify the sender instead of blocking on a
// timeout.
func (s *Server) relayToMachine(targetID string, message []byte) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	conn, ok := s.connections[targetID]
	if !ok {
		return false
	}
	select {
	case conn.send <- message:
		return true
	default:
		log.Printf("[signaling] send buffer full for %s, dropping message", targetID)
		return false
	}
}

// resolveHubPending checks whether an incoming relay payload is an api-response
// for a Hub-originated CallMachineAPI request (by requestID). If so it delivers
// the result to the waiting goroutine and returns true (the message is consumed
// here, not forwarded to a peer). Otherwise it returns false and the caller
// forwards the message as a normal machine↔machine relay.
func (s *Server) resolveHubPending(payload []byte) bool {
	var env hubRelayEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return false
	}
	if env.Kind != "api-response" || env.RequestID == "" {
		return false
	}

	s.pendingMu.Lock()
	ch, ok := s.pending[env.RequestID]
	if ok {
		delete(s.pending, env.RequestID)
	}
	s.pendingMu.Unlock()

	if !ok {
		return false
	}
	// The channel is buffered (cap 1); a non-blocking send is safe even if the
	// caller already timed out and stopped reading.
	select {
	case ch <- hubCallResult{status: env.Status, respBody: env.RespBody, errMsg: env.Error}:
	default:
	}
	return true
}

// CallMachineAPI sends an api-request relay envelope to a connected machine and
// awaits its api-response. It mirrors the local app's pending-request pattern: a
// fresh requestID is registered in the Hub's pending map, the envelope is
// relayed over the target's WebSocket, and the matching api-response (routed by
// resolveHubPending on the read path) is delivered back here. Returns the
// machine's HTTP status and (capped) response body. If the machine is not
// connected, or no response arrives before ctx/timeout, a clear error is
// returned. This is the Hub-server-originated counterpart to the local
// CallRemoteAPI; it COEXISTS with machine↔machine forwarding.
func (s *Server) CallMachineAPI(ctx context.Context, machineID, method, path string, body []byte, query map[string]string) (status int, respBody []byte, err error) {
	// Fail fast if the target has no live connection.
	s.mu.RLock()
	_, connected := s.connections[machineID]
	s.mu.RUnlock()
	if !connected {
		return 0, nil, fmt.Errorf("%s: %w", machineID, ErrMachineUnreachable)
	}

	requestID := fmt.Sprintf("hub-%d", time.Now().UnixNano())

	respCh := make(chan hubCallResult, 1)
	s.pendingMu.Lock()
	s.pending[requestID] = respCh
	s.pendingMu.Unlock()
	defer func() {
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
	}()

	env := hubRelayEnvelope{
		Kind:      "api-request",
		RequestID: requestID,
		Method:    method,
		Path:      path,
		Query:     query,
	}
	if len(body) > 0 {
		env.Body = json.RawMessage(body)
	}
	payload, merr := json.Marshal(env)
	if merr != nil {
		return 0, nil, fmt.Errorf("marshal relay envelope: %w", merr)
	}
	// From is left empty: the Hub server is the originator. The target's local
	// handler keys its response by requestID and replies to From (empty), which
	// the Hub routes back here via resolveHubPending.
	message, merr := json.Marshal(SignalMessage{
		Type:    "relay-data",
		To:      machineID,
		Payload: payload,
	})
	if merr != nil {
		return 0, nil, fmt.Errorf("marshal signal message: %w", merr)
	}

	if !s.relayToMachine(machineID, message) {
		return 0, nil, fmt.Errorf("%s: %w", machineID, ErrMachineUnreachable)
	}

	timeout := time.NewTimer(hubCallTimeout)
	defer timeout.Stop()

	select {
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	case <-timeout.C:
		return 0, nil, fmt.Errorf("等待机器 %s 响应超时", machineID)
	case res := <-respCh:
		if res.errMsg != "" {
			return res.status, res.respBody, fmt.Errorf("机器返回错误: %s", res.errMsg)
		}
		return res.status, res.respBody, nil
	}
}

// relayEnvelopePeek extracts just enough of a relay payload to construct an
// undeliverable notice back to the sender. It mirrors the requester's
// RelayEnvelope (apps/api/internal/hubconn) but only the fields we need.
type relayEnvelopePeek struct {
	Kind      string `json:"kind"`
	RequestID string `json:"requestId"`
}

// notifyRelayUndeliverable tells the sender that its api-request could not be
// delivered because the target machine has no live signaling connection. The
// sender's connection manager keys pending responses by requestId, so we echo
// the same requestId back inside an api-response envelope (with From set to the
// intended target) and let it resolve the waiting call immediately.
func (s *Server) notifyRelayUndeliverable(sender, target string, payload []byte) {
	var peek relayEnvelopePeek
	if err := json.Unmarshal(payload, &peek); err != nil {
		return
	}
	// Only api-requests have a caller waiting on a response. If an api-response
	// itself failed to deliver, there is nothing useful to send back.
	if peek.Kind != "api-request" || peek.RequestID == "" {
		return
	}

	respPayload, err := json.Marshal(map[string]any{
		"kind":      "api-response",
		"requestId": peek.RequestID,
		"status":    http.StatusBadGateway,
		"error":     "目标机器离线或未连接，无法送达请求",
	})
	if err != nil {
		return
	}
	notice, err := json.Marshal(SignalMessage{
		Type:    "relay-data",
		From:    target,
		To:      sender,
		Payload: respPayload,
	})
	if err != nil {
		return
	}
	s.relayToMachine(sender, notice)
}

// relayToAccountMachine forwards a message to targetID ONLY when its live
// connection belongs to the same account (userID). This is the machine↔machine
// directed-relay primitive（reverse-connect 与其 result 回执使用）——账号边界在此强制，
// 不同账号的机器之间连一条信令都不会互通。Returns false when the target has
// no live same-account connection (caller nacks the sender).
func (s *Server) relayToAccountMachine(userID, targetID string, message []byte) bool {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conn, ok := s.connections[targetID]
	if !ok || conn.userID != userID {
		return false
	}
	select {
	case conn.send <- message:
		return true
	default:
		log.Printf("[signaling] send buffer full for %s, dropping directed relay", targetID)
		return false
	}
}

// isolatedInitiator reports whether sender is an isolated machine trying to
// START a connection to another machine (机器隔离：单向，它连不出去). Only the
// initiating half is refused — reverse-connect and loom-offer. Its answers to a
// connection someone else started (reverse-connect-result / loom-answer) are
// relayed as usual, or the other machines could no longer reach it.
func (s *Server) isolatedInitiator(sender, target string) bool {
	if strings.TrimSpace(target) == "" || target == sender {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	conn, ok := s.connections[sender]
	return ok && conn.isolated
}

// sendReverseConnectNack tells the requester its reverse-connect could not be
// delivered. From is set to the intended target so the requester's pending map
// (keyed by target machine id) resolves.
func (s *Server) sendReverseConnectNack(requester, target, reason string) {
	payload, err := json.Marshal(map[string]string{"reason": reason})
	if err != nil {
		return
	}
	notice, err := json.Marshal(SignalMessage{
		Type:    "reverse-connect-nack",
		From:    target,
		To:      requester,
		Payload: payload,
	})
	if err != nil {
		return
	}
	s.relayToMachine(requester, notice)
}

// broadcastToAccount forwards a message to every connected machine in the given
// account (userID), except excludeMachineID. It replaces the retired N:M
// broadcastToWorkgroup — the account (owning user) is the one and only grouping.
// Its only use is presence, so isolated machines are skipped.
func (s *Server) broadcastToAccount(userID string, message []byte, excludeMachineID string) {
	if userID == "" {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	for id, conn := range s.connections {
		if id == excludeMachineID || conn.userID != userID || conn.isolated {
			continue
		}
		select {
		case conn.send <- message:
		default:
			log.Printf("[signaling] send buffer full for %s, dropping broadcast", id)
		}
	}
}

// GetOnlineMachineIDs returns the IDs of all currently connected machines.
func (s *Server) GetOnlineMachineIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := make([]string, 0, len(s.connections))
	for id := range s.connections {
		ids = append(ids, id)
	}
	return ids
}

func (s *Server) broadcastPresence(machineID, status string) {
	msg, _ := json.Marshal(SignalMessage{
		Type:    "presence",
		From:    machineID,
		Payload: json.RawMessage(`{"status":"` + status + `"}`),
	})

	s.mu.RLock()
	defer s.mu.RUnlock()

	sender, hasSender := s.connections[machineID]
	if !hasSender {
		return
	}

	for id, conn := range s.connections {
		if id == machineID {
			continue
		}
		// Presence is only visible to same-account peers, and never to an
		// isolated machine.
		if conn.userID != sender.userID || conn.isolated {
			continue
		}
		select {
		case conn.send <- msg:
		default:
		}
	}
}

// broadcastPresenceGone announces a machine's disconnect to its same-account
// peers. Unlike broadcastPresence it does not require the sender to still be
// registered (it just left the table).
func (s *Server) broadcastPresenceGone(machineID, userID string) {
	msg, _ := json.Marshal(SignalMessage{
		Type:    "presence",
		From:    machineID,
		Payload: json.RawMessage(`{"status":"disconnected"}`),
	})

	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, conn := range s.connections {
		if id == machineID || conn.userID != userID || conn.isolated {
			continue
		}
		select {
		case conn.send <- msg:
		default:
		}
	}
}

// BroadcastMachineRenamed 通知同账号所有在线机器：某台机器被改名（name_custom）。
// 对端收到后立即刷新 workgroup 目录——否则改名后要等 60s 心跳轮询才看到新名，
// 用户在 hub 页面改完名、客户端却迟迟不更新（2026-08-16 用户反馈）。
// 广播不发给被改名机器自己（它不通过 peer 目录看自己）。改名是罕见操作，
// 广播成本可忽略；对端收不到（离线）自然退回 60s 心跳轮询。
func (s *Server) BroadcastMachineRenamed(userID, machineID, name string) {
	payload, _ := json.Marshal(map[string]string{"machineId": machineID, "name": name})
	msg, _ := json.Marshal(SignalMessage{
		Type:    "machine-renamed",
		From:    machineID,
		Payload: payload,
	})

	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, conn := range s.connections {
		if id == machineID || conn.userID != userID || conn.isolated {
			continue
		}
		select {
		case conn.send <- msg:
		default:
		}
	}
}

// storeLastPresence saves the last presence message for a machine,
// so it can be replayed to newly connecting peers.
func (s *Server) storeLastPresence(machineID string, message []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if conn, ok := s.connections[machineID]; ok {
		stored := make([]byte, len(message))
		copy(stored, message)
		conn.lastPresence = stored
	}
}

// sendExistingPeers sends the last stored presence of all connected peers
// to a newly connected machine, so it immediately learns about them.
func (s *Server) sendExistingPeers(machineID string) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	target, ok := s.connections[machineID]
	if !ok || target.isolated {
		return
	}

	for id, conn := range s.connections {
		if id == machineID {
			continue
		}

		// Only surface peers in the same account.
		if conn.userID != target.userID {
			continue
		}

		if conn.lastPresence != nil {
			select {
			case target.send <- conn.lastPresence:
			default:
				log.Printf("[signaling] send buffer full for %s, dropping peer presence", machineID)
			}
		}
	}
}

func (c *machineConn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.ws.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				// Channel closed
				c.ws.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("[signaling] write error to %s: %v", c.machineID, err)
				return
			}
		case <-ticker.C:
			c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
