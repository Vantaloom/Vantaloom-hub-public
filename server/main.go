// Vantaloom Hub — Multi-machine mesh topology, official VMH gateway & plugin market server
package main

import (
	"context"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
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

const usageRetention = 90 * 24 * time.Hour

func main() {
	if !shouldUseLegacyFlagMode(os.Args[1:]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	addr := flag.String("addr", ":9800", "HTTP listen address")
	dbPath := flag.String("db", "hub.db", "SQLite database path")
	jwtSecret := flag.String("secret", "", "JWT signing secret (auto-generated if empty)")
	webDir := flag.String("web", "web", "Path to static web directory")
	skillsDir := flag.String("skills", "skills", "Legacy flag kept for CLI compatibility")
	pluginsDir := flag.String("plugins", "plugins", "Path to the read-only official plugin package directory")
	flag.Parse()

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
	if envPlugins := os.Getenv("HUB_PLUGINS_DIR"); envPlugins != "" {
		*pluginsDir = envPlugins
	}

	searchURL := os.Getenv("VANTALOOM_HUB_SEARCH_URL")
	searchKey := os.Getenv("VANTALOOM_HUB_SEARCH_KEY")

	logRing := ops.NewLogRing(400)
	log.SetOutput(io.MultiWriter(os.Stderr, logRing))

	auth.InitJWTSecret(*jwtSecret)

	st, err := store.New(*dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize store: %v", err)
	}
	defer st.Close()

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

	sig := signaling.NewServer()
	sig.SetMachineAuthorizer(func(userID, machineID string) bool {
		ok, err := st.UserCanReachMachine(userID, machineID)
		return err == nil && ok
	})

	directSrv := directtls.NewServer()
	directSrv.SetStatsTracker(statsTracker)
	directKeyFile := strings.TrimSpace(os.Getenv("HUB_DIRECT_KEY_FILE"))
	if directKeyFile == "" {
		directKeyFile = filepath.Join(filepath.Dir(*dbPath), "direct-tls-key.pem")
	}
	directSrv.SetKeyFile(directKeyFile)

	_ = *skillsDir
	pluginsRoot, _ := filepath.Abs(*pluginsDir)

	apiSrv := api.NewServer(st, sig, nil, "", pluginsRoot, searchURL, searchKey)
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

	auth.SetAccountChecker(st.UserExists)
	auth.SetTokenStateProvider(st)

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

	if err := ops.ApplyIngressToRuntime(bgCtx, directSrv, apiSrv, runtimeCfg); err != nil {
		log.Printf("[ingress] 直连 TLS 启动受阻: %v", err)
	} else if bound := directSrv.DirectBoundAddr(); bound != "" {
		log.Printf("[ingress] 直连 TLS 监听 %s (公网坐标 %s)", bound, directSrv.DirectPublicAddr())
	}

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

	webRoot, _ := filepath.Abs(*webDir)
	mux := newTopMux(apiSrv, webRoot)
	topHandler := withSecurityHeaders(withCORS(mux))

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
			log.Printf("[ops] 本机内部运维端口 127.0.0.1:%d 未启用: %v", opsPort, opsErr)
		} else {
			ctrlToken := ""
			if dataDir != "" {
				ctrlToken, _ = daemon.LoadOrCreateControlToken(dataDir)
			}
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
