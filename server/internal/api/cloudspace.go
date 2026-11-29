package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/cloudbridge"
	"github.com/vantaloom/hub/internal/models"
)

// ── Hub 云空间（Cloud Space，relay-only v1）────────────────────────────────
//
// 设计见主仓 docs/hub-cloud-space-design.md。三层门：
//   1. 账号级开通（仅管理员，默认关）——/api/admin/cloud-space/*
//   2. 机器级开放（属主自己点）——PUT /api/machines/{id}/cloud-space
//   3. 会话令牌（一机一人、短 TTL、可吊销）——POST /api/cloud-space/launch + 独立源落地
//      （HUB_SPACE_HOST，见 cloudspace_host.go）
//
// 数据面是 Hub 居中的**中继隧道**（cloudbridge，见 internal/cloudbridge）：机器在线 +
// Hub 可达就一定能用。阶段 2 的浏览器↔机器 WebRTC 直连（Vantaloom#224）在机器侧实现，
// 信令就走这条中继，Hub 不参与（见 cloudbridge.UpgradeSeam 的注释）。
//
// ⚠️ 诚实边界（设计 §7）：中继模式下 Hub 终结浏览器 TLS、向机器重放，**明文过 Hub**。
// 所以整套功能默认关、只有管理员能开通——自建 / 隐私敏感部署可以一直不开。

const (
	// cloudSpaceCookieName 是云空间会话 cookie 名（HttpOnly，只属于独立源，路径 /）。
	cloudSpaceCookieName = "vtl_space"
	// cloudSpaceSessionTTL 是会话默认有效期（短 TTL；设计建议「若干小时」，可续）。
	cloudSpaceSessionTTL = 8 * time.Hour
	// cloudSpaceTokenBytes 是云空间会话令牌的随机字节数（高熵，照 GenerateAPIKey）。
	cloudSpaceTokenBytes = 32
)

// cloudBridgeUpgrader 用于机器侧 cloudbridge 隧道的 WS 升级（与 signaling 同配置）。
var cloudBridgeUpgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
}

// ── 机器侧：cloudbridge 隧道连入 ──

// handleCloudBridgeConnect 接受机器开放进云空间后常驻的多路复用隧道。
// 自行鉴权（WS 客户端只能用 query 传 JWT）：有效 JWT + 属主 + 机器已开放。
func (s *Server) handleCloudBridgeConnect(w http.ResponseWriter, r *http.Request) {
	token := cloudSpaceWSToken(r)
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
	machineID := strings.TrimSpace(r.URL.Query().Get("machineId"))
	if machineID == "" {
		http.Error(w, `{"error":"machineId query parameter required"}`, http.StatusBadRequest)
		return
	}
	// 绑定到某台机器的令牌（一次性接入码接入的机器，isolation.go）只能给**它自己**接隧道。
	// 同一台机器的新隧道会顶掉旧的（Registry.Attach）：放它替别的机器接，就是让一台受限的
	// 机器冒充同账号的另一台，接下用户打开那台机器的云空间会话。账号级令牌本来就代表整个
	// 账号，不在此列。这条路由在公共 mux 上、不经 isolationGate，所以要在这里自己判。
	if claims.MachineID != "" && claims.MachineID != machineID {
		http.Error(w, `{"error":"token is bound to a different machine"}`, http.StatusForbidden)
		return
	}
	if ok, cerr := s.store.UserCanReachMachine(userID, machineID); cerr != nil || !ok {
		http.Error(w, `{"error":"machine not registered to this account"}`, http.StatusForbidden)
		return
	}
	optIn, owner, found, oerr := s.store.GetMachineCloudSpaceOptIn(machineID)
	if oerr != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if !found || owner != userID {
		http.Error(w, `{"error":"machine not registered to this account"}`, http.StatusForbidden)
		return
	}
	if !optIn {
		http.Error(w, `{"error":"machine has not opted in to cloud space"}`, http.StatusForbidden)
		return
	}
	// 容量预检（避免白白升级一条会被拒的 WS）。Attach 内部还会再查一次（并发安全）。
	if s.cloudBridge.Count() >= cloudbridge.MaxTunnels {
		http.Error(w, `{"error":"cloud space tunnel capacity reached"}`, http.StatusServiceUnavailable)
		return
	}
	ws, err := cloudBridgeUpgrader.Upgrade(w, r, cloudbridge.UpgradeHeader())
	if err != nil {
		log.Printf("[cloudbridge] upgrade error: %v", err)
		return
	}
	if err := s.cloudBridge.Attach(userID, machineID, ws); err != nil {
		log.Printf("[cloudbridge] attach rejected (%s): %v", machineID, err)
		ws.Close()
	}
}

// CloudBridgeConnectHandler 把隧道入口交给 main 挂到中继的直连监听上（Vantaloom#223）：
// 机器 → Hub 这一半不经 Cloudflare。直连监听前面没有任何中间件，这个处理器本来就
// 自己鉴权（见上），两条入口上行为一致。
func (s *Server) CloudBridgeConnectHandler() http.Handler {
	return http.HandlerFunc(s.handleCloudBridgeConnect)
}

// cloudSpaceWSToken 从 WS 请求取 JWT：Authorization: Bearer 头，否则 ?token=。
func cloudSpaceWSToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		parts := strings.SplitN(h, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

// ── 用户侧：状态 / 可用机器 / 铸令牌 ──

// handleCloudSpaceStatus 回当前账号的云空间状态（客户端据此决定「开放」开关是否可用）。
func (s *Server) handleCloudSpaceStatus(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	enabled, grant, err := s.store.CloudSpaceEnabled(userID)
	if err != nil {
		log.Printf("cloud-space status error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	status := models.CloudSpaceStatus{Enabled: enabled, MaxSessions: 1, SpaceReady: s.currentSpaceHost() != ""}
	if grant != nil {
		status.MaxSessions = grant.MaxSessions
		status.ExpiresAt = grant.ExpiresAt
	}
	if n, cerr := s.store.CountActiveCloudSpaceSessions(userID); cerr == nil {
		status.ActiveSessions = n
	}
	writeJSON(w, http.StatusOK, status)
}

// cloudSpaceMachine 是云空间可用机器列表的一行。
type cloudSpaceMachine struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Online   bool   `json:"online"`
	OptIn    bool   `json:"optIn"`
	// TunnelReady = 机器的 cloudbridge 隧道当前已连上（= 云空间数据面就绪）。
	TunnelReady bool `json:"tunnelReady"`
}

// handleCloudSpaceMachines 列出调用者的机器 + 在线 / 已开放 / 隧道就绪三个标志。
// 前端据此只给「已开放且在线」的机器显示「打开云空间」。
func (s *Server) handleCloudSpaceMachines(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	machines, err := s.store.ListMachinesByUser(userID)
	if err != nil {
		log.Printf("cloud-space machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	online := s.onlineSet()
	out := make([]cloudSpaceMachine, 0, len(machines))
	for _, m := range machines {
		out = append(out, cloudSpaceMachine{
			ID:          m.ID,
			Name:        m.Name,
			Platform:    m.Platform,
			Arch:        m.Arch,
			Online:      online[m.ID],
			OptIn:       m.CloudSpaceOptIn,
			TunnelReady: s.cloudBridge.HasTunnel(m.ID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": out})
}

// handleSetMachineCloudSpaceOptIn 设置/清除一台机器的云空间开放标志（属主自己点）。
// 关闭即吊销该机器全部活跃会话 + 断 cloudbridge 隧道（设计 §4.2 / §5.4）。
func (s *Server) handleSetMachineCloudSpaceOptIn(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	machineID := r.PathValue("id")
	var req struct {
		OptIn bool `json:"optIn"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	ok, err := s.store.SetMachineCloudSpaceOptIn(userID, machineID, req.OptIn)
	if err != nil {
		log.Printf("set opt-in error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "machine not found"})
		return
	}
	action := models.CloudSpaceActionOptOut
	if req.OptIn {
		action = models.CloudSpaceActionOptIn
	}
	_ = s.store.AppendCloudSpaceAudit(userID, action, userID, machineID, "")
	if !req.OptIn {
		// 撤销开放：立即吊销该机器会话 + 断隧道。
		s.revokeMachineCloudSpace(machineID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "optIn": req.OptIn})
}

// handleCloudSpaceLaunch 铸一枚绑定到 (user, machine)、短 TTL、可吊销的云空间会话令牌。
// 校验链（禁静默兜底，任何一关失败都明说）：账号已开通且未过期未超并发 → 机器属于本人
// 且已开放 → 机器在线。
func (s *Server) handleCloudSpaceLaunch(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		MachineID string `json:"machineId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	req.MachineID = strings.TrimSpace(req.MachineID)
	if req.MachineID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "machineId is required"})
		return
	}
	// 没有独立源就没有地方承载机器页面：明说，且一个会话都不铸（cloudspace_host.go）。
	if s.currentSpaceHost() == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "这个 Hub 还没有配置云空间的独立地址，暂时无法打开。"})
		return
	}

	enabled, grant, err := s.store.CloudSpaceEnabled(userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !enabled {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "你的账号还没有开通云空间，请联系管理员开通。"})
		return
	}
	if ok, cerr := s.store.UserCanReachMachine(userID, req.MachineID); cerr != nil || !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "机器不存在或不属于你"})
		return
	}
	optIn, _, found, oerr := s.store.GetMachineCloudSpaceOptIn(req.MachineID)
	if oerr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "机器不存在"})
		return
	}
	if !optIn {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "这台机器还没有开放进云空间，请先在它的客户端里开启。"})
		return
	}
	if !s.onlineSet()[req.MachineID] {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "机器当前离线（信令未连接），无法打开云空间。"})
		return
	}

	// 撞上并发上限时新的顶替最旧的：打开的人就是已在控制台登录的账号本人，而关掉标签页
	// 不会结束会话（cookie 会话活到 TTL）——拒绝 = 关一次标签页就被锁在门外好几个小时。
	// 上限管的「同时在用几个」不变：被顶替的那一页下一个请求就是 401。放在所有校验之后，
	// 打不开的请求不顶掉任何人。
	if active, _ := s.store.CountActiveCloudSpaceSessions(userID); active >= grant.MaxSessions {
		superseded, rerr := s.store.RevokeOldestCloudSpaceSessions(userID, grant.MaxSessions-1)
		if rerr != nil {
			log.Printf("supersede cloud-space sessions error: %v", rerr)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		for _, id := range superseded {
			_ = s.store.AppendCloudSpaceAudit(userID, models.CloudSpaceActionSessionRevoke, userID, req.MachineID, id+" superseded")
		}
	}

	tok, err := genCloudSpaceToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	sess, err := s.store.CreateCloudSpaceSession(userID, req.MachineID, auth.HashAPIKey(tok), cloudSpaceSessionTTL, extractClientIP(r), r.UserAgent())
	if err != nil {
		log.Printf("create cloud-space session error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	_ = s.store.AppendCloudSpaceAudit(userID, models.CloudSpaceActionSessionOpen, userID, req.MachineID, sess.ID)

	writeJSON(w, http.StatusCreated, map[string]any{
		"url":       s.spaceLaunchURL(r, tok),
		"expiresAt": sess.ExpiresAt,
	})
}

// ── 云空间独立源：落地与反代（入口在 cloudspace_host.go）──

// sessionFromCookie 从云空间 cookie 取出一个仍然有效的会话；无 / 失效返回 nil。
func (s *Server) sessionFromCookie(r *http.Request) *models.CloudSpaceSession {
	c, err := r.Cookie(spaceCookieName(r))
	if err != nil || c.Value == "" {
		return nil
	}
	sess, err := s.store.GetValidCloudSpaceSessionByTokenHash(auth.HashAPIKey(c.Value))
	if err != nil {
		log.Printf("space cookie lookup error: %v", err)
		return nil
	}
	return sess
}

// proxyToMachine 把一个已鉴权的浏览器请求经 cloudbridge 隧道反代到目标机器。
//
// 在交给隧道之前：剥掉浏览器自带的 X-Vantaloom-* / X-Loom-* / X-Relay-* 头与 Hub
// cookie / Authorization，再注入 Hub 为这次会话背书的身份（云空间标记 + 用户 + 会话 +
// 机器）。权限与在机器上操作一样（用户 2026-10-19 拍板）：Hub 不再注入任何权限姿态，
// 机器按会话自己的档跑，只拦会切断这条连接本身的写入口（主仓 cloud_space_gate.go）。
func (s *Server) proxyToMachine(w http.ResponseWriter, r *http.Request, sess *models.CloudSpaceSession, targetPath string) {
	if s.spaceTouch.due(sess.ID, time.Now()) {
		_ = s.store.TouchCloudSpaceSession(sess.ID)
	}

	// 剥：浏览器不能自己带这些进机器。
	r.Header.Del("Cookie")
	r.Header.Del("Authorization")
	// X-Loom-* / X-Relay-*：机器的对端面把它们当成「哪台机器在调我」的可信标识，
	// 浏览器绝不能自己带进去（机器侧隧道客户端也会再剥一次）。
	for k := range r.Header {
		canonical := http.CanonicalHeaderKey(k)
		if strings.HasPrefix(canonical, "X-Vantaloom-") || strings.HasPrefix(canonical, "X-Loom-") || strings.HasPrefix(canonical, "X-Relay-") {
			r.Header.Del(k)
		}
	}
	// 注入：Hub 为这次会话背书的身份。
	r.Header.Set("X-Vantaloom-Cloud-Space", "1")
	r.Header.Set("X-Vantaloom-Cloud-Space-User", sess.UserID)
	r.Header.Set("X-Vantaloom-Cloud-Space-Session", sess.ID)
	r.Header.Set("X-Vantaloom-Cloud-Space-Machine", sess.MachineID)

	err := s.cloudBridge.Proxy(w, r, sess.MachineID, targetPath)
	if err == nil {
		return // 响应已经（至少部分）写给浏览器了
	}
	switch {
	case errors.Is(err, cloudbridge.ErrNoTunnel):
		writeSpaceMessage(w, http.StatusServiceUnavailable, "机器通道未就绪",
			"这台机器的云空间通道还没连上。请确认它在线、已开放进云空间，机器端的云空间连接建立后再重试。")
	case errors.Is(err, cloudbridge.ErrTunnelFull):
		writeSpaceMessage(w, http.StatusServiceUnavailable, "连接繁忙",
			"这台机器的云空间通道并发已满，请稍后重试。")
	default:
		log.Printf("space proxy error (machine=%s path=%s): %v", sess.MachineID, targetPath, err)
		writeSpaceMessage(w, http.StatusBadGateway, "暂时无法连接", "与机器之间的云空间通道出错了，请稍后重试。")
	}
}

// spaceTouchThrottle 让会话的「最后活跃」每分钟至多写一次库：机器前端加载时几十个
// 并发请求，原先每个都写一次，就是几十个并发写。零值可用。
type spaceTouchThrottle struct {
	mu   sync.Mutex
	last map[string]time.Time
}

const spaceTouchEvery = time.Minute

func (t *spaceTouchThrottle) due(id string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		t.last = make(map[string]time.Time)
	}
	if at, ok := t.last[id]; ok && now.Sub(at) < spaceTouchEvery {
		return false
	}
	if len(t.last) >= 1024 {
		for k, at := range t.last {
			if now.Sub(at) >= spaceTouchEvery {
				delete(t.last, k)
			}
		}
	}
	t.last[id] = now
	return true
}

// ── 管理员开通台 ──

// handleAdminListCloudSpaceGrants 列出全部开通记录（带用户名/邮箱 + 活跃会话数）。
func (s *Server) handleAdminListCloudSpaceGrants(w http.ResponseWriter, r *http.Request) {
	grants, err := s.store.ListCloudSpaceGrants()
	if err != nil {
		log.Printf("admin list cloud-space grants error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if grants == nil {
		grants = make([]models.CloudSpaceGrantView, 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

// handleAdminSetCloudSpaceGrant 开通 / 停用一个用户的云空间（可带并发上限与到期）。
// 停用（enabled=false）立即吊销该用户全部活跃会话 + 断其机器的 cloudbridge 隧道。
func (s *Server) handleAdminSetCloudSpaceGrant(w http.ResponseWriter, r *http.Request) {
	actorID := auth.UserIDFromContext(r.Context())
	targetUser := r.PathValue("userId")
	var req struct {
		Enabled     bool    `json:"enabled"`
		MaxSessions int     `json:"maxSessions"`
		ExpiresAt   *string `json:"expiresAt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if _, err := s.store.GetUserByID(targetUser); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if req.MaxSessions < 1 {
		req.MaxSessions = 1
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil && strings.TrimSpace(*req.ExpiresAt) != "" {
		t, perr := time.Parse(time.RFC3339, strings.TrimSpace(*req.ExpiresAt))
		if perr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expiresAt 不是合法的 RFC3339 时间"})
			return
		}
		expiresAt = &t
	}

	if err := s.store.SetCloudSpaceGrant(targetUser, req.Enabled, req.MaxSessions, expiresAt, actorID); err != nil {
		log.Printf("set cloud-space grant error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	action := models.CloudSpaceActionGrant
	if !req.Enabled {
		action = models.CloudSpaceActionRevokeGrant
	}
	detail, _ := json.Marshal(map[string]any{"maxSessions": req.MaxSessions, "expiresAt": req.ExpiresAt})
	_ = s.store.AppendCloudSpaceAudit(actorID, action, targetUser, "", string(detail))

	// 停用立即生效：吊销该用户全部会话 + 断其机器隧道（设计 §3.2 / §5.4）。
	if !req.Enabled {
		_, _ = s.store.RevokeCloudSpaceSessionsForUser(targetUser)
		if machines, merr := s.store.ListMachinesByUser(targetUser); merr == nil {
			for _, m := range machines {
				s.cloudBridge.DisconnectMachine(m.ID)
			}
		}
	}

	grant, _ := s.store.GetCloudSpaceGrant(targetUser)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "grant": grant})
}

// handleAdminCloudSpaceAudit 返回最近的云空间审计（?limit=，默认 100，上限 500）。
func (s *Server) handleAdminCloudSpaceAudit(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	entries, err := s.store.ListCloudSpaceAudit(limit)
	if err != nil {
		log.Printf("admin cloud-space audit error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if entries == nil {
		entries = make([]models.CloudSpaceAuditEntry, 0)
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// ── 小工具 ──

// revokeMachineCloudSpace 吊销一台机器的全部活跃云空间会话并断掉它的 cloudbridge 隧道。
// opt-out、删机器、管理员删机器都调它（设计 §5.4）。
func (s *Server) revokeMachineCloudSpace(machineID string) {
	if _, err := s.store.RevokeCloudSpaceSessionsForMachine(machineID); err != nil {
		log.Printf("revoke machine cloud-space sessions error (%s): %v", machineID, err)
	}
	s.cloudBridge.DisconnectMachine(machineID)
}

// genCloudSpaceToken 生成一枚高熵的云空间会话令牌（hex；只以 sha256 入库）。
func genCloudSpaceToken() (string, error) {
	b := make([]byte, cloudSpaceTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "vtl_space_" + hex.EncodeToString(b), nil
}

// isSecureRequest 判断对外是不是 https（决定 cookie 的 Secure 标志）。生产走
// Cloudflare Tunnel 会带 X-Forwarded-Proto: https；本机自测明文回环则为 http。
func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(firstHeaderValue(r.Header.Get("X-Forwarded-Proto"))), "https")
}

// writeSpaceMessage 渲染一个自包含的云空间状态页（复用 share 的内联样式）。
// 覆盖掉 ServeHTTP 预置的 application/json；noindex（私下入口不该被收录）。
func writeSpaceMessage(w http.ResponseWriter, status int, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width,initial-scale=1">`)
	b.WriteString(`<meta name="robots" content="noindex,nofollow"><title>`)
	b.WriteString(html.EscapeString(title + " · Vantaloom 云空间"))
	b.WriteString(`</title><style>`)
	b.WriteString(shareCSS)
	b.WriteString(`</style></head><body><main class="center"><div class="brand">Vantaloom 云空间</div><h1>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</h1><p>`)
	b.WriteString(html.EscapeString(msg))
	b.WriteString(`</p></main></body></html>`)
	_, _ = w.Write([]byte(b.String()))
}
