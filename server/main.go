// Vantaloom Hub — SaaS multi-machine collaboration server
//
// This is the central coordination server for Vantaloom's multi-machine
// collaborative development platform. It provides:
//
//   - User authentication and machine registration
//   - Unified LLM API gateway (proxies to upstream providers)
//   - WebSocket signaling for P2P machine connectivity
//   - Server relay fallback for NAT-blocked machines
//   - Static web frontend hosting (Next.js static export)
//
// Usage:
//
//	go run . [flags]
//
//	  -addr    string   listen address (default ":9800")
//	  -db      string   SQLite database path (default "hub.db")
//	  -secret  string   JWT signing secret (auto-generated if empty)
//	  -web     string   path to static web directory (default "web")
//	  -skills  string   path to the read-only official skills directory (default "skills")
//	  -plugins string   path to the read-only official plugin package directory (default "plugins")
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/daemon"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/ops"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
	"github.com/vantaloom/hub/internal/updater"
	"github.com/vantaloom/hub/internal/webembed"
)

// usageRetention is how long usage records are kept before the GC goroutine
// prunes them.
const usageRetention = 90 * 24 * time.Hour

func main() {
	if !shouldUseLegacyFlagMode(os.Args[1:]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	addr := flag.String("addr", ":9800", "HTTP listen address")
	dbPath := flag.String("db", "hub.db", "SQLite database path")
	jwtSecret := flag.String("secret", "", "JWT signing secret (auto-generated if empty)")
	webDir := flag.String("web", "web", "Path to static web directory")
	skillsDir := flag.String("skills", "skills", "Path to the read-only official skills directory (each skill is a <name>/SKILL.md)")
	pluginsDir := flag.String("plugins", "plugins", "Path to the read-only official plugin package directory (each package is one <id>.vtlx)")
	flag.Parse()

	// Allow environment variable override
	if envAddr := os.Getenv("HUB_ADDR"); envAddr != "" {
		*addr = envAddr
	}
	if envDB := os.Getenv("HUB_DB"); envDB != "" {
		*dbPath = envDB
	}
	if envSecret := os.Getenv("HUB_JWT_SECRET"); envSecret != "" {
		*jwtSecret = envSecret
	}
	if envWeb := os.Getenv("HUB_WEB_DIR"); envWeb != "" {
		*webDir = envWeb
	}
	if envSkills := os.Getenv("HUB_SKILLS_DIR"); envSkills != "" {
		*skillsDir = envSkills
	}
	if envPlugins := os.Getenv("HUB_PLUGINS_DIR"); envPlugins != "" {
		*pluginsDir = envPlugins
	}

	// Metered search gateway (POST /api/search). searchURL is the Tavily-shaped
	// upstream; searchKey (if set) is sent both as a body "api_key" and a Bearer
	// header.
	searchURL := os.Getenv("VANTALOOM_HUB_SEARCH_URL")
	if searchURL == "" {
		searchURL = "https://grok.2capi.com/v1/search"
	}
	searchKey := os.Getenv("VANTALOOM_HUB_SEARCH_KEY")

	logRing := ops.NewLogRing(400)
	log.SetOutput(io.MultiWriter(os.Stderr, logRing))

	// Initialize JWT
	auth.InitJWTSecret(*jwtSecret)

	// Initialize store
	st, err := store.New(*dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize store: %v", err)
	}
	defer st.Close()

	// Background lifecycle context, cancelled on shutdown.
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	statsTracker := netstats.NewTracker()
	statsTracker.SetAuditSink(func(event, source, detail string) {
		st.AppendSecurityLog(models.SecurityLogEntry{
			Event:   event,
			Success: false,
			IP:      source,
			Detail:  detail,
		})
	})
	go statsTracker.Start(bgCtx)

	// Async usage-record writer (keeps metering off the request hot path).
	go st.Usage.Start(bgCtx)

	// Periodic GC: prune expired temp keys and old usage records.
	go runGC(bgCtx, st)

	dataDir := ""
	cfgPath := ""
	if *dbPath != "" && *dbPath != ":memory:" && !strings.HasPrefix(*dbPath, "file::memory:") {
		if absDB, err := filepath.Abs(*dbPath); err == nil {
			dataDir = filepath.Dir(absDB)
			cfgPath = filepath.Join(dataDir, "hub-config.json")
		}
	}

	initHost, initPort := splitListenHostPort(*addr)
	regEnv := registrationConfigFromEnv()
	runtimeCfg, _, cfgErr := ops.LoadOrInitConfig(cfgPath, ops.DefaultConfigOverrides{
		PublicHost:     initHost,
		PublicPort:     initPort,
		VerifyEmail:    regEnv.Mailer != nil && regEnv.VerifyEmail,
		VerifyEmailSet: true,
	})
	if cfgErr != nil {
		log.Fatalf("Failed to load runtime config: %v", cfgErr)
	}
	seededSMTP := ops.SeedSMTPFromEnvIfUnset(st, runtimeCfg)
	seededExt := ops.SeedIngressAndSearchFromEnvIfUnset(st, runtimeCfg)
	if (seededSMTP || seededExt) && cfgPath != "" {
		_ = ops.SaveConfig(cfgPath, runtimeCfg)
	}

	// Initialize signaling server. Bind the WS machineID-ownership check to the
	// store so a connection's self-reported machineID must belong to its
	// JWT-authenticated account (loomnet §2.3/§5 signaling auth fix).
	sig := signaling.NewServer()
	sig.SetMachineAuthorizer(func(userID, machineID string) bool {
		ok, err := st.UserCanReachMachine(userID, machineID)
		return err == nil && ok
	})

	// 内置中继服务（loomnet 中继连接方式的 Hub 侧）。TURN 式密文包转发器，
	// 内置进 Hub 主进程（不另开二进制）。监听端口从 LOOM_RELAY_QUIC_ADDR 提取
	//（绑所有接口 ":port"），原值通过 /api/overlay/config 下发给客户端。
	// 这样 quicAddr 可以是公网可达地址（如 "203.0.113.5:7343"），Hub 在 NAT 后
	// 也能正确监听本机所有接口，客户端拿到公网地址去连。
	// WSS 端点始终可用（走 HTTP，经 Cloudflare Tunnel），即使 QUIC 未配置。
	relayQuicAddr := strings.TrimSpace(runtimeCfg.Ingress.RelayQUICAddr)
	relayListenAddr := relayListenFromPublic(relayQuicAddr)
	relaySrv := relay.NewServer(relayListenAddr)
	relaySrv.SetStatsTracker(statsTracker)
	// 中继 / 直连入口的私钥落盘，指纹跨重启不变（运行时内置了它，见 relay_key.go）。
	// 缺省放在数据库旁边；LOOM_RELAY_KEY_FILE 可以改。
	relayKeyFile := strings.TrimSpace(os.Getenv("LOOM_RELAY_KEY_FILE"))
	if relayKeyFile == "" {
		relayKeyFile = filepath.Join(filepath.Dir(*dbPath), "relay-key.pem")
	}
	relaySrv.SetKeyFile(relayKeyFile)
	// HELLO 自报的 machineID 必须属于 JWT 认证的账号（与信令层同一不变量）。
	relaySrv.SetMachineAuthorizer(func(userID, machineID string) bool {
		ok, err := st.UserCanReachMachine(userID, machineID)
		return err == nil && ok
	})
	// 机器隔离（2026-10）：隔离机器收不到别的机器的在线广播、不能经中继连出去。
	// 中继每次开电路都查一次，查询出错按「隔离」拦（下一次重试就过）；信令只在
	// 连接建立时查一次、整条连接沿用，出错时按「不隔离」——一次 SQLITE_BUSY 不该
	// 让一台普通机器整条连接都收不到在线广播（漏给隔离机器的只是在线状态）。
	sig.SetIsolationLookup(func(machineID string) bool {
		iso, err := st.MachineIsolatedByID(machineID)
		return err == nil && iso
	})
	relaySrv.SetIsolationLookup(func(machineID string) bool {
		iso, err := st.MachineIsolatedByID(machineID)
		return err != nil || iso
	})
	// 官方渠道网关也挂在直连监听上（Vantaloom-hub#6）：国内用户直连这台机器比绕
	// Cloudflare 快一个数量级。apiSrv 要到下面才建出来，这里先挂一个转发壳。
	var officialGateway atomic.Pointer[http.Handler]
	relaySrv.SetDirectHandler("/api/official/v1/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := officialGateway.Load(); h != nil {
			(*h).ServeHTTP(w, r)
			return
		}
		http.Error(w, "official gateway not ready", http.StatusServiceUnavailable)
	}))
	// 云空间隧道（机器 → Hub）也挂上来（Vantaloom#223）：经 Cloudflare 这条路
	// 要绕中转链路，又窄又会整条断；机器那一半流量走直连，就不再挤在里面。处理器
	// 自己鉴权（JWT + 属主 + 已开放），与常规地址上是同一个函数。
	var cloudBridgeConnect atomic.Pointer[http.Handler]
	// 整棵 Hub API 也挂到直连入口上（主仓 0.23.17）：有的网络到 Cloudflare 只能建 TCP、
	// 一发数据就卡死（境外地址一律如此，国内站点正常），运行时在那里只能经这个国内 IP
	// 的入口登录、注册机器、收信令。与常规地址是同一个处理链（同一套鉴权、限流、审计）；
	// 只多一步：这里前面没有 Cloudflare，客户端自己写的 CF-Connecting-IP / X-Forwarded-For
	// 一律删掉，来源 IP 只认 TCP 对端。
	var directAPI atomic.Pointer[http.Handler]
	serveDirectAPI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := directAPI.Load()
		if h == nil {
			http.Error(w, "hub api not ready", http.StatusServiceUnavailable)
			return
		}
		for _, name := range []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP", "True-Client-IP"} {
			r.Header.Del(name)
		}
		(*h).ServeHTTP(w, r)
	})
	relaySrv.SetDirectHandler("/api/", serveDirectAPI)
	relaySrv.SetDirectHandler("/v1/", serveDirectAPI)
	relaySrv.SetDirectHandler("GET /api/cloudbridge/connect", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := cloudBridgeConnect.Load(); h != nil {
			(*h).ServeHTTP(w, r)
			return
		}
		http.Error(w, "cloud bridge not ready", http.StatusServiceUnavailable)
	}))
	if relayQuicAddr != "" {
		if err := relaySrv.Start(bgCtx); err != nil {
			log.Printf("[relay] 启动失败: %v", err)
		} else {
			defer relaySrv.Close()
			log.Printf("[relay] 中继监听 %s (公网坐标 %s)", relayListenAddr, relayQuicAddr)
		}

		// 第二个 STUN 观测点（纯 STUN，无 QUIC）。端口从 LOOM_RELAY_STUN_ADDR
		// 读，默认在中继端口 +1。两个观测点的 reflexive port 对比判定 NAT 类型：
		// 相同 = cone NAT（可打洞），不同 = symmetric NAT（降级中继）。
		stunAddr := os.Getenv("LOOM_RELAY_STUN_ADDR")
		if stunAddr == "" {
			stunAddr = relayListenFromPublic(relayQuicAddr)
			stunAddr = incrementPort(stunAddr)
		} else {
			stunAddr = relayListenFromPublic(stunAddr)
		}
		stunSrv, err := relay.NewStunOnlyServer(stunAddr)
		if err != nil {
			log.Printf("[stun] 第二观测点启动失败: %v", err)
		} else {
			defer stunSrv.Close()
			log.Printf("[stun] STUN 监听 %s", stunSrv.Addr())
		}
	}

	// Resolve the read-only official skills directory to an absolute path so the
	// catalog endpoints work regardless of the server's working directory.
	skillsRoot, _ := filepath.Abs(*skillsDir)

	// 同理：官方插件托管目录（每个包一个 .vtlx）也解析成绝对路径。
	pluginsRoot, _ := filepath.Abs(*pluginsDir)

	// Initialize API server (handles /api/* and /v1/*)
	apiSrv := api.NewServer(st, sig, relaySrv, skillsRoot, pluginsRoot, searchURL, searchKey)
	apiSrv.SetStatsTracker(statsTracker)
	ops.ApplySearchToRuntime(st, apiSrv, runtimeCfg)

	gateway := apiSrv.OfficialGateway()
	officialGateway.Store(&gateway)
	bridge := apiSrv.CloudBridgeConnectHandler()
	cloudBridgeConnect.Store(&bridge)
	apiSrv.ConfigureOfficialDirect(func() (string, string) {
		addr := relaySrv.WSSDirectAddr()
		if addr == "" {
			return "", ""
		}
		return "https://" + addr + "/api/official/v1", relaySrv.SPKIFingerprint()
	})
	go apiSrv.RunOfficialGC(bgCtx)
	// 中继看门狗：信令在线、中继控制连接却迟迟不在的机器，Hub 主动叫它重建（主仓 0.23.30）。
	go apiSrv.RunRelayWatchdog(bgCtx)

	// 删号 / 禁用 / 吊销令牌：在 ValidateToken 与中间件统一拦截。
	auth.SetAccountChecker(st.UserExists)
	auth.SetTokenStateProvider(st)

	// 注册：邮箱验证码 + 主流后缀白名单（支持内网运维台加密内置 SMTP 热覆盖）。
	regEnv.VerifyEmail = runtimeCfg.VerifyEmail
	if builtMailer, _, mErr := ops.BuildMailerFromRuntime(st, runtimeCfg.SMTP); mErr == nil && builtMailer != nil {
		regEnv.Mailer = builtMailer
		regEnv.DailyMailLimit = runtimeCfg.SMTP.DailyMailLimit
	}
	log.Printf("  Register: %s", apiSrv.ConfigureRegistration(regEnv))
	if regEnv.Mailer != nil || runtimeCfg.SMTP.AllowedDomains != "" {
		apiSrv.SetRuntimeMailerAndDomains(regEnv.Mailer, runtimeCfg.SMTP.DailyMailLimit, runtimeCfg.SMTP.AllowedDomains)
	}
	apiSrv.SetRuntimeAuthPolicy(runtimeCfg.VerifyEmail, runtimeCfg.RegistrationOpen)

	if err := ops.ApplyIngressToRuntime(bgCtx, relaySrv, apiSrv, runtimeCfg); err != nil {
		log.Printf("[relay] 直连 WSS 启动失败（只剩 Cloudflare 回退）: %v", err)
	} else if bound := relaySrv.DirectBoundAddr(); bound != "" {
		log.Printf("[relay] 直连 WSS 监听 %s (公网坐标 %s)", bound, relaySrv.WSSDirectAddr())
	}
	log.Printf("  CloudSpace: %s", apiSrv.ConfigureCloudSpaceHost(runtimeCfg.Ingress.CloudSpaceHost))

	var edgeBridgeSvc *edgebridge.Service
	if dataDir != "" {
		if eb, ebErr := edgebridge.NewService(edgebridge.Options{
			RootDir:       filepath.Join(dataDir, "edge-bridge"),
			InitialConfig: runtimeCfg.EdgeBridge,
			PrivateKeyPEM: ops.LoadSealedEdgePrivateKey(st),
			Stats:         statsTracker,
		}); ebErr != nil {
			log.Printf("[edge-bridge] 初始化失败: %v", ebErr)
		} else {
			edgeBridgeSvc = eb
			go edgeBridgeSvc.Start(bgCtx)
		}
	}

	var npmMirrorSvc *npmmirror.Service
	if dataDir != "" {
		if nm, nmErr := npmmirror.NewService(npmmirror.Options{
			RootDir:       filepath.Join(dataDir, "npm-mirror"),
			InitialConfig: runtimeCfg.NpmMirror,
			PublicURLGetter: func() string {
				return runtimeCfg.PublicURL
			},
		}); nmErr != nil {
			log.Printf("[npm-mirror] 初始化失败: %v", nmErr)
		} else {
			npmMirrorSvc = nm
			apiSrv.SetNpmMirrorHandler(npmMirrorSvc)
			go npmMirrorSvc.Start(bgCtx)
		}
	}

	// Top-level mux: API routes first, then static files
	webRoot, _ := filepath.Abs(*webDir)
	mux := newTopMux(apiSrv, webRoot)

	// 云空间独立源上的请求在 CORS 包装**之外**分走：它是另一个源，不该带控制台
	// API 的 Access-Control-Allow-Origin: *。
	topHandler := apiSrv.WithDynamicCloudSpaceHost(withSecurityHeaders(withCORS(mux)))
	directAPI.Store(&topHandler)

	opsPort := resolveLegacyOpsPort()
	pubMgr := ops.NewPublicListenerManager(topHandler)
	pubMgr.SetStatsTracker(statsTracker)
	defer pubMgr.Close()
	snap, pubErr := pubMgr.StartInitial(runtimeCfg.PublicHost, runtimeCfg.PublicPort, opsPort, false)
	if pubErr != nil {
		log.Fatalf("HTTP server error on %s:%d: %v", runtimeCfg.PublicHost, runtimeCfg.PublicPort, pubErr)
	}

	stopCh := make(chan bool, 1)
	var opsHTTP *http.Server
	if opsPort > 0 && opsPort != snap.Port {
		if opsLn, opsErr := ops.ListenLoopbackExclusive(opsPort); opsErr != nil {
			log.Printf("[ops] 本机内部运维端口 127.0.0.1:%d 未启用（已被占用或无权限）: %v", opsPort, opsErr)
		} else {
			ctrlToken := ""
			if dataDir != "" {
				ctrlToken, _ = daemon.LoadOrCreateControlToken(dataDir)
			}
			opsSrv := ops.NewServer(ops.ServerOptions{
				Store:        st,
				APIServer:    apiSrv,
				RelayServer:  relaySrv,
				PublicMgr:    pubMgr,
				EdgeBridge:   edgeBridgeSvc,
				NetStats:     statsTracker,
				NpmMirror:    npmMirrorSvc,
				RuntimeCtx:   bgCtx,
				Config:       runtimeCfg,
				ConfigPath:   cfgPath,
				DBPath:       *dbPath,
				DataDir:      dataDir,
				LogFilePath:  resolveLegacyLogFilePath(dataDir),
				LogRing:      logRing,
				WebRoot:      webRoot,
				EmbeddedWeb:  webembed.FS(),
				MgmtPort:     opsPort,
				Supervised:   true,
				ControlToken: ctrlToken,
				StartedAt:    time.Now().UTC(),
				OnStopRequest: func(restart bool) {
					select {
					case stopCh <- restart:
					default:
					}
				},
			})
			opsHTTP = &http.Server{
				Handler:           opsSrv,
				ReadHeaderTimeout: 10 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaxHeaderBytes:    1 << 20,
			}
			go func() {
				if serr := opsHTTP.Serve(opsLn); serr != nil && serr != http.ErrServerClosed {
					log.Printf("[ops] HTTP server error: %v", serr)
				}
			}()
		}
	}

	log.Printf("Vantaloom Hub v%s starting on %s", updater.NormalizeVersion(updater.Version), snap.BoundAddr)
	log.Printf("  Database: %s", *dbPath)
	log.Printf("  Web root: %s", webRoot)
	log.Printf("  Skills:   %s (read-only official catalog)", skillsRoot)
	log.Printf("  Plugins:  %s (read-only official .vtlx catalog)", pluginsRoot)
	if opsHTTP != nil {
		log.Printf("  Ops UI:   http://127.0.0.1:%d (loopback 2FA console)", opsPort)
	}

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-ch:
		log.Println("Shutting down...")
	case restart := <-stopCh:
		log.Printf("Shutting down via Internal Ops request (restart=%t)...", restart)
	}
	bgCancel()
	if opsHTTP != nil {
		shCtx, shCancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = opsHTTP.Shutdown(shCtx)
		shCancel()
	}
	pubMgr.Close()
	log.Println("Vantaloom Hub stopped")
}

func splitListenHostPort(addr string) (string, int) {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return ops.DefaultPublicHost, ops.DefaultPublicPort
	}
	if h, pStr, err := net.SplitHostPort(raw); err == nil {
		p, perr := strconv.Atoi(pStr)
		if perr == nil && p > 0 && p <= 65535 {
			if strings.TrimSpace(h) == "" {
				return ops.DefaultPublicHost, p
			}
			return strings.TrimSpace(h), p
		}
	}
	return ops.DefaultPublicHost, ops.DefaultPublicPort
}

func resolveLegacyOpsPort() int {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("HUB_OPS_PORT")))
	switch raw {
	case "":
		return ops.DefaultOpsPort
	case "0", "off", "false", "none", "disable", "disabled":
		return 0
	default:
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
			return p
		}
		return ops.DefaultOpsPort
	}
}

func resolveLegacyLogFilePath(dataDir string) string {
	if envLog := strings.TrimSpace(os.Getenv("HUB_LOG_FILE")); envLog != "" {
		return envLog
	}
	if dataDir == "" {
		return ""
	}
	parentLog := filepath.Join(filepath.Dir(dataDir), "logs", "hub.log")
	if _, err := os.Stat(parentLog); err == nil {
		return parentLog
	}
	return filepath.Join(dataDir, "logs", "hub.log")
}

// newTopMux 组装顶层路由：先把该给 API 服务的子树交出去，其余全部落静态站点。
//
// 提成函数是为了它能被测（main_test.go）。这里最容易悄悄坏掉的一条是
// `/share/`：漏了它，公开分享页会被 staticWebHandler 的 SPA 回落吞成
// index.html —— 页面照样 200，只是内容变成了 dashboard 的空壳，没有任何报错。
func newTopMux(apiSrv http.Handler, webRoot string) *http.ServeMux {
	mux := http.NewServeMux()

	// API routes — all paths starting with /api/ or /v1/
	mux.Handle("/api/", apiSrv)
	mux.Handle("/v1/", apiSrv)

	// 公开分享页（会话分享，0.16.54）：Go 服务端渲染的自包含 HTML，不走 Next.js
	// 静态导出那条路。必须在静态兜底**之前**接管这棵子树。
	// See internal/api/share.go.
	mux.Handle("/share/", apiSrv)

	// 云空间已搬到独立源（HUB_SPACE_HOST），控制台域名上的 /space 只剩一句指路的话。
	// 与 /share 同理仍要在静态兜底**之前**接管，否则 SPA 回落会把 /space/* 吞成
	// index.html（200 空壳）。See internal/api/cloudspace_host.go.
	mux.Handle("/space", apiSrv)
	mux.Handle("/space/", apiSrv)

	// Static web frontend — everything else
	mux.HandleFunc("/", staticWebHandler(webRoot))
	return mux
}

// registrationConfigFromEnv 组装注册配置：
//
//	HUB_SMTP_*                  发信（见 mailer.FromEnv）；没配 = 注册关闭（第一个账号除外）
//	HUB_REGISTER_EMAIL_VERIFY   "off" 关掉邮箱验证（只给自建 Hub 用）；缺省开
//	HUB_MAIL_DAILY_LIMIT        全站每天最多发几封验证码；缺省 300
//
// SMTP 配置写错（缺授权码、端口不是数字……）不让进程起不来：登录、中继、信令都与它
// 无关。日志里大声说出来，注册按「没配发信」处理。
func registrationConfigFromEnv() api.RegistrationConfig {
	cfg := api.RegistrationConfig{VerifyEmail: true}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("HUB_REGISTER_EMAIL_VERIFY"))) {
	case "off", "0", "false", "no":
		cfg.VerifyEmail = false
	}
	if v := strings.TrimSpace(os.Getenv("HUB_MAIL_DAILY_LIMIT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.DailyMailLimit = n
		} else {
			log.Printf("  Register: ignoring invalid HUB_MAIL_DAILY_LIMIT=%q", v)
		}
	}
	mcfg, err := mailer.FromEnv()
	switch {
	case errors.Is(err, mailer.ErrNotConfigured):
		log.Printf("  Mailer:   not configured (HUB_SMTP_HOST empty)")
	case err != nil:
		log.Printf("  Mailer:   MISCONFIGURED, mail disabled: %v", err)
	default:
		sender, err := mailer.NewSMTPSender(mcfg)
		if err != nil {
			log.Printf("  Mailer:   MISCONFIGURED, mail disabled: %v", err)
		} else {
			cfg.Mailer = sender
			log.Printf("  Mailer:   %s", mcfg.Describe())
		}
	}
	return cfg
}

// runGC periodically prunes expired temp API keys and usage records older than
// usageRetention, until ctx is cancelled.
func runGC(ctx context.Context, st *store.Store) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := st.DeleteExpiredTempKeys(); err != nil {
				log.Printf("[gc] delete expired temp keys: %v", err)
			} else if n > 0 {
				log.Printf("[gc] removed %d expired temp keys", n)
			}
			// 过期的云空间会话（设计 §3.4）：与 temp keys 同处清理。
			if n, err := st.DeleteExpiredCloudSessions(); err != nil {
				log.Printf("[gc] delete expired cloud-space sessions: %v", err)
			} else if n > 0 {
				log.Printf("[gc] removed %d expired cloud-space sessions", n)
			}
			cutoff := time.Now().Add(-usageRetention)
			if n, err := st.DeleteUsageRecordsOlderThan(cutoff); err != nil {
				log.Printf("[gc] delete old usage records: %v", err)
			} else if n > 0 {
				log.Printf("[gc] removed %d usage records older than %s", n, cutoff.Format(time.RFC3339))
			}
		}
	}
}

// relayListenFromPublic 从公网坐标（如 "203.0.113.5:7343" 或 ":7343"）提取监听地址，
// 始终绑所有接口 ":port"。这样 Hub 在 NAT 后面也能正确监听，而 /api/overlay/config
// 返回的原公网坐标供客户端连接。
func relayListenFromPublic(publicAddr string) string {
	// 形如 ":7343" → 直接返回
	if strings.HasPrefix(publicAddr, ":") {
		return publicAddr
	}
	// 形如 "host:port" → 取端口，绑所有接口
	if i := strings.LastIndex(publicAddr, ":"); i >= 0 {
		return ":" + publicAddr[i+1:]
	}
	// 无端口 → 原样返回（让 relay.NewServer 报错）
	return publicAddr
}

// incrementPort 把 ":port" 或 "host:port" 的端口 +1，用于从中继端口推导
// 第二个 STUN 观测点端口。端口溢出（65535）回 1。
func incrementPort(addr string) string {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return addr
	}
	port, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return addr
	}
	port++
	if port > 65535 {
		port = 1
	}
	return addr[:i+1] + strconv.Itoa(port)
}

// staticWebHandler serves the static web export (on-disk webRoot first, then
// embedded single-binary web bundle), with SPA-style fallback to index.html.
func staticWebHandler(webRoot string) http.HandlerFunc {
	embedded := webembed.FS()
	hasDisk := webRoot != "" && fileExists(filepath.Join(webRoot, "index.html"))
	var fileServer http.Handler
	if webRoot != "" {
		fileServer = http.FileServer(http.Dir(webRoot))
	}

	serveEmbeddedFile := func(w http.ResponseWriter, r *http.Request, slashPath string) bool {
		if embedded == nil {
			return false
		}
		f, err := embedded.Open(slashPath)
		if err != nil {
			return false
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			return false
		}
		if rs, ok := f.(io.ReadSeeker); ok {
			http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
			return true
		}
		data, err := io.ReadAll(f)
		if err != nil {
			return false
		}
		http.ServeContent(w, r, st.Name(), st.ModTime(), bytes.NewReader(data))
		return true
	}

	return func(w http.ResponseWriter, r *http.Request) {
		// Root → index.html
		if r.URL.Path == "/" {
			if hasDisk {
				http.ServeFile(w, r, filepath.Join(webRoot, "index.html"))
				return
			}
			if serveEmbeddedFile(w, r, "index.html") {
				return
			}
			http.NotFound(w, r)
			return
		}

		// Sanitize path
		cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if cleanPath == "." || strings.HasPrefix(cleanPath, "..") {
			http.NotFound(w, r)
			return
		}

		// Dotfiles and dot-directories are never servable content: this is the
		// last line of defense in case a secret file (.jwt-secret, .env, *.db)
		// is ever dropped into the web root by accident.
		for _, seg := range strings.Split(cleanPath, string(filepath.Separator)) {
			if strings.HasPrefix(seg, ".") {
				http.NotFound(w, r)
				return
			}
		}

		if webRoot != "" && fileServer != nil {
			target := filepath.Join(webRoot, filepath.FromSlash(cleanPath))
			info, err := os.Stat(target)

			// Exact file match → serve it
			if err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}

			// Directory with index.html → serve that
			if err == nil && info.IsDir() {
				indexPath := filepath.Join(target, "index.html")
				if _, indexErr := os.Stat(indexPath); indexErr == nil {
					http.ServeFile(w, r, indexPath)
					return
				}
			}

			// .html fallback: /login → /login.html
			htmlPath := target + ".html"
			if _, htmlErr := os.Stat(htmlPath); htmlErr == nil {
				http.ServeFile(w, r, htmlPath)
				return
			}

			if hasDisk {
				if hasFileExtension(r.URL.Path) {
					http.NotFound(w, r)
					return
				}
				parentDir := filepath.Dir(target)
				dynamicPage := filepath.Join(parentDir, "_.html")
				if fileExists(dynamicPage) {
					http.ServeFile(w, r, dynamicPage)
					return
				}
				http.ServeFile(w, r, filepath.Join(webRoot, "index.html"))
				return
			}
		}

		slashPath := filepath.ToSlash(cleanPath)
		if serveEmbeddedFile(w, r, slashPath) {
			return
		}
		if hasFileExtension(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if serveEmbeddedFile(w, r, "index.html") {
			return
		}
		http.NotFound(w, r)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasFileExtension(urlPath string) bool {
	lastSegment := urlPath
	if i := strings.LastIndex(urlPath, "/"); i >= 0 {
		lastSegment = urlPath[i+1:]
	}
	return strings.Contains(lastSegment, ".")
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/v1/") {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		next.ServeHTTP(w, r)
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
