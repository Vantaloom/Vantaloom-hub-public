package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/cloudbridge"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

type Server struct {
	store     *store.Store
	signaling *signaling.Server
	relay     *relay.Server
	mux       *http.ServeMux
	// skillsDir is the read-only directory of official skills served via
	// GET /api/skills and GET /api/skills/{name} (see skills.go).
	skillsDir string
	// pluginsDir 是只读的官方插件托管目录（每个包一个 .vtlx），由
	// GET /api/plugins 与 GET /api/plugins/{file} 对外提供。pluginCache 按
	// (体积, mtime) 缓存派生出来的索引条目——生成索引要全文件哈希，而那两条
	// 路由是免鉴权的。See plugins.go.
	pluginsDir  string
	pluginCache *pluginCatalogCache
	// netStatus 是各机器随心跳上报的连接概况（只在内存，见 netstatus.go）。
	netStatus *netStatusStore
	// telemetry rate-limits the unauthenticated POST /api/telemetry ingest
	// endpoint per device id / coarse IP (see telemetry.go).
	telemetry *telemetryLimiter
	// hookFire rate-limits the unauthenticated POST /api/hooks/{machineId}/{token}/fire
	// relay endpoint per target machine id (see hooks.go).
	hookFire *telemetryLimiter
	// searchURL/searchKey configure the upstream Tavily-shaped search API the
	// metered POST /api/search gateway forwards to (see search_gateway.go).
	searchURL string
	searchKey string

	// cloudBridge 是 Hub 云空间（relay-only v1）的数据面注册表：机器常驻的多路
	// 复用隧道按 machineID 登记在这里，独立源上的反代把浏览器请求派进去。见 cloudspace.go
	// 与 internal/cloudbridge。
	cloudBridge *cloudbridge.Registry
	// spaceTouch 节流会话「最后活跃」的写库（cloudspace.go）。
	spaceTouch spaceTouchThrottle
	// spacePanels 是云空间里插件工程面板的通道钥匙（cloudspace_panel.go）。零值可用。
	spacePanels spacePanelKeys
	// spaceHost 是云空间的独立源（HUB_SPACE_HOST，规范化后的 host[:port]）；空 = 云空间
	// 数据面不对外。见 cloudspace_host.go。
	spaceHost string

	// 注册 / 登录加固（Vantaloom-hub#1，见 auth_register.go）。
	// mailer 为 nil = 没配发信；verifyEmail 为真时注册因此关闭（第一个账号除外）。
	mailer           mailer.Sender
	verifyEmail      bool
	registrationOpen bool
	emailPolicy      *emailPolicy
	emailCodes       *emailCodeStore
	loginLimit       *loginLimiter
	policyMu         sync.RWMutex

	// 官方渠道（Vantaloom-hub#3 #6）：签名会话表、并发上限、上游客户端。见 official.go。
	official *officialState

	// downloads 缓存首页「立即安装」要的各平台安装包直链（Vantaloom-hub#15，见 downloads.go）。
	downloads *downloadsCache

	// relayEpochs / relayWatch：叫机器重建中继连接（relay_reactivate.go）。
	relayEpochs    *relayEpochs
	relayWatch     *relayWatchdog
	relayTraffic   *relayTrafficTracker
	reactivateCd   *reactivateCooldownStore
	npmMirror      http.Handler
	runtimeOverlay *RuntimeOverlayConfig
	stats          *netstats.Tracker
}

func NewServer(st *store.Store, sig *signaling.Server, relaySrv *relay.Server, skillsDir, pluginsDir, searchURL, searchKey string) *Server {
	rt := newRelayTrafficTracker(st)
	if relaySrv != nil {
		relaySrv.SetTrafficObserver(
			func(userID string, bytesDelta int64) { rt.addBytes(userID, bytesDelta) },
			func(userID, machineID string, ok bool, reason string) {
				if st != nil {
					st.RecordRelayEvent(userID, machineID, "circuit", 0, ok, reason)
				}
			},
		)
	}
	s := &Server{
		store:        st,
		signaling:    sig,
		relay:        relaySrv,
		mux:          http.NewServeMux(),
		skillsDir:    skillsDir,
		pluginsDir:   pluginsDir,
		pluginCache:  newPluginCatalogCache(),
		netStatus:    newNetStatusStore(),
		downloads:    newDownloadsCache(),
		telemetry:    newTelemetryLimiter(),
		hookFire:     newTelemetryLimiter(),
		searchURL:        searchURL,
		searchKey:        searchKey,
		verifyEmail:      true,
		registrationOpen: true,
		emailPolicy:      newEmailPolicy(defaultRegisterEmailDomains),
		emailCodes:   newEmailCodeStore(0),
		loginLimit:   newLoginLimiter(),
		cloudBridge:  cloudbridge.NewRegistry(),
		official:     newOfficialState(),
		relayEpochs:  newRelayEpochs(),
		relayWatch:   newRelayWatchdog(),
		relayTraffic: rt,
		reactivateCd: newReactivateCooldownStore(),
	}
	s.routes()
	return s
}

// CloudBridge 暴露云空间隧道注册表，供 main.go 在 GC / 关停等处引用。
func (s *Server) CloudBridge() *cloudbridge.Registry { return s.cloudBridge }

// SetStatsTracker 绑定统一的多渠道流量与异常审计追踪器。
func (s *Server) SetStatsTracker(tr *netstats.Tracker) {
	s.policyMu.Lock()
	s.stats = tr
	s.policyMu.Unlock()
}

func (s *Server) statsTracker() *netstats.Tracker {
	s.policyMu.RLock()
	tr := s.stats
	s.policyMu.RUnlock()
	return tr
}

// LiveEndpointCounts 返回当前信令在线机器数与活跃云空间隧道数。
func (s *Server) LiveEndpointCounts() (signalingOnline int, cloudTunnels int) {
	if s.signaling != nil {
		signalingOnline = len(s.signaling.GetOnlineMachineIDs())
	}
	if s.cloudBridge != nil {
		cloudTunnels = s.cloudBridge.Count()
	}
	return signalingOnline, cloudTunnels
}

// SetRuntimeBuiltinSearch 热更新内置搜索渠道（VANTALOOM_HUB_SEARCH_URL / _KEY 的内网后台覆盖）。
func (s *Server) SetRuntimeBuiltinSearch(endpoint, apiKey string) {
	s.policyMu.Lock()
	s.searchURL = strings.TrimSpace(endpoint)
	s.searchKey = strings.TrimSpace(apiKey)
	s.policyMu.Unlock()
}

// RegistrationConfig 是 main.go 从环境变量组装好的注册配置。
type RegistrationConfig struct {
	// Mailer 为 nil 表示没有配置发信。
	Mailer mailer.Sender
	// VerifyEmail 为 false 时注册不要求验证码（HUB_REGISTER_EMAIL_VERIFY=off，给自建 Hub）。
	VerifyEmail bool
	// DailyMailLimit 是全站每天最多发几封验证码；<=0 用缺省值。
	DailyMailLimit int
}

// ConfigureRegistration 装上发信器与注册策略，返回一行给启动日志的摘要。
// 邮箱后缀白名单读 HUB_REGISTER_EMAIL_DOMAINS（见 emailpolicy.go）。
func (s *Server) ConfigureRegistration(cfg RegistrationConfig) string {
	s.policyMu.Lock()
	s.mailer = cfg.Mailer
	s.verifyEmail = cfg.VerifyEmail
	s.registrationOpen = true
	s.emailPolicy = emailPolicyFromEnv()
	s.emailCodes = newEmailCodeStore(cfg.DailyMailLimit)
	s.policyMu.Unlock()
	state := "email verification ON"
	switch {
	case !cfg.VerifyEmail:
		state = "email verification OFF"
	case cfg.Mailer == nil:
		state = "email verification ON but NO MAILER — registration is CLOSED (except the very first account)"
	}
	return fmt.Sprintf("%s; daily mail limit %d; allowed domains: %s", state, s.emailCodes.globalDay, s.emailPolicy.describe())
}

// SetRuntimeAuthPolicy 热更新注册开关与邮箱验证要求（由本机内部运维台调用，立即生效）。
func (s *Server) SetRuntimeAuthPolicy(verifyEmail, registrationOpen bool) {
	s.policyMu.Lock()
	s.verifyEmail = verifyEmail
	s.registrationOpen = registrationOpen
	s.policyMu.Unlock()
}

// SetRuntimeMailerAndDomains 热更新内置 SMTP 发信器、全站每日发信上限与允许注册的邮箱后缀白名单（无需重启）。
func (s *Server) SetRuntimeMailerAndDomains(m mailer.Sender, dailyLimit int, allowedDomains string) {
	var pol *emailPolicy
	if strings.TrimSpace(allowedDomains) != "" {
		pol = newEmailPolicy(strings.Split(allowedDomains, ","))
	} else {
		pol = emailPolicyFromEnv()
	}
	s.policyMu.Lock()
	s.mailer = m
	s.emailPolicy = pol
	if s.emailCodes != nil {
		s.emailCodes.setGlobalDayLimit(dailyLimit)
	}
	s.policyMu.Unlock()
}

// GetRuntimeAuthPolicy 返回当前运行期注册策略与发信器是否就绪。
func (s *Server) GetRuntimeAuthPolicy() (verifyEmail, registrationOpen, mailerConfigured bool) {
	s.policyMu.RLock()
	defer s.policyMu.RUnlock()
	return s.verifyEmail, s.registrationOpen, s.mailer != nil
}

// RuntimeOverviewCounts 返回当前信令在线机器数与中继控制流数，供本机运维台观测健康度。
func (s *Server) RuntimeOverviewCounts() (onlineMachines, relayControls int) {
	if s.signaling != nil {
		onlineMachines = len(s.signaling.GetOnlineMachineIDs())
	}
	if s.relay != nil {
		relayControls = s.relay.ActiveControlCount()
	}
	return onlineMachines, relayControls
}

// FillUserTwoFactorFlags 补齐用户列表的双因素开启标记（供本机应急运维台复用）。
func (s *Server) FillUserTwoFactorFlags(users []models.User) {
	s.fillTwoFactorFlags(users)
}

// SetNpmMirrorHandler 挂载可选的 Vantaloom npm 运行时更新镜像只读处理器（/api/npm-mirror/*）。
func (s *Server) SetNpmMirrorHandler(h http.Handler) {
	s.policyMu.Lock()
	s.npmMirror = h
	s.policyMu.Unlock()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// CORS
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Range")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// 直接拦截 /api/npm-mirror（含 @vantaloom%2fruntime-* 的百分号编码路径），避免 ServeMux 触发 301 路径清洗。
	if r.URL.Path == "/api/npm-mirror" || strings.HasPrefix(r.URL.Path, "/api/npm-mirror/") {
		s.policyMu.RLock()
		nm := s.npmMirror
		s.policyMu.RUnlock()
		if nm != nil {
			nm.ServeHTTP(w, r)
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "Hub npm 更新镜像当前未启用",
			"code":  "npm_mirror_disabled",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Public routes（注册 / 登录的加固见 auth_register.go）
	s.mux.HandleFunc("POST /api/auth/register/code", s.handleSendRegisterCode)
	s.mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)

	// Health check
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "vantaloom-hub"})
	})

	// Device connection (from Vantaloom client)
	s.mux.HandleFunc("POST /api/connect", s.handleDeviceConnect)

	// 中继坐标（免鉴权）：临时连接的匿名会合要在没有账号的情况下取到中继地址。
	// 返回的两项都是公开信息（公网 UDP 监听口 + 证书公钥哈希）。See overlayconfig.go.
	s.mux.HandleFunc("GET /api/overlay/rendezvous", s.handleOverlayRendezvous)

	// Official skills (read-only public catalog). Served on the public mux with
	// NO auth — these are the official SKILL.md sources the local app's
	// skills.NewHubSource(<hub>/api/skills) lists and fetches. See skills.go.
	s.mux.HandleFunc("GET /api/skills", s.handleListSkills)
	s.mux.HandleFunc("GET /api/skills/{name}", s.handleGetSkill)

	// 官方插件托管（只读公开目录，与 skills 同形）：JSON 索引 + .vtlx 原始字节。
	// **免鉴权**的理由与 extdocs 一致——要评估「值不值得装」的人不该先注册。
	// 裸 `/api/plugins/`（链接被截断）单独接一条：{file} 通配符匹配不到空段，
	// 不接的话它会落进下面 `s.mux.Handle("/", RequireAuth(protected))` 的兜底
	// 变成一条 401 JSON，让人以为是「没登录」。See plugins.go.
	s.mux.HandleFunc("GET /api/plugins", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{$}", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{file}", s.handleGetPlugin)
	s.mux.HandleFunc("GET /api/plugins/by-id/{id}", s.handleGetPluginByID)
	// 示例插件（开发参考，不进插件市场）：<pluginsDir>/examples。See plugins.go examplesDir。
	s.mux.HandleFunc("GET /api/plugin-examples", s.handleListPluginExamples)
	s.mux.HandleFunc("GET /api/plugin-examples/{$}", s.handleListPluginExamples)
	s.mux.HandleFunc("GET /api/plugin-examples/{file}", s.handleGetPluginExample)

	// Extension developer docs (ExtensionDoc), public + agent-friendly: the
	// content is embedded markdown and the index is derived from frontmatter.
	// The two literal paths are registered alongside the {slug} wildcard — Go
	// 1.22 mux precedence gives literals priority, so they can't be shadowed by
	// a page slug. See extdocs.go.
	// 首页「立即安装」：各平台安装包的直链 + 当前版本（免鉴权，同首页一样谁都能看）。See downloads.go.
	s.mux.HandleFunc("GET /api/downloads/latest", s.handleLatestDownloads)

	s.mux.HandleFunc("GET /api/extension-docs", s.handleListExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/llms.txt", s.handleExtensionDocsLLMs)
	s.mux.HandleFunc("GET /api/extension-docs/all.md", s.handleAllExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/{slug}", s.handleGetExtensionDoc)

	// Network-diagnostic telemetry (opt-in, non-private). INGEST takes no login
	// (a local app may report pre-auth) and is body-capped + rate-limited inside
	// the handler. The READ endpoints are registered on the PUBLIC mux too because
	// they accept EITHER an admin JWT OR a SERVICE token (= the Hub JWT secret);
	// the latter is not a JWT, so the JWT middleware can't gate them — they do
	// their own auth via telemetryAuthorized. See telemetry.go.
	s.mux.HandleFunc("POST /api/telemetry", s.handleIngestTelemetry)
	s.mux.HandleFunc("GET /api/telemetry", s.handleListTelemetry)
	s.mux.HandleFunc("GET /api/telemetry/{id}", s.handleGetTelemetry)

	// External hook fire (relayed to a machine's local app). NO auth: the token
	// IS the secret, exactly like the local endpoint. The Hub relays the (capped)
	// POST body into the target machine's local /v1/agent/hooks/{token}/fire so
	// {{payload}} reaches the woken agent. Best-effort per-machine rate limited.
	// See hooks.go.
	s.mux.HandleFunc("POST /api/hooks/{machineId}/{token}/fire", s.handleFireHook)

	// WebSocket signaling — presence (WS liveness = the ONLY online source) +
	// hub-originated api-request envelopes (hook fire).
	s.mux.HandleFunc("GET /api/ws/signal", s.signaling.HandleWebSocket)

	// 云空间数据面隧道（relay-only v1）：机器开放进云空间后，常驻一条多路复用 WS
	// 隧道，承载云空间独立源上的浏览器请求。注册在公共 mux（非 protected）——WebSocket 客户端
	// 只能用 query param 传 JWT，RequireAuth 只认 header 会 401；与 /api/ws/signal、
	// /api/loom-relay 同模式，鉴权在处理器内部自己做。See cloudspace.go。
	s.mux.HandleFunc("GET /api/cloudbridge/connect", s.handleCloudBridgeConnect)

	// 云空间的落地与反代住在**独立源**上（HUB_SPACE_HOST，见 cloudspace_host.go 与
	// WithCloudSpaceHost），控制台域名上不反代任何机器页面。这里的 /space 与 /space/*
	// 只剩一句指路的话（旧链接 / 手打的地址）；main.go 的顶层 mux 仍把这两棵子树转给本
	// Server，免得落进静态兜底 SPA 回落成 index.html。
	s.mux.HandleFunc("/space", s.handleConsoleSpace)
	s.mux.HandleFunc("/space/{path...}", s.handleConsoleSpace)

	// 公开分享页（会话分享，0.16.54）。**无鉴权**：高熵的 id 本身就是准入凭据。
	// 它不在 /api/ 或 /v1/ 下，所以 main.go 的顶层 mux 还要把 "/share/" 这棵子树
	// 转给本 Server，否则请求会落进静态文件兜底（SPA 回落成 index.html）。
	// 注册在公共 mux 上：下面那条 `s.mux.Handle("/", RequireAuth(protected))` 是
	// 兜底模式，Go 1.22 的最具体优先规则让这条精确路由稳稳压过它。See share.go.
	s.mux.HandleFunc("GET /share/{id}", s.handleSharePage)
	// 裸 `/share/`（链接被截断了）走同一张 404 页。不接的话它会落进下面的兜底
	// 鉴权路由变成一条 401 JSON——那会让用户以为是「没登录」，而真相是链接不全。
	s.mux.HandleFunc("GET /share/{$}", s.handleSharePage)

	// 官方渠道网关（Vantaloom-hub#3 #6）：**自己鉴权**（签名会话），不走 JWT 中间件。
	// 同一个处理器还挂在中继的直连监听上（main.go），国内用户不经 Cloudflare 直连。
	s.mux.Handle("/api/official/v1/", s.OfficialGateway())

	// Protected routes (require JWT)
	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/auth/me", s.handleMe)
	protected.HandleFunc("POST /api/auth/renew", s.handleRenewToken)
	protected.HandleFunc("POST /api/auth/password", s.handleChangePassword)
	// 双因素认证（twofactor.go）。
	protected.HandleFunc("GET /api/auth/2fa", s.handleTwoFactorStatus)
	protected.HandleFunc("POST /api/auth/2fa/setup", s.handleTwoFactorSetup)
	protected.HandleFunc("POST /api/auth/2fa/enable", s.handleTwoFactorEnable)
	protected.HandleFunc("POST /api/auth/2fa/disable", s.handleTwoFactorDisable)
	protected.HandleFunc("POST /api/auth/2fa/recovery-codes", s.handleTwoFactorRecoveryCodes)

	// Machines
	protected.HandleFunc("GET /api/machines", s.handleListMachines)
	protected.HandleFunc("GET /api/machines/peers", s.handleListPeerMachines)
	protected.HandleFunc("GET /api/machines/authorize", s.handleAuthorizeMachine)
	protected.HandleFunc("POST /api/machines/token", s.handleCreateMachineToken)
	// 机器隔离 + 一次性接入码（2026-10）。See isolation.go.
	protected.HandleFunc("POST /api/machines/enrollment-code", s.handleCreateEnrollmentCode)
	protected.HandleFunc("PUT /api/machines/{id}/isolation", s.handleSetMachineIsolation)
	protected.HandleFunc("DELETE /api/machines/{id}", s.handleDeleteMachine)
	protected.HandleFunc("PUT /api/machines/{id}", s.handleRenameMachine)
	protected.HandleFunc("POST /api/machines/reactivate", s.handleUserReactivateConnections)

	// API Keys
	protected.HandleFunc("GET /api/keys", s.handleListApiKeys)
	protected.HandleFunc("POST /api/keys", s.handleCreateApiKey)
	protected.HandleFunc("DELETE /api/keys/{id}", s.handleDeleteApiKey)

	// Machine metadata heartbeat (last_heartbeat + overlay fingerprint/LAN
	// endpoints + IPs; NOT an online signal — WS liveness is).
	protected.HandleFunc("POST /api/machines/heartbeat", s.handleMachineHeartbeat)

	// 机器开放/撤销进云空间（设计 §4.2）：属主自己点的机器级开关。关掉即吊销该机器
	// 全部活跃云空间会话 + 断 cloudbridge 隧道。客户端 UI 在主仓；这里只有 API。
	protected.HandleFunc("PUT /api/machines/{id}/cloud-space", s.handleSetMachineCloudSpaceOptIn)

	// 云空间（protected）：状态查询、可用机器列表、铸云空间会话令牌。
	protected.HandleFunc("GET /api/cloud-space/status", s.handleCloudSpaceStatus)
	protected.HandleFunc("GET /api/cloud-space/machines", s.handleCloudSpaceMachines)
	protected.HandleFunc("POST /api/cloud-space/launch", s.handleCloudSpaceLaunch)

	// 余额与用量（余额 = 计费搜索的扣费来源；0.16.63 下线转卖模型 API 后它仍然
	// 是活的：POST /api/search 按次从这里扣钱，兑换码往这里充值）。
	protected.HandleFunc("GET /api/billing/balance", s.handleBillingBalance)
	protected.HandleFunc("GET /api/billing/usage", s.handleBillingUsage)
	protected.HandleFunc("GET /api/billing/logs", s.handleBillingLogs)
	protected.HandleFunc("POST /api/billing/redeem", s.handleBillingRedeem)
	protected.HandleFunc("GET /api/relay/traffic", s.handleRelayTraffic)

	// 官方渠道 + 订阅（Vantaloom-hub#3 #4 #6）：可用模型 / 套餐 / 我的订阅，以及本机换签名会话。
	protected.HandleFunc("GET /api/official/catalog", s.handleOfficialCatalog)
	protected.HandleFunc("GET /api/official/subscription", s.handleOfficialSubscription)
	protected.HandleFunc("POST /api/official/session", s.handleOfficialSession)

	// Metered search gateway: charges a flat per-search price, then forwards to a
	// Tavily-shaped upstream and returns its JSON verbatim. See search_gateway.go.
	protected.HandleFunc("POST /api/search", s.handleSearch)

	// Per-account synced user preferences (machine-independent UI prefs:
	// appearance theme, dark/light mode …): one JSON blob per user, atomic
	// last-write-wins by client timestamp. See userprefs.go.
	protected.HandleFunc("GET /api/user/preferences", s.handleGetUserPrefs)
	protected.HandleFunc("PUT /api/user/preferences", s.handlePutUserPrefs)

	// 模型路由云端同步（0.15.38，客户端默认关闭的危险操作）：按条目的共享账本，
	// 一次往返完成推 + 拉。删除靠墓碑，云端绝不把「这次没上传」理解成删除。
	// See modelroutesync.go.
	protected.HandleFunc("POST /api/model-routes/sync", s.handleModelRouteSync)
	protected.HandleFunc("DELETE /api/model-routes/sync", s.handleModelRouteSyncPurge)
	protected.HandleFunc("GET /api/model-routes/sync/stats", s.handleModelRouteSyncStats)

	// 公网直连一键开启辅助（0.14.1）：观察 IP + 公网 QUIC 可达性探测。
	// See overlayassist.go.
	protected.HandleFunc("GET /api/overlay/observed-ip", s.handleOverlayObservedIP)
	protected.HandleFunc("POST /api/overlay/probe", s.handleOverlayProbe)

	// 中继坐标下发（loomnet 中继连接方式的 Hub 侧）：返回 LOOM_RELAY_QUIC_ADDR
	// / LOOM_RELAY_WSS_URL 环境变量配置的中继地址；两者都空时 relay=null
	// （客户端据此判断中继不可用）。See overlayconfig.go.
	protected.HandleFunc("GET /api/overlay/config", s.handleOverlayConfig)

	// 中继 WSS 端点（QUIC 不可达时的 TCP 回退，经 Cloudflare Tunnel）。
	// 每个 WebSocket 连接 = 一条 relay 流。JWT 认证在 relay.HandleWebSocket
	// 内部完成（从 Authorization header 或 query param `jwt` 取）。
	// 注册在公共 mux（非 protected），因为 WebSocket 客户端只能通过 query
	// param 传 JWT（无法设 Authorization header），RequireAuth 中间件只认
	// header 会 401。与 /api/ws/signal 同模式：自己做 JWT 认证。
	s.mux.HandleFunc("GET /api/loom-relay", s.handleRelayWSS)

	// 会话分享（0.16.54）：本机上传一段紧凑转录，Hub 存原文并回一条公开链接。
	// 创建/列出/删除都要登录；公开的渲染页 GET /share/{id} 注册在公共 mux 上
	// （见下）。See share.go.
	protected.HandleFunc("POST /api/share", s.handleCreateShare)
	protected.HandleFunc("GET /api/share", s.handleListShares)
	protected.HandleFunc("DELETE /api/share/{id}", s.handleDeleteShare)

	// Issue feedback (问题反馈)
	protected.HandleFunc("POST /api/issues", s.handleCreateIssue)
	protected.HandleFunc("GET /api/issues", s.handleListIssues)
	protected.HandleFunc("POST /api/issues/{id}/images", s.handleUploadIssueImage)
	protected.HandleFunc("GET /api/issues/{id}/images/{imageId}", s.handleGetIssueImage)
	protected.HandleFunc("POST /api/issues/{id}/attachments", s.handleUploadIssueAttachment)
	protected.HandleFunc("GET /api/issues/{id}/attachments/{attachmentId}", s.handleGetIssueAttachment)

	// 隔离机器（机器令牌）的白名单执法在路由之前（isolation.go）。
	s.mux.Handle("/", auth.RequireAuth(s.isolationGate(protected)))

	// Admin routes (require admin privileges)
	adminMux := http.NewServeMux()
	adminMux.HandleFunc("GET /api/admin/stats", s.handleAdminStats)
	adminMux.HandleFunc("GET /api/admin/users", s.handleAdminUsers)
	adminMux.HandleFunc("GET /api/admin/machines", s.handleAdminMachines)
	adminMux.HandleFunc("DELETE /api/admin/users/{id}", s.handleAdminDeleteUser)
	adminMux.HandleFunc("DELETE /api/admin/machines/{id}", s.handleAdminDeleteMachine)
	adminMux.HandleFunc("POST /api/admin/machines/{id}/relay-reactivate", s.handleAdminRelayReactivate)
	adminMux.HandleFunc("POST /api/admin/users/{id}/password", s.handleAdminResetPassword)
	adminMux.HandleFunc("POST /api/admin/users/{id}/2fa/disable", s.handleAdminDisableTwoFactor)
	adminMux.HandleFunc("PUT /api/admin/users/{id}/disabled", s.handleAdminSetUserDisabled)
	adminMux.HandleFunc("PUT /api/admin/users/{id}/admin", s.handleAdminSetUserAdmin)
	adminMux.HandleFunc("POST /api/admin/users/{id}/revoke-sessions", s.handleAdminRevokeUserSessions)
	adminMux.HandleFunc("GET /api/admin/users/{id}/security-logs", s.handleAdminUserSecurityLogs)
	adminMux.HandleFunc("GET /api/admin/users/{id}/usage-logs", s.handleAdminUserUsageLogs)
	adminMux.HandleFunc("GET /api/admin/users/{id}/relay-cloud-analytics", s.handleAdminUserRelayCloudAnalytics)
	adminMux.HandleFunc("GET /api/admin/channels/sla", s.handleAdminChannelSLA)

	// 计费管理：按次搜索定价、兑换码、全局用量分析。
	adminMux.HandleFunc("GET /api/admin/search-price", s.handleAdminGetSearchPrice)
	adminMux.HandleFunc("PUT /api/admin/search-price", s.handleAdminSetSearchPrice)
	// 官方搜索的检索渠道（search_channels.go）。
	adminMux.HandleFunc("GET /api/admin/search-channels", s.handleAdminListSearchChannels)
	adminMux.HandleFunc("POST /api/admin/search-channels", s.handleAdminCreateSearchChannel)
	adminMux.HandleFunc("POST /api/admin/search-channels/test", s.handleAdminTestSearchChannel)
	adminMux.HandleFunc("PUT /api/admin/search-channels/{id}", s.handleAdminUpdateSearchChannel)
	adminMux.HandleFunc("DELETE /api/admin/search-channels/{id}", s.handleAdminDeleteSearchChannel)
	adminMux.HandleFunc("POST /api/admin/search-channels/{id}/activate", s.handleAdminActivateSearchChannel)
	adminMux.HandleFunc("POST /api/admin/redemption-codes", s.handleAdminCreateCodes)
	adminMux.HandleFunc("GET /api/admin/redemption-codes", s.handleAdminListCodes)
	adminMux.HandleFunc("GET /api/admin/usage/analytics", s.handleAdminUsageAnalytics)

	// 官方渠道：供应商 / 官方模型 / 云端系统提示（Vantaloom-hub#3 #6）。
	adminMux.HandleFunc("GET /api/admin/official/providers", s.handleAdminListOfficialProviders)
	adminMux.HandleFunc("POST /api/admin/official/providers", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialProvider))
	adminMux.HandleFunc("PUT /api/admin/official/providers/{id}", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialProvider))
	adminMux.HandleFunc("DELETE /api/admin/official/providers/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeleteOfficialProvider))
	adminMux.HandleFunc("POST /api/admin/official/fetch-models", s.handleAdminFetchOfficialModels)
	adminMux.HandleFunc("GET /api/admin/official/models", s.handleAdminListOfficialModels)
	adminMux.HandleFunc("POST /api/admin/official/models", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialModel))
	adminMux.HandleFunc("PUT /api/admin/official/models/{id}", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialModel))
	adminMux.HandleFunc("DELETE /api/admin/official/models/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeleteOfficialModel))
	adminMux.HandleFunc("GET /api/admin/official/preamble", s.handleAdminGetOfficialPreamble)
	adminMux.HandleFunc("PUT /api/admin/official/preamble", s.notifyOfficialOnSuccess(s.handleAdminSetOfficialPreamble))

	// jev 官方渠道（Vantaloom-hub#7）：多条上游轮询 + 单一定价。
	adminMux.HandleFunc("GET /api/admin/official/jev", s.handleAdminGetJev)
	adminMux.HandleFunc("PUT /api/admin/official/jev", s.notifyOfficialOnSuccess(s.handleAdminSaveJev))
	adminMux.HandleFunc("POST /api/admin/official/jev/test", s.handleAdminTestJev)

	// 订阅套餐（Vantaloom-hub#4）：增删改、按套餐一键重置 7 天额度。
	adminMux.HandleFunc("GET /api/admin/plans", s.handleAdminListPlans)
	adminMux.HandleFunc("POST /api/admin/plans", s.notifyOfficialOnSuccess(s.handleAdminSavePlan))
	adminMux.HandleFunc("PUT /api/admin/plans/{id}", s.notifyOfficialOnSuccess(s.handleAdminSavePlan))
	adminMux.HandleFunc("DELETE /api/admin/plans/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeletePlan))
	adminMux.HandleFunc("POST /api/admin/plans/{id}/reset-weekly", s.notifyOfficialOnSuccess(s.handleAdminResetPlanWeekly))

	// 余额（Vantaloom-hub#5）：给用户充值 / 扣减、每个用户的余额与订阅摘要、计费审计。
	adminMux.HandleFunc("POST /api/admin/users/{id}/balance", s.handleAdminAdjustBalance)
	adminMux.HandleFunc("GET /api/admin/billing/users", s.handleAdminListUserBilling)
	adminMux.HandleFunc("GET /api/admin/billing/audit", s.handleAdminBillingAudit)
	// 直接给用户开通 / 续期订阅（免兑换码）、看一个用户的额度明细（Vantaloom-hub#13）。
	adminMux.HandleFunc("GET /api/admin/users/{id}/subscription", s.handleAdminUserSubscription)
	adminMux.HandleFunc("POST /api/admin/users/{id}/subscription", s.handleAdminGrantPlan)

	// Issue feedback (问题反馈) admin board
	adminMux.HandleFunc("GET /api/admin/issues", s.handleAdminListIssues)
	adminMux.HandleFunc("PATCH /api/admin/issues/{id}", s.handleAdminUpdateIssue)
	adminMux.HandleFunc("DELETE /api/admin/issues/{id}", s.handleAdminDeleteIssue)

	// 云空间开通台（设计 §3.2）：列出/授予/停用用户的云空间 + 审计。默认全关，
	// 只有管理员能开通——云空间让 Hub 成为明文 MITM、吃中继带宽、是新公网攻击面，
	// 不能对所有注册用户默认敞开。See cloudspace.go。
	adminMux.HandleFunc("GET /api/admin/cloud-space/grants", s.handleAdminListCloudSpaceGrants)
	adminMux.HandleFunc("PUT /api/admin/cloud-space/grants/{userId}", s.handleAdminSetCloudSpaceGrant)
	adminMux.HandleFunc("GET /api/admin/cloud-space/audit", s.handleAdminCloudSpaceAudit)

	isAdmin := func(userID string) bool {
		admin, err := s.store.IsUserAdmin(userID)
		return err == nil && admin
	}
	s.mux.Handle("/api/admin/", auth.RequireAdmin(isAdmin, adminMux))
}

// ── Auth handlers ──

// handleRenewToken 用一个**尚未过期**的令牌换一个新的（同账号，重新计 7 天）。
//
// 为什么需要它：Hub 令牌 TTL 是 7 天，而在此之前**整个运行时没有任何一处会续期**
// ——只有前端页面在挂载时经 /api/machines/token + /api/connect 顺带换一个新的。
// 于是「一直开着、没人去开它网页」的那台机器（典型就是服务器上那一台）在第 7 天
// 令牌到期，中继 HELLO 与信令 WS 重连一起开始被拒，表现为「两台机器忽然连不上，
// 重启一下或者更新一下又好了」——重启之所以有效，只是因为它顺带读回了被前端
// 刷新过的 local.json。
//
// 它不碰 machines 表（区别于 /api/machines/token 那条要走设备令牌+upsert 的路）：
// 续期只是换一张同账号的通行证，不该有任何副作用。已经过期的令牌换不了——
// RequireAuth 先一步就 401 了，那种情况只能重新登录，这是 7 天窗口的固有代价。
func (s *Server) handleRenewToken(w http.ResponseWriter, r *http.Request) {
	claims := auth.ClaimsFromContext(r.Context())
	if claims == nil || claims.UserID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	// 机器令牌续出来的还是同一台机器的机器令牌（隔离不能靠续期绕开）。
	token, err := auth.RenewToken(claims)
	if err != nil {
		log.Printf("renew token error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if state, err := s.store.GetTwoFactor(userID); err == nil {
		user.TwoFactorEnabled = state.Enabled
	}
	writeJSON(w, http.StatusOK, user)
}

// handleChangePassword lets an authenticated user change their own password
// after re-confirming the current one.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.NewPassword) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "new password must be at least 8 characters"})
		return
	}
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if !auth.CheckPassword(req.CurrentPassword, user.PasswordHash) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password is incorrect"})
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if err := s.store.UpdateUserPassword(userID, hash); err != nil {
		log.Printf("change password error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    userID,
		Email:     user.Email,
		Event:     "password_changed",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleAdminResetPassword lets an admin set a new password for any user without
// knowing the old one, and revokes existing sessions of that user.
func (s *Server) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	targetUserID := r.PathValue("id")
	var req struct {
		NewPassword string `json:"newPassword"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > maxPasswordBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "new password must be 8 to 72 characters"})
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if err := s.store.UpdateUserPassword(targetUserID, hash); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	_ = s.store.RevokeUserTokens(targetUserID)
	s.EvictUserRuntime(targetUserID)
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetUserID,
		Event:     "password_reset",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
		Detail:    "管理员重置密码并吊销旧会话",
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ── Device connection ──

func (s *Server) handleDeviceConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceToken string `json:"deviceToken"`
		HardwareID  string `json:"hardwareId"`
		Name        string `json:"name"`
		Platform    string `json:"platform"`
		Arch        string `json:"arch"`
		LocalIP     string `json:"localIp"`
		Role        string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	grant, err := s.store.ConsumeDeviceGrant(req.DeviceToken)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	userID := grant.UserID

	// Device binding (security): once a physical device (stable hardware ID) is
	// registered to a user, it is locked to that user. Any attempt to connect this
	// device under a DIFFERENT account is strictly rejected until the owning user
	// removes the machine from their account (which deletes the row and frees the
	// hardware ID). Legacy clients with no hardware ID can't be enforced.
	if owner, found, oerr := s.store.MachineOwnerByHardwareID(req.HardwareID); oerr != nil {
		log.Printf("device owner lookup error: %v", oerr)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	} else if found && owner != userID {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "此设备已绑定到其他账户。请先让原账户在“机器管理”中移除该设备，然后才能用其它账户登录。",
		})
		return
	}

	// 接入码只接入**新**设备，或重新接入一台本来就隔离的设备。撞上账号里一台不隔离的
	// 机器（同一硬件 id）就拒绝：下面的 Upsert 会复用那一行，把一台受信的机器静默改成
	// 隔离、再给出示接入码的这一方签一张绑定到它的令牌——在已入账号的机器上误跑 join
	// 会把自己隔离掉，知道别人硬件 id 的接入码持有者则能顶替那台机器。
	if grant.Enrollment && req.HardwareID != "" {
		found, isolated, ierr := s.store.MachineIsolationByHardwareID(userID, req.HardwareID)
		if ierr != nil {
			log.Printf("enrollment hardware lookup error: %v", ierr)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if found && !isolated {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "这台设备已经在账号里了，不需要接入码：直接登录即可。",
			})
			return
		}
	}

	// Sanitize the optional machine role. Only "" (normal runtime machine) and
	// "controller" (control-only node, excluded from peer run/proxy targets) are
	// accepted; anything else falls back to "" so a bad value can't grant a role.
	role := ""
	if req.Role == "controller" && !grant.Enrollment {
		role = "controller"
	}

	// Upsert by stable hardware ID so re-registration reuses the same machine row
	// instead of creating a duplicate every time the user logs in.
	machine, err := s.store.UpsertMachine(userID, req.HardwareID, req.Name, req.Platform, req.Arch, req.LocalIP, role)
	if err != nil {
		log.Printf("upsert machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	// 接入码接入的机器默认隔离（isolation.go）。凡是结果为隔离的机器——刚用接入码
	// 接入的，或本来就被隔离、这次又走普通配对重新注册的——拿到的都是绑定到它自己
	// 的机器令牌，不是账号级通行证。普通机器照旧签账号令牌。
	isolated := grant.Enrollment
	if grant.Enrollment {
		if err := s.store.SetMachineIsolated(userID, machine.ID, true); err != nil {
			log.Printf("isolate enrolled machine error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		s.signaling.SetMachineIsolated(machine.ID, true)
		log.Printf("[isolation] machine %s enrolled by code (isolated, account %s)", machine.ID, userID)
	} else if _, iso, ierr := s.store.MachineIsolation(userID, machine.ID); ierr != nil {
		log.Printf("machine isolation lookup error: %v", ierr)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	} else {
		isolated = iso
	}
	machine.Isolated = isolated
	var token string
	if isolated {
		token, err = auth.GenerateMachineToken(userID, machine.ID)
	} else {
		token, err = auth.GenerateToken(userID)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"token":   token,
		"machine": machine,
	})
}

// ── Admin handlers ──

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetAdminStats()
	if err != nil {
		log.Printf("admin stats error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	// Online machine count = live signaling connections (the only definition).
	stats.OnlineMachines = len(s.signaling.GetOnlineMachineIDs())
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListAllUsers()
	if err != nil {
		log.Printf("admin list users error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if users == nil {
		users = make([]models.User, 0)
	}
	s.fillTwoFactorFlags(users)
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleAdminMachines(w http.ResponseWriter, r *http.Request) {
	machines, err := s.store.ListAllMachines()
	if err != nil {
		log.Printf("admin list machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if machines == nil {
		machines = make([]models.Machine, 0)
	}
	// Build a userId → username map so the admin overview can group machines by
	// their owning user and show the owner's name.
	nameByUser := map[string]string{}
	if users, uerr := s.store.ListAllUsers(); uerr == nil {
		for _, u := range users {
			nameByUser[u.ID] = u.Name
		}
	}
	// Status = live WS presence (the only definition) + attach the owning
	// user's name.
	online := s.onlineSet()
	type adminMachine struct {
		models.Machine
		OwnerName string `json:"ownerName"`
		// RelayConnected：这台机器此刻有没有登记中的中继控制连接（只对在线机器有意义）。
		// 信令在线而它为 false = 别的机器经中继连不到它。
		RelayConnected bool `json:"relayConnected"`
	}
	out := make([]adminMachine, 0, len(machines))
	for i := range machines {
		machines[i].Status = liveStatus(online, machines[i].ID)
		machines[i].NetStatus = s.netStatusFor(machines[i].ID, machines[i].Status)
		row := adminMachine{Machine: machines[i], OwnerName: nameByUser[machines[i].UserID]}
		if s.relay != nil {
			row.RelayConnected = s.relay.HasControl(machines[i].ID)
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, out)
}

// EvictUserRuntime 断开一个账号名下所有在线信令、中继控制流、官方渠道签名会话与云空间隧道。
func (s *Server) EvictUserRuntime(userID string) {
	if userID == "" {
		return
	}
	if machines, err := s.store.ListMachinesByUser(userID); err == nil {
		for _, m := range machines {
			s.netStatus.drop(m.ID)
			s.revokeMachineCloudSpace(m.ID)
		}
	}
	if s.signaling != nil {
		s.signaling.DisconnectUser(userID)
	}
	if s.relay != nil {
		s.relay.DisconnectUser(userID)
	}
	if s.official != nil && s.official.sessions != nil {
		s.official.sessions.RevokeUser(userID)
	}
}

// EvictAllRuntime 应急断开全站所有活跃信令、中继与官方渠道会话。
func (s *Server) EvictAllRuntime() {
	if s.signaling != nil {
		s.signaling.DisconnectAll()
	}
	if s.relay != nil {
		s.relay.DisconnectAll()
	}
	if s.official != nil && s.official.sessions != nil {
		s.official.sessions.RevokeAll()
	}
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	if userID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能删除当前登录的管理员账号"})
		return
	}

	s.EvictUserRuntime(userID)
	if err := s.store.AdminDeleteUser(userID); err != nil {
		log.Printf("admin delete user error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleAdminSetUserDisabled(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Disabled && targetID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能禁用当前登录的管理员账号"})
		return
	}
	if err := s.store.SetUserDisabled(targetID, req.Disabled); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if req.Disabled {
		s.EvictUserRuntime(targetID)
	}
	ev := "account_enabled"
	if req.Disabled {
		ev = "account_disabled"
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "disabled": req.Disabled})
}

func (s *Server) handleAdminSetUserAdmin(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	var req struct {
		IsAdmin bool `json:"isAdmin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if !req.IsAdmin && targetID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能在网页后台撤销自己的管理员权限（请在内网本机运维台操作）"})
		return
	}
	if err := s.store.SetUserAdmin(targetID, req.IsAdmin); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	ev := "admin_revoked"
	if req.IsAdmin {
		ev = "admin_granted"
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "isAdmin": req.IsAdmin})
}

func (s *Server) handleAdminRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if err := s.store.RevokeUserTokens(targetID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	s.EvictUserRuntime(targetID)
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     "sessions_revoked",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleAdminUserSecurityLogs(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	user, err := s.store.GetUserByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	payload, err := s.buildUserSecurityLogsPayload(targetID, user.Email)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAdminDeleteMachine(w http.ResponseWriter, r *http.Request) {
	machineID := r.PathValue("id")

	if err := s.store.AdminDeleteMachine(machineID); err != nil {
		log.Printf("admin delete machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	s.signaling.DisconnectMachine(machineID)
	// 管理员删机器也连带吊销其云空间会话 + 断 cloudbridge 隧道（设计 §5.4）。
	s.revokeMachineCloudSpace(machineID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ── Helper ──

// handleRelayWSS 把 WSS 中继请求转给 relay.Server.HandleWebSocket。
// JWT 认证在 relay 侧完成（从 Authorization header 或 query param `jwt`）。
func (s *Server) handleRelayWSS(w http.ResponseWriter, r *http.Request) {
	if s.relay == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "中继未启用"})
		return
	}
	s.relay.HandleWebSocket(w, r)
}

// writeJSON 先把响应编码进内存、再写状态码。
//
// 反过来（`WriteHeader` 之后再 `Encode` 到 w）有一个很难查的失败形态：编码中途
// 出错时状态码**已经发出去了**，客户端收到的是一个「200 + 半截 body」——它会按
// 成功去解析，解析失败又报不出是谁的错。编码先行就能把这种情况变成一个诚实的 500。
// 代价是响应要在内存里过一遍，而这条路上的响应本来就都是有界的（流式走 SSE，
// 文件字节走 ServeContent，都不经这里）。
func writeJSON(w http.ResponseWriter, status int, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		log.Printf("[api] 响应编码失败 (status=%d): %v", status, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("{\"error\":\"response encoding failed\"}\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// 补一个换行：与原先 json.Encoder 的输出逐字节一致（它每条记录后面加 \n）。
	_, _ = w.Write(append(body, '\n'))
}

const maxJSONBodyBytes = 2 << 20 // 2 MiB default bound for JSON endpoints

// decodeJSON is a helper for decoding JSON request bodies (bounded to 2 MiB).
func decodeJSON(r *http.Request, v any) error {
	// Accept empty bodies gracefully
	if r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxJSONBodyBytes {
		return fmt.Errorf("request body exceeds 2 MiB limit")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	return json.Unmarshal(body, v)
}
