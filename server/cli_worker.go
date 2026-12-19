package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/daemon"
	"github.com/vantaloom/hub/internal/directtls"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/ops"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
	"github.com/vantaloom/hub/internal/updater"
	"github.com/vantaloom/hub/internal/webembed"
)

func cmdReset2FA(args []string) int {
	fs := flag.NewFlagSet("reset-2fa", flag.ContinueOnError)
	dataDir := fs.String("data-dir", daemon.DefaultDataDir(), "hub data directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	absDir, _ := filepath.Abs(*dataDir)
	dbPath := daemon.DBFilePath(absDir)
	if _, err := os.Stat(dbPath); err != nil {
		fmt.Fprintf(os.Stderr, "未找到数据库文件 %s\n", dbPath)
		return 1
	}
	signingKey, err := daemon.LoadOrCreateSigningKey(absDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取签名密钥失败: %v\n", err)
		return 1
	}
	auth.InitJWTSecret(signingKey)
	st, err := store.New(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "打开数据库失败: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := ops.ResetTwoFactor(st); err != nil {
		fmt.Fprintf(os.Stderr, "重置内部运维 2FA 失败: %v\n", err)
		return 1
	}
	fmt.Println("已重置本机内部运维台 2FA 绑定。重新访问 http://127.0.0.1:<port> 即可重新扫码初始化。")
	return 0
}

func cmdService(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: vantaloom-hub service <install|uninstall> [--port <port>] [--data-dir <dir>]")
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "install":
		cf, err := parseCommonFlags("service install", args[1:])
		if err != nil {
			return 2
		}
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取可执行文件路径失败: %v\n", err)
			return 1
		}
		target, err := daemon.InstallBootService(exe, cf.dataDir, cf.port)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		fmt.Printf("已注册开机自启服务: %s\n", target)
		return 0
	case "uninstall", "remove":
		if err := daemon.UninstallBootService(); err != nil {
			fmt.Fprintf(os.Stderr, "卸载服务失败: %v\n", err)
			return 1
		}
		fmt.Println("已移除 Vantaloom Hub 开机自启服务。")
		return 0
	default:
		fmt.Fprintf(os.Stderr, "未知 service 操作 %q（支持 install / uninstall）\n", sub)
		return 2
	}
}

func resolveStaticWebRoot(explicit string) string {
	if explicit != "" {
		if abs, err := filepath.Abs(explicit); err == nil && fileExists(filepath.Join(abs, "index.html")) {
			return abs
		}
	}
	if envWeb := strings.TrimSpace(os.Getenv("HUB_WEB_DIR")); envWeb != "" {
		if abs, err := filepath.Abs(envWeb); err == nil && fileExists(filepath.Join(abs, "index.html")) {
			return abs
		}
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		for _, rel := range []string{
			filepath.Join(exeDir, "web", "out"),
			filepath.Join(exeDir, "web"),
			filepath.Join(exeDir, "..", "web", "out"),
		} {
			if abs, err := filepath.Abs(rel); err == nil && fileExists(filepath.Join(abs, "index.html")) {
				return abs
			}
		}
	}
	for _, rel := range []string{filepath.Join("web", "out"), "web"} {
		if abs, err := filepath.Abs(rel); err == nil && fileExists(filepath.Join(abs, "index.html")) {
			return abs
		}
	}
	return ""
}

func runManagedHubWorker(dataDir string, mgmtPort int, initialPublicPort int, explicitWebDir string) int {
	if err := daemon.EnsureDataLayout(dataDir); err != nil {
		log.Printf("Failed to prepare data dir %s: %v", dataDir, err)
		return 1
	}

	logRing := ops.NewLogRing(400)
	log.SetOutput(io.MultiWriter(os.Stderr, logRing))

	signingKey, err := daemon.LoadOrCreateSigningKey(dataDir)
	if err != nil {
		log.Printf("Failed to initialize signing key: %v", err)
		return 1
	}
	auth.InitJWTSecret(signingKey)

	dbPath := daemon.DBFilePath(dataDir)
	st, err := store.New(dbPath)
	if err != nil {
		log.Printf("Failed to open SQLite store (%s): %v", dbPath, err)
		return 1
	}
	defer st.Close()

	auth.SetAccountChecker(st.UserExists)
	auth.SetTokenStateProvider(st)

	regEnv := registrationConfigFromEnv()
	cfgOverrides := ops.DefaultConfigOverrides{
		PublicPort:     initialPublicPort,
		VerifyEmail:    regEnv.Mailer != nil && regEnv.VerifyEmail,
		VerifyEmailSet: true,
	}
	cfgPath := daemon.ConfigFilePath(dataDir)
	runtimeCfg, cfgExisted, err := ops.LoadOrInitConfig(cfgPath, cfgOverrides)
	if err != nil {
		log.Printf("Failed to load runtime config: %v", err)
		return 1
	}
	seededSMTP := ops.SeedSMTPFromEnvIfUnset(st, runtimeCfg)
	seededExt := ops.SeedIngressAndSearchFromEnvIfUnset(st, runtimeCfg)
	if seededSMTP || seededExt {
		_ = ops.SaveConfig(cfgPath, runtimeCfg)
	}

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
	go st.Usage.Start(bgCtx)
	go runGC(bgCtx, st)

	sig := signaling.NewServer()
	sig.SetMachineAuthorizer(func(userID, machineID string) bool {
		ok, err := st.UserCanReachMachine(userID, machineID)
		return err == nil && ok
	})

	directSrv := directtls.NewServer()
	directSrv.SetStatsTracker(statsTracker)
	directKeyFile := strings.TrimSpace(os.Getenv("HUB_DIRECT_KEY_FILE"))
	if directKeyFile == "" {
		legacyPem := filepath.Join(filepath.Dir(dbPath), "direct-tls-key.pem")
		defaultPem := filepath.Join(dataDir, "direct-tls-key.pem")
		if fileExists(legacyPem) {
			directKeyFile = legacyPem
		} else {
			directKeyFile = defaultPem
		}
	}
	directSrv.SetKeyFile(directKeyFile)

	pluginsDir := os.Getenv("HUB_PLUGINS_DIR")
	if pluginsDir == "" {
		pluginsDir = filepath.Join(dataDir, "plugins")
	}

	apiSrv := api.NewServer(st, sig, nil, "", pluginsDir, runtimeCfg.Search.Endpoint, "")
	apiSrv.SetStatsTracker(statsTracker)
	ops.ApplySearchToRuntime(st, apiSrv, runtimeCfg)
	directSrv.SetDirectHandler("/api/", apiSrv.MachineIngress())
	apiSrv.ConfigureOfficialDirect(func() (string, string) {
		addr := directSrv.DirectPublicAddr()
		if addr == "" {
			return "", ""
		}
		return "https://" + addr + "/api/official/v1", directSrv.SPKIFingerprint()
	})
	go apiSrv.RunOfficialGC(bgCtx)
	go apiSrv.RunChannelPingProber(bgCtx)

	regEnv.VerifyEmail = runtimeCfg.VerifyEmail
	if builtMailer, _, mErr := ops.BuildMailerFromRuntime(st, runtimeCfg.SMTP); mErr == nil && builtMailer != nil {
		regEnv.Mailer = builtMailer
		regEnv.DailyMailLimit = runtimeCfg.SMTP.DailyMailLimit
	}
	log.Printf("  Register:   %s", apiSrv.ConfigureRegistration(regEnv))
	if regEnv.Mailer != nil || runtimeCfg.SMTP.AllowedDomains != "" {
		apiSrv.SetRuntimeMailerAndDomains(regEnv.Mailer, runtimeCfg.SMTP.DailyMailLimit, runtimeCfg.SMTP.AllowedDomains)
	}
	apiSrv.SetRuntimeAuthPolicy(runtimeCfg.VerifyEmail, runtimeCfg.RegistrationOpen)
	if err := ops.ApplyIngressToRuntime(bgCtx, directSrv, apiSrv, runtimeCfg); err != nil {
		log.Printf("[ingress] 初始直连监听受阻（可通过本机运维台调整）: %v", err)
	}

	edgeBridgeSvc, ebErr := edgebridge.NewService(edgebridge.Options{
		RootDir:       filepath.Join(dataDir, "edge-bridge"),
		InitialConfig: runtimeCfg.EdgeBridge,
		PrivateKeyPEM: ops.LoadSealedEdgePrivateKey(st),
		Stats:         statsTracker,
	})
	if ebErr != nil {
		log.Printf("[edge-bridge] 初始化失败: %v", ebErr)
	} else {
		go edgeBridgeSvc.Start(bgCtx)
	}

	npmMirrorSvc, nmErr := npmmirror.NewService(npmmirror.Options{
		RootDir:       filepath.Join(dataDir, "npm-mirror"),
		InitialConfig: runtimeCfg.NpmMirror,
		PublicURLGetter: func() string {
			return runtimeCfg.PublicURL
		},
	})
	if nmErr != nil {
		log.Printf("[npm-mirror] 初始化失败: %v", nmErr)
	} else {
		apiSrv.SetNpmMirrorHandler(npmMirrorSvc)
		go npmMirrorSvc.Start(bgCtx)
	}

	webRoot := resolveStaticWebRoot(explicitWebDir)
	publicMux := newTopMux(apiSrv, webRoot)
	publicHandler := withSecurityHeaders(withCORS(publicMux))

	pubMgr := ops.NewPublicListenerManager(publicHandler)
	pubMgr.SetStatsTracker(statsTracker)
	defer pubMgr.Close()
	snap, pubErr := pubMgr.StartInitial(runtimeCfg.PublicHost, runtimeCfg.PublicPort, mgmtPort, !cfgExisted)
	if pubErr != nil {
		log.Printf("[public] 初始对外监听 %s:%d 启动受阻（可通过本机运维台调整）: %v", runtimeCfg.PublicHost, runtimeCfg.PublicPort, pubErr)
	} else {
		if snap.Port != runtimeCfg.PublicPort {
			runtimeCfg.PublicPort = snap.Port
			_ = ops.SaveConfig(cfgPath, runtimeCfg)
		}
		log.Printf("[public] 对外监听已就绪 %s", snap.BoundAddr)
	}

	opsLn, err := ops.ListenLoopbackExclusive(mgmtPort)
	if err != nil {
		log.Printf("[ops] 无法绑定本机内部运维端口 127.0.0.1:%d: %v", mgmtPort, err)
		return 1
	}

	supervised := os.Getenv(daemon.EnvSupervised) == "1"
	restarts, _ := strconv.Atoi(os.Getenv(daemon.EnvRestartCount))
	ctrlToken := strings.TrimSpace(os.Getenv(daemon.EnvControlToken))
	if ctrlToken == "" {
		ctrlToken, _ = daemon.LoadOrCreateControlToken(dataDir)
	}

	stopCh := make(chan bool, 1)
	opsSrv := ops.NewServer(ops.ServerOptions{
		Store:        st,
		APIServer:    apiSrv,
		DirectTLS:    directSrv,
		PublicMgr:    pubMgr,
		EdgeBridge:   edgeBridgeSvc,
		NetStats:     statsTracker,
		NpmMirror:    npmMirrorSvc,
		RuntimeCtx:   bgCtx,
		Config:       runtimeCfg,
		ConfigPath:   cfgPath,
		DBPath:       dbPath,
		DataDir:      dataDir,
		LogFilePath:  daemon.LogFilePath(dataDir),
		LogRing:      logRing,
		WebRoot:      webRoot,
		EmbeddedWeb:  webembed.FS(),
		MgmtPort:     mgmtPort,
		Supervised:   supervised,
		RestartCount: restarts,
		ControlToken: ctrlToken,
		StartedAt:    time.Now().UTC(),
		OnStopRequest: func(restart bool) {
			select {
			case stopCh <- restart:
			default:
			}
		},
	})

	opsHTTP := &http.Server{
		Handler:           opsSrv,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	log.Printf("Vantaloom Hub v%s started (Ops: http://127.0.0.1:%d, Public: %s)",
		updater.NormalizeVersion(updater.Version), mgmtPort, snap.BoundAddr)

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- opsHTTP.Serve(opsLn)
	}()

	sigOS := make(chan os.Signal, 1)
	signal.Notify(sigOS, syscall.SIGINT, syscall.SIGTERM)

	restartRequested := false
	select {
	case <-sigOS:
		log.Println("Received OS shutdown signal, stopping...")
	case restartRequested = <-stopCh:
		log.Printf("Received control shutdown (restart=%t)...", restartRequested)
	case serr := <-serveErrCh:
		if serr != nil && serr != http.ErrServerClosed {
			log.Printf("Ops HTTP server error: %v", serr)
			return 1
		}
	}

	bgCancel()
	shCtx, shCancel := context.WithTimeout(context.Background(), 3*time.Second)
	_ = opsHTTP.Shutdown(shCtx)
	shCancel()
	pubMgr.Close()
	_ = st.Close()

	if restartRequested {
		return updater.ExitCodeUpdateRestart
	}
	return 0
}
